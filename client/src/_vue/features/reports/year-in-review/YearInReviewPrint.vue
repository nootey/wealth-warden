<script setup lang="ts">
import { computed } from "vue";
import YearInReviewSlide from "./YearInReviewSlide.vue";
import yearInReviewHelper from "../../../../utils/year_in_review_helper.ts";
import type { YearInReview } from "../../../../models/analytics_models.ts";

const props = defineProps<{ review: YearInReview }>();

const slides = computed(() => yearInReviewHelper.slides(props.review));
</script>

<template>
  <!-- Off screen at the printed page width, so the charts draw at their final size. -->
  <Teleport to="body">
    <div
      id="year-in-review-print"
      class="fixed top-0 -left-[10000px] w-[1000px] bg-canvas text-ink print:static"
      aria-hidden="true"
    >
      <section
        v-for="(slide, i) in slides"
        :key="slide"
        class="flex flex-col h-[700px] overflow-hidden"
        :class="i < slides.length - 1 ? 'break-after-page' : ''"
      >
        <header
          class="flex flex-row justify-between gap-4 border-b border-line pb-2 text-xs text-muted"
        >
          <span class="font-semibold">
            Wealth Warden - {{ review.year }} Year in Review
          </span>
          <span>{{ yearInReviewHelper.stamp(review) }}</span>
        </header>
        <YearInReviewSlide :review="review" :slide="slide" print />
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
@media print {
  @page {
    size: A4 landscape;
    margin: 10mm;
  }

  :global(body:has(#year-in-review-print) > :not(#year-in-review-print)) {
    display: none !important;
  }

  #year-in-review-print {
    print-color-adjust: exact;
    -webkit-print-color-adjust: exact;
  }
}
</style>
