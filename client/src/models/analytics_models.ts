export interface AvailableStatsYear {
  year: number;
  months?: number[];
}

export interface CategoryStat {
  category_id: number;
  category_name?: string | null;
  inflow: string;
  outflow: string;
  net: string;
  pct_of_inflow: number;
  pct_of_outflow: number;
}

export interface NecessitySplit {
  needs: string;
  wants: string;
  other: string;
  needs_pct: number;
  wants_pct: number;
  other_pct: number;
}

export interface BasicAccountStats {
  user_id: number;
  account_id?: number | null;
  currency: string;
  year: number;
  inflow: string;
  outflow: string;
  net: string;
  avg_monthly_inflow: string;
  avg_monthly_outflow: string;
  avg_monthly_net: string;
  active_months: number;
  necessity: NecessitySplit;
  categories?: CategoryStat[];
  generated_at: Date;
}

export interface MonthlyStats {
  user_id: number;
  account_id?: number | null;
  currency: string;
  year: number;
  inflow: string;
  outflow: string;
  net: string;
  savings: string;
  investments: string;
  debt_repayments: string;
  savings_rate: string;
  investments_rate: string;
  debt_repayment_rate: string;
  necessity: NecessitySplit;
  generated_at: Date;
  categories?: CategoryStat[];
}

export interface DailyStats {
  user_id: number;
  account_id?: number | null;
  currency: string;
  year: number;
  inflow: string;
  outflow: string;
  generated_at: Date;
}

export interface YearStatsWithAllocations {
  year: number;
  inflow: string;
  outflow: string;
  avg_monthly_inflow: string;
  avg_monthly_outflow: string;
  net: string;
  avg_monthly_net: string;
  savings_allocated: string;
  investment_allocated: string;
  debt_allocated: string;
  total_allocated: string;
  savings_pct: number;
  investment_pct: number;
  debt_pct: number;
  necessity: NecessitySplit;
}

export interface YearlyBreakdownStats {
  current_year: YearStatsWithAllocations;
  comparison_year?: YearStatsWithAllocations | null;
  category_changes?: CategoryChanges | null;
}

export interface CategoryChange {
  category_id: number;
  category: string;
  current: string;
  comparison: string;
  change: string;
  change_pct?: number | null;
}

export interface CategoryChanges {
  through_month: number;
  expense: CategoryChange[];
  income: CategoryChange[];
}

export type ChartPoint = {
  date: string;
  value: number | string;
};

export type Change = {
  prev_period_end_date: string;
  prev_period_end_value: number;
  current_end_date: string;
  current_end_value: number;
  abs: number;
  pct: number;
};

export type NetworthResponse = {
  currency: string;
  points: ChartPoint[];
  current: ChartPoint;
  change?: Change;
  asset_type?: string;
};

export type AssetChartResponse = {
  currency: string;
  market_value_points: ChartPoint[];
  cost_basis_points: ChartPoint[];
};

export type YearlyCashFlowResponse = {
  year: number;
  months: MonthData[];
};

export type MonthData = {
  month: number;
  categories: {
    inflows: string | number;
    outflows: string | number;
    investments: string | number;
    savings: string | number;
    debt_repayments: string | number;
    net: string | number;
  };
};

export interface YearStat {
  total: string;
  monthly_avg: string;
  months_with_data: number;
}

export interface YearlyCategoryStats {
  year_stats: Record<number, YearStat>;
  all_time_total: string;
  all_time_avg: string;
  all_time_months: number;
}

export interface CategoryFlow {
  category_id: number;
  category_name: string;
  amount: string;
  percentage: string;
}

export type ReportStatus = "pending" | "processing" | "completed" | "failed";

export interface CategoryReportSettings {
  Name?: string;
  Note?: string;
  InflowCategoryIDs: number[] | null;
  OutflowCategoryIDs: number[] | null;
  Years: number[] | null;
  Description: string;
  AllTime: boolean;
  AccountID: number | null;
  AccountTypeOnly: boolean;
}

export interface Report {
  id: number;
  user_id: number;
  name: string;
  type: string;
  status: ReportStatus;
  metadata?: CategoryReportSettings | null;
  error?: string | null;
  created_at: string;
  updated_at: string;
  completed_at?: string | null;
}

export interface YearlySankeyData {
  year: number;
  currency: string;
  total_income: string;
  savings: string;
  investments: string;
  debt_repayments: string;
  expenses: string;
  expense_categories: CategoryFlow[];
}

export interface YearInReviewComparison {
  previous: string;
  change: string;
  change_pct?: number | null;
}

export interface YearInReviewMonthAmount {
  month: number;
  amount: string;
}

export interface YearInReviewMonth {
  month: number;
  money_in: string;
  money_out: string;
  kept: string;
}

export interface YearInReviewNetWorth {
  start: ChartPoint;
  end: ChartPoint;
  peak: ChartPoint;
  abs: string;
  pct?: number | null;
  points: ChartPoint[];
}

export interface YearInReviewMoneyIn {
  total: string;
  comparison?: YearInReviewComparison | null;
  best_month?: YearInReviewMonthAmount | null;
}

export interface YearInReviewMoneyOut {
  total: string;
  comparison?: YearInReviewComparison | null;
  avg_per_month: string;
  avg_per_day: string;
}

export interface YearInReviewNecessity {
  current: NecessitySplit;
  previous?: NecessitySplit | null;
  top_needs: CategoryFlow[];
  top_wants: CategoryFlow[];
}

export interface YearInReviewRun {
  months: number;
  start_month: number;
  end_month: number;
}

export interface YearInReviewSavingsRate {
  kept: string;
  rate: number;
  previous_rate?: number | null;
  best_month?: YearInReviewMonthAmount | null;
  longest_run?: YearInReviewRun | null;
}

export interface YearInReview {
  year: number;
  checking_only: boolean;
  period_start: string;
  period_end: string;
  comparison_start?: string | null;
  comparison_end?: string | null;
  is_partial: boolean;
  generated_at: string;
  currency: string;
  intro: {
    transaction_count: number;
    accounts_used: number;
    active_months: number;
  };
  months: YearInReviewMonth[];
  net_worth?: YearInReviewNetWorth | null;
  money_in?: YearInReviewMoneyIn | null;
  money_out?: YearInReviewMoneyOut | null;
  top_categories?: CategoryFlow[] | null;
  movers?: CategoryChange[] | null;
  necessity?: YearInReviewNecessity | null;
  flow?: YearlySankeyData | null;
  savings_rate?: YearInReviewSavingsRate | null;
  calendar?: YearInReviewCalendar | null;
  goals?: YearInReviewGoals | null;
  investments?: YearInReviewInvestments | null;
  debt?: YearInReviewDebt | null;
  money_type?: YearInReviewMoneyType | null;
  outlook?: YearInReviewOutlook | null;
}

export interface YearInReviewCalendar {
  priciest_month?: YearInReviewMonthAmount | null;
  quietest_month?: YearInReviewMonthAmount | null;
  busiest_weekday?: { weekday: number; count: number; amount: string } | null;
  no_spend_days: number;
  days_counted: number;
  biggest_purchase?: {
    amount: string;
    date: string;
    description?: string | null;
    category_name: string;
  } | null;
}

export interface YearInReviewGoals {
  completed: { name: string; target: string; completed_on: string }[];
  contributed: string;
  closest?: {
    name: string;
    current: string;
    target: string;
    progress_pct: number;
  } | null;
}

export interface YearInReviewAssetMove {
  ticker: string;
  name: string;
  change_pct: number;
}

export interface YearInReviewInvestments {
  put_in: string;
  start_value: string;
  end_value: string;
  net_added: string;
  growth: string;
  return_pct?: number | null;
  dividends: string;
  fees: string;
  best?: YearInReviewAssetMove | null;
  worst?: YearInReviewAssetMove | null;
}

export interface YearInReviewDebt {
  repaid: string;
  start_balance: string;
  end_balance: string;
}

export type YearInReviewMoneyType =
  | "big_climber"
  | "debt_crusher"
  | "investor"
  | "steady_saver"
  | "balanced"
  | "tracker";

export interface YearInReviewOutlook {
  mode: "ahead" | "hindsight";
  as_of: string;
  net_worth_now?: string | null;
  monthly_pace?: string | null;
  in_12_months?: string | null;
  milestone?: { amount: string; month: string } | null;
  goals?:
    | {
        name: string;
        remaining: string;
        monthly_pace: string;
        month: string;
        target_date?: string | null;
      }[]
    | null;
  debt?: { balance: string; monthly_paydown: string; month: string } | null;
  hindsight?: { projected: string; actual: string; as_of: string } | null;
  cushion?: { cash: string; months: number } | null;
}

export type YearInReviewSlide =
  | "intro"
  | "net_worth"
  | "money_in"
  | "money_out"
  | "top_categories"
  | "movers"
  | "necessity"
  | "flow"
  | "savings_rate"
  | "calendar"
  | "goals"
  | "investments"
  | "debt"
  | "money_type"
  | "outlook"
  | "wrap_up";
