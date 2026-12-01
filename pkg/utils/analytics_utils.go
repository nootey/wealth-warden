package utils

import (
	"sort"
	"strconv"
	"time"
	"wealth-warden/internal/models"

	"github.com/shopspring/decimal"
)

func LinearTrend(values []decimal.Decimal) decimal.Decimal {
	n := len(values)
	if n < 2 {
		return decimal.Zero
	}
	nD := decimal.NewFromInt(int64(n))
	var sumX, sumY, sumXY, sumX2 decimal.Decimal
	for i, y := range values {
		x := decimal.NewFromInt(int64(i))
		sumX = sumX.Add(x)
		sumY = sumY.Add(y)
		sumXY = sumXY.Add(x.Mul(y))
		sumX2 = sumX2.Add(x.Mul(x))
	}
	denom := nD.Mul(sumX2).Sub(sumX.Mul(sumX))
	if denom.IsZero() {
		return decimal.Zero
	}
	return nD.Mul(sumXY).Sub(sumX.Mul(sumY)).Div(denom)
}

func TrendDirection(slope decimal.Decimal) string {
	if slope.IsPositive() {
		return "upward"
	}
	if slope.IsNegative() {
		return "downward"
	}
	return "stable"
}

func SignedFixed(d decimal.Decimal) string {
	if d.IsPositive() {
		return "+" + d.StringFixed(2)
	}
	return d.StringFixed(2)
}

func SortedInts(set map[int]struct{}) []int {
	out := make([]int, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// CalendarMonths returns the number of elapsed months to use as the denominator.
// For past years it's always 12; for the current year it's the current month.
func CalendarMonths(year int) int {
	now := time.Now()
	if year < now.Year() {
		return 12
	}
	if year > now.Year() {
		return 12
	}
	return int(now.Month())
}

func TopCategoryChanges(current, comparison []models.YearlyCategoryRow, income bool, limit int) []models.CategoryChange {
	byID := make(map[int64]*models.CategoryChange)
	collect := func(rows []models.YearlyCategoryRow, isCurrent bool) {
		for _, r := range rows {
			text := r.OutflowText
			if income {
				text = r.InflowText
			}
			amount, _ := decimal.NewFromString(text)

			c, ok := byID[r.CategoryID]
			if !ok {
				name := "Uncategorized"
				if r.DisplayName != nil {
					name = *r.DisplayName
				}
				c = &models.CategoryChange{CategoryID: r.CategoryID, Category: name}
				byID[r.CategoryID] = c
			}
			if isCurrent {
				c.Current = amount.Abs()
			} else {
				c.Comparison = amount.Abs()
			}
		}
	}
	collect(current, true)
	collect(comparison, false)

	out := make([]models.CategoryChange, 0, len(byID))
	for _, c := range byID {
		c.Change = c.Current.Sub(c.Comparison)
		if c.Change.IsZero() {
			continue
		}
		if !c.Comparison.IsZero() {
			pct := c.Change.Div(c.Comparison).InexactFloat64() * 100.0
			c.ChangePct = &pct
		}
		out = append(out, *c)
	}

	sort.Slice(out, func(i, j int) bool {
		ai, aj := out[i].Change.Abs(), out[j].Change.Abs()
		if !ai.Equal(aj) {
			return ai.GreaterThan(aj)
		}
		return out[i].CategoryID < out[j].CategoryID
	})

	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func SplitByNecessity(rows []models.YearlyCategoryRow) models.NecessitySplit {
	var split models.NecessitySplit
	for _, r := range rows {
		amount, _ := decimal.NewFromString(r.OutflowText)
		amount = amount.Abs()
		switch {
		case r.Necessity == nil:
			split.Other = split.Other.Add(amount)
		case *r.Necessity == models.CategoryNecessityNeed:
			split.Needs = split.Needs.Add(amount)
		default:
			split.Wants = split.Wants.Add(amount)
		}
	}

	total := split.Needs.Add(split.Wants).Add(split.Other)
	if !total.IsZero() {
		split.NeedsPct = split.Needs.Div(total).InexactFloat64() * 100.0
		split.WantsPct = split.Wants.Div(total).InexactFloat64() * 100.0
		split.OtherPct = split.Other.Div(total).InexactFloat64() * 100.0
	}
	return split
}

func YearStrings(years []int) []string {
	out := make([]string, len(years))
	for i, y := range years {
		out[i] = strconv.Itoa(y)
	}
	return out
}

func YearInReviewBounds(year int, now time.Time) (start, end time.Time, partial bool) {
	start = time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	end = time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)
	if year != now.Year() {
		return start, end, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return start, today, true
}

// SamePeriodLastYear keeps "so far" comparisons fair. Feb 29 maps to Feb 28.
func SamePeriodLastYear(start, end time.Time) (time.Time, time.Time) {
	shift := func(t time.Time) time.Time {
		s := t.AddDate(-1, 0, 0)
		if s.Month() != t.Month() {
			s = s.AddDate(0, 0, -s.Day())
		}
		return s
	}
	return shift(start), shift(end)
}

// YearInReviewMonths adds money moved to and from accounts outside net worth to the ledger totals,
// the same way the other yearly analytics count it.
func YearInReviewMonths(p *models.YearInReviewPeriod) []models.YearInReviewMonth {
	months := make([]models.YearInReviewMonth, int(p.End.Month()))
	for i := range months {
		months[i].Month = i + 1
	}

	for _, r := range p.Months {
		if r.Month < 1 || r.Month > len(months) {
			continue
		}
		in, _ := decimal.NewFromString(r.InflowText)
		out, _ := decimal.NewFromString(r.OutflowText)
		months[r.Month-1].MoneyIn = months[r.Month-1].MoneyIn.Add(in)
		months[r.Month-1].MoneyOut = months[r.Month-1].MoneyOut.Sub(out)
	}

	excludedByMonth := make(map[int][]models.Transfer)
	for _, tr := range p.Excluded {
		month := int(tr.TransactionOutflow.TxnDate.Month())
		excludedByMonth[month] = append(excludedByMonth[month], tr)
	}
	for month, trs := range excludedByMonth {
		if month > len(months) {
			continue
		}
		in, out := SplitExcludedFlows(trs, p.AccountIDs)
		months[month-1].MoneyIn = months[month-1].MoneyIn.Add(in)
		months[month-1].MoneyOut = months[month-1].MoneyOut.Sub(out)
	}

	for i := range months {
		months[i].Kept = months[i].MoneyIn.Sub(months[i].MoneyOut)
	}
	return months
}

func YearInReviewTotals(months []models.YearInReviewMonth) (moneyIn, moneyOut decimal.Decimal) {
	for _, m := range months {
		moneyIn = moneyIn.Add(m.MoneyIn)
		moneyOut = moneyOut.Add(m.MoneyOut)
	}
	return moneyIn, moneyOut
}

func YearInReviewCompare(current, previous decimal.Decimal) *models.YearInReviewComparison {
	c := &models.YearInReviewComparison{Previous: previous, Change: current.Sub(previous)}
	if !previous.IsZero() {
		pct := c.Change.Div(previous.Abs()).InexactFloat64() * 100.0
		c.ChangePct = &pct
	}
	return c
}

func BestMonth(months []models.YearInReviewMonth, amount func(models.YearInReviewMonth) decimal.Decimal) *models.YearInReviewMonthAmount {
	var best *models.YearInReviewMonthAmount
	for _, m := range months {
		v := amount(m)
		if !v.IsPositive() {
			continue
		}
		if best == nil || v.GreaterThan(best.Amount) {
			best = &models.YearInReviewMonthAmount{Month: m.Month, Amount: v}
		}
	}
	return best
}

// On a tie, the earlier run wins.
func LongestKeptRun(months []models.YearInReviewMonth) *models.YearInReviewRun {
	var best *models.YearInReviewRun
	runStart := 0
	for i, m := range months {
		if !m.Kept.IsPositive() {
			runStart = i + 1
			continue
		}
		length := i - runStart + 1
		if best == nil || length > best.Months {
			best = &models.YearInReviewRun{Months: length, StartMonth: months[runStart].Month, EndMonth: m.Month}
		}
	}
	return best
}

func YearInReviewNetWorth(points []models.ChartPoint) *models.YearInReviewNetWorth {
	if len(points) < 2 {
		return nil
	}

	start, end := points[0], points[len(points)-1]
	peak := start
	for _, p := range points {
		if p.Value.GreaterThan(peak.Value) {
			peak = p
		}
	}

	nw := &models.YearInReviewNetWorth{
		Start:  start,
		End:    end,
		Peak:   peak,
		Abs:    end.Value.Sub(start.Value),
		Points: points,
	}
	if !start.Value.IsZero() {
		pct := nw.Abs.Div(start.Value.Abs()).InexactFloat64() * 100.0
		nw.Pct = &pct
	}
	return nw
}

func TopExpenseCategories(rows []models.YearlyCategoryRow, totalOut decimal.Decimal, limit int) []models.CategoryFlow {
	out := make([]models.CategoryFlow, 0, len(rows))
	for _, r := range rows {
		amount, _ := decimal.NewFromString(r.OutflowText)
		amount = amount.Abs()
		if amount.IsZero() {
			continue
		}
		name := "Uncategorized"
		if r.DisplayName != nil {
			name = *r.DisplayName
		}
		cat := models.CategoryFlow{CategoryID: r.CategoryID, CategoryName: name, Amount: amount}
		if totalOut.IsPositive() {
			cat.Percentage = amount.Div(totalOut).Mul(decimal.NewFromInt(100))
		}
		out = append(out, cat)
	}

	sort.Slice(out, func(i, j int) bool {
		if !out[i].Amount.Equal(out[j].Amount) {
			return out[i].Amount.GreaterThan(out[j].Amount)
		}
		return out[i].CategoryID < out[j].CategoryID
	})

	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// YearInReviewFlow keeps the sign conventions of the yearly sankey endpoint, so the client can reuse its chart.
func YearInReviewFlow(p *models.YearInReviewPeriod, moneyIn decimal.Decimal) *models.YearlySankeyData {
	if !moneyIn.IsPositive() {
		return nil
	}

	flow := &models.YearlySankeyData{TotalIncome: moneyIn, ExpenseCategories: []models.CategoryFlow{}}

	for _, tr := range p.Transfers {
		isSavings, isInvestment, isDebt := CategorizeTransferDestination(&tr.TransactionInflow.Account.AccountType)
		switch {
		case isSavings:
			flow.Savings = flow.Savings.Add(tr.Amount)
		case isInvestment:
			flow.Investments = flow.Investments.Add(tr.Amount)
		case isDebt:
			flow.DebtRepayments = flow.DebtRepayments.Add(tr.Amount)
		}
	}

	for _, r := range p.Categories {
		outflow, _ := decimal.NewFromString(r.OutflowText)
		if outflow.IsZero() {
			continue
		}
		name := "Uncategorized"
		if r.DisplayName != nil {
			name = *r.DisplayName
		}
		flow.Expenses = flow.Expenses.Add(outflow)
		flow.ExpenseCategories = append(flow.ExpenseCategories, models.CategoryFlow{
			CategoryID:   r.CategoryID,
			CategoryName: name,
			Amount:       outflow,
		})
	}

	_, excludedOut := SplitExcludedFlows(p.Excluded, p.AccountIDs)
	if !excludedOut.IsZero() {
		flow.Expenses = flow.Expenses.Add(excludedOut)
		flow.ExpenseCategories = append(flow.ExpenseCategories, models.CategoryFlow{
			CategoryName: "Not included in net worth",
			Amount:       excludedOut,
		})
	}

	if !flow.Expenses.IsZero() {
		for i := range flow.ExpenseCategories {
			flow.ExpenseCategories[i].Percentage = flow.ExpenseCategories[i].Amount.Div(flow.Expenses).Mul(decimal.NewFromInt(100))
		}
	}
	return flow
}

func savingsRate(moneyIn, moneyOut decimal.Decimal) float64 {
	if !moneyIn.IsPositive() {
		return 0
	}
	return moneyIn.Sub(moneyOut).Div(moneyIn).InexactFloat64() * 100.0
}

// Comparisons stay empty when the previous period has no ledger activity, so a first year shows none.
func FillYearInReview(r *models.YearInReview, cur, prev *models.YearInReviewPeriod) {
	r.Intro = models.YearInReviewIntro{
		TransactionCount: cur.Activity.TxnCount,
		AccountsUsed:     cur.Activity.AccountCount,
		ActiveMonths:     cur.Activity.ActiveMonths,
	}

	months := YearInReviewMonths(cur)
	r.Months = months
	moneyIn, moneyOut := YearInReviewTotals(months)

	var prevIn, prevOut decimal.Decimal
	hasPrev := prev != nil && prev.Activity.TxnCount > 0
	if hasPrev {
		prevIn, prevOut = YearInReviewTotals(YearInReviewMonths(prev))
		r.ComparisonStart = &prev.Start
		r.ComparisonEnd = &prev.End
	}

	if moneyIn.IsPositive() {
		r.MoneyIn = &models.YearInReviewMoneyIn{
			Total:     moneyIn,
			BestMonth: BestMonth(months, func(m models.YearInReviewMonth) decimal.Decimal { return m.MoneyIn }),
		}
		if hasPrev {
			r.MoneyIn.Comparison = YearInReviewCompare(moneyIn, prevIn)
		}

		r.SavingsRate = &models.YearInReviewSavingsRate{
			Kept:       moneyIn.Sub(moneyOut),
			Rate:       savingsRate(moneyIn, moneyOut),
			BestMonth:  BestMonth(months, func(m models.YearInReviewMonth) decimal.Decimal { return m.Kept }),
			LongestRun: LongestKeptRun(months),
		}
		if hasPrev && prevIn.IsPositive() {
			rate := savingsRate(prevIn, prevOut)
			r.SavingsRate.PreviousRate = &rate
		}
	}

	if moneyOut.IsPositive() {
		r.MoneyOut = &models.YearInReviewMoneyOut{Total: moneyOut}
		from := cur.Start
		if cur.Activity.FirstTxnDate != nil && cur.Activity.FirstTxnDate.After(from) {
			from = *cur.Activity.FirstTxnDate
		}
		days := int64(cur.End.Sub(from).Hours()/24) + 1
		if days > 0 {
			r.MoneyOut.AvgPerDay = moneyOut.Div(decimal.NewFromInt(days))
			// Counted in days, so a part month (the review opens on Dec 1) does not count as a full one.
			daysInYear := int64(time.Date(cur.Start.Year(), time.December, 31, 0, 0, 0, 0, time.UTC).YearDay())
			r.MoneyOut.AvgPerMonth = moneyOut.Mul(decimal.NewFromInt(daysInYear)).Div(decimal.NewFromInt(12 * days))
		}
		if hasPrev {
			r.MoneyOut.Comparison = YearInReviewCompare(moneyOut, prevOut)
		}
	}

	r.TopCategories = TopExpenseCategories(cur.Categories, moneyOut, models.YearInReviewTopCategoryLimit)

	if hasPrev {
		r.Movers = TopCategoryChanges(cur.Categories, prev.Categories, false, models.CategoryChangesLimit)
	}

	split := SplitByNecessity(cur.Categories)
	if !split.Needs.Add(split.Wants).Add(split.Other).IsZero() {
		r.Necessity = &models.YearInReviewNecessity{Current: split}
		if hasPrev {
			prevSplit := SplitByNecessity(prev.Categories)
			if !prevSplit.Needs.Add(prevSplit.Wants).Add(prevSplit.Other).IsZero() {
				r.Necessity.Previous = &prevSplit
			}
		}
	}

	if flow := YearInReviewFlow(cur, moneyIn); flow != nil {
		flow.Year = r.Year
		flow.Currency = r.Currency
		r.Flow = flow
	}
}
