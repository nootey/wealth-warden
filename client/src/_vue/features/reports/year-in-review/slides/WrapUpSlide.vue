<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { YearInReview } from "../../../../../models/analytics_models.ts";

const props = defineProps<{ review: YearInReview }>();

const stats = computed(() => {
  const r = props.review;
  const out: { label: string; value: string; tone: string }[] = [];
  if (r.money_in) {
    out.push({
      label: "Came in",
      value: vueHelper.displayAsCurrency(r.money_in.total, r.currency) ?? "",
      tone: "text-gain",
    });
  }
  if (r.money_out) {
    out.push({
      label: "Went out",
      value: vueHelper.displayAsCurrency(r.money_out.total, r.currency) ?? "",
      tone: "text-loss",
    });
  }
  if (r.savings_rate) {
    out.push({
      label: "Kept",
      value: yearInReviewHelper.pct(r.savings_rate.rate),
      tone: Number(r.savings_rate.kept) >= 0 ? "text-gain" : "text-loss",
    });
  }
  if (r.net_worth && out.length < 3) {
    const abs = Number(r.net_worth.abs);
    out.push({
      label: "Net worth change",
      value: vueHelper.displayAsCurrency(abs, r.currency) ?? "",
      tone: abs >= 0 ? "text-gain" : "text-loss",
    });
  }
  return out.slice(0, 3);
});

const gridCols: Record<number, string> = {
  1: "md:grid-cols-1",
  2: "md:grid-cols-2",
  3: "md:grid-cols-3",
};

const topCategory = computed(() => props.review.top_categories?.[0]);
</script>

<template>
  <div class="flex flex-col gap-8">
    <span class="text-4xl md:text-6xl font-bold tracking-tight">
      That was your {{ review.year }}
      <span v-if="review.is_partial" class="text-muted">so far</span>
    </span>

    <div
      v-if="stats.length"
      class="grid grid-cols-1 gap-3 max-w-3xl rounded-2xl border border-line bg-card p-4"
      :class="gridCols[stats.length]"
    >
      <div
        v-for="s in stats"
        :key="s.label"
        class="flex flex-col gap-1 min-w-0"
      >
        <span class="text-xs text-muted">{{ s.label }}</span>
        <span
          class="text-2xl md:text-3xl font-bold break-words"
          :class="s.tone"
        >
          {{ s.value }}
        </span>
      </div>
    </div>

    <span v-if="topCategory" class="text-lg">
      Most of your spending went to
      <span class="font-semibold">{{ topCategory.category_name }}</span
      >.
    </span>
    <span class="text-lg text-muted">
      You kept track of it all. That is the hard part.
    </span>

    <span class="text-xs text-faint">
      {{ yearInReviewHelper.stamp(review) }}
    </span>
  </div>
</template>
