package utils_test

import (
	"math"
	"slices"
	"testing"
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
)

func d(v int) decimal.Decimal { return decimal.NewFromInt(int64(v)) }

func TestLinearTrend_EmptyAndSingle(t *testing.T) {
	if got := utils.LinearTrend(nil); !got.IsZero() {
		t.Errorf("LinearTrend(nil) = %s, want 0", got)
	}
	if got := utils.LinearTrend([]decimal.Decimal{d(5)}); !got.IsZero() {
		t.Errorf("LinearTrend(single) = %s, want 0", got)
	}
}

func TestLinearTrend_Ascending(t *testing.T) {
	values := []decimal.Decimal{d(1), d(2), d(3), d(4)}
	if got := utils.LinearTrend(values); !got.IsPositive() {
		t.Errorf("LinearTrend(ascending) = %s, want positive", got)
	}
}

func TestLinearTrend_Descending(t *testing.T) {
	values := []decimal.Decimal{d(4), d(3), d(2), d(1)}
	if got := utils.LinearTrend(values); !got.IsNegative() {
		t.Errorf("LinearTrend(descending) = %s, want negative", got)
	}
}

func TestLinearTrend_Flat(t *testing.T) {
	values := []decimal.Decimal{d(5), d(5), d(5), d(5)}
	if got := utils.LinearTrend(values); !got.IsZero() {
		t.Errorf("LinearTrend(flat) = %s, want 0", got)
	}
}

func TestTrendDirection(t *testing.T) {
	cases := []struct {
		slope decimal.Decimal
		want  string
	}{
		{decimal.NewFromInt(3), "upward"},
		{decimal.NewFromInt(-2), "downward"},
		{decimal.Zero, "stable"},
	}
	for _, c := range cases {
		if got := utils.TrendDirection(c.slope); got != c.want {
			t.Errorf("TrendDirection(%s) = %q, want %q", c.slope, got, c.want)
		}
	}
}

func TestSignedFixed(t *testing.T) {
	cases := []struct {
		input decimal.Decimal
		want  string
	}{
		{decimal.NewFromFloat(3.5), "+3.50"},
		{decimal.NewFromFloat(-2.1), "-2.10"},
		{decimal.Zero, "0.00"},
	}
	for _, c := range cases {
		if got := utils.SignedFixed(c.input); got != c.want {
			t.Errorf("SignedFixed(%s) = %q, want %q", c.input, got, c.want)
		}
	}
}

func TestSortedInts(t *testing.T) {
	in := map[int]struct{}{3: {}, 1: {}, 5: {}, 2: {}}
	got := utils.SortedInts(in)
	want := []int{1, 2, 3, 5}
	if len(got) != len(want) {
		t.Fatalf("SortedInts len = %d, want %d", len(got), len(want))
	}
	for i, v := range want {
		if got[i] != v {
			t.Errorf("SortedInts[%d] = %d, want %d", i, got[i], v)
		}
	}
}

func TestSortedInts_Empty(t *testing.T) {
	if got := utils.SortedInts(map[int]struct{}{}); len(got) != 0 {
		t.Errorf("expected empty, got %v", got)
	}
}

func TestYearStrings(t *testing.T) {
	got := utils.YearStrings([]int{2023, 2024, 2025})
	want := []string{"2023", "2024", "2025"}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("YearStrings[%d] = %q, want %q", i, got[i], w)
		}
	}
}

func TestCalendarMonths_PastYear(t *testing.T) {
	if got := utils.CalendarMonths(2000); got != 12 {
		t.Errorf("CalendarMonths(2000) = %d, want 12", got)
	}
}

func TestCalendarMonths_FutureYear(t *testing.T) {
	if got := utils.CalendarMonths(9999); got != 12 {
		t.Errorf("CalendarMonths(9999) = %d, want 12", got)
	}
}

func catRow(id int64, name, inflow, outflow string) models.YearlyCategoryRow {
	return models.YearlyCategoryRow{CategoryID: id, DisplayName: &name, InflowText: inflow, OutflowText: outflow}
}

func TestTopCategoryChanges_RanksExpensesByAbsoluteChange(t *testing.T) {
	current := []models.YearlyCategoryRow{
		catRow(1, "Groceries", "0", "-4660.00"),
		catRow(2, "Travel", "0", "-1140.00"),
		catRow(3, "Car", "0", "-420.00"),
		catRow(4, "Rent", "0", "-9000.00"),
	}
	comparison := []models.YearlyCategoryRow{
		catRow(1, "Groceries", "0", "-3820.00"),
		catRow(2, "Travel", "0", "-1750.00"),
		catRow(4, "Rent", "0", "-9000.00"),
	}

	got := utils.TopCategoryChanges(current, comparison, false, 5)

	if len(got) != 3 {
		t.Fatalf("len = %d, want 3 (unchanged Rent is skipped)", len(got))
	}
	wantOrder := []string{"Groceries", "Travel", "Car"}
	wantChange := []string{"840", "-610", "420"}
	for i := range wantOrder {
		if got[i].Category != wantOrder[i] {
			t.Errorf("got[%d].Category = %q, want %q", i, got[i].Category, wantOrder[i])
		}
		if !got[i].Change.Equal(decimal.RequireFromString(wantChange[i])) {
			t.Errorf("got[%d].Change = %s, want %s", i, got[i].Change, wantChange[i])
		}
	}
	if got[0].ChangePct == nil || *got[0].ChangePct < 21.98 || *got[0].ChangePct > 21.99 {
		t.Errorf("Groceries ChangePct = %v, want ~21.99", got[0].ChangePct)
	}
	if got[2].ChangePct != nil {
		t.Errorf("Car ChangePct = %v, want nil for a new category", *got[2].ChangePct)
	}
}

func TestTopCategoryChanges_IncomeUsesInflowsAndLimit(t *testing.T) {
	current := []models.YearlyCategoryRow{
		catRow(1, "Salary", "30000.00", "0"),
		catRow(2, "Bonus", "500.00", "0"),
		catRow(3, "Refunds", "100.00", "-50.00"),
	}
	comparison := []models.YearlyCategoryRow{
		catRow(1, "Salary", "28000.00", "0"),
	}

	got := utils.TopCategoryChanges(current, comparison, true, 2)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Category != "Salary" || got[1].Category != "Bonus" {
		t.Errorf("order = [%s, %s], want [Salary, Bonus]", got[0].Category, got[1].Category)
	}
}

func TestTopCategoryChanges_NilNameIsUncategorized(t *testing.T) {
	current := []models.YearlyCategoryRow{{CategoryID: 0, InflowText: "0", OutflowText: "-10.00"}}

	got := utils.TopCategoryChanges(current, nil, false, 5)

	if len(got) != 1 || got[0].Category != "Uncategorized" {
		t.Errorf("got %+v, want one Uncategorized change", got)
	}
}

func TestSplitByNecessity_SumsOutflowsPerBucket(t *testing.T) {
	need, want := models.CategoryNecessityNeed, models.CategoryNecessityWant
	rows := []models.YearlyCategoryRow{
		{CategoryID: 1, Necessity: &need, InflowText: "0", OutflowText: "-600.00"},
		{CategoryID: 2, Necessity: &want, InflowText: "0", OutflowText: "-300.00"},
		{CategoryID: 3, InflowText: "0", OutflowText: "-100.00"},
		{CategoryID: 4, Necessity: &want, InflowText: "500.00", OutflowText: "0"},
	}

	got := utils.SplitByNecessity(rows)

	if !got.Needs.Equal(d(600)) || !got.Wants.Equal(d(300)) || !got.Other.Equal(d(100)) {
		t.Errorf("got needs %s, wants %s, other %s; want 600, 300, 100", got.Needs, got.Wants, got.Other)
	}
	if got.NeedsPct != 60 || got.WantsPct != 30 || got.OtherPct != 10 {
		t.Errorf("got pcts %v, %v, %v; want 60, 30, 10", got.NeedsPct, got.WantsPct, got.OtherPct)
	}
}

func TestFillYearInReview_TopNeedsAndWants(t *testing.T) {
	need, want := models.CategoryNecessityNeed, models.CategoryNecessityWant
	cur := &models.YearInReviewPeriod{
		Start: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		End:   time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC),
		Categories: []models.YearlyCategoryRow{
			{CategoryID: 1, Necessity: &need, OutflowText: "-10"},
			{CategoryID: 2, Necessity: &need, OutflowText: "-20"},
			{CategoryID: 3, Necessity: &need, OutflowText: "-30"},
			{CategoryID: 4, Necessity: &need, OutflowText: "-40"},
			{CategoryID: 5, Necessity: &need, OutflowText: "-50"},
			{CategoryID: 6, Necessity: &need, OutflowText: "-50"},
			{CategoryID: 7, Necessity: &want, OutflowText: "-25"},
			{CategoryID: 8, Necessity: &want, InflowText: "500", OutflowText: "0"},
			{CategoryID: 9, OutflowText: "-900"},
		},
	}
	r := &models.YearInReview{Year: 2024}

	utils.FillYearInReview(r, cur, nil)

	if r.Necessity == nil {
		t.Fatal("necessity is nil")
	}
	ids := func(cats []models.CategoryFlow) []int64 {
		out := make([]int64, len(cats))
		for i, c := range cats {
			out[i] = c.CategoryID
		}
		return out
	}
	if got := ids(r.Necessity.TopNeeds); !slices.Equal(got, []int64{5, 6, 4, 3, 2}) {
		t.Errorf("top needs = %v, want [5 6 4 3 2]", got)
	}
	if got := ids(r.Necessity.TopWants); !slices.Equal(got, []int64{7}) {
		t.Errorf("top wants = %v, want [7]", got)
	}
	if got := r.Necessity.TopNeeds[0].Percentage; !got.Equal(d(25)) {
		t.Errorf("share = %s, want 25: the share of needs", got)
	}
}

func TestSplitByNecessity_NoOutflows(t *testing.T) {
	got := utils.SplitByNecessity(nil)

	if !got.Needs.IsZero() || !got.Wants.IsZero() || !got.Other.IsZero() {
		t.Errorf("got %+v, want all zero amounts", got)
	}
	if got.NeedsPct != 0 || got.WantsPct != 0 || got.OtherPct != 0 {
		t.Errorf("got %+v, want all zero percentages", got)
	}
}

func TestYearInReviewBounds(t *testing.T) {
	now := time.Date(2026, 12, 1, 14, 5, 0, 0, time.UTC)

	start, end, partial := utils.YearInReviewBounds(2026, now)
	if !start.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) || !end.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || !partial {
		t.Errorf("current year = %s..%s partial=%v, want Jan 1..Dec 1 partial", start, end, partial)
	}

	_, end, partial = utils.YearInReviewBounds(2025, now)
	if !end.Equal(time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)) || partial {
		t.Errorf("past year ends %s partial=%v, want Dec 31 and not partial", end, partial)
	}
}

func TestSamePeriodLastYear_LeapDayMapsToFeb28(t *testing.T) {
	start, end := utils.SamePeriodLastYear(
		time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC),
	)
	if !start.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("start = %s, want 2027-01-01", start)
	}
	if !end.Equal(time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("end = %s, want 2027-02-28", end)
	}
}

func TestLongestKeptRun(t *testing.T) {
	kept := []int{100, -20, 50, 60, 70, 0, 10}
	months := make([]models.YearInReviewMonth, len(kept))
	for i, k := range kept {
		months[i] = models.YearInReviewMonth{Month: i + 1, Kept: d(k)}
	}

	run := utils.LongestKeptRun(months)
	if run == nil || *run != (models.YearInReviewRun{Months: 3, StartMonth: 3, EndMonth: 5}) {
		t.Errorf("LongestKeptRun = %+v, want 3 months from 3 to 5", run)
	}

	if run := utils.LongestKeptRun([]models.YearInReviewMonth{{Month: 1, Kept: d(-5)}}); run != nil {
		t.Errorf("LongestKeptRun(no kept months) = %+v, want nil", run)
	}
}

func TestTopExpenseCategories_SortsCapsAndShares(t *testing.T) {
	name := func(s string) *string { return &s }
	rows := []models.YearlyCategoryRow{
		{CategoryID: 1, DisplayName: name("Rent"), OutflowText: "-600"},
		{CategoryID: 2, DisplayName: name("Salary"), OutflowText: "0", InflowText: "3000"},
		{CategoryID: 3, DisplayName: name("Food"), OutflowText: "-300"},
		{CategoryID: 4, DisplayName: name("Fun"), OutflowText: "-100"},
	}

	got := utils.TopExpenseCategories(rows, d(1000), 2)

	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].CategoryName != "Rent" || !got[0].Amount.Equal(d(600)) || !got[0].Percentage.Equal(d(60)) {
		t.Errorf("first = %+v, want Rent 600 at 60%%", got[0])
	}
	if got[1].CategoryName != "Food" {
		t.Errorf("second = %s, want Food", got[1].CategoryName)
	}
}

func TestNextMilestone(t *testing.T) {
	cases := map[int]int{-500: 0, 0: 1000, 4200: 5000, 37000: 40000, 120000: 125000, 900000: 1000000}
	for in, want := range cases {
		if got := utils.NextMilestone(d(in)); !got.Equal(d(want)) {
			t.Errorf("NextMilestone(%d) = %s, want %d", in, got, want)
		}
	}
}

func TestYearInReviewOutlookModeFor(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	want := map[int]models.YearInReviewOutlookMode{
		2026: models.OutlookModeAhead,
		2025: models.OutlookModeAhead,
		2024: models.OutlookModeHindsight,
	}
	for year, mode := range want {
		if got := utils.YearInReviewOutlookModeFor(year, now); got != mode {
			t.Errorf("mode(%d) = %s, want %s", year, got, mode)
		}
	}
}

func TestYearInReviewCalendar_CountsFromFirstTransaction(t *testing.T) {
	first := time.Date(2024, 3, 10, 0, 0, 0, 0, time.UTC)
	desc := "Laptop"
	p := &models.YearInReviewPeriod{
		Start:    time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		End:      time.Date(2024, 3, 19, 0, 0, 0, 0, time.UTC),
		Activity: models.YearInReviewActivityRow{FirstTxnDate: &first},
		Weekdays: []models.YearInReviewWeekdayRow{
			{Weekday: 1, TxnCount: 3, OutflowText: "30", SpendDays: 2},
			{Weekday: 5, TxnCount: 3, OutflowText: "90", SpendDays: 1},
		},
		Purchase: &models.YearInReviewPurchaseRow{AmountText: "900", TxnDate: first, Description: &desc},
	}
	months := []models.YearInReviewMonth{
		{Month: 1, MoneyOut: d(0)},
		{Month: 2, MoneyOut: d(0)},
		{Month: 3, MoneyOut: d(1020)},
	}

	cal := utils.YearInReviewCalendar(p, months)

	if cal == nil {
		t.Fatal("calendar is nil")
	}
	if cal.QuietestMonth != nil {
		t.Errorf("quietest = %+v, want nil: only March counts", cal.QuietestMonth)
	}
	if cal.BusiestWeekday == nil || cal.BusiestWeekday.Weekday != 5 {
		t.Errorf("busiest = %+v, want Friday: same count, more spent", cal.BusiestWeekday)
	}
	if cal.DaysCounted != 10 || cal.NoSpendDays != 7 {
		t.Errorf("days = %d, no-spend = %d, want 10 and 7", cal.DaysCounted, cal.NoSpendDays)
	}
	if cal.BiggestPurchase == nil || cal.BiggestPurchase.CategoryName != "Uncategorized" || !cal.BiggestPurchase.Amount.Equal(d(900)) {
		t.Errorf("biggest = %+v, want 900, Uncategorized", cal.BiggestPurchase)
	}
}

func TestYearInReviewInvestments_GrowthReturnAndMoves(t *testing.T) {
	price := func(s string) *string { return &s }
	b := &models.YearInReviewBalances{
		Start:              []models.AccountBalanceAtRow{{Type: "investment", Subtype: "brokerage", Classification: "asset", BalanceText: "10000"}},
		End:                []models.AccountBalanceAtRow{{Type: "investment", Subtype: "brokerage", Classification: "asset", BalanceText: "13000"}},
		InvestmentNetAdded: d(2000),
		AssetPrices: []models.AssetPriceMoveRow{
			{Ticker: "AAA", StartPriceText: price("100"), EndPriceText: price("150")},
			{Ticker: "AAA", StartPriceText: price("100"), EndPriceText: price("10")},
			{Ticker: "BBB", StartPriceText: price("50"), EndPriceText: price("40")},
			{Ticker: "CCC", EndPriceText: price("40")},
		},
	}

	inv := utils.YearInReviewInvestments(b, d(1500))

	if inv == nil || !inv.Growth.Equal(d(1000)) || !inv.PutIn.Equal(d(1500)) {
		t.Fatalf("investments = %+v, want growth 1000 and put in 1500", inv)
	}
	if inv.ReturnPct == nil || math.Abs(*inv.ReturnPct-1000.0/11000.0*100) > 0.001 {
		t.Errorf("return = %v, want growth over start plus half the money added", inv.ReturnPct)
	}
	if inv.Best == nil || inv.Best.Ticker != "AAA" || inv.Best.ChangePct != 50 {
		t.Errorf("best = %+v, want AAA +50%%, first row per ticker", inv.Best)
	}
	if inv.Worst == nil || inv.Worst.Ticker != "BBB" || inv.Worst.ChangePct != -20 {
		t.Errorf("worst = %+v, want BBB -20%%", inv.Worst)
	}
}

func TestPickMoneyType_FirstMatchWins(t *testing.T) {
	pct := func(v float64) *float64 { return &v }
	base := func() *models.YearInReview {
		months := make([]models.YearInReviewMonth, 12)
		for i := range months {
			months[i] = models.YearInReviewMonth{Month: i + 1, Kept: d(100)}
		}
		return &models.YearInReview{
			Year:        2024,
			PeriodStart: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			PeriodEnd:   time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC),
			Intro:       models.YearInReviewIntro{TransactionCount: 10},
			Months:      months,
			NetWorth:    &models.YearInReviewNetWorth{Pct: pct(30)},
			MoneyIn:     &models.YearInReviewMoneyIn{Total: d(1000)},
			Flow:        &models.YearlySankeyData{DebtRepayments: d(200), Investments: d(200)},
			SavingsRate: &models.YearInReviewSavingsRate{Rate: 25},
			Necessity:   &models.YearInReviewNecessity{Current: models.NecessitySplit{NeedsPct: 50, WantsPct: 30, OtherPct: 20}},
		}
	}

	steps := []struct {
		name  string
		strip func(r *models.YearInReview)
		want  models.YearInReviewMoneyType
	}{
		{"net worth counts with the filter off", func(r *models.YearInReview) {}, models.MoneyTypeBigClimber},
		{"net worth is skipped with the filter on", func(r *models.YearInReview) { r.CheckingOnly = true }, models.MoneyTypeDebtCrusher},
		{"investments", func(r *models.YearInReview) { r.Flow.DebtRepayments = d(0) }, models.MoneyTypeInvestor},
		{"saver", func(r *models.YearInReview) { r.Flow.Investments = d(0) }, models.MoneyTypeSteadySaver},
		{"balanced", func(r *models.YearInReview) { r.Months[0].Kept, r.Months[1].Kept, r.Months[2].Kept = d(0), d(0), d(0) }, models.MoneyTypeBalanced},
		{"tracker", func(r *models.YearInReview) { r.Necessity = nil }, models.MoneyTypeTracker},
		{"nothing logged", func(r *models.YearInReview) { r.Intro.TransactionCount = 0 }, ""},
	}

	r := base()
	for _, step := range steps {
		step.strip(r)
		if got := utils.PickMoneyType(r); got != step.want {
			t.Errorf("%s: got %q, want %q", step.name, got, step.want)
		}
	}
}

func keptMonths(kept ...*int) []models.YearInReviewMonth {
	months := make([]models.YearInReviewMonth, len(kept))
	for i, k := range kept {
		months[i].Month = i + 1
		if k != nil {
			months[i].MoneyIn, months[i].Kept = d(1), d(*k)
		}
	}
	return months
}

func ints(vals ...int) []*int {
	out := make([]*int, len(vals))
	for i := range vals {
		out[i] = &vals[i]
	}
	return out
}

func TestTypicalMonthKept(t *testing.T) {
	cases := map[string]struct {
		months  []*int
		partial bool
		want    *int
	}{
		"a spike month does not pull the median": {months: ints(1000, 1100, 5000, 900, 1200), want: ptr(1100)},
		"an even count averages the middle two":  {months: ints(1000, 2000, 3000, 4000), want: ptr(2500)},
		"the current part month is left out":     {months: ints(1000, 1000, 1000, -9000), partial: true, want: ptr(1000)},
		"months before the first activity skip":  {months: append([]*int{nil, nil}, ints(1500, 1600, 1700)...), want: ptr(1600)},
		"too few months gives no pace":           {months: append([]*int{nil}, ints(1500, 1600)...), want: nil},
	}
	for name, tc := range cases {
		got := utils.TypicalMonthKept(&models.YearInReview{Months: keptMonths(tc.months...), IsPartial: tc.partial})
		switch {
		case tc.want == nil && got != nil:
			t.Errorf("%s: got %s, want nil", name, got)
		case tc.want != nil && (got == nil || !got.Equal(d(*tc.want))):
			t.Errorf("%s: got %v, want %d", name, got, *tc.want)
		}
	}
}

func ptr(v int) *int { return &v }

func TestYearInReviewOutlook_AheadHidesFallingNetWorth(t *testing.T) {
	today := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	r := &models.YearInReview{
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   today,
		IsPartial:   true,
		Months:      keptMonths(ints(-100, -100, -100, -100, -100, -100, -100, -100, -100, -100, -100, 0)...),
		NetWorth:    &models.YearInReviewNetWorth{End: models.ChartPoint{Date: today, Value: d(18000)}},
		MoneyOut:    &models.YearInReviewMoneyOut{AvgPerMonth: d(1000)},
	}
	loan := func(balance string) []models.AccountBalanceAtRow {
		return []models.AccountBalanceAtRow{
			{Type: "loan", Subtype: "personal", Classification: "liability", BalanceText: balance},
			{Type: "cash", Subtype: "savings", Classification: "asset", BalanceText: "6000"},
		}
	}
	b := &models.YearInReviewBalances{
		Start: loan("-3300"),
		End:   loan("-2200"),
		Now:   loan("-2200"),
		Goals: []models.SavingGoal{
			{ID: 1, Name: "Trip", Status: models.SavingGoalStatusActive, TargetAmount: d(1000), CurrentAmount: d(400), CreatedAt: created},
			{ID: 2, Name: "Idle", Status: models.SavingGoalStatusActive, TargetAmount: d(1000), CurrentAmount: d(100), CreatedAt: created},
			{ID: 3, Name: "Paused", Status: models.SavingGoalStatusPaused, TargetAmount: d(1000), CurrentAmount: d(100), CreatedAt: created},
		},
		GoalContributions: map[int64]decimal.Decimal{1: d(1200), 3: d(500)},
	}

	o := utils.YearInReviewOutlook(r, b, models.OutlookModeAhead, today)

	if o == nil {
		t.Fatal("outlook is nil")
	}
	if o.In12Months != nil || o.Milestone != nil {
		t.Errorf("net worth line = %v / %+v, want hidden for a typical month below zero", o.In12Months, o.Milestone)
	}
	if len(o.Goals) != 1 || o.Goals[0].Name != "Trip" || !o.Goals[0].Month.Equal(time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("goals = %+v, want only Trip, landing in Jun 2027", o.Goals)
	}
	if o.Debt == nil || !o.Debt.Month.Equal(time.Date(2028, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("debt = %+v, want debt-free in Nov 2028", o.Debt)
	}
	if o.Cushion == nil || o.Cushion.Months != 6 {
		t.Errorf("cushion = %+v, want 6 months", o.Cushion)
	}
}

func TestYearInReviewOutlook_HindsightComparesWithAYearLater(t *testing.T) {
	end := time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC)
	later := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)
	r := &models.YearInReview{
		PeriodStart: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   end,
		Months:      keptMonths(ints(1000, 1000, 1000, 1000, 5000, 1000, 1000, 1000, 1000, 1000, 1000, 1000)...),
		NetWorth:    &models.YearInReviewNetWorth{End: models.ChartPoint{Date: end, Value: d(22000)}},
	}
	b := &models.YearInReviewBalances{NetWorthNextYear: &models.ChartPoint{Date: later, Value: d(30000)}}

	o := utils.YearInReviewOutlook(r, b, models.OutlookModeHindsight, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))

	if o == nil || o.Hindsight == nil {
		t.Fatalf("outlook = %+v, want hindsight", o)
	}
	if !o.Hindsight.Projected.Equal(d(34000)) || !o.Hindsight.Actual.Equal(d(30000)) {
		t.Errorf("hindsight = %+v, want 34000 projected (typical month 1000) and 30000 actual", o.Hindsight)
	}
	if o.Milestone != nil || o.Goals != nil {
		t.Error("hindsight should not look ahead")
	}
}

func TestYearInReviewOutlook_MilestoneIsAFewMonthsOut(t *testing.T) {
	today := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	r := &models.YearInReview{
		PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:   today,
		IsPartial:   true,
		Months:      keptMonths(ints(1900, 1900, 1900, 1900, 1900, 1900, 1900, 1900, 1900, 1900, 1900, 0)...),
	}
	b := &models.YearInReviewBalances{NetWorthNow: &models.ChartPoint{Date: today, Value: d(69600)}}

	o := utils.YearInReviewOutlook(r, b, models.OutlookModeAhead, today)

	if o == nil || o.Milestone == nil {
		t.Fatalf("outlook = %+v, want a milestone", o)
	}
	if !o.MonthlyPace.Equal(d(1900)) {
		t.Errorf("pace = %s, want 1900", o.MonthlyPace)
	}
	if !o.Milestone.Amount.Equal(d(80000)) || !o.Milestone.Month.Equal(time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("milestone = %+v, want 80000 in Jun 2027: 70000 is under 3 months away", o.Milestone)
	}
}
