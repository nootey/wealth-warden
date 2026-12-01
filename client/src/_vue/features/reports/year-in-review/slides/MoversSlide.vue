<script setup lang="ts">
import vueHelper from "../../../../../utils/vue_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { CategoryChange } from "../../../../../models/analytics_models.ts";

defineProps<{
  movers: CategoryChange[];
  currency: string;
  partial: boolean;
}>();
</script>

<template>
  <div class="flex flex-col gap-6">
    <span class="text-lg">
      The categories that changed the most since
      {{ partial ? "the same time last year" : "last year" }}.
    </span>
    <div
      class="flex flex-col max-w-2xl divide-y divide-line rounded-xl border border-line bg-card"
    >
      <div
        v-for="m in movers"
        :key="m.category_id"
        class="flex flex-row items-center justify-between gap-3 px-4 py-3"
      >
        <div class="flex flex-col min-w-0">
          <span class="font-medium truncate">{{ m.category }}</span>
          <span class="text-xs text-muted">
            {{ vueHelper.displayAsCurrency(m.comparison, currency) }} to
            {{ vueHelper.displayAsCurrency(m.current, currency) }}
          </span>
        </div>
        <span
          class="flex flex-row items-center gap-1 font-semibold whitespace-nowrap"
          :class="Number(m.change) > 0 ? 'text-loss' : 'text-gain'"
        >
          <i
            :class="
              Number(m.change) > 0 ? 'pi pi-angle-up' : 'pi pi-angle-down'
            "
          />
          {{
            vueHelper.displayAsCurrency(Math.abs(Number(m.change)), currency)
          }}
          <span v-if="m.change_pct != null" class="text-sm font-medium">
            ({{ yearInReviewHelper.pct(Math.abs(m.change_pct)) }})
          </span>
        </span>
      </div>
    </div>
  </div>
</template>
