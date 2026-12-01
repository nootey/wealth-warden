<script setup lang="ts">
import SegmentedTabs from "../components/layout/SegmentedTabs.vue";
import AccountBasicStats from "../features/AccountBasicStats.vue";
import PageHeader from "../components/layout/PageHeader.vue";
import SlotSkeleton from "../components/layout/SlotSkeleton.vue";
import YearlyBreakdownStats from "../features/YearlyBreakdownStats.vue";
import NewReportModule from "../features/reports/NewReportModule.vue";
import YearInReview from "../features/reports/year-in-review/YearInReview.vue";
import ReportsPaginated from "../components/data/ReportsPaginated.vue";
import EmptyState from "../components/base/EmptyState.vue";
import ShowLoading from "../components/base/ShowLoading.vue";
import { useTransactionStore } from "../../services/stores/transaction_store.ts";
import { useToastStore } from "../../services/stores/toast_store.ts";
import { onMounted, ref } from "vue";

const transactionStore = useTransactionStore();
const toastStore = useToastStore();

const hasTransactions = ref<boolean | null>(null);

onMounted(async () => {
  try {
    hasTransactions.value = (await transactionStore.getTransactionCount()) > 0;
  } catch (error) {
    hasTransactions.value = true;
    toastStore.errorResponseToast(error);
  }
});

const newReportModal = ref(false);
const reportsPaginated = ref<InstanceType<typeof ReportsPaginated>>();

function onReportComplete() {
  newReportModal.value = false;
  reportsPaginated.value?.refresh();
}

const activeTab = ref("overview");
const reportsTab = ref("by-category");
</script>

<template>
  <Dialog
    v-model:visible="newReportModal"
    class="rounded-dialog"
    :breakpoints="{ '751px': '90vw' }"
    :modal="true"
    :style="{ width: '750px' }"
    header="New Report"
  >
    <NewReportModule @complete="onReportComplete" />
  </Dialog>

  <main
    class="flex flex-col w-full items-center"
    style="padding: 0 0.5rem 0 0.5rem"
  >
    <div
      id="mobile-container"
      class="flex flex-col justify-center w-full gap-6"
    >
      <PageHeader
        eyebrow="Insights"
        title="Analytics"
        description="Comprehensive insights into your financial health."
      />

      <ShowLoading v-if="hasTransactions === null" :num-fields="5" />

      <EmptyState
        v-else-if="!hasTransactions"
        icon="pi pi-chart-bar"
        title="No transactions yet."
        description="Add transactions to see insights into your finances."
      />

      <SegmentedTabs
        v-else
        v-model="activeTab"
        :options="[
          { key: 'overview', label: 'Overview' },
          { key: 'reports', label: 'Reports' },
        ]"
      />

      <Transition v-if="hasTransactions" name="fade" mode="out-in">
        <div
          v-if="activeTab === 'overview'"
          key="overview"
          class="flex flex-col justify-center w-full gap-4"
        >
          <Panel :collapsed="false" header="Basic" toggleable>
            <SlotSkeleton bg="transparent">
              <AccountBasicStats :pie-chart-size="260" />
            </SlotSkeleton>
          </Panel>
          <Panel :collapsed="false" header="Compare" toggleable>
            <SlotSkeleton bg="transparent">
              <YearlyBreakdownStats />
            </SlotSkeleton>
          </Panel>
        </div>
        <div v-else key="reports" class="w-full flex flex-col gap-4">
          <SegmentedTabs
            v-model="reportsTab"
            :options="[
              { key: 'by-category', label: 'By category' },
              { key: 'year-in-review', label: 'Year in Review' },
            ]"
          />
          <template v-if="reportsTab === 'by-category'">
            <div class="flex flex-row justify-start">
              <Button class="main-button" @click="newReportModal = true">
                <div class="flex flex-row gap-1 items-center">
                  <i class="pi pi-plus" />
                  <span>New Report</span>
                </div>
              </Button>
            </div>
            <div
              class="flex flex-col w-full p-4 gap-4 rounded-2xl"
              style="
                background-color: var(--background-secondary);
                border: 1px solid var(--border-color);
              "
            >
              <span class="font-bold">Reports</span>
              <ReportsPaginated ref="reportsPaginated" />
            </div>
          </template>
          <YearInReview v-else />
        </div>
      </Transition>
    </div>
  </main>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.3s ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
