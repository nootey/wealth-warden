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
    if (review.calendar) slides.push("calendar");
    if (review.goals) slides.push("goals");
    if (review.investments) slides.push("investments");
    if (review.debt) slides.push("debt");
    if (review.money_type) slides.push("money_type");
    if (review.outlook) slides.push("outlook");
    slides.push("wrap_up");
    return slides;
  },

  // Balance slides do not flow through checking, so they always cover every account.
  slideScope(slide: YearInReviewSlide, checkingOnly: boolean): string {
    const balanceSlides: YearInReviewSlide[] = [
      "net_worth",
      "goals",
      "investments",
      "outlook",
    ];
    return this.scopeLabel(
      balanceSlides.includes(slide) ? false : checkingOnly,
    );
  },

  // Jan 7, 2024 was a Sunday, and the backend counts weekdays from Sunday as 0.
  weekdayName(weekday: number): string {
    return new Intl.DateTimeFormat(navigator.language, {
      weekday: "long",
      timeZone: "UTC",
    }).format(new Date(Date.UTC(2024, 0, 7 + weekday)));
  },

  monthYear(date: string): string {
    return dateHelper.formatDate(date, false, "MMM YYYY", true);
  },

  pct(value: number, decimals = 0): string {
    return `${value.toFixed(decimals)}%`;
  },
};

export default yearInReviewHelper;
