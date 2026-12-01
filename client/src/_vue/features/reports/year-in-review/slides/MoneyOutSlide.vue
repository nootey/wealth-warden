<script setup lang="ts">
import ReviewDelta from "../ReviewDelta.vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import type { YearInReviewMoneyOut } from "../../../../../models/analytics_models.ts";

defineProps<{
  moneyOut: YearInReviewMoneyOut;
  currency: string;
  partial: boolean;
}>();
</script>

<template>
  <div class="flex flex-col gap-4">
    <span class="text-lg text-muted">
      {{ partial ? "So far this year," : "This year," }} you spent
    </span>
    <span class="text-5xl md:text-7xl font-bold tracking-tight text-loss">
      {{ vueHelper.displayAsCurrency(moneyOut.total, currency) }}
    </span>
    <ReviewDelta
      v-if="moneyOut.comparison"
      :comparison="moneyOut.comparison"
      better="down"
      :partial="partial"
      :currency="currency"
    />
    <span class="text-lg">
      That is about
      <span class="font-semibold">
        {{ vueHelper.displayAsCurrency(moneyOut.avg_per_month, currency) }}
      </span>
      a month, or
      <span class="font-semibold">
        {{ vueHelper.displayAsCurrency(moneyOut.avg_per_day, currency) }}
      </span>
      a day.
    </span>
  </div>
</template>
