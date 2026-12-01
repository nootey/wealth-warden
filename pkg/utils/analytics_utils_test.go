package utils_test

import (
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
