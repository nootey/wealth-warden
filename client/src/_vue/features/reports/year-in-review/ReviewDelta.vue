<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../utils/vue_helper.ts";
import type { YearInReviewComparison } from "../../../../models/analytics_models.ts";

const props = defineProps<{
  comparison: YearInReviewComparison;
  better: "up" | "down";
  partial: boolean;
  currency: string;
}>();

const change = computed(() => Number(props.comparison.change));

const tone = computed(() => {
  if (change.value === 0) return "text-muted";
  return change.value > 0 === (props.better === "up")
    ? "text-gain"
    : "text-loss";
});

const label = computed(() => {
  const since = props.partial ? "the same time last year" : "last year";
  if (change.value === 0) return `The same as ${since}`;

  const pct = props.comparison.change_pct;
  const size =
    pct != null
      ? `${Math.abs(pct).toFixed(0)}%`
      : vueHelper.displayAsCurrency(Math.abs(change.value), props.currency);
  return `${size} ${change.value > 0 ? "more" : "less"} than ${since}`;
});
</script>

<template>
  <div class="flex flex-row items-center gap-1 font-medium" :class="tone">
    <i
      v-if="change !== 0"
      :class="change > 0 ? 'pi pi-angle-up' : 'pi pi-angle-down'"
    />
    <span>{{ label }}</span>
  </div>
</template>
