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
import CalendarSlide from "./slides/CalendarSlide.vue";
import GoalsSlide from "./slides/GoalsSlide.vue";
import InvestmentsSlide from "./slides/InvestmentsSlide.vue";
import DebtSlide from "./slides/DebtSlide.vue";
import MoneyTypeSlide from "./slides/MoneyTypeSlide.vue";
import OutlookSlide from "./slides/OutlookSlide.vue";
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
  calendar: "Your calendar",
  goals: "Goals",
  investments: "Investments",
  debt: "Debt",
  money_type: "Money type",
  outlook: "Looking ahead",
  wrap_up: "Wrap-up",
};

const title = computed(() =>
  props.slide === "outlook" && props.review.outlook?.mode === "hindsight"
    ? "How it played out"
    : titles[props.slide],
);

const scope = computed(() =>
  yearInReviewHelper.slideScope(props.slide, props.review.checking_only),
);
</script>

<template>
  <div class="flex flex-col h-full w-full gap-6 p-6 md:p-10">
    <div class="flex flex-row items-center justify-between gap-2">
      <span class="text-xs font-semibold uppercase tracking-widest text-muted">
        {{ title }}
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
        :income-change="review.money_in?.comparison?.change_pct"
        :spend-change="review.money_out?.comparison?.change_pct"
      />
      <CalendarSlide
        v-else-if="slide === 'calendar' && review.calendar"
        :calendar="review.calendar"
        :currency="review.currency"
        :partial="review.is_partial"
      />
      <GoalsSlide
        v-else-if="slide === 'goals' && review.goals"
        :goals="review.goals"
        :currency="review.currency"
      />
      <InvestmentsSlide
        v-else-if="slide === 'investments' && review.investments"
        :investments="review.investments"
        :currency="review.currency"
        :checking-only="review.checking_only"
      />
      <DebtSlide
        v-else-if="slide === 'debt' && review.debt"
        :debt="review.debt"
        :currency="review.currency"
        :partial="review.is_partial"
      />
      <MoneyTypeSlide
        v-else-if="slide === 'money_type' && review.money_type"
        :review="review"
        :type="review.money_type"
      />
      <OutlookSlide
        v-else-if="slide === 'outlook' && review.outlook"
        :outlook="review.outlook"
        :currency="review.currency"
        :year="review.year"
        :partial="review.is_partial"
      />
      <WrapUpSlide v-else-if="slide === 'wrap_up'" :review="review" />
    </div>
  </div>
</template>
