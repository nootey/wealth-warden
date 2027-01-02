<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import dayjs from "dayjs";
import { useRegle } from "@regle/core";
import { maxLength, required } from "@regle/rules";
import {
  decimalMax,
  decimalMin,
  decimalValid,
} from "../../../validators/currency.ts";
import currencyHelper from "../../../utils/currency_helper.ts";
import vueHelper from "../../../utils/vue_helper.ts";
import { usePermissions } from "../../../utils/use_permissions.ts";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import { useReceiptScanStore } from "../../../services/stores/receipt_scan_store.ts";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useTransactionStore } from "../../../services/stores/transaction_store.ts";
import { useWsStore } from "../../../services/stores/ws_store.ts";
import AmountInput from "../../components/base/AmountInput.vue";
import BaseForm from "../../components/base/BaseForm.vue";
import DisplayStatus from "../../components/base/DisplayStatus.vue";
import ShowLoading from "../../components/base/ShowLoading.vue";
import ValidationError from "../../components/validation/ValidationError.vue";
import ReceiptScanItems from "./ReceiptScanItems.vue";
import type { Account } from "../../../models/account_models.ts";
import type {
  ReceiptScan,
  ReceiptScanRow,
} from "../../../models/receipt_scan_models.ts";
import type { CurrencyInfo } from "../../../models/settings_models.ts";
import type { ReceiptScanPayload } from "../../../models/ws_models.ts";

const props = defineProps<{
  scanId: number;
}>();

const emit = defineEmits<{
  (event: "changed", transactionsChanged: boolean): void;
}>();

const accountStore = useAccountStore();
const scanStore = useReceiptScanStore();
const settingsStore = useSettingsStore();
const toastStore = useToastStore();
const transactionStore = useTransactionStore();
const wsStore = useWsStore();
const { hasPermission } = usePermissions();

const scan = ref<ReceiptScan | null>(null);
const photoUrl = ref<string | null>(null);
const currencies = ref<CurrencyInfo[]>([]);
const defaultAccountId = ref<number | null>(null);
const submitting = ref(false);
const deleteDialog = ref(false);
const deleteTransactions = ref(false);
const rows = ref<ReceiptScanRow[]>([]);
const itemsRef = ref<InstanceType<typeof ReceiptScanItems> | null>(null);

const record = ref({
  account_id: null as number | null,
  shop: "",
  receipt_date: null as Date | null,
  amount: null as string | null,
  currency: null as string | null,
  category_id: null as number | null,
});

const { r$ } = useRegle(record, {
  account_id: { required },
  shop: { maxLength: maxLength(255) },
  receipt_date: { required },
  amount: {
    required,
    decimalValid,
    decimalMin: decimalMin("0.01"),
    decimalMax: decimalMax(1_000_000_000),
  },
  currency: { required },
  category_id: {},
});

const amountRef = computed({
  get: () => record.value.amount,
  set: (v) => (record.value.amount = v),
});
const { number: amountNumber } = currencyHelper.useMoneyField(amountRef, 2);

const accounts = computed<Account[]>(() =>
  accountStore.accounts.filter((a: Account) => a.is_active && !a.closed_at),
);
const categories = computed(() =>
  transactionStore.categories.filter(
    (c) => c.classification === "expense" && c.parent_id != null,
  ),
);

const confirmedItems = computed(() =>
  scan.value?.status === "confirmed"
    ? (scan.value.items ?? []).filter((i) => i.transaction_id !== null)
    : [],
);
const confirmLabel = computed(() =>
  rows.value.length > 1
    ? `Confirm ${rows.value.length} transactions`
    : "Confirm",
);

const canManage = computed(() => hasPermission("manage_data"));
const isWaiting = computed(() => scan.value?.status === "waiting");
const isEditable = computed(() => isWaiting.value && canManage.value);
const canReject = computed(
  () =>
    canManage.value &&
    ["queued", "processing", "waiting", "failed"].includes(
      scan.value?.status ?? "",
    ),
);
const canRetry = computed(
  () =>
    canManage.value &&
    ["waiting", "rejected", "failed"].includes(scan.value?.status ?? ""),
);

const canDelete = computed(
  () =>
    canManage.value &&
    !["queued", "processing"].includes(scan.value?.status ?? ""),
);

const hasTransactions = computed(
  () =>
    !!scan.value &&
    (scan.value.transaction_id !== null ||
      (scan.value.items ?? []).some((i) => i.transaction_id !== null)),
);

const accountCurrency = computed(
  () => accounts.value.find((a) => a.id === record.value.account_id)?.currency,
);
const currencyDiffers = computed(
  () =>
    isEditable.value &&
    !!record.value.currency &&
    !!accountCurrency.value &&
    record.value.currency !== accountCurrency.value,
);

const notice = computed(() => {
  switch (scan.value?.status) {
    case "queued":
    case "processing":
      return "The receipt is being read. This can take a few minutes.";
    case "failed":
      return scan.value.error;
    case "confirmed":
      return scan.value.auto_confirmed ? "Confirmed automatically." : null;
    case "waiting":
      if (scan.value.result_status === "not_an_invoice") {
        return "This photo does not look like a receipt.";
      }
      return scan.value.result_status === "ok"
        ? null
        : "The date or the total is not certain. Compare them with the photo.";
    default:
      return null;
  }
});

let unsubscribe: (() => void) | null = null;

onMounted(async () => {
  unsubscribe = wsStore.on("receipt_scan.updated", (payload) => {
    const id = (payload as ReceiptScanPayload | undefined)?.scan_id;
    if (id === props.scanId && !submitting.value) loadScan();
  });
  await loadOptions();
  await loadScan();
  await loadPhoto();
});

onBeforeUnmount(() => {
  unsubscribe?.();
  if (photoUrl.value) URL.revokeObjectURL(photoUrl.value);
});

async function loadOptions() {
  try {
    const [settings, available] = await Promise.all([
      settingsStore.getReceiptScanSettings(),
      settingsStore.getAvailableCurrencies(),
    ]);
    defaultAccountId.value = settings.account_id;
    currencies.value = available.data;
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function loadScan() {
  try {
    const loaded = await scanStore.getScan(props.scanId);
    const preselected =
      accounts.value.find((a) => a.id === defaultAccountId.value) ??
      accounts.value.find(
        (a) => a.is_default && a.account_type?.sub_type === "checking",
      );
    record.value = {
      account_id: preselected?.id ?? null,
      shop: loaded.shop ?? "",
      // Only the day counts, so the time zone must not touch it.
      receipt_date: loaded.receipt_date
        ? dayjs(loaded.receipt_date.slice(0, 10)).toDate()
        : null,
      amount: loaded.amount,
      currency: loaded.currency,
      category_id:
        categories.value.find((c) => c.id === loaded.category_id)?.id ?? null,
    };
    rows.value = (loaded.items ?? []).map((item) => ({
      key: item.id,
      item_ids: [item.id],
      name: item.name,
      amount: item.amount,
      category_id:
        categories.value.find((c) => c.id === item.category_id)?.id ?? null,
    }));
    scan.value = loaded;
    r$.$reset();
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function loadPhoto() {
  if (!scan.value || scan.value.photo_removed_at) return;
  try {
    photoUrl.value = URL.createObjectURL(
      await scanStore.getPhoto(props.scanId),
    );
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function run(
  action: () => Promise<{ title: string; message: string }>,
  transactionsChanged = false,
) {
  if (submitting.value) return;
  submitting.value = true;
  try {
    toastStore.successResponseToast(await action());
    emit("changed", transactionsChanged);
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    submitting.value = false;
  }
}

function openDelete() {
  deleteTransactions.value = false;
  deleteDialog.value = true;
}

async function deleteScan() {
  await run(
    () => scanStore.deleteScan(props.scanId, deleteTransactions.value),
    deleteTransactions.value,
  );
  deleteDialog.value = false;
}

async function confirmScan() {
  if (!isEditable.value || currencyDiffers.value) return;
  const { valid } = await r$.$validate();
  const itemsValid = await itemsRef.value?.validate();
  if (!valid || itemsValid === false) return;

  await run(
    () =>
      scanStore.confirmScan(props.scanId, {
        account_id: record.value.account_id!,
        shop: record.value.shop,
        receipt_date: dayjs(record.value.receipt_date).format("YYYY-MM-DD"),
        amount: record.value.amount!,
        currency: record.value.currency!,
        category_id: record.value.category_id,
        transactions: rows.value.map((row) => ({
          item_ids: row.item_ids,
          name: row.name,
          amount: row.amount,
          category_id: row.category_id,
        })),
      }),
    true,
  );
}
</script>

<template>
  <Dialog
    v-model:visible="deleteDialog"
    class="rounded-dialog"
    :breakpoints="{ '501px': '90vw' }"
    :modal="true"
    :style="{ width: '400px' }"
    header="Delete scan?"
  >
    <div class="flex flex-col gap-4">
      <span>This will delete the scan and its photo.</span>
      <div v-if="hasTransactions" class="flex items-center gap-2">
        <Checkbox
          v-model="deleteTransactions"
          input-id="delete-scan-transactions"
          binary
          :disabled="submitting"
        />
        <label for="delete-scan-transactions" class="cursor-pointer">
          Also delete the created transactions
        </label>
      </div>
      <div class="flex flex-row gap-2">
        <Button
          class="outline-button flex-1"
          label="Cancel"
          :disabled="submitting"
          @click="deleteDialog = false"
        />
        <Button
          class="delete-button flex-1"
          label="Delete"
          :disabled="submitting"
          :loading="submitting"
          @click="deleteScan"
        />
      </div>
    </div>
  </Dialog>

  <ShowLoading v-if="!scan" :num-fields="5" />

  <div v-else class="flex flex-col gap-4 p-1">
    <div class="flex flex-row items-center gap-3">
      <DisplayStatus :status="scan.status" />
      <span v-if="notice" class="text-sm text-muted">{{ notice }}</span>
    </div>

    <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
      <a
        v-if="photoUrl"
        :href="photoUrl"
        target="_blank"
        rel="noopener"
        class="self-start rounded-xl border border-line bg-sunken overflow-hidden"
      >
        <img
          :src="photoUrl"
          alt="Photo of the receipt"
          class="w-full max-h-[60vh] object-contain"
        />
      </a>
      <div
        v-else
        class="flex items-center justify-center rounded-xl border border-line bg-sunken h-40 text-sm text-muted"
      >
        <span v-if="scan.photo_removed_at">Photo removed</span>
      </div>

      <BaseForm
        class="flex flex-col gap-4"
        :disabled="submitting || !isEditable"
        @submit="confirmScan"
      >
        <div v-if="isWaiting" class="flex flex-col gap-1">
          <ValidationError is-required :message="r$.account_id.$errors[0]">
            <label>Account</label>
          </ValidationError>
          <Select
            v-model="record.account_id"
            :options="accounts"
            option-label="name"
            option-value="id"
            filter
            size="small"
            placeholder="Select account"
            :disabled="!isEditable"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError :message="r$.shop.$errors[0]">
            <label>Shop</label>
          </ValidationError>
          <InputText
            v-model="record.shop"
            size="small"
            :disabled="!isEditable"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError is-required :message="r$.receipt_date.$errors[0]">
            <label>Date</label>
          </ValidationError>
          <DatePicker
            v-model="record.receipt_date"
            date-format="dd/mm/yy"
            show-icon
            fluid
            icon-display="input"
            size="small"
            :max-date="dayjs().endOf('day').toDate()"
            :disabled="!isEditable"
          />
        </div>

        <div class="grid grid-cols-2 gap-4">
          <div class="flex flex-col gap-1 min-w-0">
            <ValidationError is-required :message="r$.amount.$errors[0]">
              <label>Total</label>
            </ValidationError>
            <AmountInput
              v-model="amountNumber"
              size="small"
              fluid
              :min-fraction-digits="2"
              :max-fraction-digits="2"
              :locale="
                vueHelper.getCurrencyLocale(settingsStore.defaultCurrency)
              "
              :disabled="!isEditable"
            />
          </div>
          <div class="flex flex-col gap-1 min-w-0">
            <ValidationError is-required :message="r$.currency.$errors[0]">
              <label>Currency</label>
            </ValidationError>
            <Select
              v-model="record.currency"
              :options="currencies"
              option-label="value"
              option-value="value"
              :filter-fields="['label']"
              filter
              size="small"
              placeholder="Select currency"
              :disabled="!isEditable"
            />
          </div>
        </div>
        <span v-if="currencyDiffers" class="text-sm text-loss">
          The account is in {{ accountCurrency }}. Enter the total in
          {{ accountCurrency }} and change the currency.
        </span>

        <div
          v-if="rows.length === 0 || !isWaiting"
          v-show="confirmedItems.length === 0"
          class="flex flex-col gap-1"
        >
          <ValidationError :message="r$.category_id.$errors[0]">
            <label>Category</label>
          </ValidationError>
          <Select
            v-model="record.category_id"
            :options="categories"
            option-label="display_name"
            option-value="id"
            filter
            show-clear
            size="small"
            placeholder="Select category"
            :disabled="!isEditable"
          />
        </div>

        <ReceiptScanItems
          v-if="isEditable"
          ref="itemsRef"
          v-model="rows"
          :total="record.amount"
          :currency="record.currency"
          :shop="record.shop"
          :categories="categories"
          :default-category-id="record.category_id"
          :disabled="submitting"
          @use-as-total="(total) => (record.amount = total)"
        />

        <div v-if="confirmedItems.length > 0" class="flex flex-col gap-2">
          <label>Items</label>
          <div
            v-for="item in confirmedItems"
            :key="item.id"
            class="flex flex-row justify-between gap-3 text-sm"
          >
            <span class="min-w-0">
              {{ item.name }}
              <span class="text-muted">
                {{
                  categories.find((c) => c.id === item.category_id)
                    ?.display_name
                }}
              </span>
            </span>
            <span class="tabular-nums whitespace-nowrap">
              {{
                vueHelper.displayAsCurrency(
                  item.amount,
                  scan.currency ?? undefined,
                )
              }}
            </span>
          </div>
        </div>

        <Button
          v-if="isEditable"
          class="main-button"
          :label="confirmLabel"
          :disabled="submitting || currencyDiffers"
          :loading="submitting"
          @click="confirmScan"
        />
        <div v-if="canManage" class="flex flex-row gap-2">
          <Button
            v-if="canRetry"
            class="outline-button flex-1"
            label="Retry"
            :disabled="submitting"
            @click="run(() => scanStore.retryScan(scanId))"
          />
          <Button
            v-if="canReject"
            class="delete-button flex-1"
            label="Reject"
            :disabled="submitting"
            @click="run(() => scanStore.rejectScan(scanId))"
          />
          <Button
            v-if="canDelete"
            class="delete-button flex-1"
            label="Delete"
            :disabled="submitting"
            @click="openDelete"
          />
        </div>
      </BaseForm>
    </div>

    <details v-if="scan.result" class="text-sm">
      <summary class="cursor-pointer text-muted">Raw result</summary>
      <pre
        class="mt-2 p-3 max-h-80 overflow-auto rounded-xl border border-line bg-sunken text-xs"
        >{{ JSON.stringify(scan.result, null, 2) }}</pre>
    </details>
  </div>
</template>
