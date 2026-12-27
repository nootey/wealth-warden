package models

import (
	"encoding/json"
	"time"

	"github.com/shopspring/decimal"
)

const (
	CategoryChangesLimit           = 5
	YearInReviewTopCategoryLimit   = 5
	YearInReviewOutlookGoalLimit   = 3
	YearInReviewMilestoneMinMonths = 3
	YearInReviewPaceMinMonths      = 3
	YearInReviewMilestoneMaxMonths = 120
)

type YearInReviewMoneyType string

const (
	MoneyTypeBigClimber  YearInReviewMoneyType = "big_climber"
	MoneyTypeDebtCrusher YearInReviewMoneyType = "debt_crusher"
	MoneyTypeInvestor    YearInReviewMoneyType = "investor"
	MoneyTypeSteadySaver YearInReviewMoneyType = "steady_saver"
	MoneyTypeBalanced    YearInReviewMoneyType = "balanced"
	MoneyTypeTracker     YearInReviewMoneyType = "tracker"
)

const (
	MoneyTypeBigClimberPct     = 25.0
	MoneyTypeDebtCrusherPct    = 15.0
	MoneyTypeInvestorPct       = 15.0
	MoneyTypeSteadySaverRate   = 20.0
	MoneyTypeSteadySaverMonths = 10
	MoneyTypeBalancedMaxNeeds  = 60.0
	MoneyTypeBalancedMaxWants  = 35.0
	MoneyTypeBalancedMaxOther  = 30.0
)

type YearInReviewOutlookMode string

const (
	OutlookModeAhead     YearInReviewOutlookMode = "ahead"
	OutlookModeHindsight YearInReviewOutlookMode = "hindsight"
)

type ChartPoint struct {
	Date  time.Time       `json:"date"`
	Value decimal.Decimal `json:"value"`
}

type Change struct {
	PrevPeriodEndDate  time.Time       `json:"prev_period_end_date"`
	PrevPeriodEndValue decimal.Decimal `json:"prev_period_end_value"`
	CurrentEndDate     time.Time       `json:"current_end_date"`
	CurrentEndValue    decimal.Decimal `json:"current_end_value"`
	Abs                decimal.Decimal `json:"abs"`
	Pct                decimal.Decimal `json:"pct"`
}

type NetWorthResponse struct {
	Currency  string       `json:"currency"`
	Points    []ChartPoint `json:"points"`
	Current   ChartPoint   `json:"current"`
	Change    *Change      `json:"change,omitempty"`
	AssetType *string      `json:"asset_type"`
}

type AssetChartResponse struct {
	Currency          string       `json:"currency"`
	MarketValuePoints []ChartPoint `json:"market_value_points"`
	CostBasisPoints   []ChartPoint `json:"cost_basis_points"`
}

type MonthlyCategoryUsage struct {
	Month      int              `json:"month"`
	CategoryID int64            `json:"category_id"`
	Category   string           `json:"category"`
	Amount     decimal.Decimal  `json:"amount"`
	Percentage *decimal.Decimal `json:"percentage,omitempty"`
}

type CategoryUsageResponse struct {
	Year   int                    `json:"year"`
	Class  string                 `json:"classification"`
	Series []MonthlyCategoryUsage `json:"series"`
}

type MultiYearCategoryUsageResponse struct {
	Years  []int                         `json:"years"`
	Class  string                        `json:"classification"`
	ByYear map[int]CategoryUsageResponse `json:"by_year"`
	Stats  MultiYearYCategoryStats       `json:"stats"`
}

type MultiYearYCategoryStats struct {
	YearStats     map[int]YearStat `json:"year_stats"`
	AllTimeTotal  decimal.Decimal  `json:"all_time_total"`
	AllTimeAvg    decimal.Decimal  `json:"all_time_avg"`
	AllTimeMonths int              `json:"all_time_months"`
}

type YearStat struct {
	Total          decimal.Decimal `json:"total"`
	MonthlyAvg     decimal.Decimal `json:"monthly_avg"`
	MonthsWithData int             `json:"months_with_data"`
}

type YearlyCashflowBreakdown struct {
	Year   int              `json:"year"`
	Months []MonthBreakdown `json:"months"`
}

type MonthBreakdown struct {
	Month      int             `json:"month"`
	Categories MonthCategories `json:"categories"`
}

type MonthCategories struct {
	Inflows        decimal.Decimal `json:"inflows"`
	Outflows       decimal.Decimal `json:"outflows"`
	Investments    decimal.Decimal `json:"investments"`
	Savings        decimal.Decimal `json:"savings"`
	DebtRepayments decimal.Decimal `json:"debt_repayments"`
	Net            decimal.Decimal `json:"net"`
}

type YearlySankeyData struct {
	Year     int    `json:"year"`
	Currency string `json:"currency"`

	// Starting point
	TotalIncome decimal.Decimal `json:"total_income"`

	// Primary allocations (first level flows)
	Savings        decimal.Decimal `json:"savings"`
	Investments    decimal.Decimal `json:"investments"`
	DebtRepayments decimal.Decimal `json:"debt_repayments"`
	Expenses       decimal.Decimal `json:"expenses"`

	// Second level flows - expense breakdown by category
	ExpenseCategories []CategoryFlow `json:"expense_categories,omitempty"`
}

type CategoryFlow struct {
	CategoryID   int64           `json:"category_id"`
	CategoryName string          `json:"category_name"`
	Amount       decimal.Decimal `json:"amount"`
	Percentage   decimal.Decimal `json:"percentage"`
}

type BasicAccountStats struct {
	UserID            int64           `json:"user_id"`
	AccountID         *int64          `json:"account_id,omitempty"` // nil => all accounts
	Currency          string          `json:"currency"`
	Year              int             `json:"year"`
	Inflow            decimal.Decimal `json:"inflow"`
	Outflow           decimal.Decimal `json:"outflow"`
	Net               decimal.Decimal `json:"net"`
	AvgMonthlyInflow  decimal.Decimal `json:"avg_monthly_inflow"`
	AvgMonthlyOutflow decimal.Decimal `json:"avg_monthly_outflow"`
	AvgMonthlyNet     decimal.Decimal `json:"avg_monthly_net"`
	ActiveMonths      int             `json:"active_months"`
	Necessity         NecessitySplit  `json:"necessity"`
	Categories        []CategoryStat  `json:"categories,omitempty"`
	GeneratedAt       time.Time       `json:"generated_at"`
}

type CategoryStat struct {
	CategoryID   int64           `json:"category_id"`
	CategoryName *string         `json:"category_name,omitempty"`
	Inflow       decimal.Decimal `json:"inflow"`
	Outflow      decimal.Decimal `json:"outflow"`
	Net          decimal.Decimal `json:"net"`
	PctOfInflow  float64         `json:"pct_of_inflow"`
	PctOfOutflow float64         `json:"pct_of_outflow"`
}

type YearlyTotalsRow struct {
	Year         int
	InflowText   string
	OutflowText  string
	NetText      string
	ActiveMonths int
}

type YearlyCategoryRow struct {
	Year        int
	CategoryID  int64
	DisplayName *string
	Necessity   *CategoryNecessity
	InflowText  string
	OutflowText string
	NetText     string
}

type NecessitySplit struct {
	Needs    decimal.Decimal `json:"needs"`
	Wants    decimal.Decimal `json:"wants"`
	Other    decimal.Decimal `json:"other"`
	NeedsPct float64         `json:"needs_pct"`
	WantsPct float64         `json:"wants_pct"`
	OtherPct float64         `json:"other_pct"`
}

type MonthlyTotalsRow struct {
	Month       int
	InflowText  string
	OutflowText string
	NetText     string
}

type AvailableStatsYear struct {
	Year   int   `json:"year"`
	Months []int `json:"months,omitempty"`
}

type MonthlyStats struct {
	UserID            int64           `json:"user_id"`
	AccountID         *int64          `json:"account_id,omitempty"`
	Currency          string          `json:"currency"`
	Year              int             `json:"year"`
	Month             int             `json:"month"`
	Inflow            decimal.Decimal `json:"inflow"`
	Outflow           decimal.Decimal `json:"outflow"`
	Net               decimal.Decimal `json:"net"`
	Savings           decimal.Decimal `json:"savings"`
	Investments       decimal.Decimal `json:"investments"`
	DebtRepayments    decimal.Decimal `json:"debt_repayments"`
	SavingsRate       decimal.Decimal `json:"savings_rate"`
	InvestRate        decimal.Decimal `json:"investments_rate"`
	DebtRepaymentRate decimal.Decimal `json:"debt_repayment_rate"`
	Necessity         NecessitySplit  `json:"necessity"`
	GeneratedAt       time.Time       `json:"generated_at"`
	Categories        []CategoryStat  `json:"categories,omitempty"`
}

type TodayStats struct {
	UserID      int64           `json:"user_id"`
	AccountID   *int64          `json:"account_id,omitempty"`
	Currency    string          `json:"currency"`
	Year        int             `json:"year"`
	Inflow      decimal.Decimal `json:"inflow"`
	Outflow     decimal.Decimal `json:"outflow"`
	GeneratedAt time.Time       `json:"generated_at"`
}

type YearlyBreakdownStats struct {
	CurrentYear     *YearStatsWithAllocations `json:"current_year"`
	ComparisonYear  *YearStatsWithAllocations `json:"comparison_year,omitempty"`
	CategoryChanges *CategoryChanges          `json:"category_changes,omitempty"`
}

type CategoryChanges struct {
	ThroughMonth int              `json:"through_month"`
	Expense      []CategoryChange `json:"expense"`
	Income       []CategoryChange `json:"income"`
}

type CategoryChange struct {
	CategoryID int64           `json:"category_id"`
	Category   string          `json:"category"`
	Current    decimal.Decimal `json:"current"`
	Comparison decimal.Decimal `json:"comparison"`
	Change     decimal.Decimal `json:"change"`
	ChangePct  *float64        `json:"change_pct,omitempty"`
}

type YearStatsWithAllocations struct {
	Year int `json:"year"`

	Inflow            decimal.Decimal `json:"inflow"`
	Outflow           decimal.Decimal `json:"outflow"`
	AvgMonthlyInflow  decimal.Decimal `json:"avg_monthly_inflow"`
	AvgMonthlyOutflow decimal.Decimal `json:"avg_monthly_outflow"`

	Net           decimal.Decimal `json:"net"`
	AvgMonthlyNet decimal.Decimal `json:"avg_monthly_net"`

	SavingsAllocated    decimal.Decimal `json:"savings_allocated"`
	InvestmentAllocated decimal.Decimal `json:"investment_allocated"`
	DebtAllocated       decimal.Decimal `json:"debt_allocated"`
	TotalAllocated      decimal.Decimal `json:"total_allocated"`

	SavingsPct    float64 `json:"savings_pct"`
	InvestmentPct float64 `json:"investment_pct"`
	DebtPct       float64 `json:"debt_pct"`

	Necessity NecessitySplit `json:"necessity"`
}

type YearInReview struct {
	Year            int        `json:"year"`
	CheckingOnly    bool       `json:"checking_only"`
	PeriodStart     time.Time  `json:"period_start"`
	PeriodEnd       time.Time  `json:"period_end"`
	ComparisonStart *time.Time `json:"comparison_start,omitempty"`
	ComparisonEnd   *time.Time `json:"comparison_end,omitempty"`
	IsPartial       bool       `json:"is_partial"`
	GeneratedAt     time.Time  `json:"generated_at"`
	Currency        string     `json:"currency"`

	Intro         YearInReviewIntro        `json:"intro"`
	Months        []YearInReviewMonth      `json:"months"`
	NetWorth      *YearInReviewNetWorth    `json:"net_worth,omitempty"`
	MoneyIn       *YearInReviewMoneyIn     `json:"money_in,omitempty"`
	MoneyOut      *YearInReviewMoneyOut    `json:"money_out,omitempty"`
	TopCategories []CategoryFlow           `json:"top_categories,omitempty"`
	Movers        []CategoryChange         `json:"movers,omitempty"`
	Necessity     *YearInReviewNecessity   `json:"necessity,omitempty"`
	Flow          *YearlySankeyData        `json:"flow,omitempty"`
	SavingsRate   *YearInReviewSavingsRate `json:"savings_rate,omitempty"`
	Calendar      *YearInReviewCalendar    `json:"calendar,omitempty"`
	Goals         *YearInReviewGoals       `json:"goals,omitempty"`
	Investments   *YearInReviewInvestments `json:"investments,omitempty"`
	Debt          *YearInReviewDebt        `json:"debt,omitempty"`
	MoneyType     YearInReviewMoneyType    `json:"money_type,omitempty"`
	Outlook       *YearInReviewOutlook     `json:"outlook,omitempty"`
}

type YearInReviewIntro struct {
	TransactionCount int64 `json:"transaction_count"`
	AccountsUsed     int   `json:"accounts_used"`
	ActiveMonths     int   `json:"active_months"`
}

type YearInReviewMonth struct {
	Month    int             `json:"month"`
	MoneyIn  decimal.Decimal `json:"money_in"`
	MoneyOut decimal.Decimal `json:"money_out"`
	Kept     decimal.Decimal `json:"kept"`
}

type YearInReviewComparison struct {
	Previous  decimal.Decimal `json:"previous"`
	Change    decimal.Decimal `json:"change"`
	ChangePct *float64        `json:"change_pct,omitempty"`
}

type YearInReviewMonthAmount struct {
	Month  int             `json:"month"`
	Amount decimal.Decimal `json:"amount"`
}

type YearInReviewNetWorth struct {
	Start  ChartPoint      `json:"start"`
	End    ChartPoint      `json:"end"`
	Peak   ChartPoint      `json:"peak"`
	Abs    decimal.Decimal `json:"abs"`
	Pct    *float64        `json:"pct,omitempty"`
	Points []ChartPoint    `json:"points"`
}

type YearInReviewMoneyIn struct {
	Total      decimal.Decimal          `json:"total"`
	Comparison *YearInReviewComparison  `json:"comparison,omitempty"`
	BestMonth  *YearInReviewMonthAmount `json:"best_month,omitempty"`
}

type YearInReviewMoneyOut struct {
	Total       decimal.Decimal         `json:"total"`
	Comparison  *YearInReviewComparison `json:"comparison,omitempty"`
	AvgPerMonth decimal.Decimal         `json:"avg_per_month"`
	AvgPerDay   decimal.Decimal         `json:"avg_per_day"`
}

type YearInReviewNecessity struct {
	Current  NecessitySplit  `json:"current"`
	Previous *NecessitySplit `json:"previous,omitempty"`
	// Percentages are shares of the group, not of all spending.
	TopNeeds []CategoryFlow `json:"top_needs"`
	TopWants []CategoryFlow `json:"top_wants"`
}

type YearInReviewSavingsRate struct {
	Kept         decimal.Decimal          `json:"kept"`
	Rate         float64                  `json:"rate"`
	PreviousRate *float64                 `json:"previous_rate,omitempty"`
	BestMonth    *YearInReviewMonthAmount `json:"best_month,omitempty"`
	LongestRun   *YearInReviewRun         `json:"longest_run,omitempty"`
}

type YearInReviewRun struct {
	Months     int `json:"months"`
	StartMonth int `json:"start_month"`
	EndMonth   int `json:"end_month"`
}

// Weekday follows Postgres DOW and JS getDay: 0 is Sunday.
type YearInReviewWeekday struct {
	Weekday int             `json:"weekday"`
	Count   int64           `json:"count"`
	Amount  decimal.Decimal `json:"amount"`
}

type YearInReviewPurchase struct {
	Amount       decimal.Decimal `json:"amount"`
	Date         time.Time       `json:"date"`
	Description  *string         `json:"description,omitempty"`
	CategoryName string          `json:"category_name"`
}

type YearInReviewCalendar struct {
	PriciestMonth   *YearInReviewMonthAmount `json:"priciest_month,omitempty"`
	QuietestMonth   *YearInReviewMonthAmount `json:"quietest_month,omitempty"`
	BusiestWeekday  *YearInReviewWeekday     `json:"busiest_weekday,omitempty"`
	NoSpendDays     int                      `json:"no_spend_days"`
	DaysCounted     int                      `json:"days_counted"`
	BiggestPurchase *YearInReviewPurchase    `json:"biggest_purchase,omitempty"`
}

type YearInReviewGoalDone struct {
	Name        string          `json:"name"`
	Target      decimal.Decimal `json:"target"`
	CompletedOn time.Time       `json:"completed_on"`
}

type YearInReviewGoalProgress struct {
	Name        string          `json:"name"`
	Current     decimal.Decimal `json:"current"`
	Target      decimal.Decimal `json:"target"`
	ProgressPct float64         `json:"progress_pct"`
}

type YearInReviewGoals struct {
	Completed   []YearInReviewGoalDone    `json:"completed"`
	Contributed decimal.Decimal           `json:"contributed"`
	Closest     *YearInReviewGoalProgress `json:"closest,omitempty"`
}

type YearInReviewAssetMove struct {
	Ticker    string  `json:"ticker"`
	Name      string  `json:"name"`
	ChangePct float64 `json:"change_pct"`
}

type YearInReviewInvestments struct {
	PutIn      decimal.Decimal        `json:"put_in"`
	StartValue decimal.Decimal        `json:"start_value"`
	EndValue   decimal.Decimal        `json:"end_value"`
	NetAdded   decimal.Decimal        `json:"net_added"`
	Growth     decimal.Decimal        `json:"growth"`
	ReturnPct  *float64               `json:"return_pct,omitempty"`
	Dividends  decimal.Decimal        `json:"dividends"`
	Fees       decimal.Decimal        `json:"fees"`
	Best       *YearInReviewAssetMove `json:"best,omitempty"`
	Worst      *YearInReviewAssetMove `json:"worst,omitempty"`
}

// Balances are what is owed, so they are positive.
type YearInReviewDebt struct {
	Repaid       decimal.Decimal `json:"repaid"`
	StartBalance decimal.Decimal `json:"start_balance"`
	EndBalance   decimal.Decimal `json:"end_balance"`
}

type YearInReviewMilestone struct {
	Amount decimal.Decimal `json:"amount"`
	Month  time.Time       `json:"month"`
}

type YearInReviewGoalETA struct {
	Name        string          `json:"name"`
	Remaining   decimal.Decimal `json:"remaining"`
	MonthlyPace decimal.Decimal `json:"monthly_pace"`
	Month       time.Time       `json:"month"`
	TargetDate  *time.Time      `json:"target_date,omitempty"`
}

type YearInReviewDebtETA struct {
	Balance        decimal.Decimal `json:"balance"`
	MonthlyPaydown decimal.Decimal `json:"monthly_paydown"`
	Month          time.Time       `json:"month"`
}

type YearInReviewHindsight struct {
	Projected decimal.Decimal `json:"projected"`
	Actual    decimal.Decimal `json:"actual"`
	AsOf      time.Time       `json:"as_of"`
}

type YearInReviewCushion struct {
	Cash   decimal.Decimal `json:"cash"`
	Months float64         `json:"months"`
}

type YearInReviewOutlook struct {
	Mode        YearInReviewOutlookMode `json:"mode"`
	AsOf        time.Time               `json:"as_of"`
	NetWorthNow *decimal.Decimal        `json:"net_worth_now,omitempty"`
	MonthlyPace *decimal.Decimal        `json:"monthly_pace,omitempty"`
	In12Months  *decimal.Decimal        `json:"in_12_months,omitempty"`
	Milestone   *YearInReviewMilestone  `json:"milestone,omitempty"`
	Goals       []YearInReviewGoalETA   `json:"goals,omitempty"`
	Debt        *YearInReviewDebtETA    `json:"debt,omitempty"`
	Hindsight   *YearInReviewHindsight  `json:"hindsight,omitempty"`
	Cushion     *YearInReviewCushion    `json:"cushion,omitempty"`
}

type YearInReviewWeekdayRow struct {
	Weekday     int
	TxnCount    int64
	OutflowText string
	SpendDays   int
}

type YearInReviewPurchaseRow struct {
	AmountText   string
	TxnDate      time.Time
	Description  *string
	CategoryName *string
}

type AccountBalanceAtRow struct {
	AccountID      int64
	Type           string
	Subtype        string
	Classification string
	BalanceText    string
}

// FirstTxnDate is the first ledger date ever, not the first in the period. A quiet start of
// the year still counts for a user who logged transactions before it.
type YearInReviewActivityRow struct {
	TxnCount     int64
	AccountCount int
	ActiveMonths int
	FirstTxnDate *time.Time
}

// End is the last day included.
type YearInReviewPeriod struct {
	Start      time.Time
	End        time.Time
	AccountIDs []int64
	Activity   YearInReviewActivityRow
	Months     []MonthlyTotalsRow
	Categories []YearlyCategoryRow
	Transfers  []Transfer
	Excluded   []Transfer
	Weekdays   []YearInReviewWeekdayRow
	Purchase   *YearInReviewPurchaseRow
}

type YearInReviewBalances struct {
	Start              []AccountBalanceAtRow
	End                []AccountBalanceAtRow
	Now                []AccountBalanceAtRow
	InvestmentNetAdded decimal.Decimal
	Dividends          decimal.Decimal
	Fees               decimal.Decimal
	AssetPrices        []AssetPriceMoveRow
	Goals              []SavingGoal
	GoalContributions  map[int64]decimal.Decimal
	GoalsCompleted     []GoalCompletedRow
	NetWorthNow        *ChartPoint
	NetWorthNextYear   *ChartPoint
}

type NetWorthQuery struct {
	Currency string `form:"currency"`
	Range    string `form:"range"`
	From     string `form:"from"`
	To       string `form:"to"`
	Account  *int64 `form:"account"`
}

type YearAccountQuery struct {
	Year         int    `form:"year" validate:"required,min=1900,max=3000"`
	Account      *int64 `form:"account"`
	CheckingOnly bool   `form:"checking_only,default=true"`
}

type CategoryBreakdownQuery struct {
	Year     int    `form:"year" validate:"required_without=Years,omitempty,min=1900,max=3000"`
	Years    []int  `form:"years" collection_format:"csv" validate:"max=6"`
	Account  *int64 `form:"account"`
	Category *int64 `form:"category"`
	Class    string `form:"class,default=expense"`
	Percent  bool   `form:"percent"`
}

type AccountStatsQuery struct {
	Year         int    `form:"year" validate:"required,min=1900,max=3000"`
	AccID        *int64 `form:"acc_id"`
	CheckingOnly bool   `form:"checking_only,default=true"`
}

type YearlyBreakdownQuery struct {
	Year           int    `form:"year" validate:"required,min=1900,max=3000"`
	AccID          *int64 `form:"acc_id"`
	ComparisonYear *int   `form:"comparison_year" validate:"omitempty,min=1900,max=3000"`
	CheckingOnly   bool   `form:"checking_only,default=true"`
}

type YearInReviewQuery struct {
	Year         int  `form:"year" validate:"required,min=1900,max=3000"`
	CheckingOnly bool `form:"checking_only,default=true"`
}

type StatsYearsQuery struct {
	AccID         *int64 `form:"acc_id"`
	IncludeMonths bool   `form:"include_months"`
}

type MonthlyStatsQuery struct {
	Year  int `form:"year" validate:"omitempty,min=1900,max=3000"`
	Month int `form:"month" validate:"omitempty,min=1,max=12"`
}

type CategoryAverageQuery struct {
	AccountID int64 `form:"account_id" validate:"required"`
	IsGroup   bool  `form:"is_group"`
}

type CategoryReportReq struct {
	Name               string  `json:"name" validate:"max=255"`
	InflowCategoryIDs  []int64 `json:"inflow_category_ids"`
	OutflowCategoryIDs []int64 `json:"outflow_category_ids"`
	Years              []int   `json:"years" validate:"max=10"`
	Description        string  `json:"description"`
	AllTime            bool    `json:"all_time"`
	AccountID          *int64  `json:"account_id" validate:"required_if=AccountTypeOnly true"`
	AccountTypeOnly    bool    `json:"account_type_only"`
}

type ReportReq struct {
	Name        string `json:"name" validate:"required,max=255"`
	Description string `json:"description" validate:"max=500"`
}

type CategoryReportParams struct {
	Name string
	// Note is the user's own text about the report. Description below filters transactions.
	Note               string
	InflowCategoryIDs  []int64
	OutflowCategoryIDs []int64
	Years              []int
	Description        string
	AllTime            bool
	// AccountID nil scopes the report to every account. When set, AccountTypeOnly
	// widens the scope from that single account to every account sharing its type.
	AccountID       *int64
	AccountTypeOnly bool
}

type ReportAccountScope struct {
	Name    string `gorm:"column:name"`
	Type    string `gorm:"column:type"`
	Subtype string `gorm:"column:sub_type"`
}

type CategoryReportYear struct {
	Year         int             `json:"year"`
	Inflow       decimal.Decimal `json:"inflow"`
	Outflow      decimal.Decimal `json:"outflow"`
	Net          decimal.Decimal `json:"net"`
	MonthlyAvg   decimal.Decimal `json:"monthly_avg"`
	ActiveMonths int             `json:"active_months"`
}

type CategoryReport struct {
	Years       []CategoryReportYear `json:"years"`
	AllTimeNet  decimal.Decimal      `json:"all_time_net"`
	AllTimeAvg  decimal.Decimal      `json:"all_time_avg"`
	GeneratedAt time.Time            `json:"generated_at"`
}

type ReportStatus string

const (
	ReportStatusPending    ReportStatus = "pending"
	ReportStatusProcessing ReportStatus = "processing"
	ReportStatusCompleted  ReportStatus = "completed"
	ReportStatusFailed     ReportStatus = "failed"
)

func (s ReportStatus) IsFinished() bool {
	return s == ReportStatusCompleted || s == ReportStatusFailed
}

type Report struct {
	ID          int64           `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID      int64           `gorm:"not null;index" json:"user_id"`
	Name        string          `gorm:"size:255;not null" json:"name"`
	Type        string          `gorm:"size:128;not null" json:"type"`
	Status      ReportStatus    `gorm:"not null;default:'pending'" json:"status"`
	Metadata    json.RawMessage `gorm:"type:jsonb" json:"metadata,omitempty"`
	Error       *string         `gorm:"type:text" json:"error,omitempty"`
	FilePath    *string         `gorm:"type:text" json:"file_path,omitempty"`
	FileSize    *int64          `json:"file_size,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
}

var ReportSort = SortSpec[Report]{
	Fields: map[string]SortKey[Report]{
		"created_at": {Column: "reports.created_at", Value: func(r Report) any { return r.CreatedAt }},
	},
	ID:      SortKey[Report]{Column: "reports.id", Value: func(r Report) any { return r.ID }},
	Default: "created_at",
}

type CategoryReportDataRow struct {
	Year                   int
	Month                  int
	CategoryName           string
	Classification         string // "inflow" or "outflow" — slot-based grouping (primary vs secondary)
	CategoryClassification string // actual classification from the categories table
	Total                  decimal.Decimal
	TxnCount               int
}

type CategoryReportTxn struct {
	TxnDate        time.Time
	AccountName    string
	CategoryID     int64
	CategoryName   string
	Classification string // "inflow" or "outflow", same grouping as CategoryReportDataRow
	Direction      TransactionDirection
	Description    string
	Amount         decimal.Decimal
	Currency       string
}
