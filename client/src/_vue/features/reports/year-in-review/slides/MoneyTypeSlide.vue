<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type {
  YearInReview,
  YearInReviewMoneyType,
} from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  review: YearInReview;
  type: YearInReviewMoneyType;
}>();

const names: Record<YearInReviewMoneyType, string> = {
  big_climber: "Big climber",
  debt_crusher: "Debt crusher",
  investor: "Investor",
  steady_saver: "Steady saver",
  balanced: "Balanced",
  tracker: "Tracker",
};

const line = computed(() => {
  const r = props.review;
  const money = (v: string | undefined) =>
    vueHelper.displayAsCurrency(Math.abs(Number(v ?? 0)), r.currency);
  const pct = (v: number | null | undefined) => yearInReviewHelper.pct(v ?? 0);
  switch (props.type) {
    case "big_climber":
      return `Your net worth grew ${pct(r.net_worth?.pct)}.`;
    case "debt_crusher":
      return `You put ${money(r.flow?.debt_repayments)} toward debt.`;
    case "investor":
      return `You invested ${money(r.flow?.investments)}.`;
    case "steady_saver":
      return `You kept ${pct(r.savings_rate?.rate)} of your income.`;
    case "balanced":
      return `Needs ${pct(r.necessity?.current.needs_pct)}, wants ${pct(r.necessity?.current.wants_pct)}.`;
    default:
      return `You logged ${r.intro.transaction_count} transactions.`;
  }
});
</script>

<template>
  <div class="flex flex-col gap-4">
    <span class="text-lg text-muted">Your money type</span>
    <span class="text-5xl md:text-7xl font-bold tracking-tight text-accent">
      {{ names[type] }}
    </span>
    <span class="text-lg">{{ line }}</span>
  </div>
</template>
