<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { YearInReviewInvestments } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  investments: YearInReviewInvestments;
  currency: string;
  checkingOnly: boolean;
}>();

const money = (v: string | number) =>
  vueHelper.displayAsCurrency(v, props.currency) ?? "";

const growth = computed(() => Number(props.investments.growth));

const copy = {
  up: { verb: "Grew by", tone: "text-gain", icon: "pi pi-angle-up" },
  down: { verb: "Went down by", tone: "text-loss", icon: "pi pi-angle-down" },
};

const change = computed(() => copy[growth.value >= 0 ? "up" : "down"]);
const netAdded = computed(() => Number(props.investments.net_added));

const growthText = computed(() => {
  const pct = props.investments.return_pct;
  const about =
    pct == null ? "" : ` (about ${yearInReviewHelper.pct(Math.abs(pct), 1)})`;
  return `${change.value.verb} ${money(Math.abs(growth.value))}${about}`;
});

const signedPct = (v: number) =>
  `${v >= 0 ? "+" : "-"}${yearInReviewHelper.pct(Math.abs(v), 1)}`;

const facts = computed(() => {
  const inv = props.investments;
  const out: { label: string; value: string; tone?: string }[] = [];
  if (Number(inv.put_in) !== 0) {
    out.push({
      label: props.checkingOnly ? "Put in from checking" : "Put in",
      value: money(inv.put_in),
    });
  }
  if (Number(inv.dividends) !== 0) {
    out.push({
      label: "Dividends and rewards",
      value: money(inv.dividends),
      tone: "text-gain",
    });
  }
  if (Number(inv.fees) !== 0) {
    out.push({ label: "Fees", value: money(inv.fees), tone: "text-loss" });
  }
  if (inv.best) {
    out.push({
      label: "Best asset",
      value: `${inv.best.ticker} ${signedPct(inv.best.change_pct)}`,
      tone: inv.best.change_pct >= 0 ? "text-gain" : "text-loss",
    });
  }
  if (inv.worst) {
    out.push({
      label: "Weakest asset",
      value: `${inv.worst.ticker} ${signedPct(inv.worst.change_pct)}`,
      tone: inv.worst.change_pct >= 0 ? "text-gain" : "text-loss",
    });
  }
  return out;
});
</script>

<template>
  <div class="flex flex-col gap-4">
    <span class="text-lg text-muted">Your investments are worth</span>
    <span class="text-5xl md:text-6xl font-bold tracking-tight">
      {{ money(investments.end_value) }}
    </span>
    <span class="text-lg font-medium" :class="change.tone">
      <i :class="change.icon" />
      {{ growthText }}
    </span>
    <span class="text-sm text-muted">
      Started at {{ money(investments.start_value) }}.
      <template v-if="netAdded !== 0">
        The growth leaves out the {{ money(Math.abs(netAdded)) }} you
        {{ netAdded > 0 ? "added" : "took out" }}.
      </template>
    </span>
    <div
      v-if="facts.length"
      class="grid grid-cols-2 md:grid-cols-3 gap-3 max-w-3xl"
    >
      <div
        v-for="f in facts"
        :key="f.label"
        class="flex flex-col gap-1 rounded-xl border border-line bg-card p-4 min-w-0"
      >
        <span class="text-xs text-muted">{{ f.label }}</span>
        <span class="text-lg font-semibold truncate" :class="f.tone">
          {{ f.value }}
        </span>
      </div>
    </div>
  </div>
</template>
