<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from "vue";
import { maxLength, requiredIf, withMessage } from "@regle/rules";
import { useRegle } from "@regle/core";
import { useTransactionStore } from "../../../services/stores/transaction_store.ts";
import { useAnalyticsStore } from "../../../services/stores/analytics_store.ts";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import ValidationError from "../../components/validation/ValidationError.vue";
import type { Category } from "../../../models/transaction_models.ts";
import type { Account } from "../../../models/account_models.ts";
import vueHelper from "../../../utils/vue_helper.ts";

const emit = defineEmits<{ (e: "complete"): void }>();

const transactionStore = useTransactionStore();
const analyticsStore = useAnalyticsStore();
const accountStore = useAccountStore();
const toastStore = useToastStore();

const form = reactive({
  name: "",
  inflowCategories: [] as Category[],
  outflowCategories: [] as Category[],
  selectedYears: [new Date().getFullYear()] as number[],
  descriptionFilter: "",
  allTime: false,
  account: null as Account | null,
  accountTypeOnly: false,
});

const maxYears = 10;
const allYears = ref<number[]>([]);
const isLoadingCategories = ref(false);
const isLoadingYears = ref(false);
const isLoadingAccounts = ref(false);
const isGenerating = ref(false);

const selectedAccountSubtype = computed(() =>
  form.account
    ? vueHelper.formatString(form.account.account_type.sub_type)
    : "",
);

watch(
  () => form.account,
  (account) => {
    if (!account) form.accountTypeOnly = false;
  },
);

const rules = {
  name: { maxLength: maxLength(255) },
  selectedYears: {
    required: withMessage(
      requiredIf(() => !form.allTime),
      "Select at least one year",
    ),
  },
  inflowCategories: {
    atLeastOne: withMessage(
      () => form.inflowCategories.length > 0,
      "Select at least one primary category",
    ),
  },
  outflowCategories: {
    atLeastOne: withMessage(
      () => form.inflowCategories.length > 0,
      "Must have a primary category selected",
    ),
  },
};

const { r$ } = useRegle(form, rules);

onMounted(async () => {
  const categoryLoad = async () => {
    if (!transactionStore.categories.length) {
      isLoadingCategories.value = true;
      try {
        await transactionStore.getCategories();
      } finally {
        isLoadingCategories.value = false;
      }
    }
  };

  const yearLoad = async () => {
    isLoadingYears.value = true;
    try {
      const result = await analyticsStore.getAvailableStatsYears(null);
      allYears.value = result.map((y) => y.year);
      const current = new Date().getFullYear();
      form.selectedYears = allYears.value.includes(current)
        ? [current]
        : allYears.value.slice(0, 1);
    } finally {
      isLoadingYears.value = false;
    }
  };

  const accountLoad = async () => {
    if (!accountStore.accounts.length) {
      isLoadingAccounts.value = true;
      try {
        await accountStore.getAllAccounts(false, true);
      } finally {
        isLoadingAccounts.value = false;
      }
    }
  };

  try {
    await Promise.all([categoryLoad(), yearLoad(), accountLoad()]);
  } catch (e) {
    toastStore.errorResponseToast(e);
  }
});

const classOrder = [
  "income",
  "expense",
  "savings",
  "investments",
  "uncategorized",
];

const groupedCategories = computed(() => {
  const groups: Record<string, Category[]> = {};
  for (const cat of transactionStore.categories.filter(
    (c) => !c.deleted_at && c.parent_id !== null,
  )) {
    const key = cat.classification ?? "other";
    if (!groups[key]) groups[key] = [];
    groups[key].push(cat);
  }
  return classOrder
    .filter((k) => groups[k]?.length)
    .map((k) => ({
      label: vueHelper.formatString(k),
      items: groups[k]!.sort((a, b) =>
        (a.display_name ?? a.name).localeCompare(b.display_name ?? b.name),
      ),
    }));
});

async function generate() {
  const { valid: isValid } = await r$.$validate();
  if (!isValid) return;

  isGenerating.value = true;
  try {
    await analyticsStore.getCategoryReport({
      name: form.name,
      inflowCategoryIDs: form.inflowCategories.map((c) => c.id as number),
      outflowCategoryIDs: form.outflowCategories.map((c) => c.id as number),
      years: form.selectedYears,
      description: form.descriptionFilter,
      allTime: form.allTime,
      accountID: form.account?.id ?? null,
      accountTypeOnly: form.accountTypeOnly,
    });
    emit("complete");
  } catch (e) {
    toastStore.errorResponseToast(e);
  } finally {
    isGenerating.value = false;
  }
}
</script>

<template>
  <div class="w-full flex flex-col gap-4 p-2">
    <div class="flex flex-row justify-center">
      <div class="flex flex-col gap-1 w-full max-w-[576px]">
        <ValidationError :is-required="false" :message="r$.name.$errors[0]">
          <label>Name</label>
        </ValidationError>
        <InputText
          v-model="form.name"
          size="small"
          placeholder="Leave empty for an automatic name"
        />
      </div>
    </div>

    <div id="cat-row" class="flex flex-row gap-4 justify-center">
      <div class="flex flex-col gap-1" style="flex: 1; max-width: 280px">
        <ValidationError
          :is-required="true"
          :message="r$.inflowCategories.$errors.$self?.[0]"
        >
          <label>Primary categories</label>
        </ValidationError>
        <MultiSelect
          v-model="form.inflowCategories"
          :options="groupedCategories"
          option-group-label="label"
          option-group-children="items"
          option-label="display_name"
          overlay-class="w-0"
          :loading="isLoadingCategories"
          :max-selected-labels="2"
          selected-items-label="{0} selected"
          placeholder="Select..."
          filter
          size="small"
        >
          <template #optiongroup="{ option }">
            <span
              class="text-xs font-semibold"
              style="color: var(--text-secondary)"
            >
              {{ option.label }}
            </span>
          </template>
        </MultiSelect>
      </div>

      <div class="flex flex-col gap-1" style="flex: 1; max-width: 280px">
        <ValidationError
          :is-required="false"
          :message="r$.outflowCategories.$errors.$self?.[0]"
        >
          <label>Secondary categories</label>
        </ValidationError>
        <MultiSelect
          v-model="form.outflowCategories"
          :disabled="form.inflowCategories.length < 1"
          :options="groupedCategories"
          option-group-label="label"
          option-group-children="items"
          option-label="display_name"
          overlay-class="w-0"
          :loading="isLoadingCategories"
          :max-selected-labels="2"
          selected-items-label="{0} selected"
          placeholder="Select..."
          filter
          size="small"
        >
          <template #optiongroup="{ option }">
            <span
              class="text-xs font-semibold"
              style="color: var(--text-secondary)"
            >
              {{ option.label }}
            </span>
          </template>
        </MultiSelect>
      </div>
    </div>

    <div id="filter-row" class="flex flex-row gap-4 justify-center">
      <div class="flex flex-col gap-1" style="flex: 1; max-width: 280px">
        <ValidationError
          :is-required="!form.allTime"
          :message="r$.selectedYears.$errors.$self?.[0]"
        >
          <label>Years (max {{ maxYears }})</label>
        </ValidationError>
        <MultiSelect
          v-model="form.selectedYears"
          :options="allYears"
          :selection-limit="maxYears"
          :max-selected-labels="3"
          :loading="isLoadingYears"
          :disabled="form.allTime"
          selected-items-label="{0} years"
          placeholder="Select years ..."
          size="small"
        />
      </div>

      <div class="flex flex-col gap-1" style="flex: 1; max-width: 280px">
        <ValidationError :is-required="false" :message="undefined">
          <label>Description</label>
        </ValidationError>
        <InputText
          v-model="form.descriptionFilter"
          size="small"
          placeholder="e.g. salary, rent ..."
        />
      </div>
    </div>

    <div id="account-row" class="flex flex-row gap-4 justify-center">
      <div class="flex flex-col gap-1" style="flex: 1; max-width: 280px">
        <ValidationError :is-required="false" :message="undefined">
          <label>Account</label>
        </ValidationError>
        <Select
          v-model="form.account"
          :options="accountStore.accounts"
          option-label="name"
          overlay-class="w-0"
          :loading="isLoadingAccounts"
          placeholder="All accounts"
          show-clear
          filter
          size="small"
        />
      </div>

      <div class="flex flex-col gap-1" style="flex: 1; max-width: 280px">
        <ValidationError :is-required="false" :message="undefined">
          <label>Scope</label>
        </ValidationError>
        <div class="flex flex-row gap-2 items-center h-full">
          <Checkbox
            v-model="form.accountTypeOnly"
            :binary="true"
            :disabled="!form.account"
            input-id="account-type-only"
          />
          <label for="account-type-only" class="text-sm cursor-pointer">
            {{
              form.account
                ? `This type only (${selectedAccountSubtype})`
                : "This type only"
            }}
          </label>
        </div>
      </div>
    </div>

    <div class="flex w-full justify-center">
      <div class="flex flex-row gap-2 items-center">
        <Checkbox v-model="form.allTime" :binary="true" input-id="all-time" />
        <label for="all-time" class="text-sm cursor-pointer">
          All-time comparative
        </label>
      </div>
    </div>

    <div class="flex w-full justify-center">
      <Button
        class="main-button w-6/12"
        label="Generate"
        :loading="isGenerating"
        @click="generate"
      />
    </div>
  </div>
</template>

<style scoped>
@media (max-width: 768px) {
  #cat-row,
  #filter-row,
  #account-row {
    flex-direction: column !important;
  }

  #cat-row > div,
  #filter-row > div,
  #account-row > div {
    width: 100% !important;
    flex: unset !important;
  }
}
</style>
