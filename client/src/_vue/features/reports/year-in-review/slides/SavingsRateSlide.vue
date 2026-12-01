<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import dateHelper from "../../../../../utils/date_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { YearInReviewSavingsRate } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  savingsRate: YearInReviewSavingsRate;
  currency: string;
  partial: boolean;
  incomeChange?: number | null;
  spendChange?: number | null;
}>();

const kept = computed(() => Number(props.savingsRate.kept));

const rateDiff = computed(() =>
  props.savingsRate.previous_rate == null
    ? null
    : Number(props.savingsRate.rate.toFixed(0)) -
      Number(props.savingsRate.previous_rate.toFixed(0)),
);

const rateTone: Record<number, string> = {
  1: "text-gain",
  0: "text-muted",
  [-1]: "text-loss",
};

const run = computed(() => props.savingsRate.longest_run);

const growthLine = computed(() => {
  if (props.incomeChange == null || props.spendChange == null) return null;
  const part = (label: string, v: number) => {
    const size = yearInReviewHelper.pct(Math.abs(v));
    const wording: Record<number, string> = {
      1: `${label} went up ${size}`,
      0: `${label} stayed about the same`,
      [-1]: `${label} went down ${size}`,
    };
    return wording[Math.sign(Math.round(v))];
  };
  const since = props.partial ? "the same time last year" : "last year";
  return `Since ${since}, ${part("income", props.incomeChange)} and ${part("spending", props.spendChange)}.`;
});
</script>

<template>
  <div class="flex flex-col gap-4">
    <span
      class="text-5xl md:text-7xl font-bold tracking-tight"
      :class="kept >= 0 ? 'text-gain' : 'text-loss'"
    >
      {{ yearInReviewHelper.pct(savingsRate.rate) }}
    </span>
    <span v-if="kept >= 0" class="text-lg">
      of your income was left over:
      <span class="font-semibold">
        {{ vueHelper.displayAsCurrency(kept, currency) }}</span
      >.
    </span>
    <span v-else class="text-lg">More went out than came in.</span>
    <div
      v-if="rateDiff != null && savingsRate.previous_rate != null"
      class="flex flex-row items-center gap-1 font-medium"
      :class="rateTone[Math.sign(rateDiff)]"
    >
      <i
        v-if="rateDiff !== 0"
        :class="rateDiff > 0 ? 'pi pi-angle-up' : 'pi pi-angle-down'"
      />
      <span>
        {{ partial ? "The same time last year" : "Last year" }}:
        {{ yearInReviewHelper.pct(savingsRate.previous_rate) }}
      </span>
    </div>
    <span v-if="growthLine" class="text-lg">{{ growthLine }}</span>
    <div class="flex flex-col gap-1 text-muted">
      <span v-if="savingsRate.best_month">
        Best month:
        {{ dateHelper.formatMonth(savingsRate.best_month.month) }}, with
        {{
          vueHelper.displayAsCurrency(savingsRate.best_month.amount, currency)
        }}
        left over.
      </span>
      <span v-if="run && run.months > 1">
        {{ run.months }} months in a row with money left over ({{
          dateHelper.formatMonth(run.start_month)
        }}
        to {{ dateHelper.formatMonth(run.end_month) }}).
      </span>
    </div>
  </div>
</template>
