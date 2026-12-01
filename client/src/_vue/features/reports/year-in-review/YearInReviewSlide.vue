<script setup lang="ts">
import { computed } from "vue";
import IntroSlide from "./slides/IntroSlide.vue";
import NetWorthSlide from "./slides/NetWorthSlide.vue";
import MoneyInSlide from "./slides/MoneyInSlide.vue";
import MoneyOutSlide from "./slides/MoneyOutSlide.vue";
import TopCategoriesSlide from "./slides/TopCategoriesSlide.vue";
import MoversSlide from "./slides/MoversSlide.vue";
import NecessitySlide from "./slides/NecessitySlide.vue";
import FlowSlide from "./slides/FlowSlide.vue";
import SavingsRateSlide from "./slides/SavingsRateSlide.vue";
import WrapUpSlide from "./slides/WrapUpSlide.vue";
import yearInReviewHelper from "../../../../utils/year_in_review_helper.ts";
import type {
  YearInReview,
  YearInReviewSlide,
} from "../../../../models/analytics_models.ts";

const props = defineProps<{
  review: YearInReview;
  slide: YearInReviewSlide;
  print?: boolean;
}>();

const titles: Record<YearInReviewSlide, string> = {
  intro: "Year in Review",
  net_worth: "Net worth",
  money_in: "Money in",
  money_out: "Money out",
  top_categories: "Top categories",
  movers: "Biggest changes",
  necessity: "Needs and wants",
  flow: "Where it went",
  savings_rate: "Savings rate",
  wrap_up: "Wrap-up",
};

// Net worth is a balance, not a checking flow, so it always covers every account.
const scope = computed(() =>
  props.slide === "net_worth"
    ? yearInReviewHelper.scopeLabel(false)
    : yearInReviewHelper.scopeLabel(props.review.checking_only),
);
</script>

<template>
  <div class="flex flex-col h-full w-full gap-6 p-6 md:p-10">
    <div class="flex flex-row items-center justify-between gap-2">
      <span class="text-xs font-semibold uppercase tracking-widest text-muted">
        {{ titles[slide] }}
      </span>
      <Tag :value="scope" severity="secondary" icon="pi pi-wallet" rounded />
    </div>

    <div class="flex flex-col flex-1 justify-center min-h-0">
      <IntroSlide v-if="slide === 'intro'" :review="review" />
      <NetWorthSlide
        v-else-if="slide === 'net_worth' && review.net_worth"
        :net-worth="review.net_worth"
        :currency="review.currency"
        :year="review.year"
        :print="print"
      />
      <MoneyInSlide
        v-else-if="slide === 'money_in' && review.money_in"
        :money-in="review.money_in"
        :currency="review.currency"
        :partial="review.is_partial"
      />
      <MoneyOutSlide
        v-else-if="slide === 'money_out' && review.money_out"
        :money-out="review.money_out"
        :currency="review.currency"
        :partial="review.is_partial"
      />
      <TopCategoriesSlide
        v-else-if="slide === 'top_categories' && review.top_categories?.length"
        :categories="review.top_categories"
        :currency="review.currency"
      />
      <MoversSlide
        v-else-if="slide === 'movers' && review.movers?.length"
        :movers="review.movers"
        :currency="review.currency"
        :partial="review.is_partial"
      />
      <NecessitySlide
        v-else-if="slide === 'necessity' && review.necessity"
        :necessity="review.necessity"
        :currency="review.currency"
        :partial="review.is_partial"
      />
      <FlowSlide
        v-else-if="slide === 'flow' && review.flow"
        :flow="review.flow"
        :print="print"
      />
      <SavingsRateSlide
        v-else-if="slide === 'savings_rate' && review.savings_rate"
        :savings-rate="review.savings_rate"
        :currency="review.currency"
        :partial="review.is_partial"
      />
      <WrapUpSlide v-else-if="slide === 'wrap_up'" :review="review" />
    </div>
  </div>
</template>
