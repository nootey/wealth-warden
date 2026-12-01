<script setup lang="ts">
import { nextTick, onMounted, ref, watch } from "vue";
import { Chart as ChartJS } from "chart.js";
import YearInReviewDeck from "./YearInReviewDeck.vue";
import YearInReviewPrint from "./YearInReviewPrint.vue";
import EmptyState from "../../../components/base/EmptyState.vue";
import ShowLoading from "../../../components/base/ShowLoading.vue";
import yearInReviewHelper from "../../../../utils/year_in_review_helper.ts";
import { useAnalyticsStore } from "../../../../services/stores/analytics_store.ts";
import { useThemeStore } from "../../../../services/stores/theme_store.ts";
import { useToastStore } from "../../../../services/stores/toast_store.ts";
import type { YearInReview } from "../../../../models/analytics_models.ts";

const analyticsStore = useAnalyticsStore();
const themeStore = useThemeStore();
const toastStore = useToastStore();

const years = ref<number[] | null>(null);
const selectedYear = ref<number | null>(null);
const checkingOnly = ref(true);
const review = ref<YearInReview | null>(null);
const isLoading = ref(false);
const isPrinting = ref(false);

onMounted(async () => {
  try {
    const available = await analyticsStore.getAvailableStatsYears(null);
    years.value = available
      .map((y) => y.year)
      .filter((y) => yearInReviewHelper.isYearOpen(y))
      .sort((a, b) => b - a);
    selectedYear.value = years.value[0] ?? null;
  } catch (error) {
    years.value = [];
    toastStore.errorResponseToast(error);
  }
});

watch([selectedYear, checkingOnly], async ([year, checking]) => {
  if (year == null) return;
  isLoading.value = true;
  try {
    review.value = await analyticsStore.getYearInReview(year, checking);
  } catch (error) {
    review.value = null;
    toastStore.errorResponseToast(error);
  } finally {
    isLoading.value = false;
  }
});

// Charts mount a tick late and PrimeVue creates each one after a lazy import,
// so wait until every expected canvas has a chart.
async function chartsDrawn(expected: number, timeoutMs = 3000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const canvases = [
      ...document.querySelectorAll<HTMLCanvasElement>(
        "#year-in-review-print canvas",
      ),
    ];
    if (
      canvases.length >= expected &&
      canvases.every((c) => ChartJS.getChart(c))
    ) {
      break;
    }
    await new Promise((r) => setTimeout(r, 50));
  }
  await new Promise((r) => requestAnimationFrame(r));
}

async function downloadPdf() {
  if (!review.value || isPrinting.value) return;

  const previousTitle = document.title;
  const previousTheme = themeStore.theme;

  // Paper is white, so print with the light theme whatever the app uses.
  themeStore.setTheme("light");
  isPrinting.value = true;
  await nextTick();
  await chartsDrawn(
    Number(!!review.value.net_worth) + Number(!!review.value.flow),
  );

  window.addEventListener(
    "afterprint",
    () => {
      document.title = previousTitle;
      themeStore.setTheme(previousTheme);
      isPrinting.value = false;
    },
    { once: true },
  );

  // Browsers use the title as the default PDF file name.
  document.title = yearInReviewHelper.printTitle(review.value);
  window.print();
}
</script>

<template>
  <div class="flex flex-col w-full gap-4">
    <ShowLoading v-if="years === null" :num-fields="5" />

    <EmptyState
      v-else-if="!years.length"
      icon="pi pi-calendar"
      title="Your first Year in Review is on its way."
      description="It opens in December, and past years stay here for good."
    />

    <template v-else>
      <div class="flex flex-row flex-wrap items-end justify-between gap-3">
        <div class="flex flex-row flex-wrap items-end gap-4">
          <div class="flex flex-col gap-1 w-32">
            <label class="text-xs text-muted">Year</label>
            <Select
              v-model="selectedYear"
              size="small"
              class="w-full"
              :options="years"
            />
          </div>
          <div class="flex flex-col gap-1">
            <label
              for="year-in-review-checking-only"
              class="text-xs text-muted"
            >
              Checking accounts only
            </label>
            <ToggleSwitch
              v-model="checkingOnly"
              input-id="year-in-review-checking-only"
              class="scale-75 origin-left"
            />
          </div>
        </div>
        <Button
          class="outline-button"
          :disabled="!review || isLoading || isPrinting"
          @click="downloadPdf"
        >
          <div class="flex flex-row gap-1 items-center">
            <i class="pi pi-file-pdf" />
            <span>Download PDF</span>
          </div>
        </Button>
      </div>

      <ShowLoading v-if="isLoading && !review" :num-fields="6" />
      <YearInReviewDeck v-else-if="review" :review="review" />

      <YearInReviewPrint v-if="isPrinting && review" :review="review" />
    </template>
  </div>
</template>
