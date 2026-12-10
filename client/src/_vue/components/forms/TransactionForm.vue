<script setup lang="ts">
import { useSharedStore } from "../../../services/stores/shared_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useTransactionStore } from "../../../services/stores/transaction_store.ts";
import { computed, nextTick, onMounted, ref } from "vue";
import type {
  Category,
  Transaction,
  Transfer,
} from "../../../models/transaction_models.ts";
import {
  isPartiallyEditable,
  isTransactionDeletable,
  isTransactionEditable,
} from "../../../models/transaction_models.ts";
import { required } from "@regle/rules";
import {
  decimalValid,
  decimalMin,
  decimalMax,
} from "../../../validators/currency.ts";
import { useRegle } from "@regle/core";
import ValidationError from "../validation/ValidationError.vue";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import type { Account } from "../../../models/account_models.ts";
import dayjs from "dayjs";
import dateHelper from "../../../utils/date_helper.ts";
import currencyHelper from "../../../utils/currency_helper.ts";
import vueHelper from "../../../utils/vue_helper.ts";
import searchHelper from "../../../utils/search_helper.ts";
import TransferForm from "./TransferForm.vue";
import ShowLoading from "../base/ShowLoading.vue";
import { useConfirm } from "primevue/useconfirm";
import { usePermissions } from "../../../utils/use_permissions.ts";
import AvailableBalance from "../base/AvailableBalance.vue";
import AmountInput from "../base/AmountInput.vue";
import utc from "dayjs/plugin/utc";
import timezone from "dayjs/plugin/timezone";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import type { UserSettings } from "../../../models/settings_models.ts";
import AuditTrail from "../base/AuditTrail.vue";
import BaseForm from "../base/BaseForm.vue";

dayjs.extend(utc);
dayjs.extend(timezone);

const props = defineProps<{
  mode?: "create" | "update";
  recordId?: number | null;
}>();

const emit = defineEmits<{
  (event: "completeTxOperation"): void;
  (event: "completeTrOperation"): void;
  (event: "completeTxDelete"): void;
}>();

const sharedStore = useSharedStore();
const toastStore = useToastStore();
const transactionStore = useTransactionStore();
const accountStore = useAccountStore();
const settingsStore = useSettingsStore();

const confirm = useConfirm();
const { hasPermission } = usePermissions();

const loading = ref(false);
const submitting = ref(false);
const defaultPreSelected = ref(false);
const userSettings = ref<UserSettings>();
const idempotencyKey = ref(crypto.randomUUID());

const isGlobalReadOnly = computed(
  () =>
    !!record.value.deleted_at ||
    !isTransactionEditable(record.value.transaction_type),
);

const isAccountRestricted = computed<boolean>(() => {
  const acc = record.value.account as Account | null | undefined;
  return (
    !!acc && typeof acc === "object" && (!!acc.closed_at || !acc.is_active)
  );
});

const isFormReadOnly = computed<boolean>(
  () => isGlobalReadOnly.value || isAccountRestricted.value,
);

const isRecordPartiallyEditable = computed(() =>
  isPartiallyEditable(record.value.transaction_type),
);

const isOpeningTransaction = computed(
  () => record.value.transaction_type === "opening",
);

const isFieldLocked = computed<boolean>(
  () => isFormReadOnly.value || isRecordPartiallyEditable.value,
);

const isDateLocked = computed<boolean>(
  () => isFormReadOnly.value || isOpeningTransaction.value,
);

const isTxnDeleted = computed(() => !!record.value.deleted_at);
const isAccountDeleted = computed(() => !!record.value.account?.closed_at);
const isAccountActive = computed(() => !!record.value.account?.is_active);

const canRestore = computed(
  () =>
    isTransactionDeletable(record.value.transaction_type) &&
    isFormReadOnly.value &&
    isTxnDeleted.value &&
    !isAccountDeleted.value &&
    isAccountActive.value,
);

const showCantRestore = computed(
  () => isFormReadOnly.value && isTxnDeleted.value && !canRestore.value,
);

const isTransferSelected = computed(
  () => (selectedParentCategory.value?.name ?? "").toLowerCase() === "transfer",
);

const accounts = ref<Account[]>([]);
const transfer = ref<Transfer>({
  source_id: null,
  destination_id: null,
  amount: null,
  notes: null,
  deleted_at: null,
  created_at: null,
  from: null,
  to: null,
});
const transferFormRef = ref<InstanceType<typeof TransferForm> | null>(null);

const record = ref<Transaction>(initData());

const amountRef = computed({
  get: () => record.value.amount,
  set: (v) => (record.value.amount = v),
});
const { number: amountNumber } = currencyHelper.useMoneyField(amountRef, 2);

const allCategories = computed<Category[]>(() => transactionStore.categories);
const parentCategories = computed(() => {
  const base = allCategories.value.filter(
    (c) => c.display_name === "Expense" || c.display_name === "Income",
  );

  if (props.mode === "update") {
    return base;
  }

  return [
    ...base,
    {
      id: -1,
      name: "transfer",
      display_name: "Transfer",
      classification: "Transfer",
      parent_id: null,
    } as Category,
  ];
});

const selectedParentCategory = ref<Category | null>(
  parentCategories.value.find((cat) => cat.name === "expense") || null,
);

const availableCategories = computed<Category[]>(() => {
  return allCategories.value.filter(
    (category) => category.parent_id === selectedParentCategory.value?.id,
  );
});

const filteredCategories = ref<Category[]>([]);
const filteredAccounts = ref<Account[]>([]);

const rules = {
  category: {
    name: {},
  },
  account: {
    name: {
      required,
    },
  },
  direction: {
    required,
  },
  amount: {
    required,
    decimalValid,
    decimalMin: decimalMin("0.01"),
    decimalMax: decimalMax(1_000_000_000),
  },
  txn_date: {
    required,
  },
  description: {},
};

const { r$ } = useRegle(record, rules);

onMounted(async () => {
  // Fetch accounts first
  accounts.value = accountStore.accounts;
  await getSettings();

  if (props.mode === "update" && props.recordId) {
    await loadRecord(props.recordId);
  } else if (props.mode === "create") {
    // Pre-select default checking account
    const defaultChecking = accounts.value.find(
      (acc) => acc.is_default && acc.account_type?.sub_type === "checking",
    );
    if (defaultChecking) {
      record.value.account = defaultChecking;
      record.value.account_id = defaultChecking.id;
      defaultPreSelected.value = true;
    }
  }
});

async function getSettings() {
  try {
    const res = await settingsStore.getUserSettings();
    userSettings.value = res.data;
  } catch (e) {
    toastStore.errorResponseToast(e);
  }
}

function initData(): Transaction {
  return {
    id: null,
    account_id: null,
    category_id: null,
    category: {
      id: null,
      name: "",
      display_name: "",
      classification: "",
      necessity: null,
      is_default: true,
      parent_id: null,
      deleted_at: null,
    },
    account: {
      id: null,
      name: "",
      is_active: true,
      closed_at: null,
      account_type: {
        id: null,
        name: "",
        type: "",
        sub_type: "",
        classification: "",
      },
      balance: {
        balance: null,
        total_balance: null,
        market_value: null,
      },
      include_in_net_worth: true,
    },
    direction: "Expense",
    amount: null,
    txn_date: dayjs().toDate(),
    description: null,
    deleted_at: null,
    transaction_type: "ledger",
  };
}

const todayInUserTimezone = computed(() => {
  try {
    const tz = userSettings.value?.timezone;
    if (!tz) {
      // Fallback to browser's local timezone if settings not loaded
      return dayjs().startOf("day").toDate();
    }
    return dayjs().tz(tz).startOf("day").toDate();
  } catch (error) {
    // If timezone is invalid or dayjs fails, fallback to browser local time
    console.warn(
      "Failed to calculate date in user timezone, using local:",
      error,
    );
    return dayjs().startOf("day").toDate();
  }
});

function updateSelectedParentCategory($event: any) {
  if ($event) {
    selectedParentCategory.value = $event;
    record.value.category = null;
    filteredCategories.value = [];
  }
}

const searchCategory = (event: { query: string }) => {
  filteredCategories.value = searchHelper.filterByQuery(
    availableCategories.value,
    event.query,
    (record) => [record.display_name, record.name],
    { sort: true },
  );
};

const searchAccount = (event: { query: string }) => {
  filteredAccounts.value = searchHelper.filterByQuery(
    accounts.value,
    event.query,
    (record) => [record.name],
    { sort: true },
  );
};

async function isRecordValid() {
  const { valid: isValid } = await r$.$validate();
  if (!isValid) return false;
  return true;
}

async function loadRecord(id: number) {
  try {
    loading.value = true;
    const data = await sharedStore.getRecordByID("transactions", id, {
      deleted: true,
    });

    record.value = {
      ...initData(),
      ...data,
      txn_date: data.txn_date
        ? dayjs(data.txn_date).toDate()
        : dayjs().toDate(),
    };

    selectedParentCategory.value =
      parentCategories.value.find(
        (p) =>
          p.classification?.toLowerCase?.() ===
            String(data.direction).toLowerCase() ||
          p.name?.toLowerCase?.() === String(data.direction).toLowerCase(),
      ) || null;

    await nextTick();
    loading.value = false;
  } catch (err) {
    toastStore.errorResponseToast(err);
  }
}

async function manageRecord() {
  if (submitting.value) return;

  if (isFormReadOnly.value) {
    toastStore.infoResponseToast({
      title: "Not allowed",
      message: "This record is read only!",
    });
    return;
  }

  if (selectedParentCategory.value == null) {
    return;
  }

  submitting.value = true;
  try {
    if (selectedParentCategory.value.name.toLowerCase() == "transfer") {
      await startTransferOperation();
    } else {
      if (!(await isRecordValid())) return;
      await startTransactionOperation();
    }
  } finally {
    submitting.value = false;
  }
}

async function startTransactionOperation() {
  const txn_date = dateHelper.mergeDateWithCurrentTime(
    dayjs(record.value.txn_date).format("YYYY-MM-DD"),
    userSettings.value?.timezone || "UTC",
  );

  const recordData = {
    account_id: record.value.account.id,
    category_id: record.value.category?.id,
    direction: selectedParentCategory.value?.classification,
    amount: record.value.amount,
    txn_date: txn_date,
    description: record.value.description,
  };

  try {
    let response = null;

    switch (props.mode) {
      case "create":
        response = await sharedStore.createRecord(transactionStore.apiPrefix, {
          ...recordData,
          idempotency_key: idempotencyKey.value,
        });
        idempotencyKey.value = crypto.randomUUID();
        break;
      case "update":
        response = await sharedStore.updateRecord(
          transactionStore.apiPrefix,
          record.value.id!,
          recordData,
        );
        break;
      default:
        emit("completeTxOperation");
        break;
    }

    // record.value = initData();
    if (response?.code === 208) {
      toastStore.infoResponseToast(response);
    } else {
      toastStore.successResponseToast(response);
    }
    r$.$reset();
    emit("completeTxOperation");
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function startTransferOperation() {
  const isValid = (await transferFormRef.value?.r$.$validate())?.valid;
  if (!isValid) return;

  const created_at = dateHelper.mergeDateWithCurrentTime(
    dayjs(transfer.value.created_at).format("YYYY-MM-DD"),
    userSettings.value?.timezone || "UTC",
  );

  const recordData = {
    source_id: transfer.value.source_id,
    destination_id: transfer.value.destination_id,
    amount: transfer.value.amount,
    notes: transfer.value.notes,
    created_at: created_at,
    idempotency_key: idempotencyKey.value,
  };

  try {
    const response = await transactionStore.startTransfer(recordData);
    idempotencyKey.value = crypto.randomUUID();
    if (response?.code === 208) {
      toastStore.infoResponseToast(response);
    } else {
      toastStore.successResponseToast(response);
    }
    r$.$reset();
    emit("completeTrOperation");
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function restoreTransaction() {
  try {
    let response = await transactionStore.restoreTransaction(props.recordId!);

    r$.$reset();
    toastStore.successResponseToast(response);
    emit("completeTxOperation");
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function deleteConfirmation(id: number, tx_type: string) {
  const txt = tx_type === "transfer" ? tx_type : "transaction";
  confirm.require({
    header: "Delete record?",
    message: `This will delete transaction: "${txt} : ${id}".`,
    rejectProps: { label: "Cancel" },
    acceptProps: { label: "Delete", severity: "danger" },
    accept: () => deleteRecord(id, tx_type),
  });
}

async function deleteRecord(id: number, tx_type: string) {
  if (!hasPermission("manage_data")) {
    toastStore.createInfoToast(
      "Access denied",
      "You don't have permission to perform this action.",
    );
    return;
  }

  try {
    let response = await sharedStore.deleteRecord(
      tx_type === "transfer" ? "transactions/transfers" : "transactions",
      id,
    );
    toastStore.successResponseToast(response);
    emit("completeTxDelete");
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}
</script>

<template>
  <BaseForm
    v-if="!loading"
    class="flex flex-col gap-4 p-1"
    :disabled="submitting || isFormReadOnly"
    @submit="manageRecord"
  >
    <span
      v-if="record.transaction_type == 'adjustment'"
      class="text-sm"
      style="color: var(--text-secondary)"
    >
      Adjustments do not show up in analytics.
    </span>
    <span
      v-if="isFormReadOnly"
      class="text-sm"
      style="color: var(--text-secondary)"
    >
      Read-only mode.
    </span>
    <span
      v-else-if="isRecordPartiallyEditable && isOpeningTransaction"
      class="text-sm"
      style="color: var(--text-secondary)"
    >
      Only the amount can be edited. Change the account's opening date to move
      this transaction.
    </span>
    <span
      v-else-if="isRecordPartiallyEditable"
      class="text-sm"
      style="color: var(--text-secondary)"
    >
      This transaction is partially editable.
    </span>
    <div v-else class="flex flex-row w-full justify-center">
      <div class="flex flex-col">
        <SelectButton
          v-model="selectedParentCategory"
          style="font-size: 0.875rem"
          size="small"
          :options="parentCategories"
          option-label="display_name"
          :allow-empty="false"
          @update:model-value="updateSelectedParentCategory($event)"
        />
      </div>
    </div>

    <span
      v-if="defaultPreSelected"
      class="text-sm"
      style="color: var(--text-secondary)"
    >
      Default checking account pre-selected.
    </span>

    <div
      v-if="isTransferSelected && !isFormReadOnly"
      class="flex flex-col gap-4"
    >
      <TransferForm
        ref="transferFormRef"
        v-model:transfer="transfer"
        :accounts="accounts"
      />
    </div>

    <div v-else class="flex flex-col gap-4">
      <div class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="true"
            :message="r$.account.name.$errors[0]"
          >
            <label>Account</label>
          </ValidationError>
          <AutoComplete
            v-model="record.account"
            :readonly="isFieldLocked"
            :disabled="isFieldLocked"
            size="small"
            :suggestions="filteredAccounts"
            option-label="name"
            overlay-class="w-0"
            force-selection
            placeholder="Select account"
            dropdown
            @complete="searchAccount"
            @update:model-value="defaultPreSelected = false"
          />
        </div>
      </div>

      <div class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError :is-required="true" :message="r$.amount.$errors[0]">
            <label>Amount</label>
          </ValidationError>
          <AmountInput
            v-model="amountNumber"
            :readonly="isFormReadOnly"
            :disabled="isFormReadOnly"
            size="small"
            mode="currency"
            :currency="settingsStore.defaultCurrency"
            :locale="vueHelper.getCurrencyLocale(settingsStore.defaultCurrency)"
            :placeholder="vueHelper.displayAsCurrency(0) ?? '0.00'"
          />
          <AvailableBalance
            v-if="
              mode === 'create' && selectedParentCategory?.name === 'expense'
            "
            :account="record.account"
            :on-fill="(v: string) => (amountNumber = Number(v))"
          />
        </div>
      </div>

      <div class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="false"
            :message="r$.category.name.$errors[0]"
          >
            <label>Category</label>
          </ValidationError>
          <AutoComplete
            v-model="record.category"
            :readonly="isFieldLocked"
            :disabled="isFieldLocked"
            size="small"
            :suggestions="filteredCategories"
            option-label="display_name"
            overlay-class="w-0"
            placeholder="Select category"
            dropdown
            @complete="searchCategory"
          />
        </div>
      </div>

      <div class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="true"
            :message="r$.txn_date.$errors[0]"
          >
            <label>Date</label>
          </ValidationError>
          <DatePicker
            v-model="record.txn_date"
            date-format="dd/mm/yy"
            show-icon
            fluid
            icon-display="input"
            size="small"
            :readonly="isDateLocked"
            :disabled="isDateLocked"
            :max-date="todayInUserTimezone"
          />
        </div>
      </div>

      <div class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="false"
            :message="r$.description.$errors[0]"
          >
            <label>Description</label>
          </ValidationError>
          <InputText
            v-model="record.description"
            :readonly="isFieldLocked"
            :disabled="isFieldLocked"
            size="small"
            placeholder="Describe transaction"
          />
        </div>
      </div>

      <div v-if="mode === 'update'" class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-6/12">
          <label>Created at</label>
          {{ dateHelper.formatDate(record.created_at!, true) }}
        </div>
        <div class="flex flex-col gap-1 w-6/12">
          <label>Updated at</label>
          {{ dateHelper.formatDate(record.updated_at!, true) }}
        </div>
      </div>
    </div>

    <div
      v-if="
        isTransactionEditable(record.transaction_type) || !!record.deleted_at
      "
      class="flex flex-row gap-2 w-full"
    >
      <div class="flex flex-col w-full gap-2">
        <Button
          v-if="!isFormReadOnly"
          class="main-button"
          :label="
            selectedParentCategory?.name.toLowerCase() == 'transfer'
              ? 'Start transfer'
              : (mode == 'create' ? 'Add' : 'Update') + ' transaction'
          "
          :disabled="submitting"
          :loading="submitting"
          @click="manageRecord"
        />
        <Button
          v-else-if="canRestore"
          class="main-button"
          label="Restore"
          @click="restoreTransaction"
        />
        <Button
          v-if="
            !isFormReadOnly &&
            mode == 'update' &&
            isTransactionDeletable(record.transaction_type)
          "
          label="Delete transaction"
          class="delete-button"
          @click="deleteConfirmation(record.id!, record.direction)"
        />
        <h5 v-else-if="showCantRestore" style="color: var(--text-secondary)">
          Transaction can not be restored!
        </h5>
      </div>
    </div>

    <div v-if="mode == 'update'" class="flex flex-row gap-2 w-full">
      <AuditTrail
        :record-id="props.recordId!"
        :events="['create', 'update', 'delete', 'restore']"
        :categories="['transaction']"
      />
    </div>
  </BaseForm>
  <ShowLoading v-else :num-fields="7" />
</template>

<style scoped></style>
