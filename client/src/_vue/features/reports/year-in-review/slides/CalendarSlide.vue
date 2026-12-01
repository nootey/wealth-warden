<script setup lang="ts">
import { computed } from "vue";
import vueHelper from "../../../../../utils/vue_helper.ts";
import dateHelper from "../../../../../utils/date_helper.ts";
import yearInReviewHelper from "../../../../../utils/year_in_review_helper.ts";
import type { YearInReviewCalendar } from "../../../../../models/analytics_models.ts";

const props = defineProps<{
  calendar: YearInReviewCalendar;
  currency: string;
  partial: boolean;
}>();

const facts = computed(() => {
  const c = props.calendar;
  const money = (v: string) => vueHelper.displayAsCurrency(v, props.currency);
  const out: { label: string; value: string; note?: string }[] = [];
  if (c.priciest_month) {
    out.push({
      label: "Most spent",
      value: dateHelper.formatMonth(c.priciest_month.month),
      note: money(c.priciest_month.amount) ?? "",
    });
  }
  if (c.quietest_month) {
    out.push({
      label: "Least spent",
      value: dateHelper.formatMonth(c.quietest_month.month),
      note: money(c.quietest_month.amount) ?? "",
    });
  }
  if (c.busiest_weekday) {
    out.push({
      label: "Busiest day",
      value: yearInReviewHelper.weekdayName(c.busiest_weekday.weekday),
      note: `${c.busiest_weekday.count} purchases`,
    });
  }
  if (c.biggest_purchase) {
    const p = c.biggest_purchase;
    out.push({
      label: "Biggest purchase",
      value: money(p.amount) ?? "",
      note: `${p.description || p.category_name}, ${dateHelper.formatDate(p.date, false, "MMM D", true)}`,
    });
  }
  return out;
});
</script>

<template>
  <div class="flex flex-col gap-6">
    <div class="flex flex-col gap-2">
      <span class="text-5xl md:text-7xl font-bold tracking-tight">
        {{ calendar.no_spend_days }}
      </span>
      <span class="text-lg">
        days without spending, out of {{ calendar.days_counted }}
        {{ partial ? "so far" : "" }}.
      </span>
    </div>
    <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 max-w-2xl">
      <div
        v-for="f in facts"
        :key="f.label"
        class="flex flex-col gap-1 rounded-xl border border-line bg-card p-4 min-w-0"
      >
        <span class="text-xs text-muted">{{ f.label }}</span>
        <span class="text-xl font-semibold truncate">{{ f.value }}</span>
        <span v-if="f.note" class="text-sm text-muted truncate">
          {{ f.note }}
        </span>
      </div>
    </div>
  </div>
</template>
