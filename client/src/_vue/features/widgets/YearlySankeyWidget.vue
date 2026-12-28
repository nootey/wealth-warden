<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from "vue";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import ShowLoading from "../../components/base/ShowLoading.vue";
import EmptyState from "../../components/base/EmptyState.vue";
import YearlySankeyCashFlowChart from "../../components/charts/YearlySankeyCashFlowChart.vue";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import type { Account } from "../../../models/account_models.ts";
import vueHelper from "../../../utils/vue_helper.ts";
import { useAnalyticsStore } from "../../../services/stores/analytics_store.ts";
import type { YearlySankeyData } from "../../../models/analytics_models.ts";

withDefaults(
  defineProps<{
    isMobile?: boolean;
  }>(),
  {
    isMobile: false,
  },
);

const analyticsStore = useAnalyticsStore();
const toastStore = useToastStore();
const accStore = useAccountStore();

const years = ref<number[]>([]);
const selectedYear = ref<number>(new Date().getFullYear());
const sankeyData = ref<YearlySankeyData | null>(null);
const isLoadingStats = ref(true);

const accounts = ref<Account[]>([]);
const selectedAccountID = ref<number | null>(null);
const hasDefaultChecking = ref(false);
const checkingOnly = ref(true);
const ready = ref(false);

async function fetchSankeyData(
  year: number,
  account: number | null = null,
  onlyChecking = true,
) {
  isLoadingStats.value = true;
  sankeyData.value = null;

  try {
    const params: any = { year, checking_only: onlyChecking };
    if (account) {
      params.account = account;
    }
    sankeyData.value = await analyticsStore.getYearlySankeyData(params);
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    isLoadingStats.value = false;
  }
}

async function loadAccounts() {
  try {
    accounts.value = await accStore.getAccountsBySubtype("checking");
  } catch (e) {
    toastStore.errorResponseToast(e);
  }
}

async function loadYears() {
  try {
    const result = await analyticsStore.getAvailableStatsYears(null);
    years.value = Array.isArray(result) ? result.map((y) => y.year) : [];

    const current = new Date().getFullYear();
    selectedYear.value = years.value.includes(current)
      ? current
      : (years.value[0] ?? current);
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

onMounted(async () => {
  await Promise.all([loadAccounts(), loadYears()]);
  const defaultChecking = accounts.value.find(
    (acc) => acc.is_default && acc.account_type?.sub_type === "checking",
  );
  if (defaultChecking) {
    selectedAccountID.value = defaultChecking.id;
    hasDefaultChecking.value = true;
  }
  // Let the watch see the defaults first, so they do not load the data a second time
  await nextTick();
  ready.value = true;
  if (!accounts.value.length || !years.value.length) {
    isLoadingStats.value = false;
    return;
  }
  await fetchSankeyData(
    selectedYear.value,
    selectedAccountID.value,
    checkingOnly.value,
  );
});

watch(
  () =>
    [selectedYear.value, selectedAccountID.value, checkingOnly.value] as const,
  async ([year, account, onlyChecking]) => {
    if (!ready.value) return;
    await fetchSankeyData(year, account, onlyChecking);
  },
  { flush: "post" },
);
</script>

<template>
  <div class="flex flex-col w-full p-2 gap-4">
    <div
      v-if="years.length > 0"
      class="flex flex-row gap-2 w-full justify-between items-center"
    >
      <div class="flex flex-col gap-1">
        <span class="text-sm" style="color: var(--text-secondary)">
          View your yearly cash flow breakdown.
        </span>
      </div>

      <div class="flex flex-col gap-2">
        <Select
          v-model="selectedYear"
          size="small"
          style="width: 150px"
          :options="years"
        />
      </div>
    </div>

    <div
      v-if="accounts.length > 0 && years.length > 0"
      class="flex flex-row gap-2 w-full justify-between items-center"
    >
      <div class="flex flex-col gap-2">
        <span
          v-if="hasDefaultChecking"
          class="text-sm"
          style="color: var(--text-secondary)"
        >
          A default checking account was found. The stats are representative of
          the cash flow to this account.
        </span>
      </div>

      <div
        class="flex flex-col-reverse items-end gap-1 md:flex-row md:items-center md:gap-2"
      >
        <div class="flex items-center gap-1">
          <ToggleSwitch
            v-model="checkingOnly"
            input-id="sankey-checking-only"
            :disabled="!!selectedAccountID"
            class="scale-75"
          />
          <label
            for="sankey-checking-only"
            class="text-xs text-muted whitespace-nowrap"
          >
            Checking only
          </label>
        </div>
        <Select
          v-model="selectedAccountID"
          size="small"
          style="width: 150px"
          :options="accounts"
          overlay-class="w-0"
          option-value="id"
          :placeholder="checkingOnly ? 'All checking' : 'All accounts'"
          show-clear
        >
          <template #value="slotProps">
            <span v-if="slotProps.value">
              {{ accounts.find((a) => a.id === slotProps.value)?.name }}
            </span>
            <span v-else>{{
              checkingOnly ? "All checking" : "All accounts"
            }}</span>
          </template>
          <template #option="slotProps">
            <div class="flex flex-col min-w-0">
              <span class="font-semibold block min-w-0 truncate">{{
                slotProps.option.name
              }}</span>
              <span class="text-xs" style="color: var(--text-secondary)">
                {{
                  vueHelper.formatString(
                    slotProps.option.account_type?.sub_type,
                  )
                }}
              </span>
            </div>
          </template>
        </Select>
      </div>
    </div>

    <ShowLoading v-if="isLoadingStats" :num-fields="7" />
    <EmptyState
      v-else-if="!accounts.length"
      icon="pi pi-wallet"
      title="No checking account yet."
      description="Cash flow is computed from checking accounts. Create one to see this chart."
    />
    <EmptyState
      v-else-if="!years.length"
      icon="pi pi-sitemap"
      title="No transactions yet."
      description="Add income and expenses to a checking account to see your cash flow."
    />
    <YearlySankeyCashFlowChart
      v-else-if="sankeyData"
      :key="`sankey-${selectedYear}-${selectedAccountID ?? 'all'}-${checkingOnly}`"
      :data="sankeyData"
    />
  </div>
</template>

<style scoped></style>
