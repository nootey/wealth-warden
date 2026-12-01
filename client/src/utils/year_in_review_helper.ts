import dateHelper from "./date_helper.ts";
import type {
  YearInReview,
  YearInReviewSlide,
} from "../models/analytics_models.ts";

const yearInReviewHelper = {
  // The current year opens in December, as a "so far" review.
  isYearOpen(year: number, now: Date = new Date()): boolean {
    if (year < now.getFullYear()) return true;
    return year === now.getFullYear() && now.getMonth() === 11;
  },

  scopeLabel(checkingOnly: boolean): string {
    return checkingOnly ? "Checking accounts" : "All accounts";
  },

  periodLabel(review: YearInReview): string {
    const start = dateHelper.formatDate(
      review.period_start,
      false,
      "MMM D",
      true,
    );
    const end = dateHelper.formatDate(
      review.period_end,
      false,
      "MMM D, YYYY",
      true,
    );
    return `${start} to ${end}${review.is_partial ? " (so far)" : ""}`;
  },

  stamp(review: YearInReview): string {
    const generated = dateHelper.formatDate(
      review.generated_at,
      true,
      "MMM D, YYYY",
    );
    return `${this.scopeLabel(review.checking_only)} - ${this.periodLabel(review)} - Generated ${generated}`;
  },

  printTitle(review: YearInReview): string {
    const partial = review.is_partial ? " (so far)" : "";
    return `Wealth Warden - ${review.year} Year in Review - ${this.scopeLabel(review.checking_only)}${partial}`;
  },

  slides(review: YearInReview): YearInReviewSlide[] {
    const slides: YearInReviewSlide[] = ["intro"];
    if (review.net_worth) slides.push("net_worth");
    if (review.money_in) slides.push("money_in");
    if (review.money_out) slides.push("money_out");
    if (review.top_categories?.length) slides.push("top_categories");
    if (review.movers?.length) slides.push("movers");
    if (review.necessity) slides.push("necessity");
    if (review.flow) slides.push("flow");
    if (review.savings_rate) slides.push("savings_rate");
    slides.push("wrap_up");
    return slides;
  },

  pct(value: number, decimals = 0): string {
    return `${value.toFixed(decimals)}%`;
  },
};

export default yearInReviewHelper;
