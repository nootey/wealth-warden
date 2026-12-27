package utils

import (
	"math"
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

func RowsByNecessity(rows []models.YearlyCategoryRow) (needs, wants []models.YearlyCategoryRow) {
	for _, r := range rows {
		switch {
		case r.Necessity == nil:
			continue
		case *r.Necessity == models.CategoryNecessityNeed:
			needs = append(needs, r)
		default:
			wants = append(wants, r)
		}
	}
	return needs, wants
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
		needs, wants := RowsByNecessity(cur.Categories)
		r.Necessity = &models.YearInReviewNecessity{
			Current:  split,
			TopNeeds: TopExpenseCategories(needs, split.Needs, models.YearInReviewTopCategoryLimit),
			TopWants: TopExpenseCategories(wants, split.Wants, models.YearInReviewTopCategoryLimit),
		}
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

	r.Calendar = YearInReviewCalendar(cur, months)
}

const avgDaysPerMonth = 365.25 / 12

func monthsBetween(from, to time.Time) float64 {
	return to.Sub(from).Hours() / 24 / avgDaysPerMonth
}

func monthsFrom(today time.Time, months int64) time.Time {
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, int(months), 0)
}

func toFloat(d decimal.Decimal) float64 {
	return d.InexactFloat64()
}

// The quietest month only counts months after the first logged transaction, so a user who
// started mid-year does not get an empty January as their quietest month.
func YearInReviewCalendar(p *models.YearInReviewPeriod, months []models.YearInReviewMonth) *models.YearInReviewCalendar {
	if len(p.Weekdays) == 0 && p.Purchase == nil {
		return nil
	}

	cal := &models.YearInReviewCalendar{
		PriciestMonth: BestMonth(months, func(m models.YearInReviewMonth) decimal.Decimal { return m.MoneyOut }),
	}

	from := p.Start
	if p.Activity.FirstTxnDate != nil && p.Activity.FirstTxnDate.After(from) {
		from = *p.Activity.FirstTxnDate
	}

	firstMonth := int(from.Month())
	var counted []models.YearInReviewMonth
	for _, m := range months {
		if m.Month >= firstMonth {
			counted = append(counted, m)
		}
	}
	if len(counted) >= 2 {
		quiet := counted[0]
		for _, m := range counted[1:] {
			if m.MoneyOut.LessThan(quiet.MoneyOut) {
				quiet = m
			}
		}
		if cal.PriciestMonth == nil || quiet.Month != cal.PriciestMonth.Month {
			cal.QuietestMonth = &models.YearInReviewMonthAmount{Month: quiet.Month, Amount: quiet.MoneyOut}
		}
	}

	spendDays := 0
	for _, w := range p.Weekdays {
		spendDays += w.SpendDays
		amount, _ := decimal.NewFromString(w.OutflowText)
		b := cal.BusiestWeekday
		if b == nil || w.TxnCount > b.Count || (w.TxnCount == b.Count && amount.GreaterThan(b.Amount)) {
			cal.BusiestWeekday = &models.YearInReviewWeekday{Weekday: w.Weekday, Count: w.TxnCount, Amount: amount}
		}
	}

	cal.DaysCounted = int(p.End.Sub(from).Hours()/24) + 1
	cal.NoSpendDays = max(cal.DaysCounted-spendDays, 0)

	if p.Purchase != nil {
		amount, _ := decimal.NewFromString(p.Purchase.AmountText)
		name := "Uncategorized"
		if p.Purchase.CategoryName != nil {
			name = *p.Purchase.CategoryName
		}
		cal.BiggestPurchase = &models.YearInReviewPurchase{
			Amount:       amount,
			Date:         p.Purchase.TxnDate,
			Description:  p.Purchase.Description,
			CategoryName: name,
		}
	}
	return cal
}

// BalanceGroups returns debt as the positive amount owed.
func BalanceGroups(rows []models.AccountBalanceAtRow) (investments, debt, cash decimal.Decimal) {
	for _, row := range rows {
		balance, _ := decimal.NewFromString(row.BalanceText)
		accType := models.AccountType{Type: row.Type, Subtype: row.Subtype, Classification: row.Classification}
		_, isInvestment, isDebt := CategorizeTransferDestination(&accType)
		switch {
		case isInvestment:
			investments = investments.Add(balance)
		case isDebt:
			debt = debt.Sub(balance)
		}
		if row.Type == "cash" {
			cash = cash.Add(balance)
		}
	}
	return investments, debt, cash
}

func assetMoves(rows []models.AssetPriceMoveRow) []models.YearInReviewAssetMove {
	seen := make(map[string]bool, len(rows))
	moves := make([]models.YearInReviewAssetMove, 0, len(rows))
	for _, row := range rows {
		if seen[row.Ticker] || row.StartPriceText == nil || row.EndPriceText == nil {
			continue
		}
		start, _ := decimal.NewFromString(*row.StartPriceText)
		end, _ := decimal.NewFromString(*row.EndPriceText)
		if !start.IsPositive() || !end.IsPositive() {
			continue
		}
		seen[row.Ticker] = true
		moves = append(moves, models.YearInReviewAssetMove{
			Ticker:    row.Ticker,
			Name:      row.Name,
			ChangePct: toFloat(end.Sub(start).Div(start)) * 100.0,
		})
	}
	return moves
}

// The return is a simple Dietz estimate: money moved in counts for half the period.
func YearInReviewInvestments(b *models.YearInReviewBalances, putIn decimal.Decimal) *models.YearInReviewInvestments {
	startValue, _, _ := BalanceGroups(b.Start)
	endValue, _, _ := BalanceGroups(b.End)
	moves := assetMoves(b.AssetPrices)

	if startValue.IsZero() && endValue.IsZero() && putIn.IsZero() && b.InvestmentNetAdded.IsZero() &&
		b.Dividends.IsZero() && b.Fees.IsZero() && len(moves) == 0 {
		return nil
	}

	inv := &models.YearInReviewInvestments{
		PutIn:      putIn,
		StartValue: startValue,
		EndValue:   endValue,
		NetAdded:   b.InvestmentNetAdded,
		Growth:     endValue.Sub(startValue).Sub(b.InvestmentNetAdded),
		Dividends:  b.Dividends,
		Fees:       b.Fees,
	}

	base := startValue.Add(b.InvestmentNetAdded.Div(decimal.NewFromInt(2)))
	if base.IsPositive() {
		pct := toFloat(inv.Growth.Div(base)) * 100.0
		inv.ReturnPct = &pct
	}

	if len(moves) > 0 {
		best, worst := moves[0], moves[0]
		for _, m := range moves[1:] {
			if m.ChangePct > best.ChangePct {
				best = m
			}
			if m.ChangePct < worst.ChangePct {
				worst = m
			}
		}
		inv.Best = &best
		if len(moves) > 1 {
			inv.Worst = &worst
		}
	}
	return inv
}

func YearInReviewDebt(b *models.YearInReviewBalances, repaid decimal.Decimal) *models.YearInReviewDebt {
	_, start, _ := BalanceGroups(b.Start)
	_, end, _ := BalanceGroups(b.End)
	if repaid.IsZero() && start.IsZero() && end.IsZero() {
		return nil
	}
	return &models.YearInReviewDebt{Repaid: repaid, StartBalance: start, EndBalance: end}
}

func isOpenGoal(g models.SavingGoal) bool {
	return g.Status == models.SavingGoalStatusActive && g.TargetAmount.IsPositive() && g.CurrentAmount.LessThan(g.TargetAmount)
}

// The closest goal reads today's amounts, so it only shows for the recent years.
func YearInReviewGoals(b *models.YearInReviewBalances, recent bool) *models.YearInReviewGoals {
	goals := &models.YearInReviewGoals{Completed: []models.YearInReviewGoalDone{}}

	for _, row := range b.GoalsCompleted {
		target, _ := decimal.NewFromString(row.TargetText)
		goals.Completed = append(goals.Completed, models.YearInReviewGoalDone{
			Name:        row.Name,
			Target:      target,
			CompletedOn: row.CompletedOn,
		})
	}

	for _, total := range b.GoalContributions {
		goals.Contributed = goals.Contributed.Add(total)
	}

	if recent {
		for _, g := range b.Goals {
			if !isOpenGoal(g) {
				continue
			}
			pct := toFloat(g.CurrentAmount.Div(g.TargetAmount)) * 100.0
			if goals.Closest == nil || pct > goals.Closest.ProgressPct {
				goals.Closest = &models.YearInReviewGoalProgress{
					Name:        g.Name,
					Current:     g.CurrentAmount,
					Target:      g.TargetAmount,
					ProgressPct: pct,
				}
			}
		}
	}

	if len(goals.Completed) == 0 && goals.Contributed.IsZero() && goals.Closest == nil {
		return nil
	}
	return goals
}

// Each rule only runs when its numbers are in the current view. The first match wins.
func PickMoneyType(r *models.YearInReview) models.YearInReviewMoneyType {
	if r.Intro.TransactionCount == 0 {
		return ""
	}

	if !r.CheckingOnly && r.NetWorth != nil && r.NetWorth.Pct != nil && *r.NetWorth.Pct >= models.MoneyTypeBigClimberPct {
		return models.MoneyTypeBigClimber
	}

	if r.MoneyIn != nil && r.Flow != nil {
		share := func(v decimal.Decimal) float64 { return toFloat(v.Abs().Div(r.MoneyIn.Total)) * 100.0 }
		if share(r.Flow.DebtRepayments) >= models.MoneyTypeDebtCrusherPct {
			return models.MoneyTypeDebtCrusher
		}
		if share(r.Flow.Investments) >= models.MoneyTypeInvestorPct {
			return models.MoneyTypeInvestor
		}
	}

	if r.SavingsRate != nil && r.SavingsRate.Rate >= models.MoneyTypeSteadySaverRate {
		positive := 0
		for _, m := range r.Months {
			if m.Kept.IsPositive() {
				positive++
			}
		}
		daysInYear := float64(time.Date(r.Year, time.December, 31, 0, 0, 0, 0, time.UTC).YearDay())
		elapsed := r.PeriodEnd.Sub(r.PeriodStart).Hours()/24 + 1
		needed := int(math.Ceil(float64(models.MoneyTypeSteadySaverMonths) * elapsed / daysInYear))
		if positive >= needed {
			return models.MoneyTypeSteadySaver
		}
	}

	if n := r.Necessity; n != nil && n.Current.NeedsPct+n.Current.WantsPct > 0 &&
		n.Current.NeedsPct <= models.MoneyTypeBalancedMaxNeeds &&
		n.Current.WantsPct <= models.MoneyTypeBalancedMaxWants &&
		n.Current.OtherPct < models.MoneyTypeBalancedMaxOther {
		return models.MoneyTypeBalanced
	}

	return models.MoneyTypeTracker
}

// The current and last year look ahead from today. Older years can be checked against
// what really happened a year later.
func YearInReviewOutlookModeFor(year int, now time.Time) models.YearInReviewOutlookMode {
	if year >= now.Year()-1 {
		return models.OutlookModeAhead
	}
	return models.OutlookModeHindsight
}

var milestoneSteps = []int64{1_000, 5_000, 10_000, 25_000, 50_000, 100_000, 250_000, 500_000, 1_000_000, 2_500_000, 5_000_000, 10_000_000}

func NextMilestone(value decimal.Decimal) decimal.Decimal {
	if value.IsNegative() {
		return decimal.Zero
	}
	step := decimal.NewFromInt(milestoneSteps[0])
	quarter := value.Div(decimal.NewFromInt(4))
	for _, s := range milestoneSteps {
		d := decimal.NewFromInt(s)
		if d.GreaterThan(quarter) {
			break
		}
		step = d
	}
	return value.Div(step).Floor().Add(decimal.NewFromInt(1)).Mul(step)
}

func monthsToReach(remaining, pace decimal.Decimal) (int64, bool) {
	if !pace.IsPositive() || !remaining.IsPositive() {
		return 0, false
	}
	months := remaining.Div(pace).Ceil().IntPart()
	return months, months <= models.YearInReviewMilestoneMaxMonths
}

// TypicalMonthKept is the median of what was left over in each full month. The median keeps
// one-off months, like a bonus, from pulling the line, and market gains stay out on purpose.
// Months before the first activity and the current part month do not count.
func TypicalMonthKept(r *models.YearInReview) *decimal.Decimal {
	months := r.Months
	if r.IsPartial && len(months) > 0 {
		months = months[:len(months)-1]
	}
	for len(months) > 0 && months[0].MoneyIn.IsZero() && months[0].MoneyOut.IsZero() {
		months = months[1:]
	}
	if len(months) < models.YearInReviewPaceMinMonths {
		return nil
	}

	kept := make([]decimal.Decimal, len(months))
	for i, m := range months {
		kept[i] = m.Kept
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].LessThan(kept[j]) })

	mid := len(kept) / 2
	median := kept[mid]
	if len(kept)%2 == 0 {
		median = kept[mid-1].Add(kept[mid]).Div(decimal.NewFromInt(2))
	}
	return &median
}

func YearInReviewOutlook(r *models.YearInReview, b *models.YearInReviewBalances, mode models.YearInReviewOutlookMode, today time.Time) *models.YearInReviewOutlook {
	o := &models.YearInReviewOutlook{Mode: mode, AsOf: today}
	found := false

	pace := TypicalMonthKept(r)

	var now *decimal.Decimal
	if b.NetWorthNow != nil {
		now = &b.NetWorthNow.Value
	} else if r.NetWorth != nil {
		now = &r.NetWorth.End.Value
	}

	switch mode {
	case models.OutlookModeAhead:
		if pace != nil && pace.IsPositive() && now != nil {
			now := *now
			in12 := now.Add(pace.Mul(decimal.NewFromInt(12)))
			o.NetWorthNow, o.MonthlyPace, o.In12Months = &now, pace, &in12
			// A milestone next month says little, so skip ahead to one a few months out.
			milestone := NextMilestone(now)
			months, ok := monthsToReach(milestone.Sub(now), *pace)
			for ok && months < models.YearInReviewMilestoneMinMonths {
				milestone = NextMilestone(milestone)
				months, ok = monthsToReach(milestone.Sub(now), *pace)
			}
			if ok {
				o.Milestone = &models.YearInReviewMilestone{Amount: milestone, Month: monthsFrom(today, months)}
			}
			found = true
		}

		if goals := goalETAs(r, b, today); len(goals) > 0 {
			o.Goals = goals
			found = true
		}

		if debt := debtETA(r, b, today); debt != nil {
			o.Debt = debt
			found = true
		}

	case models.OutlookModeHindsight:
		if pace != nil && r.NetWorth != nil && b.NetWorthNextYear != nil {
			o.Hindsight = &models.YearInReviewHindsight{
				Projected: r.NetWorth.End.Value.Add(pace.Mul(decimal.NewFromInt(12))),
				Actual:    b.NetWorthNextYear.Value,
				AsOf:      b.NetWorthNextYear.Date,
			}
			found = true
		}
	}

	_, _, cash := BalanceGroups(b.End)
	if r.MoneyOut != nil && cash.IsPositive() && r.MoneyOut.AvgPerMonth.IsPositive() {
		if months := toFloat(cash.Div(r.MoneyOut.AvgPerMonth)); months >= 1 {
			o.Cushion = &models.YearInReviewCushion{Cash: cash, Months: months}
			found = true
		}
	}

	if !found {
		return nil
	}
	return o
}

func goalETAs(r *models.YearInReview, b *models.YearInReviewBalances, today time.Time) []models.YearInReviewGoalETA {
	var etas []models.YearInReviewGoalETA
	for _, g := range b.Goals {
		if !isOpenGoal(g) {
			continue
		}
		from := r.PeriodStart
		if g.CreatedAt.After(from) {
			from = g.CreatedAt
		}
		months := math.Max(monthsBetween(from, r.PeriodEnd.AddDate(0, 0, 1)), 1)
		pace := b.GoalContributions[g.ID].Div(decimal.NewFromFloat(months))
		remaining := g.TargetAmount.Sub(g.CurrentAmount)
		eta, ok := monthsToReach(remaining, pace)
		if !ok {
			continue
		}
		etas = append(etas, models.YearInReviewGoalETA{
			Name:        g.Name,
			Remaining:   remaining,
			MonthlyPace: pace,
			Month:       monthsFrom(today, eta),
			TargetDate:  g.TargetDate,
		})
	}

	sort.SliceStable(etas, func(i, j int) bool { return etas[i].Month.Before(etas[j].Month) })
	if len(etas) > models.YearInReviewOutlookGoalLimit {
		etas = etas[:models.YearInReviewOutlookGoalLimit]
	}
	return etas
}

// The paydown is the change in the debt balance, so interest is already in it.
func debtETA(r *models.YearInReview, b *models.YearInReviewBalances, today time.Time) *models.YearInReviewDebtETA {
	_, start, _ := BalanceGroups(b.Start)
	_, end, _ := BalanceGroups(b.End)
	_, now, _ := BalanceGroups(b.Now)

	months := monthsBetween(r.PeriodStart.AddDate(0, 0, -1), r.PeriodEnd)
	if months < 1 {
		return nil
	}
	paydown := start.Sub(end).Div(decimal.NewFromFloat(months))
	eta, ok := monthsToReach(now, paydown)
	if !ok {
		return nil
	}
	return &models.YearInReviewDebtETA{Balance: now, MonthlyPaydown: paydown, Month: monthsFrom(today, eta)}
}

func FillYearInReviewBalances(r *models.YearInReview, b *models.YearInReviewBalances, mode models.YearInReviewOutlookMode, today time.Time) {
	var putIn, repaid decimal.Decimal
	if r.Flow != nil {
		putIn, repaid = r.Flow.Investments, r.Flow.DebtRepayments
	}

	r.Investments = YearInReviewInvestments(b, putIn)
	r.Debt = YearInReviewDebt(b, repaid)
	r.Goals = YearInReviewGoals(b, mode == models.OutlookModeAhead)
	r.Outlook = YearInReviewOutlook(r, b, mode, today)
	r.MoneyType = PickMoneyType(r)
}
