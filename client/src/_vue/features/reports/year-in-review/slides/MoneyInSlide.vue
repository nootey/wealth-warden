<script setup lang="ts">
import ReviewDelta from "../ReviewDelta.vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import dateHelper from "../../../../../utils/date_helper.ts";
import type { YearInReviewMoneyIn } from "../../../../../models/analytics_models.ts";

defineProps<{
  moneyIn: YearInReviewMoneyIn;
  currency: string;
  partial: boolean;
}>();
</script>

<template>
  <div class="flex flex-col gap-4">
    <span class="text-lg text-muted">
      {{ partial ? "So far this year," : "This year," }} you brought in
    </span>
    <span class="text-5xl md:text-7xl font-bold tracking-tight text-gain">
      {{ vueHelper.displayAsCurrency(moneyIn.total, currency) }}
    </span>
    <ReviewDelta
      v-if="moneyIn.comparison"
      :comparison="moneyIn.comparison"
      better="up"
      :partial="partial"
      :currency="currency"
    />
    <span v-if="moneyIn.best_month" class="text-lg">
      Your best month was
      <span class="font-semibold">{{
        dateHelper.formatMonth(moneyIn.best_month.month)
      }}</span
      >, with
      {{ vueHelper.displayAsCurrency(moneyIn.best_month.amount, currency) }}.
    </span>
  </div>
</template>
