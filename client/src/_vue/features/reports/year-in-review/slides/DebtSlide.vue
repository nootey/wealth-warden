<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import type { YearInReviewDebt } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  debt: YearInReviewDebt;
  currency: string;
  partial: boolean;
}>();

const repaid = computed(() => Number(props.debt.repaid));
const start = computed(() => Number(props.debt.start_balance));
const end = computed(() => Number(props.debt.end_balance));

const copy = {
  down: { tone: "text-gain", icon: "pi pi-angle-down" },
  up: { tone: "text-loss", icon: "pi pi-angle-up" },
};

const change = computed(() => copy[end.value < start.value ? "down" : "up"]);
</script>

<template>
  <div class="flex flex-col gap-4">
    <template v-if="repaid > 0">
      <span class="text-lg text-muted">
        {{ partial ? "So far this year," : "This year," }} you paid toward debt
      </span>
      <span class="text-5xl md:text-7xl font-bold tracking-tight text-gain">
        {{ vueHelper.displayAsCurrency(repaid, currency) }}
      </span>
    </template>
    <template v-else>
      <span class="text-lg text-muted">You owe</span>
      <span class="text-5xl md:text-7xl font-bold tracking-tight">
        {{ vueHelper.displayAsCurrency(end, currency) }}
      </span>
    </template>
    <div
      v-if="start !== end"
      class="flex flex-row items-center gap-1 font-medium"
      :class="change.tone"
    >
      <i :class="change.icon" />
      <span>
        Owed across all accounts:
        {{ vueHelper.displayAsCurrency(start, currency) }} at the start,
        {{ vueHelper.displayAsCurrency(end, currency) }} at the end.
      </span>
    </div>
  </div>
</template>
