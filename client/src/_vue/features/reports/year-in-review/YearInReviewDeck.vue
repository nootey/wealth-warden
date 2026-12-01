<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import YearInReviewSlide from "./YearInReviewSlide.vue";
import yearInReviewHelper from "../../../../utils/year_in_review_helper.ts";
import type { YearInReview } from "../../../../models/analytics_models.ts";

const props = defineProps<{ review: YearInReview }>();

const slides = computed(() => yearInReviewHelper.slides(props.review));
const index = ref(0);
const deckEl = ref<HTMLElement | null>(null);
const isFullscreen = ref(false);

// The slide set can change with the checking filter, so start over.
watch(
  () => props.review,
  () => {
    index.value = 0;
  },
);

const isLast = computed(() => index.value >= slides.value.length - 1);

function go(i: number) {
  index.value = Math.min(Math.max(i, 0), slides.value.length - 1);
}

function onAreaClick(e: MouseEvent) {
  const el = e.currentTarget as HTMLElement;
  const rect = el.getBoundingClientRect();
  if (e.clientX - rect.left < rect.width / 3) go(index.value - 1);
  else go(index.value + 1);
}

function onKeydown(e: KeyboardEvent) {
  const target = e.target as HTMLElement | null;
  if (
    target &&
    (["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName) ||
      target.isContentEditable ||
      target.closest('[role="combobox"], [role="listbox"]'))
  ) {
    return;
  }

  switch (e.key) {
    case "ArrowRight":
      go(index.value + 1);
      break;
    case "ArrowLeft":
      go(index.value - 1);
      break;
    case "Home":
      go(0);
      break;
    case "End":
      go(slides.value.length - 1);
      break;
    default:
      return;
  }
  e.preventDefault();
}

function onFullscreenChange() {
  isFullscreen.value = document.fullscreenElement === deckEl.value;
}

async function toggleFullscreen() {
  if (document.fullscreenElement) await document.exitFullscreen();
  else await deckEl.value?.requestFullscreen();
}

onMounted(() => {
  window.addEventListener("keydown", onKeydown);
  document.addEventListener("fullscreenchange", onFullscreenChange);
});

onUnmounted(() => {
  window.removeEventListener("keydown", onKeydown);
  document.removeEventListener("fullscreenchange", onFullscreenChange);
});
</script>

<template>
  <div
    ref="deckEl"
    class="flex flex-col w-full overflow-hidden border border-line bg-canvas"
    :class="isFullscreen ? 'h-screen' : 'h-[75vh] min-h-[560px] rounded-2xl'"
  >
    <div class="flex flex-row gap-1.5 px-4 pt-4">
      <button
        v-for="(s, i) in slides"
        :key="s"
        type="button"
        class="h-1.5 flex-1 rounded-full transition-colors cursor-pointer"
        :class="i <= index ? 'bg-accent' : 'bg-line'"
        :aria-label="`Go to slide ${i + 1}`"
        @click="go(i)"
      />
    </div>

    <div
      class="relative flex-1 min-h-0 overflow-y-auto cursor-pointer select-none"
      @click="onAreaClick"
    >
      <Transition
        mode="out-in"
        enter-active-class="transition-opacity duration-200"
        enter-from-class="opacity-0"
        leave-active-class="transition-opacity duration-150"
        leave-to-class="opacity-0"
      >
        <YearInReviewSlide
          :key="`${slides[index]}-${review.checking_only}`"
          :review="review"
          :slide="slides[index]"
        />
      </Transition>
    </div>

    <div
      class="flex flex-row items-center justify-between gap-2 px-4 py-3 border-t border-line"
    >
      <div class="flex flex-row items-center gap-1">
        <Button
          icon="pi pi-angle-left"
          text
          rounded
          aria-label="Previous slide"
          :disabled="index === 0"
          @click="go(index - 1)"
        />
        <span class="text-sm text-muted tabular-nums">
          {{ index + 1 }} / {{ slides.length }}
        </span>
        <Button
          icon="pi pi-angle-right"
          text
          rounded
          aria-label="Next slide"
          :disabled="isLast"
          @click="go(index + 1)"
        />
      </div>
      <div class="flex flex-row items-center gap-1">
        <Button
          v-if="!isLast"
          label="Skip to summary"
          text
          size="small"
          @click="go(slides.length - 1)"
        />
        <Button
          :icon="
            isFullscreen ? 'pi pi-window-minimize' : 'pi pi-window-maximize'
          "
          text
          rounded
          :aria-label="isFullscreen ? 'Exit full screen' : 'Full screen'"
          @click="toggleFullscreen"
        />
      </div>
    </div>
  </div>
</template>
