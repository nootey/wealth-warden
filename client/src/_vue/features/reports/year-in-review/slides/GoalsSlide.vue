<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { YearInReviewGoals } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  goals: YearInReviewGoals;
  currency: string;
}>();

const contributed = computed(() => Number(props.goals.contributed));
const done = computed(() => props.goals.completed.length);

const copy = {
  in: { label: "Put into goals", tone: "text-gain" },
  out: { label: "Taken out of goals", tone: "text-loss" },
};

const flow = computed(() => copy[contributed.value > 0 ? "in" : "out"]);
</script>

<template>
  <div class="flex flex-col gap-6">
    <div v-if="done" class="flex flex-col gap-2">
      <span class="text-5xl md:text-7xl font-bold tracking-tight text-gain">
        {{ done }}
      </span>
      <span class="text-lg">
        {{ done === 1 ? "goal reached" : "goals reached" }}:
        <template v-for="(g, i) in goals.completed" :key="i">
          <span class="font-semibold">{{ g.name }}</span>
          <span class="text-muted">
            ({{ yearInReviewHelper.monthYear(g.completed_on) }})</span
          >{{ i < done - 1 ? ", " : "." }}
        </template>
      </span>
    </div>

    <div v-if="contributed !== 0" class="flex flex-col gap-1">
      <span :class="done ? 'text-lg' : 'text-lg text-muted'">
        {{ flow.label }}
      </span>
      <span
        class="font-bold tracking-tight"
        :class="[done ? 'text-3xl' : 'text-5xl md:text-7xl', flow.tone]"
      >
        {{ vueHelper.displayAsCurrency(Math.abs(contributed), currency) }}
      </span>
    </div>

    <div v-if="goals.closest" class="flex flex-col gap-2 max-w-2xl">
      <span class="text-sm text-muted">Closest to done</span>
      <div class="flex flex-row items-baseline justify-between gap-3">
        <span class="font-medium truncate">{{ goals.closest.name }}</span>
        <span class="text-sm whitespace-nowrap">
          {{ vueHelper.displayAsCurrency(goals.closest.current, currency) }}
          <span class="text-muted">
            of
            {{ vueHelper.displayAsCurrency(goals.closest.target, currency) }}
          </span>
        </span>
      </div>
      <ProgressBar
        :value="Math.round(goals.closest.progress_pct)"
        :show-value="false"
        class="h-2"
      />
    </div>
  </div>
</template>
