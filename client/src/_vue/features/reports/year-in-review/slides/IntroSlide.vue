<script setup lang="ts">
import { computed } from "vue";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { YearInReview } from "../../../../../models/analytics_models.ts";

const props = defineProps<{ review: YearInReview }>();

const stats = computed(() => [
  { label: "Transactions", value: props.review.intro.transaction_count },
  { label: "Accounts", value: props.review.intro.accounts_used },
  { label: "Active months", value: props.review.intro.active_months },
]);

const line = computed(() => {
  if (props.review.intro.transaction_count > 0) {
    return "Here is how your money moved this year.";
  }
  return props.review.checking_only
    ? "No checking account activity in this period yet. Turn off checking only to see every account."
    : "No activity in this period yet.";
});
</script>

<template>
  <div class="flex flex-col gap-8">
    <div class="flex flex-col gap-3">
      <span class="text-5xl md:text-7xl font-bold tracking-tight">
        Your {{ review.year }}
        <span v-if="review.is_partial" class="text-muted">so far</span>
      </span>
      <span class="text-lg text-muted">{{ line }}</span>
    </div>

    <div class="grid grid-cols-3 gap-3 max-w-xl">
      <div
        v-for="stat in stats"
        :key="stat.label"
        class="flex flex-col gap-1 rounded-xl border border-line bg-card p-4"
      >
        <span class="text-3xl font-bold">{{ stat.value }}</span>
        <span class="text-xs text-muted">{{ stat.label }}</span>
      </div>
    </div>

    <span class="text-xs text-faint">
      {{ yearInReviewHelper.stamp(review) }}
    </span>
  </div>
</template>
