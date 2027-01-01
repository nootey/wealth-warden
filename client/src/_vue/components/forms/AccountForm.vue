<script setup lang="ts">
import ValidationError from "../../components/validation/ValidationError.vue";
import AmountInput from "../base/AmountInput.vue";
import { between, integer, maxLength, required } from "@regle/rules";
import { nameMaxLength } from "../../../validators/name.ts";
import {
  decimalValid,
  decimalMin,
  decimalMax,
} from "../../../validators/currency.ts";
import { useRegle } from "@regle/core";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useSharedStore } from "../../../services/stores/shared_store.ts";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import { useWsStore } from "../../../services/stores/ws_store.ts";
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from "vue";
import vueHelper from "../../../utils/vue_helper.ts";
import { useFeatureFlags } from "../../../utils/use_feature_flags.ts";
import type {
  Account,
  AccountType,
  Vehicle,
} from "../../../models/account_models.ts";
import currencyHelper from "../../../utils/currency_helper.ts";
import { useConfirm } from "primevue/useconfirm";
import Decimal from "decimal.js";
import ShowLoading from "../base/ShowLoading.vue";
import BaseForm from "../base/BaseForm.vue";
import dayjs from "dayjs";
import dateHelper from "../../../utils/date_helper.ts";
import AuditTrail from "../base/AuditTrail.vue";
import type { UserSettings } from "../../../models/settings_models.ts";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import searchHelper from "../../../utils/search_helper.ts";

const props = defineProps<{
  mode?: "create" | "update";
  recordId?: number | null;
}>();

const emit = defineEmits<{
  (event: "completeOperation"): void;
}>();

const sharedStore = useSharedStore();
const accountStore = useAccountStore();
const toastStore = useToastStore();
const settingsStore = useSettingsStore();
const { hasFeature } = useFeatureFlags();

let unsubscribe: (() => void) | null = null;

onMounted(async () => {
  unsubscribe = useWsStore().on("vehicle_valuation.updated", () =>
    refreshValuation(),
  );
  await getSettings();
  if (props.mode === "update" && props.recordId) {
    await loadRecord(props.recordId);
  }
});

onBeforeUnmount(() => unsubscribe?.());

const readOnly = ref(false);

const confirm = useConfirm();
const initializing = ref(false);
const submitting = ref(false);
const userSettings = ref<UserSettings>();

const record = ref<Account>(initData());
const balanceFieldRef = computed({
  get: () => record.value.balance.balance,
  set: (val) => {
    record.value.balance.balance = val;
  },
});

const balanceNumber = currencyHelper.useMoneyField(balanceFieldRef, 2).number;
const balanceAdjusted = ref(false);

// market-valued accounts (investment/crypto) hold cash and holdings separately;
// the editable field is cash only, since an adjustment posts a cash transaction
const hasMarketValue = computed(() => {
  const mv = record.value.balance.market_value;
  return props.mode === "update" && mv != null && !new Decimal(mv).isZero();
});
const balanceLabelByMode = {
  create: "Starting balance",
  update: "Current balance",
};
const balanceLabel = computed(() =>
  hasMarketValue.value
    ? "Cash balance"
    : balanceLabelByMode[props.mode ?? "update"],
);
const asOfAdjusted = ref(false);

const creditLimitRef = computed({
  get: () => record.value.credit_limit ?? null,
  set: (val: string | null) => {
    record.value.credit_limit = val;
  },
});
const creditLimitNumber = currencyHelper.useMoneyField(
  creditLimitRef,
  2,
).number;

const selectedClassification = ref<"Asset" | "Liability">("Asset");
const originalCreditLimit = ref<string | null>(null);
const selectedType = ref<string>("");
const selectedSubtype = ref<string>("");

const accountTypes = computed<AccountType[]>(() => accountStore.accountTypes);

// A personal loan tracks money lent out, so it fills through transfers and can leave net worth
const isPersonalLoan = computed(
  () => selectedType.value === "loan" && selectedSubtype.value === "personal",
);
const startsAtZero = computed(
  () => props.mode === "create" && isPersonalLoan.value,
);

watch(startsAtZero, (zero) => {
  if (zero) record.value.balance.balance = "0";
});

const vehicle = ref<Vehicle>(initVehicle());
const fuelOptions = ["any", "petrol", "diesel", "electric", "hybrid"];
const gearboxOptions = ["any", "manual", "automatic"];
const latestVehicleYear = dayjs().year() + 1;

const showVehicle = computed(
  () =>
    hasFeature("vehicle_valuations") &&
    selectedType.value === "vehicle" &&
    selectedSubtype.value === "car",
);
const vehicleComplete = computed(() => {
  const { make, model, year, km } = vehicle.value;
  return !!make?.trim() && !!model?.trim() && year != null && km != null;
});
const savedVehicle = ref("");
const startingSync = ref(false);
// The server prices the saved details, so unsaved ones must be saved first.
const syncBlocker = computed(() => {
  if (vehicleDetails() !== savedVehicle.value)
    return "Save your changes first.";
  if (!priceSync.value) return "The price sync is off for this car.";
  return null;
});
const syncRunning = computed(() =>
  ["queued", "processing"].includes(vehicle.value.last_valuation?.status ?? ""),
);

// Without the required details there is nothing to price, so the sync stays off.
const priceSync = computed({
  get: () => vehicleComplete.value && !vehicle.value.price_sync_disabled,
  set: (val: boolean) => {
    vehicle.value.price_sync_disabled = !val;
  },
});

const { r$: vehicle$ } = useRegle(vehicle, {
  make: { maxLength: maxLength(60) },
  model: { maxLength: maxLength(60) },
  year: { integer, between: between(1900, latestVehicleYear) },
  km: { integer, between: between(0, 2_000_000) },
  hp: { integer, between: between(1, 2500) },
  notes: { maxLength: maxLength(1000) },
});

// Unique type options for chosen classification
const typeOptions = computed<string[]>(() => {
  const filtered = accountTypes.value.filter(
    (a) =>
      a.classification.toLowerCase() ===
      selectedClassification.value.toLowerCase(),
  );
  return [...new Set(filtered.map((a) => a.type))];
});

// Unique subtype options for chosen type + classification
const subtypeOptions = computed<string[]>(() => {
  if (!selectedType.value) return [];
  const filtered = accountTypes.value.filter(
    (a) =>
      a.classification.toLowerCase() ===
        selectedClassification.value.toLowerCase() &&
      a.type === selectedType.value,
  );
  return [...new Set(filtered.map((a) => a.sub_type))];
});

const filteredAccountTypes = ref<string[]>([]);
const filteredSubtypeOptions = ref<string[]>([]);

const searchAccountType = (event: { query: string }) => {
  filteredAccountTypes.value = searchHelper.filterByQuery(
    typeOptions.value,
    event.query,
    (t) => [t],
  );
};

const searchSubtype = (event: { query: string }) => {
  filteredSubtypeOptions.value = searchHelper.filterByQuery(
    subtypeOptions.value,
    event.query,
    (s) => [s],
  );
};

const rules = computed(() => ({
  name: { required, nameMaxLength },
  account_type: {
    type: { required },
    sub_type: { required },
  },
  opened_at: {
    required,
  },
  balance: {
    balance: {
      required,
      decimalValid,
      ...(selectedClassification.value === "Asset" &&
      record.value.credit_limit == null &&
      originalCreditLimit.value == null
        ? { decimalMin: decimalMin(0) }
        : {}),
      decimalMax: decimalMax(1_000_000_000),
    },
  },
  credit_limit: {
    decimalMin: decimalMin(0),
    decimalMax: decimalMax(1_000_000_000),
  },
}));

const { r$ } = useRegle(record, rules);

// Format selected types
const formattedTypeModel = computed({
  get: () => vueHelper.formatString(selectedType.value),
  set: (val: string) => {
    selectedType.value = val;
  },
});

const formattedSubtypeModel = computed({
  get: () => vueHelper.formatString(selectedSubtype.value ?? ""),
  set: (val: string) => {
    selectedSubtype.value = val;
  },
});

// Keep classification in the account_type, reset selections
watch(selectedClassification, (cls) => {
  if (initializing.value) {
    // keep classification in the model without resetting type/subtype
    record.value.account_type.classification = cls;
    return;
  }
  selectedType.value = "";
  selectedSubtype.value = "";
  record.value.account_type = {
    id: null,
    name: "",
    type: "",
    sub_type: "",
    classification: cls,
  };
});

// Watch type changes
watch(
  [selectedType, selectedSubtype, selectedClassification],
  ([typeVal, subVal, clsVal], [oldType, oldSub, oldCls]) => {
    if (initializing.value) return;
    if (typeVal === oldType && subVal === oldSub && clsVal === oldCls) return;

    // keep current selections on the model
    record.value.account_type.type = typeVal || "";
    record.value.account_type.sub_type = subVal || "";
    record.value.account_type.classification = clsVal;

    // if subtype is no longer valid for the chosen type, clear it
    const stillValid = !!subVal && subtypeOptions.value.includes(subVal);
    if (!stillValid) {
      selectedSubtype.value = "";
      record.value.account_type.sub_type = "";
    }

    // resolve the exact AccountType
    const match = accountTypes.value.find(
      (a) =>
        a.classification.toLowerCase() === clsVal.toLowerCase() &&
        a.type === (typeVal || "") &&
        a.sub_type === (stillValid ? subVal : ""),
    );

    record.value.account_type = match
      ? { ...match }
      : {
          id: null,
          name: "",
          type: typeVal || "",
          sub_type: stillValid ? subVal : "",
          classification: clsVal,
        };
  },
);

function initData(): Account {
  return {
    id: null,
    name: "",
    is_active: true,
    opened_at: dayjs().toDate(),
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
    credit_limit: null,
    include_in_net_worth: true,
  };
}

function vehicleDetails() {
  const { make, model, year, km, fuel, gearbox, hp, notes } = vehicle.value;
  return JSON.stringify({
    account_type_id: record.value.account_type.id,
    make: make ?? "",
    model: model ?? "",
    year,
    km,
    fuel,
    gearbox,
    hp,
    notes: notes ?? "",
    price_sync_disabled: !priceSync.value,
  });
}

async function syncNow() {
  if (!props.recordId) return;
  startingSync.value = true;
  try {
    toastStore.successResponseToast(
      await accountStore.syncVehiclePrice(props.recordId),
    );
    await refreshValuation();
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    startingSync.value = false;
  }
}

// Updates only what a price sync changes, so unsaved edits stay.
async function refreshValuation() {
  if (props.mode !== "update" || !props.recordId) return;
  try {
    const data: Account = await sharedStore.getRecordByID(
      accountStore.apiPrefix,
      props.recordId,
    );
    vehicle.value.last_valuation = data.vehicle?.last_valuation ?? null;
    if (!balanceAdjusted.value) record.value.balance = data.balance;
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

function initVehicle(): Vehicle {
  return {
    make: null,
    model: null,
    year: null,
    km: null,
    fuel: "any",
    gearbox: "any",
    hp: null,
    notes: null,
    price_sync_disabled: false,
    last_valuation: null,
  };
}

async function getSettings() {
  try {
    const res = await settingsStore.getUserSettings();
    userSettings.value = res.data;
  } catch (e) {
    toastStore.errorResponseToast(e);
  }
}

async function loadRecord(id: number) {
  try {
    initializing.value = true;
    const data = await sharedStore.getRecordByID(accountStore.apiPrefix, id);

    readOnly.value = !!data?.deleted_at || !data.is_active;

    record.value = {
      ...initData(),
      ...data,
      opened_at: data.opened_at
        ? dayjs(data.opened_at).toDate()
        : dayjs().toDate(),
    };
    originalCreditLimit.value = data.credit_limit ?? null;
    vehicle.value = { ...initVehicle(), ...data.vehicle };
    if (!vehicleComplete.value) {
      // The server turned the sync off, not the user.
      vehicle.value.price_sync_disabled = false;
    }
    savedVehicle.value = vehicleDetails();

    selectedClassification.value = vueHelper.capitalize(
      data.account_type.classification,
    ) as "Asset" | "Liability";

    selectedType.value = data.account_type.type;
    selectedSubtype.value = data.account_type.sub_type;

    // keep form value non-negative for liabilities
    if (
      props.mode === "update" &&
      selectedClassification.value === "Liability"
    ) {
      const b = record.value.balance.balance;
      if (b !== null) {
        record.value.balance.balance = new Decimal(b).toString();
      }
    }

    await nextTick();
  } catch (err) {
    toastStore.errorResponseToast(err);
  } finally {
    initializing.value = false;
  }
}

async function isRecordValid() {
  const { valid: isValid } = await r$.$validate();
  if (!isValid) return false;
  if (showVehicle.value && !(await vehicle$.$validate()).valid) return false;
  return true;
}

async function confirmAdjustments() {
  if (
    props.mode === "update" &&
    (balanceAdjusted.value || asOfAdjusted.value)
  ) {
    const warnings: string[] = [];

    if (balanceAdjusted.value) {
      warnings.push("You have made a manual balance adjustment.");
    }

    if (asOfAdjusted.value) {
      warnings.push("You have adjusted the account opening date.");
    }

    if (asOfAdjusted.value || balanceAdjusted.value) {
      warnings.push("The operation may take some time.");
    }

    confirm.require({
      header: "Confirm changes",
      message: warnings.join("\n\n") + "\n\nDo you want to continue?",
      rejectProps: { label: "Cancel" },
      acceptProps: { label: "Confirm" },
      accept: () => manageRecord(),
    });
  } else {
    await manageRecord();
  }
}

async function manageRecord() {
  if (submitting.value) return;
  if (readOnly.value) {
    toastStore.infoResponseToast({
      title: "Not allowed",
      message: "This record is read only!",
    });
    return;
  }
  submitting.value = true;

  if (!(await isRecordValid())) {
    submitting.value = false;
    return;
  }

  const at =
    accountTypes.value.find(
      (a) =>
        a.classification.toLowerCase() ===
          selectedClassification.value.toLowerCase() &&
        a.type === selectedType.value &&
        a.sub_type === selectedSubtype.value,
    ) || null;

  if (!at) {
    toastStore.errorResponseToast({
      title: "error",
      message: "Account type not found!",
    });
    submitting.value = false;
    return;
  }

  let balanceToSend = record.value.balance.balance;

  const opened_at = dateHelper.mergeDateWithCurrentTime(
    dayjs(record.value.opened_at).format("YYYY-MM-DD"),
    userSettings.value?.timezone || "UTC",
  );

  const recordData: any = {
    account_type_id: at.id,
    name: record.value.name,
    type: at.type,
    sub_type: at.sub_type,
    classification: at.classification,
    opened_at: opened_at,
    include_in_net_worth:
      !isPersonalLoan.value || record.value.include_in_net_worth,
  };

  if (props.mode === "create") {
    recordData.balance = balanceToSend;
  } else if (props.mode === "update" && balanceAdjusted.value) {
    recordData.balance = balanceToSend;
  }

  if (selectedClassification.value === "Asset") {
    recordData.credit_limit = record.value.credit_limit ?? null;
  }

  if (showVehicle.value) {
    const { make, model, year, km, fuel, gearbox, hp, notes } = vehicle.value;
    recordData.vehicle = {
      make: make ?? "",
      model: model ?? "",
      year,
      km,
      fuel,
      gearbox,
      hp,
      notes: notes ?? "",
      price_sync_disabled: !priceSync.value,
    };
  }

  try {
    let response = null;

    switch (props.mode) {
      case "create":
        response = await sharedStore.createRecord(
          accountStore.apiPrefix,
          recordData,
        );
        break;
      case "update":
        response = await sharedStore.updateRecord(
          accountStore.apiPrefix,
          record.value.id!,
          recordData,
        );
        break;
      default:
        emit("completeOperation");
        break;
    }

    r$.$reset();
    toastStore.successResponseToast(response);
    emit("completeOperation");
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <BaseForm
    v-if="!initializing"
    class="flex flex-col gap-4 p-1"
    :disabled="submitting || readOnly"
    @submit="confirmAdjustments"
  >
    <div v-if="!readOnly" class="flex flex-row w-full justify-center">
      <div class="flex flex-col">
        <SelectButton
          v-model="selectedClassification"
          style="font-size: 0.875rem"
          size="small"
          :options="['Asset', 'Liability']"
          :allow-empty="false"
        />
      </div>
    </div>
    <div v-else>
      <h5 style="color: var(--text-secondary)">Read-only mode.</h5>
    </div>

    <div class="flex flex-row w-full">
      <div class="flex flex-col w-full">
        <ValidationError :is-required="true" :message="r$.name.$errors[0]">
          <label>Name</label>
        </ValidationError>
        <InputText
          v-model="record.name"
          :readonly="readOnly"
          :disabled="readOnly"
          size="small"
        />
      </div>
    </div>

    <div class="flex flex-col gap-1">
      <ValidationError
        :is-required="true"
        :message="r$.balance.balance?.$errors[0]"
      >
        <label>{{ balanceLabel }}</label>
      </ValidationError>
      <AmountInput
        v-model="balanceNumber"
        :readonly="readOnly || startsAtZero"
        :disabled="readOnly || startsAtZero"
        size="small"
        mode="currency"
        :currency="settingsStore.defaultCurrency"
        :locale="vueHelper.getCurrencyLocale(settingsStore.defaultCurrency)"
        :min="
          selectedClassification === 'Asset' &&
          record.credit_limit == null &&
          originalCreditLimit == null
            ? 0
            : -999999999999999
        "
        :placeholder="vueHelper.displayAsCurrency(0) ?? '0.00'"
        :min-fraction-digits="2"
        :max-fraction-digits="2"
        @update:model-value="balanceAdjusted = true"
      />
      <small v-if="startsAtZero" class="text-muted">
        A personal loan starts at zero. Use a transfer to lend money.
      </small>
      <div v-if="hasMarketValue" class="flex flex-col gap-1 text-sm">
        <div class="flex justify-between text-muted-color">
          <span>Market value</span>
          <span>{{
            vueHelper.displayAsCurrency(record.balance.market_value)
          }}</span>
        </div>
        <div class="flex justify-between font-medium">
          <span>Total balance</span>
          <span>{{
            vueHelper.displayAsCurrency(record.balance.total_balance)
          }}</span>
        </div>
      </div>
    </div>

    <div v-if="selectedClassification === 'Asset'" class="flex flex-col gap-1">
      <ValidationError
        :is-required="false"
        :message="r$.credit_limit.$errors[0]"
      >
        <label>Credit limit</label>
      </ValidationError>
      <AmountInput
        v-model="creditLimitNumber"
        :readonly="readOnly"
        :disabled="readOnly"
        size="small"
        mode="currency"
        :currency="settingsStore.defaultCurrency"
        :locale="vueHelper.getCurrencyLocale(settingsStore.defaultCurrency)"
        :min="0"
        :placeholder="'None'"
        :min-fraction-digits="2"
        :max-fraction-digits="2"
      />
    </div>

    <div class="flex flex-row w-full">
      <div class="flex flex-col gap-1 w-full">
        <ValidationError
          :is-required="true"
          :message="r$.account_type.type.$errors[0]"
        >
          <label>Type</label>
        </ValidationError>
        <AutoComplete
          v-model="formattedTypeModel"
          :readonly="readOnly"
          :disabled="readOnly"
          size="small"
          :suggestions="filteredAccountTypes"
          placeholder="Select type"
          dropdown
          @complete="searchAccountType"
        >
          <template #option="slotProps">
            <div class="flex items-center">
              {{ vueHelper.formatString(slotProps.option) }}
            </div>
          </template>
        </AutoComplete>
      </div>
    </div>

    <div class="flex flex-row gap-2 w-full">
      <div class="flex flex-col gap-1 w-full">
        <ValidationError
          :is-required="true"
          :message="r$.account_type.sub_type.$errors[0]"
        >
          <label>Subtype</label>
        </ValidationError>
        <AutoComplete
          v-model="formattedSubtypeModel"
          :readonly="readOnly"
          :disabled="!selectedType || readOnly"
          size="small"
          :suggestions="filteredSubtypeOptions"
          placeholder="Select subtype"
          dropdown
          @complete="searchSubtype"
        >
          <template #option="slotProps">
            <div class="flex items-center">
              {{ vueHelper.formatString(slotProps.option) }}
            </div>
          </template>
        </AutoComplete>
      </div>
    </div>

    <div class="flex flex-row w-full">
      <div class="flex flex-col gap-1 w-full">
        <ValidationError :is-required="true" :message="r$.opened_at.$errors[0]">
          <label>Opening date</label>
        </ValidationError>
        <DatePicker
          v-model="record.opened_at"
          date-format="dd/mm/yy"
          show-icon
          fluid
          icon-display="input"
          size="small"
          @update:model-value="asOfAdjusted = true"
        />
      </div>
    </div>

    <div
      v-if="isPersonalLoan"
      class="flex flex-row items-center justify-between gap-2 w-full"
    >
      <div class="flex flex-col gap-1">
        <ValidationError :is-required="false">
          <label>Include in net worth</label>
        </ValidationError>
        <small class="text-muted">
          Turn off for money you lent out. Transfers to it count as money out.
        </small>
      </div>
      <ToggleSwitch
        v-model="record.include_in_net_worth"
        :disabled="readOnly"
      />
    </div>

    <div v-if="showVehicle" class="flex flex-col gap-4 w-full">
      <div class="flex flex-col gap-1">
        <span class="font-bold">Vehicle</span>
        <small class="text-muted">
          The price sync needs the make, model, year and kilometres.
        </small>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <div class="flex flex-col gap-1">
          <ValidationError :message="vehicle$.make.$errors[0]">
            <label for="vehicle-make">Make</label>
          </ValidationError>
          <InputText
            id="vehicle-make"
            v-model="vehicle.make"
            :disabled="readOnly"
            size="small"
            placeholder="Volkswagen"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError :message="vehicle$.model.$errors[0]">
            <label for="vehicle-model">Model</label>
          </ValidationError>
          <InputText
            id="vehicle-model"
            v-model="vehicle.model"
            :disabled="readOnly"
            size="small"
            placeholder="Golf"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError :message="vehicle$.year.$errors[0]">
            <label for="vehicle-year">Year</label>
          </ValidationError>
          <InputNumber
            v-model="vehicle.year"
            input-id="vehicle-year"
            :disabled="readOnly"
            size="small"
            fluid
            :use-grouping="false"
            placeholder="2018"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError :message="vehicle$.km.$errors[0]">
            <label for="vehicle-km">Kilometres</label>
          </ValidationError>
          <InputNumber
            v-model="vehicle.km"
            input-id="vehicle-km"
            :disabled="readOnly"
            size="small"
            fluid
            :min="0"
            placeholder="162000"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError>
            <label id="vehicle-fuel">Fuel</label>
          </ValidationError>
          <Select
            v-model="vehicle.fuel"
            aria-labelledby="vehicle-fuel"
            :options="fuelOptions"
            :option-label="vueHelper.formatString"
            :disabled="readOnly"
            size="small"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError>
            <label id="vehicle-gearbox">Gearbox</label>
          </ValidationError>
          <Select
            v-model="vehicle.gearbox"
            aria-labelledby="vehicle-gearbox"
            :options="gearboxOptions"
            :option-label="vueHelper.formatString"
            :disabled="readOnly"
            size="small"
          />
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError :message="vehicle$.hp.$errors[0]">
            <label for="vehicle-hp">Power (hp)</label>
          </ValidationError>
          <InputNumber
            v-model="vehicle.hp"
            input-id="vehicle-hp"
            :disabled="readOnly"
            size="small"
            fluid
            :use-grouping="false"
            placeholder="None"
          />
        </div>
      </div>

      <div class="flex flex-col gap-1">
        <ValidationError :message="vehicle$.notes.$errors[0]">
          <label for="vehicle-notes">Notes</label>
        </ValidationError>
        <Textarea
          id="vehicle-notes"
          v-model="vehicle.notes"
          :disabled="readOnly"
          size="small"
          rows="2"
          auto-resize
          placeholder="New tyres, damage, service history"
        />
        <small class="text-muted">
          The provider reads the notes, and they can move the price.
        </small>
      </div>

      <div class="flex flex-row items-center justify-between gap-2">
        <div class="flex flex-col gap-1">
          <ValidationError>
            <label for="vehicle-sync">Price sync</label>
          </ValidationError>
          <small class="text-muted">
            {{
              vehicleComplete
                ? "A daily job sets the balance to the market price."
                : "Enter the required details to use the price sync."
            }}
          </small>
        </div>
        <ToggleSwitch
          v-model="priceSync"
          input-id="vehicle-sync"
          :disabled="readOnly || !vehicleComplete"
        />
      </div>

      <div
        v-if="mode === 'update' && !readOnly"
        class="flex flex-row items-center justify-between gap-2"
      >
        <small class="text-muted">
          {{ syncBlocker ?? "Ask for the market price without the daily job." }}
        </small>
        <Button
          class="outline-button shrink-0"
          label="Sync now"
          :loading="startingSync"
          :disabled="startingSync || syncRunning || !!syncBlocker"
          @click="syncNow"
        />
      </div>

      <div v-if="vehicle.last_valuation" class="flex flex-col gap-1 text-sm">
        <div class="flex justify-between">
          <span class="text-muted">Last price sync</span>
          <span>
            {{ dateHelper.formatDate(vehicle.last_valuation.updated_at, true) }}
          </span>
        </div>
        <template v-if="vehicle.last_valuation.status === 'done'">
          <div class="flex justify-between">
            <span class="text-muted">Market price</span>
            <span>
              {{
                vueHelper.displayAsCurrency(vehicle.last_valuation.market_price)
              }}
            </span>
          </div>
          <div class="flex justify-between">
            <span class="text-muted">
              After {{ Number(vehicle.last_valuation.deduction_pct) }}% off
            </span>
            <span>
              {{ vueHelper.displayAsCurrency(vehicle.last_valuation.price) }}
            </span>
          </div>
          <div class="flex justify-between">
            <span class="text-muted">Confidence</span>
            <span>
              {{
                vueHelper.formatString(vehicle.last_valuation.confidence ?? "")
              }}
            </span>
          </div>
        </template>
        <span
          v-else-if="vehicle.last_valuation.status === 'failed'"
          class="text-loss"
        >
          {{ vehicle.last_valuation.error }}
        </span>
        <span v-else class="text-muted">Waiting for the price.</span>
      </div>
    </div>

    <div v-if="mode == 'update'" class="flex flex-row gap-2 w-full">
      <AuditTrail
        :record-id="props.recordId!"
        :events="[
          'create',
          'update',
          'deactivate',
          'restore',
          'close',
          'merge',
        ]"
        :categories="['account', 'balance']"
      />
    </div>

    <div class="flex flex-row gap-2 w-full">
      <div class="flex flex-col w-full">
        <Button
          v-if="!readOnly"
          class="main-button"
          :label="(mode == 'create' ? 'Add' : 'Update') + ' account'"
          :disabled="submitting"
          :loading="submitting"
          @click="confirmAdjustments"
        />
      </div>
    </div>
  </BaseForm>
  <ShowLoading v-else :num-fields="6" />
</template>

<style scoped></style>
