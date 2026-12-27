<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import { useChartColors } from "../../../../../style/theme/chartColors.ts";
import type { YearInReviewNecessity } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  necessity: YearInReviewNecessity;
  currency: string;
  partial: boolean;
}>();

const { colors } = useChartColors();

const meter = computed(() => {
  const c = props.necessity.current;
  return [
    {
      label: "Needs",
      value: c.needs_pct,
      amount: c.needs,
      color: colors.value.primary,
    },
    {
      label: "Wants",
      value: c.wants_pct,
      amount: c.wants,
      color: colors.value.flow.investments,
    },
    {
      label: "Not labeled",
      value: c.other_pct,
      amount: c.other,
      color: colors.value.flow.unallocated,
    },
  ].filter((m) => m.value > 0);
});

const groups = computed(() =>
  [
    {
      label: "Top needs",
      categories: props.necessity.top_needs,
      color: colors.value.primary,
    },
    {
      label: "Top wants",
      categories: props.necessity.top_wants,
      color: colors.value.flow.investments,
    },
  ].filter((g) => g.categories.length > 0),
);
</script>

<template>
  <div class="flex flex-col gap-6">
    <span class="text-lg">
      Needs
      <span class="font-semibold">
        {{ yearInReviewHelper.pct(necessity.current.needs_pct) }}</span>, wants
      <span class="font-semibold">
        {{ yearInReviewHelper.pct(necessity.current.wants_pct) }}</span>.
    </span>
    <MeterGroup :value="meter" class="max-w-2xl">
      <template #label="{ value }">
        <div class="flex flex-row flex-wrap gap-x-6 gap-y-2 text-sm">
          <div
            v-for="m in value"
            :key="m.label"
            class="flex flex-row items-center gap-2"
          >
            <span
              class="w-2.5 h-2.5 rounded-full"
              :style="{ background: m.color }"
            />
            <span>{{ m.label }}</span>
            <span class="text-muted">
              {{ vueHelper.displayAsCurrency(m.amount, currency) }}
              ({{ yearInReviewHelper.pct(m.value) }})
            </span>
          </div>
        </div>
      </template>
    </MeterGroup>
    <div
      v-if="groups.length > 0"
      class="grid grid-cols-1 sm:grid-cols-2 gap-x-10 gap-y-6 max-w-2xl"
    >
      <div
        v-for="g in groups"
        :key="g.label"
        class="flex flex-col gap-3 min-w-0"
      >
        <span class="text-sm text-muted">{{ g.label }}</span>
        <div
          v-for="(cat, i) in g.categories"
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
            </span>
          </div>
          <ProgressBar
            :value="Number(cat.percentage)"
            :show-value="false"
            :pt="{ value: { style: { background: g.color } } }"
            class="h-2"
          />
        </div>
      </div>
    </div>
    <span v-if="necessity.previous" class="text-sm text-muted">
      {{ partial ? "The same time last year" : "Last year" }}: needs
      {{ yearInReviewHelper.pct(necessity.previous.needs_pct) }}, wants
      {{ yearInReviewHelper.pct(necessity.previous.wants_pct) }}.
    </span>
  </div>
</template>
