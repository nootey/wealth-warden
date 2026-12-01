<script setup lang="ts">
import { computed, onMounted, ref, onUnmounted } from "vue";
import Chart from "primevue/chart";
import vueHelper from "../../../utils/vue_helper.ts";
import { useChartColors } from "../../../style/theme/chartColors.ts";
import { Chart as ChartJS } from "chart.js";
import { SankeyController, Flow } from "chartjs-chart-sankey";
import EmptyState from "../base/EmptyState.vue";
import type { YearlySankeyData } from "../../../models/analytics_models.ts";

ChartJS.register(SankeyController, Flow);

const props = withDefaults(
  defineProps<{
    data: YearlySankeyData;
    height?: number;
    showTotal?: boolean;
    animate?: boolean;
  }>(),
  { height: 600, showTotal: true, animate: true },
);

const { colors } = useChartColors();

const toNum = (v: string | undefined): number => parseFloat(v || "0");

const hasAnyData = computed(() => toNum(props.data.total_income) > 0);

const totalIncome = computed(() => toNum(props.data.total_income));

const chartData = computed(() => {
  const data: any[] = [];

  const savings = toNum(props.data.savings);
  const investments = toNum(props.data.investments);
  const debtRepayments = toNum(props.data.debt_repayments);
  const expenses = Math.abs(toNum(props.data.expenses));

  // Calculate allocated amount
  const allocated = savings + investments + debtRepayments + expenses;
  const unallocated = Math.max(0, totalIncome.value - allocated);

  // Income -> Primary allocations
  if (savings > 0) {
    data.push({ from: "Total Income", to: "Savings", flow: savings });
  }
  if (investments > 0) {
    data.push({ from: "Total Income", to: "Investments", flow: investments });
  }
  if (debtRepayments > 0) {
    data.push({
      from: "Total Income",
      to: "Debt Repayments",
      flow: debtRepayments,
    });
  }
  if (expenses > 0) {
    data.push({ from: "Total Income", to: "Expenses", flow: expenses });
  }

  if (unallocated > 0) {
    data.push({ from: "Total Income", to: "Unallocated", flow: unallocated });
  }

  props.data.expense_categories.forEach((cat) => {
    const amount = Math.abs(toNum(cat.amount));
    if (amount > 0) {
      data.push({ from: "Expenses", to: cat.category_name, flow: amount });
    }
  });

  return {
    datasets: [
      {
        data,
        colorFrom: (c: any) => {
          if (!c?.raw?.from) return colors.value.neg;
          if (c.raw.from === "Total Income") return colors.value.primary;
          if (c.raw.from === "Expenses") return colors.value.neg;
          return colors.value.neg;
        },
        colorTo: (c: any) => {
          if (!c?.raw?.to) return colors.value.neg;
          if (c.raw.to === "Savings") return colors.value.flow.savings;
          if (c.raw.to === "Investments") return colors.value.flow.investments;
          if (c.raw.to === "Debt Repayments") return colors.value.flow.debt;
          if (c.raw.to === "Expenses") return colors.value.neg;
          if (c.raw.to === "Unallocated") return colors.value.flow.unallocated;
          return colors.value.neg;
        },
        borderWidth: 0,
      },
    ],
  };
});

const chartOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  animation: props.animate ? undefined : false,
  plugins: {
    legend: { display: false },
    tooltip: {
      backgroundColor: colors.value.ttipBg,
      borderColor: colors.value.ttipBorder,
      borderWidth: 1,
      padding: 12,
      cornerRadius: 12,
      displayColors: false,
      titleColor: colors.value.ttipTitle,
      bodyColor: colors.value.ttipText,
      titleFont: { weight: "600", size: 12 },
      bodyFont: { weight: "600", size: 14 },
      callbacks: {
        title: (items: any[]) => {
          const raw = items[0]?.raw;
          if (!raw) return "";
          return `${raw.from} → ${raw.to}`;
        },
        label: (ctx: any) => {
          if (!ctx?.raw?.flow) return "";
          const amount = ctx.raw.flow;
          const income = toNum(props.data.total_income);
          const pct = income > 0 ? ((amount / income) * 100).toFixed(1) : "0";
          return `${vueHelper.displayAsCurrency(amount)} (${pct}%)`;
        },
      },
    },
  },
  layout: {
    padding: {
      left: 10,
      right: 10,
    },
  },
  color: colors.value.axisText,
}));

const chartRef = ref<any>(null);
const isChartReady = ref(false);

onMounted(() => {
  isChartReady.value = true;
});

onUnmounted(() => {
  if (chartRef.value?.chart) {
    chartRef.value.chart.destroy();
  }
});
</script>

<template>
  <div v-if="hasAnyData" class="flex flex-col gap-4 p-2">
    <div
      v-if="showTotal"
      class="flex flex-row items-center justify-between p-4 rounded-lg"
      style="
        background: var(--surface-card);
        border: 1px solid var(--border-color);
      "
    >
      <div class="flex flex-col gap-1">
        <span class="text-sm" style="color: var(--text-secondary)">
          Total Income
        </span>
        <span class="font-bold" style="color: var(--text-color)">
          {{ vueHelper.displayAsCurrency(totalIncome) }}
        </span>
      </div>
    </div>

    <!-- Sankey Chart -->
    <Chart
      v-if="isChartReady"
      ref="chartRef"
      type="sankey"
      :data="chartData"
      :options="chartOptions"
      :style="{ width: '100%', height: `${height}px` }"
    />
  </div>
  <EmptyState
    v-else
    icon="pi pi-sitemap"
    :title="`No income recorded in ${props.data.year}.`"
    description="The chart starts from your income. Add an income transaction to a checking account to see where your money goes."
  />
</template>
