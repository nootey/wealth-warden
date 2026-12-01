<script setup lang="ts">
import { computed } from "vue";
import YearlySankeyCashFlowChart from "../../../../components/charts/YearlySankeyCashFlowChart.vue";
import type { YearlySankeyData } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  flow: YearlySankeyData;
  print?: boolean;
}>();

const parts = computed(() => {
  const income = Number(props.flow.total_income);
  const share = (v: string) => Math.round((Math.abs(Number(v)) / income) * 100);
  return [
    { label: "saved", value: share(props.flow.savings) },
    { label: "invested", value: share(props.flow.investments) },
    { label: "went to debt", value: share(props.flow.debt_repayments) },
    { label: "spent", value: share(props.flow.expenses) },
  ].filter((p) => p.value > 0);
});
</script>

<template>
  <div class="flex flex-col gap-2">
    <span v-if="parts.length" class="text-lg">
      Of every 100 that came in:
      <template v-for="(p, i) in parts" :key="p.label">
        <span class="font-semibold">{{ p.value }}</span> {{ p.label
        }}{{ i < parts.length - 1 ? ", " : "." }}
      </template>
    </span>
    <YearlySankeyCashFlowChart
      :data="flow"
      :height="print ? 400 : 340"
      :show-total="false"
      :animate="!print"
    />
  </div>
</template>
