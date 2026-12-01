<script setup lang="ts">
import vueHelper from "../../../../../utils/vue_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { CategoryFlow } from "../../../../../models/analytics_models.ts";

defineProps<{
  categories: CategoryFlow[];
  currency: string;
}>();
</script>

<template>
  <div class="flex flex-col gap-6">
    <span class="text-lg">
      <span class="font-semibold">{{ categories[0].category_name }}</span>
      took the biggest share, at
      {{ yearInReviewHelper.pct(Number(categories[0].percentage)) }} of your
      spending.
    </span>
    <div class="flex flex-col gap-4 max-w-2xl">
      <div
        v-for="(cat, i) in categories"
        :key="cat.category_id"
        class="flex flex-col gap-1.5"
      >
        <div class="flex flex-row items-baseline justify-between gap-3">
          <span class="font-medium truncate">
            <span class="text-muted">{{ i + 1 }}.</span>
            {{ cat.category_name }}
          </span>
          <span class="text-sm whitespace-nowrap">
            {{ vueHelper.displayAsCurrency(cat.amount, currency) }}
            <span class="text-muted">
              {{ yearInReviewHelper.pct(Number(cat.percentage)) }}
            </span>
          </span>
        </div>
        <ProgressBar
          :value="Number(cat.percentage)"
          :show-value="false"
          class="h-2"
        />
      </div>
    </div>
  </div>
</template>
