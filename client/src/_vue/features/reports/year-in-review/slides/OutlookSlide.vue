<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import dateHelper from "../../../../../utils/date_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { YearInReviewOutlook } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  outlook: YearInReviewOutlook;
  currency: string;
  year: number;
  partial: boolean;
}>();

const money = (v: string | number) =>
  vueHelper.displayAsCurrency(v, props.currency) ?? "";
const monthYear = yearInReviewHelper.monthYear;

const paceLabel = computed(() =>
  props.partial ? "this year's pace" : `your ${props.year} pace`,
);

const milestoneText = computed(() => {
  const m = props.outlook.milestone;
  if (!m) return "";
  return Number(m.amount) === 0
    ? `Your net worth turns positive around ${monthYear(m.month)}.`
    : `You pass ${money(m.amount)} around ${monthYear(m.month)}.`;
});

const hindsight = computed(() => props.outlook.hindsight);
const hindsightDate = computed(() =>
  hindsight.value
    ? dateHelper.formatDate(hindsight.value.as_of, false, "MMM D, YYYY", true)
    : "",
);

const goalOnTime = (month: string, target?: string | null) =>
  target ? month.slice(0, 7) <= target.slice(0, 7) : null;

const hasProjection = computed(
  () =>
    !!props.outlook.in_12_months ||
    !!props.outlook.goals?.length ||
    !!props.outlook.debt,
);

const footnote = computed(() => {
  if (props.outlook.mode === "hindsight") {
    return hindsight.value
      ? "The projection uses a typical month and leaves out market gains."
      : "";
  }
  if (!hasProjection.value) return "";
  const source = props.partial ? "this year's" : `${props.year}'s`;
  const gains = props.outlook.in_12_months
    ? ", with market gains left out"
    : "";
  return `Based on ${source} numbers${gains}. Not a forecast.`;
});

const cushionMonths = computed(() =>
  props.outlook.cushion ? Math.floor(props.outlook.cushion.months) : 0,
);
</script>

<template>
  <div class="flex flex-col gap-6 max-w-3xl">
    <template v-if="outlook.mode === 'ahead'">
      <div v-if="outlook.in_12_months" class="flex flex-col gap-2">
        <span class="text-lg text-muted">
          With a typical month, your net worth in 12 months
        </span>
        <span class="text-5xl md:text-6xl font-bold tracking-tight text-gain">
          {{ money(outlook.in_12_months) }}
        </span>
        <span class="text-lg">
          {{ milestoneText }}
          <span v-if="outlook.monthly_pace" class="text-muted">
            In a typical month, you kept about
            {{ money(outlook.monthly_pace) }}.
          </span>
        </span>
      </div>

      <div v-if="outlook.goals?.length" class="flex flex-col gap-2">
        <span class="text-sm text-muted">Goals at {{ paceLabel }}</span>
        <div
          class="flex flex-col divide-y divide-line rounded-xl border border-line bg-card"
        >
          <div
            v-for="(g, i) in outlook.goals"
            :key="i"
            class="flex flex-row items-center justify-between gap-3 px-4 py-3"
          >
            <span class="font-medium truncate">{{ g.name }}</span>
            <span class="flex flex-col items-end whitespace-nowrap">
              <span class="font-semibold">{{ monthYear(g.month) }}</span>
              <span
                v-if="g.target_date"
                class="text-xs"
                :class="
                  goalOnTime(g.month, g.target_date)
                    ? 'text-gain'
                    : 'text-muted'
                "
              >
                Target {{ monthYear(g.target_date) }}
              </span>
            </span>
          </div>
        </div>
      </div>

      <span v-if="outlook.debt" class="text-lg">
        Debt-free around
        <span class="font-semibold">{{ monthYear(outlook.debt.month) }}</span
        >.
        <span class="text-muted">
          You paid it down by about
          {{ money(outlook.debt.monthly_paydown) }} a month.
        </span>
      </span>
    </template>

    <template v-else-if="hindsight">
      <div class="flex flex-col gap-2">
        <span class="text-lg text-muted">
          At the end of {{ year }}, a typical month pointed to
        </span>
        <span class="text-4xl md:text-5xl font-bold tracking-tight">
          {{ money(hindsight.projected) }}
        </span>
        <span class="text-lg">
          by {{ hindsightDate }}. You reached
          <span
            class="font-semibold"
            :class="
              Number(hindsight.actual) >= Number(hindsight.projected)
                ? 'text-gain'
                : ''
            "
          >
            {{ money(hindsight.actual) }} </span
          >.
        </span>
      </div>
    </template>

    <span v-if="outlook.cushion && cushionMonths >= 1" class="text-lg">
      {{
        outlook.mode === "ahead"
          ? "Your cash covers"
          : `At the end of ${year}, your cash covered`
      }}
      about
      <span class="font-semibold">
        {{ cushionMonths }} {{ cushionMonths === 1 ? "month" : "months" }}
      </span>
      of spending.
    </span>

    <span v-if="footnote" class="text-xs text-faint">{{ footnote }}</span>
  </div>
</template>
