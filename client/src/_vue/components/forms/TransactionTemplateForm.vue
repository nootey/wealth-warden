<script setup lang="ts">
import { useSharedStore } from "../../../services/stores/shared_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useTransactionStore } from "../../../services/stores/transaction_store.ts";
import { computed, nextTick, onMounted, ref, watch } from "vue";
import type {
  Category,
  TemplateState,
  TransactionTemplate,
} from "../../../models/transaction_models.ts";
import { maxValue, minValue, required } from "@regle/rules";
import { nameMaxLength } from "../../../validators/name.ts";
import {
  decimalValid,
  decimalMin,
  decimalMax,
} from "../../../validators/currency.ts";
import { useRegle } from "@regle/core";
import ValidationError from "../validation/ValidationError.vue";
import AmountInput from "../base/AmountInput.vue";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import type { Account } from "../../../models/account_models.ts";
import dayjs from "dayjs";
import currencyHelper from "../../../utils/currency_helper.ts";
import ShowLoading from "../base/ShowLoading.vue";
import BaseForm from "../base/BaseForm.vue";
import vueHelper from "../../../utils/vue_helper.ts";
import AuditTrail from "../base/AuditTrail.vue";
import dateHelper from "../../../utils/date_helper.ts";
import searchHelper from "../../../utils/search_helper.ts";
import type { UserSettings } from "../../../models/settings_models.ts";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import { useConfirm } from "primevue/useconfirm";
import { usePermissions } from "../../../utils/use_permissions.ts";

const props = defineProps<{
  mode?: "create" | "update";
  recordId?: number | null;
  templateType?: "transaction" | "transfer";
}>();

const emit = defineEmits<{
  (event: "completeOperation"): void;
  (event: "completeDelete"): void;
  (event: "refreshList"): void;
}>();

const sharedStore = useSharedStore();
const toastStore = useToastStore();
const transactionStore = useTransactionStore();
const accountStore = useAccountStore();
const settingsStore = useSettingsStore();
const confirm = useConfirm();
const { hasPermission } = usePermissions();

const presetOptions = [
  { label: "Recurring", value: "recurring" },
  { label: "Once", value: "once" },
];

const isReadOnly = ref(false);
const isImmutable = ref(false);
const userSettings = ref<UserSettings>();

// In create mode: driven by the prop. In update mode: driven by the loaded record.
const effectiveTemplateType = computed<"transaction" | "transfer">(() => {
  if (props.mode === "update") {
    return (
      (record.value.template_type as "transaction" | "transfer") ||
      "transaction"
    );
  }
  return props.templateType ?? "transaction";
});
const isTransfer = computed(() => effectiveTemplateType.value === "transfer");

const isAccountRestricted = computed<boolean>(() => {
  const acc = record.value.account as Account | null | undefined;
  return (
    !!acc && typeof acc === "object" && (!!acc.closed_at || !acc.is_active)
  );
});

const finishedReasons: Partial<Record<TemplateState, string>> = {
  completed: "Completed: max runs reached",
  expired: "Expired: end date passed",
  executed: "Executed: ran once",
};
const finishedReason = computed<string | undefined>(() =>
  record.value.state ? finishedReasons[record.value.state] : undefined,
);

const loading = ref(false);
const submitting = ref(false);

const record = ref<TransactionTemplate>(initData());
const amountRef = computed({
  get: () => record.value.amount,
  set: (v) => (record.value.amount = v),
});
const { number: amountNumber } = currencyHelper.useMoneyField(amountRef, 2);

const frequencies = ref<string[]>([
  "Weekly",
  "Biweekly",
  "Monthly",
  "Quarterly",
  "Annually",
]);
const accounts = ref<Account[]>([]);
const allCategories = computed<Category[]>(() => transactionStore.categories);
const parentCategories = computed(() => {
  const base = allCategories.value.filter(
    (c) => c.display_name === "Expense" || c.display_name === "Income",
  );

  if (props.mode === "update") {
    return base;
  }

  return [...base];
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
const filteredToAccounts = ref<Account[]>([]);
const filteredFrequencies = ref<string[]>([]);

const rules = computed(() => ({
  name: { required, nameMaxLength },
  account: {
    name: { required },
  },
  to_account: isTransfer.value ? { name: { required } } : { name: {} },
  category: {
    name: {},
  },
  direction: isTransfer.value ? {} : { required },
  amount: {
    required,
    decimalValid,
    decimalMin: decimalMin("0.01"),
    decimalMax: decimalMax(1_000_000_000),
  },
  frequency: { required },
  next_run_at: { required },
  end_date: {},
  max_runs: {
    min: minValue(1),
    max: maxValue(99999),
  },
  is_active: { required },
}));

const { r$ } = useRegle(record, rules);

onMounted(async () => {
  await getSettings();
  // Fetch accounts first
  accounts.value = accountStore.accounts;

  if (props.mode === "update" && props.recordId) {
    await loadRecord(props.recordId);
  }
});

watch(
  () => record.value.schedule_type,
  (scheduleType) => {
    if (props.mode !== "create") return;
    if (scheduleType === "once") {
      record.value.max_runs = 1;
      record.value.end_date = null;
      record.value.frequency = "Annually";
    } else {
      record.value.max_runs = null;
      record.value.frequency = "";
    }
  },
);

async function getSettings() {
  try {
    const res = await settingsStore.getUserSettings();
    userSettings.value = res.data;
  } catch (e) {
    toastStore.errorResponseToast(e);
  }
}

function initData(): TransactionTemplate {
  const emptyAccount = () => ({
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
  });

  return {
    id: null,
    name: "",
    template_type: props.templateType ?? "transaction",
    schedule_type: "recurring",
    account_id: null,
    to_account_id: null,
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
    account: emptyAccount(),
    to_account: emptyAccount(),
    direction: "Expense",
    amount: null,
    period: "",
    run_count: 0,
    next_run_at: null,
    end_date: null,
    is_active: true,
    frequency: "",
  };
}

const tomorrowUtcMidnight = computed(() => {
  const now = new Date();
  return new Date(
    Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 1),
  );
});

const endDateMin = computed(() => {
  if (record.value.next_run_at) {
    return dayjs(record.value.next_run_at).add(1, "day").toDate();
  }
  return tomorrowUtcMidnight.value;
});

watch(
  () => record.value.next_run_at,
  (newNextRun) => {
    if (!newNextRun) {
      record.value.end_date = null;
      return;
    }

    if (record.value.end_date && record.value.end_date < newNextRun) {
      record.value.end_date = null;
    }
  },
);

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
  const pool = isTransfer.value
    ? accounts.value.filter((a) => a.account_type.sub_type === "checking")
    : accounts.value;
  filteredAccounts.value = searchHelper.filterByQuery(
    pool,
    event.query,
    (a) => [a.name],
    { sort: true },
  );
};

const searchToAccount = (event: { query: string }) => {
  const sourceId = record.value.account?.id;
  const pool = accounts.value.filter((a) => a.id !== sourceId);
  filteredToAccounts.value = searchHelper.filterByQuery(
    pool,
    event.query,
    (a) => [a.name],
    { sort: true },
  );
};

const searchFrequency = (event: { query: string }) => {
  filteredFrequencies.value = searchHelper.filterByQuery(
    frequencies.value,
    event.query,
    (record) => [record],
  );
};

async function isRecordValid() {
  const { valid: isValid } = await r$.$validate();
  if (!isValid) return false;
  return true;
}

async function loadRecord(id: number) {
  try {
    isImmutable.value = true;
    loading.value = true;
    const data = await sharedStore.getRecordByID("transactions/templates", id);

    record.value = {
      ...initData(),
      ...data,
      frequency: vueHelper.capitalize(data.frequency),
      next_run_at: data.next_run_at ? dayjs(data.next_run_at).toDate() : null,
      end_date: data.end_date ? dayjs(data.end_date).toDate() : null,
      to_account: data.to_account ?? initData().to_account,
    };

    if (!record.value.is_active || finishedReason.value)
      isReadOnly.value = true;

    if (data.template_type !== "transfer") {
      selectedParentCategory.value =
        parentCategories.value.find(
          (p) =>
            p.classification?.toLowerCase?.() ===
              String(data.direction).toLowerCase() ||
            p.name?.toLowerCase?.() === String(data.direction).toLowerCase(),
        ) || null;
    }

    await nextTick();
    loading.value = false;
  } catch (err) {
    toastStore.errorResponseToast(err);
  }
}

async function manageRecord() {
  if (submitting.value) return;
  if (isReadOnly.value || isAccountRestricted.value) {
    toastStore.infoResponseToast({
      title: "Not allowed",
      message: "This record is read only!",
    });
    return;
  }

  if (!isTransfer.value && selectedParentCategory.value == null) {
    return;
  }

  if (!(await isRecordValid())) return;

  submitting.value = true;
  try {
    await startOperation();
  } finally {
    submitting.value = false;
  }
}

async function renameRecord() {
  if (submitting.value) return;
  const { valid: isValid } = await r$.name.$validate();
  if (!isValid) return;
  submitting.value = true;
  try {
    const response = await transactionStore.renameTemplate(
      record.value.id!,
      record.value.name,
    );
    r$.$reset();
    toastStore.successResponseToast(response);
    emit("completeOperation");
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    submitting.value = false;
  }
}

async function toggleActive(nextValue: boolean) {
  const previous = record.value.is_active;

  try {
    record.value.is_active = nextValue;
    isReadOnly.value = !nextValue;

    const response = await transactionStore.toggleTemplateActiveState(
      record.value.id!,
    );
    toastStore.successResponseToast(response);
    emit("refreshList");
  } catch (error) {
    // add a small delay for the toggle animation to complete
    await new Promise((resolve) => setTimeout(resolve, 300));
    record.value.is_active = previous;
    isReadOnly.value = !previous;
    toastStore.errorResponseToast(error);
  }
}

async function executeConfirmation() {
  confirm.require({
    header: "Execute template early?",
    message: `This will run "${vueHelper.truncate(record.value.name)}" today and advance it to its next scheduled date. Can only be done once per day.`,
    rejectProps: { label: "Cancel" },
    acceptProps: { label: "Execute" },
    accept: () => executeTemplate(),
  });
}

async function executeTemplate() {
  if (!hasPermission("manage_data")) {
    toastStore.createInfoToast(
      "Access denied",
      "You don't have permission to perform this action.",
    );
    return;
  }

  try {
    const response = await transactionStore.executeTemplate(record.value.id!);
    toastStore.successResponseToast(response);
    await loadRecord(record.value.id!);
    emit("refreshList");
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function deleteConfirmation() {
  confirm.require({
    header: "Delete record?",
    message: `This will delete template: "${vueHelper.truncate(record.value.name)}".`,
    rejectProps: { label: "Cancel" },
    acceptProps: { label: "Delete", severity: "danger" },
    accept: () => deleteRecord(),
  });
}

async function deleteRecord() {
  if (!hasPermission("manage_data")) {
    toastStore.createInfoToast(
      "Access denied",
      "You don't have permission to perform this action.",
    );
    return;
  }

  try {
    const response = await sharedStore.deleteRecord(
      "transactions/templates",
      record.value.id!,
    );
    toastStore.successResponseToast(response);
    emit("completeDelete");
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function startOperation() {
  const next_run_at = dateHelper.mergeDateWithCurrentTime(
    dayjs(record.value.next_run_at).format("YYYY-MM-DD"),
    userSettings.value?.timezone || "UTC",
  );

  const end_date = record.value.end_date
    ? dateHelper.mergeDateWithCurrentTime(
        dayjs(record.value.end_date).format("YYYY-MM-DD"),
        userSettings.value?.timezone || "UTC",
      )
    : null;

  const recordData: Record<string, unknown> = {
    name: record.value.name,
    template_type: effectiveTemplateType.value,
    schedule_type: record.value.schedule_type,
    is_active: record.value.is_active,
    account_id: record.value.account.id,
    amount: record.value.amount,
    frequency: record.value.frequency,
    next_run_at: next_run_at,
    end_date: end_date,
    max_runs: record.value.max_runs,
  };

  if (isTransfer.value) {
    recordData.to_account_id = record.value.to_account?.id;
  } else {
    recordData.category_id = record.value.category?.id;
    recordData.direction = selectedParentCategory.value?.classification;
  }

  try {
    let response = null;

    switch (props.mode) {
      case "create":
        response = await sharedStore.createRecord(
          "transactions/templates",
          recordData,
        );
        break;
      case "update":
        response = await sharedStore.updateRecord(
          "transactions/templates",
          record.value.id!,
          recordData,
        );
        break;
      default:
        emit("completeOperation");
        break;
    }

    // record.value = initData();
    r$.$reset();
    toastStore.successResponseToast(response);
    emit("completeOperation");
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}
</script>

<template>
  <BaseForm
    v-if="!loading"
    class="flex flex-col gap-4 p-1"
    :disabled="submitting || isReadOnly || isAccountRestricted"
    @submit="manageRecord"
  >
    <div
      v-if="!isImmutable && !isTransfer"
      class="flex flex-row w-full justify-center"
    >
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
    <h5 v-if="isImmutable" style="color: var(--text-secondary)">
      Some parts of the record are immutable.
    </h5>
    <h5 v-if="isReadOnly" style="color: var(--text-secondary)">
      Record is read-only.
    </h5>

    <div
      v-if="mode === 'update'"
      class="flex flex-row w-full gap-2 pb-4"
      style="border-bottom: 1px solid var(--border-color)"
    >
      <div class="flex flex-col gap-1 flex-1">
        <small>Last ran at</small>
        <span
          style="
            color: var(--text-secondary);
            border: 1px solid var(--border-color);
            padding: 0.5rem;
            border-radius: 8px;
            background: var(--background-secondary);
          "
        >
          {{
            record.last_run_at
              ? dateHelper.formatDate(record.last_run_at, false)
              : "Not ran yet"
          }}</span
        >
      </div>
      <div class="flex flex-col gap-1 flex-1">
        <small>Run count</small>
        <span
          style="
            color: var(--text-secondary);
            border: 1px solid var(--border-color);
            padding: 0.5rem;
            border-radius: 8px;
            background: var(--background-secondary);
          "
        >
          {{ record.run_count }}</span
        >
      </div>
      <div class="flex flex-col gap-1 flex-1">
        <small>Active</small>
        <div class="flex items-center" style="height: 100%">
          <span v-if="hasPermission('manage_data')" v-tooltip="finishedReason">
            <ToggleSwitch
              :model-value="record.is_active"
              :disabled="!!finishedReason"
              @update:model-value="toggleActive"
            />
          </span>
          <i
            v-else
            v-tooltip="'No action available'"
            class="pi pi-exclamation-circle"
            style="font-size: 0.875rem"
          />
        </div>
      </div>
    </div>

    <div class="flex flex-col gap-4">
      <div class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError :is-required="true" :message="r$.name.$errors[0]">
            <label>Name</label>
          </ValidationError>
          <InputText
            v-model="record.name"
            size="small"
            placeholder="Input name"
          />
        </div>
      </div>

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
            :readonly="isAccountRestricted || isReadOnly || isImmutable"
            :disabled="isAccountRestricted || isReadOnly || isImmutable"
            size="small"
            :suggestions="filteredAccounts"
            option-label="name"
            overlay-class="w-0"
            force-selection
            placeholder="Select account"
            dropdown
            @complete="searchAccount"
          />
        </div>
      </div>

      <div v-if="isTransfer" class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="true"
            :message="r$.to_account?.name.$errors[0]"
          >
            <label>To account</label>
          </ValidationError>
          <AutoComplete
            v-model="record.to_account"
            :readonly="isReadOnly"
            :disabled="isReadOnly"
            size="small"
            :suggestions="filteredToAccounts"
            option-label="name"
            overlay-class="w-0"
            force-selection
            placeholder="Select destination account"
            dropdown
            @complete="searchToAccount"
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
            :readonly="isReadOnly"
            :disabled="isReadOnly"
            size="small"
            mode="currency"
            :currency="settingsStore.defaultCurrency"
            :locale="vueHelper.getCurrencyLocale(settingsStore.defaultCurrency)"
            :placeholder="vueHelper.displayAsCurrency(0) ?? '0.00'"
          />
        </div>
      </div>

      <div v-if="!isTransfer" class="flex flex-row w-full">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="false"
            :message="r$.category.name.$errors[0]"
          >
            <label>Category</label>
          </ValidationError>
          <AutoComplete
            v-model="record.category"
            :readonly="isImmutable"
            :disabled="isImmutable"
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

      <div v-if="!isImmutable" class="flex flex-row w-full justify-center">
        <div class="flex flex-col gap-1">
          <SelectButton
            v-model="record.schedule_type"
            style="font-size: 0.875rem"
            size="small"
            :options="presetOptions"
            option-label="label"
            option-value="value"
            :allow-empty="false"
            :readonly="isReadOnly || isImmutable"
            :disabled="isReadOnly || isImmutable"
          />
        </div>
      </div>

      <div
        v-if="record.schedule_type === 'recurring'"
        class="flex flex-row w-full gap-2 items-center"
      >
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="true"
            :message="r$.frequency.$errors[0]"
          >
            <label>Frequency</label>
          </ValidationError>
          <AutoComplete
            v-model="record.frequency"
            :readonly="isImmutable"
            :disabled="isImmutable"
            size="small"
            :suggestions="filteredFrequencies"
            placeholder="Select frequency"
            dropdown
            @complete="searchFrequency"
          />
        </div>
      </div>

      <div class="flex flex-row w-full gap-2 items-center">
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="true"
            :message="r$.frequency.$errors[0]"
          >
            <label>{{ mode === "create" ? "First run" : "Next run" }}</label>
          </ValidationError>
          <DatePicker
            v-model="record.next_run_at"
            date-format="dd/mm/yy"
            show-icon
            fluid
            icon-display="input"
            size="small"
            :readonly="isReadOnly"
            :disabled="isReadOnly"
            :min-date="tomorrowUtcMidnight"
          />
        </div>
      </div>

      <div
        v-if="record.schedule_type === 'recurring'"
        class="flex flex-row w-full gap-2 w-full"
      >
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="false"
            :message="r$.end_date?.$errors[0]"
          >
            <label>End date</label>
          </ValidationError>
          <DatePicker
            v-model="record.end_date"
            date-format="dd/mm/yy"
            show-icon
            fluid
            icon-display="input"
            size="small"
            :readonly="isReadOnly"
            :disabled="isReadOnly"
            :min-date="endDateMin"
            class="w-full"
          />
        </div>
      </div>

      <div
        v-if="record.schedule_type === 'recurring'"
        class="flex flex-row w-full gap-2 w-full"
      >
        <div class="flex flex-col gap-1 w-full">
          <ValidationError
            :is-required="false"
            :message="r$.max_runs.$errors[0]"
          >
            <label>Max runs</label>
          </ValidationError>
          <InputNumber
            v-model="record.max_runs"
            :readonly="isReadOnly"
            :disabled="isReadOnly"
            size="small"
            placeholder="1"
          />
        </div>
      </div>

      <div v-if="mode == 'update'" class="flex flex-row gap-2 w-full">
        <AuditTrail
          :record-id="props.recordId!"
          :events="['create', 'update']"
          :categories="['txn_template']"
        />
      </div>
    </div>

    <div class="flex flex-row gap-2 w-full">
      <div class="flex flex-col w-full gap-2">
        <Button
          v-if="!isReadOnly"
          class="main-button"
          :label="(mode == 'create' ? 'Add' : 'Update') + ' template'"
          :disabled="submitting"
          :loading="submitting"
          @click="manageRecord"
        />
        <Button
          v-else-if="(isReadOnly || isImmutable) && mode === 'update'"
          class="main-button"
          label="Rename template"
          :disabled="submitting"
          :loading="submitting"
          @click="renameRecord"
        />
        <Button
          v-if="
            mode === 'update' &&
            record.is_active &&
            hasPermission('manage_data')
          "
          label="Execute now"
          class="outline-button"
          @click="executeConfirmation"
        />
        <Button
          v-if="mode === 'update'"
          label="Delete template"
          class="delete-button"
          @click="deleteConfirmation"
        />
      </div>
    </div>
  </BaseForm>
  <ShowLoading v-else :num-fields="7" />
</template>

<style scoped></style>
