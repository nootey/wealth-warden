<script setup lang="ts">
import { computed } from "vue";
import NetworthChart from "../../../../components/charts/NetworthChart.vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import dateHelper from "../../../../../utils/date_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import { useChartColors } from "../../../../../style/theme/chartColors.ts";
import type { YearInReviewNetWorth } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  netWorth: YearInReviewNetWorth;
  currency: string;
  year: number;
  print?: boolean;
}>();

const { colors } = useChartColors();

const abs = computed(() => Number(props.netWorth.abs));

const copy = {
  up: {
    sign: "+",
    lead: "Your net worth grew by",
    tail: ".",
    tone: "text-gain",
    icon: "pi pi-angle-up",
  },
  down: {
    sign: "-",
    lead: "Your net worth moved down by",
    tail: ". Balances go up and down, and that is fine.",
    tone: "text-loss",
    icon: "pi pi-angle-down",
  },
};

const change = computed(() => copy[abs.value >= 0 ? "up" : "down"]);

const changeText = computed(() => {
  const amount = vueHelper.displayAsCurrency(
    Math.abs(abs.value),
    props.currency,
  );
  const pct =
    props.netWorth.pct == null
      ? ""
      : ` (${change.value.sign}${yearInReviewHelper.pct(Math.abs(props.netWorth.pct), 1)})`;
  return `${change.value.lead} ${amount}${pct}${change.value.tail}`;
});

const fmtDate = (d: string) => dateHelper.formatDate(d, false, "MMM D", true);

const startText = computed(() => {
  const amount = vueHelper.displayAsCurrency(
    props.netWorth.start.value,
    props.currency,
  );
  return new Date(props.netWorth.start.date).getUTCFullYear() < props.year
    ? `Started the year at ${amount}`
    : `Started at ${amount} on ${fmtDate(props.netWorth.start.date)}`;
});
</script>

<template>
  <div class="flex flex-col gap-4">
    <span class="text-5xl md:text-6xl font-bold tracking-tight">
      {{ vueHelper.displayAsCurrency(netWorth.end.value, currency) }}
    </span>
    <span class="text-lg font-medium" :class="change.tone">
      <i :class="change.icon" />
      {{ changeText }}
    </span>
    <div class="flex flex-row flex-wrap gap-x-6 gap-y-1 text-sm text-muted">
      <span>{{ startText }}</span>
      <span>
        Highest point:
        {{ vueHelper.displayAsCurrency(netWorth.peak.value, currency) }} on
        {{ fmtDate(netWorth.peak.date) }}
      </span>
    </div>
    <NetworthChart
      :data-points="netWorth.points"
      :currency="currency"
      :active-color="colors.primary"
      :height="print ? 260 : 200"
      :animate="!print"
    />
  </div>
</template>
