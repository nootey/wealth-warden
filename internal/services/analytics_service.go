package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/reports"
	"wealth-warden/internal/repositories"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type AnalyticsServiceInterface interface {
	GetNetWorthSeries(ctx context.Context, userID int64, currency, rangeKey, from, to string, accountID *int64) (*models.NetWorthResponse, error)
	FetchAssetChart(ctx context.Context, userID, assetID int64, rangeKey string) (*models.AssetChartResponse, error)
	GetCategoryUsageForYear(ctx context.Context, userID int64, year int, class string, accID, catID *int64, asPercent bool) (*models.CategoryUsageResponse, error)
	GetCategoryUsageForYears(ctx context.Context, userID int64, years []int, class string, accID, catID *int64, asPercent bool) (*models.MultiYearCategoryUsageResponse, error)
	GetYearlyCashFlowBreakdown(ctx context.Context, userID int64, year int, accountID *int64, checkingOnly bool) (*models.YearlyCashflowBreakdown, error)
	GetYearlySankeyData(ctx context.Context, userID int64, accountID *int64, year int, checkingOnly bool) (*models.YearlySankeyData, error)
	GetAccountBasicStatistics(ctx context.Context, accID *int64, userID int64, year int, checkingOnly bool) (*models.BasicAccountStats, error)
	GetAvailableStatsYears(ctx context.Context, accID *int64, userID int64, includeMonths bool) ([]models.AvailableStatsYear, error)
	GetMonthlyStats(ctx context.Context, userID int64, accountID *int64, year, month int) (*models.MonthlyStats, error)
	GetTodayStats(ctx context.Context, userID int64, accountID *int64) (*models.TodayStats, error)
	GetYearlyBreakdownStats(ctx context.Context, accID *int64, userID int64, year int, comparisonYear *int, checkingOnly bool) (*models.YearlyBreakdownStats, error)
	GetYearInReview(ctx context.Context, userID int64, year int, checkingOnly bool) (*models.YearInReview, error)
	GetYearlyAverageForCategory(ctx context.Context, userID int64, accountID int64, categoryID int64, isGroup bool) (float64, error)
	GenerateCategoryReport(ctx context.Context, userID int64, params models.CategoryReportParams) (*models.Report, error)
	RerunReport(ctx context.Context, userID, id int64) (*models.Report, error)
	UpdateReport(ctx context.Context, userID, id int64, req models.ReportReq) error
	FindReportByID(ctx context.Context, id, userID int64) (*models.Report, error)
	DownloadReport(ctx context.Context, id, userID int64) ([]byte, string, error)
	ListReportsPaginated(ctx context.Context, userID int64, p utils.PaginationParams) ([]models.Report, *utils.Paginator, error)
	DeleteReport(ctx context.Context, userID, id int64) error
	MarkReportProcessing(ctx context.Context, reportID int64) error
	MarkReportCompleted(ctx context.Context, reportID int64, name, filePath string, fileSize int64, completedAt time.Time) error
	MarkReportFailed(ctx context.Context, reportID int64, reason string) error
	FetchCategoryReportData(ctx context.Context, userID int64, params models.CategoryReportParams) ([]models.CategoryReportDataRow, error)
	FetchCategoryReportTransactions(ctx context.Context, userID int64, params models.CategoryReportParams) ([]models.CategoryReportTxn, error)
	FindReportCategoryNames(ctx context.Context, userID int64, ids []int64) (map[int64]string, error)
	FindReportAccountScope(ctx context.Context, userID, accountID int64) (*models.ReportAccountScope, error)
}
type AnalyticsService struct {
	repo           repositories.AnalyticsRepositoryInterface
	accRepo        repositories.AccountRepositoryInterface
	txnRepo        repositories.TransactionRepositoryInterface
	settingsRepo   repositories.SettingsRepositoryInterface
	savingsRepo    repositories.SavingsRepositoryInterface
	investmentRepo repositories.InvestmentRepositoryInterface
	jobDispatcher  jobqueue.Dispatcher
}

func NewAnalyticsService(
	repo *repositories.AnalyticsRepository,
	accRepo *repositories.AccountRepository,
	txRepo *repositories.TransactionRepository,
	settingsRepo *repositories.SettingsRepository,
	savingsRepo *repositories.SavingsRepository,
	investmentRepo *repositories.InvestmentRepository,
	jobDispatcher jobqueue.Dispatcher,
) *AnalyticsService {
	return &AnalyticsService{
		repo:           repo,
		accRepo:        accRepo,
		txnRepo:        txRepo,
		settingsRepo:   settingsRepo,
		savingsRepo:    savingsRepo,
		investmentRepo: investmentRepo,
		jobDispatcher:  jobDispatcher,
	}
}

var _ AnalyticsServiceInterface = (*AnalyticsService)(nil)

func (s *AnalyticsService) GetNetWorthSeries(ctx context.Context, userID int64, currency, rangeKey, from, to string, accountID *int64) (*models.NetWorthResponse, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if currency == "" {
		settings, sErr := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
		if sErr != nil {
			tx.Rollback()
			return nil, sErr
		}
		currency = settings.DefaultCurrency
	}

	var dfrom, dto time.Time

	if from != "" || to != "" {
		if to == "" {
			dto = time.Now().UTC().Truncate(24 * time.Hour)
		} else {
			dto, err = time.Parse("2006-01-02", to)
			if err != nil {
				tx.Rollback()
				return nil, apperr.Wrap(apperr.Invalid, "'to' must be a date in YYYY-MM-DD format", err)
			}
		}
		if from == "" {
			dfrom = dto.AddDate(0, 0, -30)
		} else {
			dfrom, err = time.Parse("2006-01-02", from)
			if err != nil {
				tx.Rollback()
				return nil, apperr.Wrap(apperr.Invalid, "'from' must be a date in YYYY-MM-DD format", err)
			}
		}
	} else {
		dto = time.Now().UTC().Truncate(24 * time.Hour)
		switch rangeKey {
		case "1w":
			dfrom = dto.AddDate(0, 0, -7)
		case "1m":
			dfrom = dto.AddDate(0, -1, 0)
		case "3m":
			dfrom = dto.AddDate(0, -3, 0)
		case "6m":
			dfrom = dto.AddDate(0, -6, 0)
		case "ytd":
			dfrom = time.Date(dto.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		case "1y":
			dfrom = dto.AddDate(-1, 0, 0)
		case "5y":
			dfrom = dto.AddDate(-5, 0, 0)
		default:
			dfrom = dto.AddDate(0, -1, 0)
		}
	}
	if dfrom.After(dto) {
		dfrom = dto
	}

	// Choose granularity
	days := int(dto.Sub(dfrom).Hours()/24) + 1
	gran := "day"
	if days > 90 && days <= 370 {
		gran = "week"
	}
	if days > 370 {
		gran = "month"
	}

	points, err := s.repo.FetchNetWorthSeries(ctx, tx, userID, currency, dfrom, dto, gran, accountID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	// ensure ascending order by date
	sort.Slice(points, func(i, j int) bool { return points[i].Date.Before(points[j].Date) })

	// keep the original number of real points
	origLen := len(points)

	// forward-fill so we end exactly at dto (and optionally start at dfrom)
	if origLen > 0 {
		last := points[origLen-1]
		// If last point isn't exactly dto, append a synthetic point at dto with last known value
		if !last.Date.Equal(dto) {
			points = append(points, models.ChartPoint{
				Date:  dto,
				Value: last.Value,
			})
		}
	}

	// latest snapshot
	curDate, curStr, err := s.repo.FetchLatestNetWorth(ctx, tx, userID, currency, accountID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// brand-new user: pretend current is zero as of dto
			curDate = dto
			curStr = "0"
		} else {
			tx.Rollback()
			return nil, err
		}
	}
	curDec, _ := decimal.NewFromString(curStr)

	// compute change: first vs last point in the chart window
	var prevEndDate, currentEndDate time.Time
	var prevEndVal, currentEndVal decimal.Decimal

	if len(points) > 0 {
		prevEndDate = points[0].Date
		prevEndVal = points[0].Value
		currentEndDate = points[len(points)-1].Date
		currentEndVal = points[len(points)-1].Value
	} else {
		prevEndVal = decimal.Zero
		currentEndVal = decimal.Zero
	}

	abs := currentEndVal.Sub(prevEndVal)
	pct := decimal.Zero
	if !prevEndVal.IsZero() {
		pct = abs.Div(prevEndVal)
	}

	// special case: initial account balance spike (only one real bucket in window)
	if origLen == 1 {
		prevEndDate = points[0].Date
		prevEndVal = decimal.Zero
		currentEndDate = points[len(points)-1].Date
		currentEndVal = points[len(points)-1].Value
		abs = currentEndVal
		pct = decimal.NewFromInt(1) // 100% gain
	}

	var at *models.AccountType
	if accountID != nil {
		at, err = s.accRepo.FindAccountTypeByAccID(ctx, tx, *accountID, userID)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	nwRes := &models.NetWorthResponse{
		Currency: currency,
		Points:   points,
		Current:  models.ChartPoint{Date: curDate, Value: curDec},
		Change: &models.Change{
			PrevPeriodEndDate:  prevEndDate,
			PrevPeriodEndValue: prevEndVal,
			CurrentEndDate:     currentEndDate,
			CurrentEndValue:    currentEndVal,
			Abs:                abs,
			Pct:                pct,
		},
	}

	if at != nil {
		nwRes.AssetType = &at.Classification
	}

	return nwRes, nil
}

func (s *AnalyticsService) GetYearlyCashFlowBreakdown(ctx context.Context, userID int64, year int, accountID *int64, checkingOnly bool) (*models.YearlyCashflowBreakdown, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	// Validate account if provided
	if accountID != nil {
		acc, err := s.accRepo.FindAccountByID(ctx, tx, *accountID, userID, true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	var shouldSubtractTransfers bool
	var transferAccountIDs []int64

	switch {
	case accountID != nil:
		acc, err := s.accRepo.FindAccountByID(ctx, tx, *accountID, userID, false)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
		if acc.AccountType.Subtype == "checking" {
			shouldSubtractTransfers = true
			transferAccountIDs = []int64{*accountID}
		}
	case checkingOnly:
		checkingAccounts, err := s.accRepo.FindAccountsBySubtype(ctx, tx, userID, "checking", true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		for _, a := range checkingAccounts {
			transferAccountIDs = append(transferAccountIDs, a.ID)
		}
		shouldSubtractTransfers = len(transferAccountIDs) > 0
	default:
		accounts, err := s.accRepo.FindAccountsForUser(ctx, tx, userID)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		for _, a := range accounts {
			transferAccountIDs = append(transferAccountIDs, a.ID)
		}
		shouldSubtractTransfers = len(transferAccountIDs) > 0
	}

	var mrows []models.MonthlyTotalsRow
	if accountID == nil && checkingOnly {
		mrows, err = s.repo.FetchMonthlyTotalsCheckingOnly(ctx, tx, userID, transferAccountIDs, year)
	} else {
		mrows, err = s.repo.FetchMonthlyTotals(ctx, tx, userID, accountID, year)
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	// Fetch all transfers for the year at once
	var allTransfers, excludedTransfers []models.Transfer
	if shouldSubtractTransfers {
		allTransfers, err = s.txnRepo.GetYearlyTransfersFromChecking(ctx, tx, userID, transferAccountIDs, year)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		allTransfers = utils.TransfersWithinNetWorth(allTransfers)
		if accountID == nil && !checkingOnly {
			allTransfers = utils.TransfersFromSpendingAccounts(allTransfers)
		}

		yearStart := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		excludedTransfers, err = s.txnRepo.GetTransfersOutsideNetWorth(ctx, tx, userID, transferAccountIDs, yearStart, yearStart.AddDate(1, 0, 0))
		if err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	// Group by month
	transfersByMonth := make(map[int][]models.Transfer)
	for _, tr := range allTransfers {
		month := int(tr.TransactionOutflow.TxnDate.Month())
		transfersByMonth[month] = append(transfersByMonth[month], tr)
	}
	excludedByMonth := make(map[int][]models.Transfer)
	for _, tr := range excludedTransfers {
		month := int(tr.TransactionOutflow.TxnDate.Month())
		excludedByMonth[month] = append(excludedByMonth[month], tr)
	}

	months := make([]models.MonthBreakdown, 0, 12)

	for month := 1; month <= 12; month++ {
		var inflow, outflow, investments, savings, debtRepayments decimal.Decimal

		for _, mr := range mrows {
			if mr.Month == month {
				inflow, _ = decimal.NewFromString(mr.InflowText)
				outflow, _ = decimal.NewFromString(mr.OutflowText)
				break
			}
		}

		excludedIn, excludedOut := utils.SplitExcludedFlows(excludedByMonth[month], transferAccountIDs)
		inflow = inflow.Add(excludedIn)
		outflow = outflow.Add(excludedOut)

		net := inflow.Add(outflow)

		// Get transfers and calculate categories
		if shouldSubtractTransfers {
			for _, tr := range transfersByMonth[month] {

				isSavings, isInvestment, isDebt := utils.CategorizeTransferDestination(&tr.TransactionInflow.Account.AccountType)

				switch {
				case isSavings:
					savings = savings.Add(tr.Amount)
				case isInvestment:
					investments = investments.Add(tr.Amount)
				case isDebt:
					debtRepayments = debtRepayments.Add(tr.Amount)
				}

			}
		}

		categorizedTransfersTotal := savings.Add(investments).Add(debtRepayments)

		months = append(months, models.MonthBreakdown{
			Month: month,
			Categories: models.MonthCategories{
				Inflows:        inflow,
				Outflows:       outflow,
				Investments:    investments,
				Savings:        savings,
				DebtRepayments: debtRepayments,
				Net:            net.Sub(categorizedTransfersTotal),
			},
		})
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return &models.YearlyCashflowBreakdown{
		Year:   year,
		Months: months,
	}, nil
}

func (s *AnalyticsService) GetCategoryUsageForYear(ctx context.Context, userID int64, year int, class string, accID, catID *int64, asPercent bool) (*models.CategoryUsageResponse, error) {
	txs, err := s.txnRepo.GetTransactionsByYearAndClass(ctx, nil, userID, year, class, accID)
	if err != nil {
		return nil, err
	}

	months := make(map[int]map[int64]decimal.Decimal)
	totals := make(map[int]decimal.Decimal)

	for m := 1; m <= 12; m++ {
		months[m] = make(map[int64]decimal.Decimal)
		totals[m] = decimal.NewFromInt(0)
	}

	for _, tx := range txs {

		if catID != nil {
			if tx.CategoryID == nil || *tx.CategoryID != *catID {
				continue
			}
		}

		month := int(tx.TxnDate.Month())
		var categoryID int64 = 0
		if tx.CategoryID != nil {
			categoryID = *tx.CategoryID
		}
		months[month][categoryID] = months[month][categoryID].Add(tx.Amount)
		totals[month] = totals[month].Add(tx.Amount)
	}

	var series []models.MonthlyCategoryUsage
	for m := 1; m <= 12; m++ {
		for catID, amt := range months[m] {
			entry := models.MonthlyCategoryUsage{
				Month:      m,
				CategoryID: catID,
				Category:   "",
				Amount:     amt,
			}
			if asPercent && !totals[m].IsZero() {
				perc := amt.Div(totals[m]).Mul(decimal.NewFromInt(100))
				entry.Percentage = &perc
			}
			series = append(series, entry)
		}
	}

	return &models.CategoryUsageResponse{
		Year:   year,
		Class:  class,
		Series: series,
	}, nil
}

func (s *AnalyticsService) GetCategoryUsageForYears(ctx context.Context, userID int64, years []int, class string, accID, catID *int64, asPercent bool) (*models.MultiYearCategoryUsageResponse, error) {
	type yearResult struct {
		year int
		data *models.CategoryUsageResponse
		err  error
	}

	resultsChan := make(chan yearResult, len(years))

	// Fetch all years concurrently
	for _, y := range years {
		go func(year int) {
			data, err := s.GetCategoryUsageForYear(ctx, userID, year, class, accID, catID, asPercent)
			resultsChan <- yearResult{year: year, data: data, err: err}
		}(y)
	}

	// Collect results
	byYear := make(map[int]models.CategoryUsageResponse, len(years))
	yearStats := make(map[int]models.YearStat, len(years))

	for range years {
		result := <-resultsChan
		if result.err != nil {
			return nil, result.err
		}

		byYear[result.year] = *result.data

		yearTotal := decimal.NewFromInt(0)
		monthsWithData := make(map[int]bool)

		for _, entry := range result.data.Series {
			if entry.Amount.GreaterThan(decimal.NewFromInt(0)) {
				yearTotal = yearTotal.Add(entry.Amount)
				monthsWithData[entry.Month] = true
			}
		}

		monthlyAvg := decimal.NewFromInt(0)
		if yearTotal.GreaterThan(decimal.Zero) {
			divisor := 12
			if result.year == time.Now().Year() {
				divisor = int(time.Now().Month())
			}
			monthlyAvg = yearTotal.Div(decimal.NewFromInt(int64(divisor)))
		}

		yearStats[result.year] = models.YearStat{
			Total:          yearTotal,
			MonthlyAvg:     monthlyAvg,
			MonthsWithData: len(monthsWithData),
		}
	}

	// Get all-time stats from the database
	allTimeTotal, allTimeMonths, err := s.txnRepo.GetAllTimeStatsByClass(ctx, nil, userID, class, accID, catID)
	if err != nil {
		return nil, err
	}

	allTimeAvg := decimal.NewFromInt(0)
	if allTimeMonths > 0 {
		allTimeAvg = allTimeTotal.Div(decimal.NewFromInt(int64(allTimeMonths)))
	}

	return &models.MultiYearCategoryUsageResponse{
		Years:  years,
		Class:  class,
		ByYear: byYear,
		Stats: models.MultiYearYCategoryStats{
			YearStats:     yearStats,
			AllTimeTotal:  allTimeTotal,
			AllTimeAvg:    allTimeAvg,
			AllTimeMonths: allTimeMonths,
		},
	}, nil
}

func (s *AnalyticsService) GetYearlySankeyData(ctx context.Context, userID int64, accountID *int64, year int, checkingOnly bool) (*models.YearlySankeyData, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var accountIDs []int64

	switch {
	case accountID != nil:
		// Validate account belongs to user
		acc, err := s.accRepo.FindAccountByID(ctx, tx, *accountID, userID, false)
		if err != nil {
			return nil, err
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			return nil, err
		}

		accountIDs = []int64{*accountID}
	case checkingOnly:
		checkingAccounts, err := s.accRepo.FindAccountsBySubtype(ctx, tx, userID, "checking", true)
		if err != nil {
			return nil, err
		}
		for _, a := range checkingAccounts {
			accountIDs = append(accountIDs, a.ID)
		}
	default:
		accounts, err := s.accRepo.FindAccountsForUser(ctx, tx, userID)
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			accountIDs = append(accountIDs, a.ID)
		}
	}

	if len(accountIDs) == 0 {
		tx.Commit()
		return nil, nil
	}

	var yearlyTotals models.YearlyTotalsRow
	if accountID == nil && checkingOnly {
		yearlyTotals, err = s.repo.FetchYearlyTotalsCheckingOnly(ctx, tx, userID, accountIDs, year)
	} else {
		yearlyTotals, err = s.repo.FetchYearlyTotals(ctx, tx, userID, accountID, year)
	}
	if err != nil {
		return nil, err
	}
	totalIncome, _ := decimal.NewFromString(yearlyTotals.InflowText)

	// Get all transfers for the year
	savings := decimal.Zero
	investments := decimal.Zero
	debtRepayments := decimal.Zero

	transfers, err := s.txnRepo.GetYearlyTransfersFromChecking(ctx, tx, userID, accountIDs, year)
	if err != nil {
		return nil, err
	}
	transfers = utils.TransfersWithinNetWorth(transfers)
	if accountID == nil && !checkingOnly {
		transfers = utils.TransfersFromSpendingAccounts(transfers)
	}

	yearStart := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	excludedTransfers, err := s.txnRepo.GetTransfersOutsideNetWorth(ctx, tx, userID, accountIDs, yearStart, yearStart.AddDate(1, 0, 0))
	if err != nil {
		return nil, err
	}

	for _, tr := range transfers {
		isSavings, isInvestment, isDebt := utils.CategorizeTransferDestination(&tr.TransactionInflow.Account.AccountType)
		if isSavings {
			savings = savings.Add(tr.Amount)
		}
		if isInvestment {
			investments = investments.Add(tr.Amount)
		}
		if isDebt {
			debtRepayments = debtRepayments.Add(tr.Amount)
		}
	}

	excludedIn, excludedOut := utils.SplitExcludedFlows(excludedTransfers, accountIDs)
	totalIncome = totalIncome.Add(excludedIn)

	// Get expense categories
	var categoryRows []models.YearlyCategoryRow
	if accountID == nil && checkingOnly {
		categoryRows, err = s.repo.FetchYearlyCategoryTotalsCheckingOnly(ctx, tx, userID, accountIDs, year, 12)
	} else {
		categoryRows, err = s.repo.FetchYearlyCategoryTotals(ctx, tx, userID, accountID, year, 12)
	}
	if err != nil {
		return nil, err
	}

	expenseCategories := []models.CategoryFlow{}
	totalExpenses := decimal.Zero

	for _, cat := range categoryRows {
		outflow, _ := decimal.NewFromString(cat.OutflowText)
		totalExpenses = totalExpenses.Add(outflow)

		categoryName := "Uncategorized"
		if cat.DisplayName != nil {
			categoryName = *cat.DisplayName
		}

		expenseCategories = append(expenseCategories, models.CategoryFlow{
			CategoryID:   cat.CategoryID,
			CategoryName: categoryName,
			Amount:       outflow,
			Percentage:   decimal.Zero,
		})
	}

	if !excludedOut.IsZero() {
		totalExpenses = totalExpenses.Add(excludedOut)
		expenseCategories = append(expenseCategories, models.CategoryFlow{
			CategoryName: "Not included in net worth",
			Amount:       excludedOut,
			Percentage:   decimal.Zero,
		})
	}

	// Calculate percentages
	for i := range expenseCategories {
		if !totalExpenses.IsZero() {
			expenseCategories[i].Percentage = expenseCategories[i].Amount.Div(totalExpenses).Mul(decimal.NewFromInt(100))
		}
	}

	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return &models.YearlySankeyData{
		Year:              year,
		Currency:          settings.DefaultCurrency,
		TotalIncome:       totalIncome,
		Savings:           savings,
		Investments:       investments,
		DebtRepayments:    debtRepayments,
		Expenses:          totalExpenses,
		ExpenseCategories: expenseCategories,
	}, nil
}

func (s *AnalyticsService) GetAccountBasicStatistics(ctx context.Context, accID *int64, userID int64, year int, checkingOnly bool) (*models.BasicAccountStats, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if accID != nil {
		acc, err := s.accRepo.FindAccountByID(ctx, tx, *accID, userID, true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	var shouldSubtractTransfers bool
	var transferAccountIDs []int64

	switch {
	case accID != nil:
		acc, errAcc := s.accRepo.FindAccountByID(ctx, tx, *accID, userID, false)
		if errAcc != nil {
			tx.Rollback()
			return nil, errAcc
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
		if acc.AccountType.Subtype == "checking" {
			shouldSubtractTransfers = true
			transferAccountIDs = []int64{*accID}
		}
	case checkingOnly:
		checkingAccounts, err := s.accRepo.FindAccountsBySubtype(ctx, tx, userID, "checking", true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		for _, a := range checkingAccounts {
			transferAccountIDs = append(transferAccountIDs, a.ID)
		}
		shouldSubtractTransfers = len(transferAccountIDs) > 0
	default:
		accounts, err := s.accRepo.FindAccountsForUser(ctx, tx, userID)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		for _, a := range accounts {
			transferAccountIDs = append(transferAccountIDs, a.ID)
		}
		shouldSubtractTransfers = len(transferAccountIDs) > 0
	}

	var tot models.YearlyTotalsRow
	var mrows []models.MonthlyTotalsRow
	if accID == nil && checkingOnly {
		tot, err = s.repo.FetchYearlyTotalsCheckingOnly(ctx, tx, userID, transferAccountIDs, year)
		if err == nil {
			mrows, err = s.repo.FetchMonthlyTotalsCheckingOnly(ctx, tx, userID, transferAccountIDs, year)
		}
	} else {
		tot, err = s.repo.FetchYearlyTotals(ctx, tx, userID, accID, year)
		if err == nil {
			mrows, err = s.repo.FetchMonthlyTotals(ctx, tx, userID, accID, year)
		}
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	inflow, _ := decimal.NewFromString(tot.InflowText)
	outflow, _ := decimal.NewFromString(tot.OutflowText)

	net := decimal.Zero

	// Fetch all transfers for the year at once
	var allTransfers, excludedTransfers []models.Transfer
	if shouldSubtractTransfers {
		allTransfers, err = s.txnRepo.GetYearlyTransfersFromChecking(ctx, tx, userID, transferAccountIDs, year)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		allTransfers = utils.TransfersWithinNetWorth(allTransfers)
		if accID == nil && !checkingOnly {
			allTransfers = utils.TransfersFromSpendingAccounts(allTransfers)
		}

		yearStart := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		excludedTransfers, err = s.txnRepo.GetTransfersOutsideNetWorth(ctx, tx, userID, transferAccountIDs, yearStart, yearStart.AddDate(1, 0, 0))
		if err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	// Group transfers by month
	transfersByMonth := make(map[int][]models.Transfer)
	for _, tr := range allTransfers {
		month := int(tr.TransactionOutflow.TxnDate.Month())
		transfersByMonth[month] = append(transfersByMonth[month], tr)
	}

	// Process each month using pre-grouped transfers
	for _, mr := range mrows {
		inm, _ := decimal.NewFromString(mr.InflowText)
		outm, _ := decimal.NewFromString(mr.OutflowText)
		netm := inm.Add(outm)

		if shouldSubtractTransfers {

			categorizedTransfersTotal := decimal.Zero

			for _, tr := range transfersByMonth[mr.Month] {
				isSavings, isInvestment, isDebt := utils.CategorizeTransferDestination(&tr.TransactionInflow.Account.AccountType)

				if isSavings || isInvestment || isDebt {
					categorizedTransfersTotal = categorizedTransfersTotal.Add(tr.Amount)
				}
			}

			netm = netm.Sub(categorizedTransfersTotal)
		}

		net = net.Add(netm)
	}

	excludedIn, excludedOut := utils.SplitExcludedFlows(excludedTransfers, transferAccountIDs)
	inflow = inflow.Add(excludedIn)
	outflow = outflow.Add(excludedOut)
	net = net.Add(excludedIn).Add(excludedOut)

	activeMonths := tot.ActiveMonths
	if activeMonths < 1 {
		activeMonths = 0
	}

	avgIn := decimal.Zero
	avgOut := decimal.Zero
	avgNet := decimal.Zero
	if activeMonths > 0 {
		avgIn = inflow.Div(decimal.NewFromInt(int64(activeMonths)))
		avgOut = outflow.Div(decimal.NewFromInt(int64(activeMonths)))
		avgNet = net.Div(decimal.NewFromInt(int64(activeMonths)))
	}

	var rows []models.YearlyCategoryRow
	if accID == nil && checkingOnly {
		rows, err = s.repo.FetchYearlyCategoryTotalsCheckingOnly(ctx, tx, userID, transferAccountIDs, year, 12)
	} else {
		rows, err = s.repo.FetchYearlyCategoryTotals(ctx, tx, userID, accID, year, 12)
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	var cats []models.CategoryStat
	for _, r := range rows {
		ci, _ := decimal.NewFromString(r.InflowText)
		co, _ := decimal.NewFromString(r.OutflowText)
		cn, _ := decimal.NewFromString(r.NetText)

		var pctIn, pctOut float64
		if !inflow.IsZero() {
			pctIn = ci.Div(inflow).InexactFloat64() * 100.0
		}
		if !outflow.IsZero() {
			pctOut = co.Div(outflow).InexactFloat64() * 100.0
		}

		cats = append(cats, models.CategoryStat{
			CategoryID:   r.CategoryID,
			CategoryName: r.DisplayName,
			Inflow:       ci,
			Outflow:      co,
			Net:          cn,
			PctOfInflow:  pctIn,
			PctOfOutflow: pctOut,
		})
	}

	sort.Slice(cats, func(i, j int) bool {
		return cats[i].Outflow.GreaterThan(cats[j].Outflow)
	})

	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return &models.BasicAccountStats{
		UserID:            userID,
		AccountID:         accID,
		Currency:          settings.DefaultCurrency,
		Year:              year,
		Inflow:            inflow,
		Outflow:           outflow,
		Net:               net,
		AvgMonthlyInflow:  avgIn,
		AvgMonthlyOutflow: avgOut,
		AvgMonthlyNet:     avgNet,
		ActiveMonths:      activeMonths,
		Necessity:         utils.SplitByNecessity(rows),
		Categories:        cats,
		GeneratedAt:       time.Now().UTC(),
	}, nil
}

func (s *AnalyticsService) GetAvailableStatsYears(ctx context.Context, accID *int64, userID int64, includeMonths bool) ([]models.AvailableStatsYear, error) {
	return s.repo.GetAvailableStatsYears(ctx, nil, accID, userID, includeMonths)
}

func (s *AnalyticsService) GetMonthlyStats(ctx context.Context, userID int64, accountID *int64, year, month int) (*models.MonthlyStats, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	var mrows []models.MonthlyTotalsRow
	var checkingAccounts []models.Account

	if accountID != nil {
		acc, errAcc := s.accRepo.FindAccountByID(ctx, tx, *accountID, userID, false)
		if errAcc != nil {
			tx.Rollback()
			return nil, errAcc
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
		checkingAccounts = []models.Account{*acc}
		mrows, err = s.repo.FetchMonthlyTotals(ctx, tx, userID, accountID, year)
	} else {
		checkingAccounts, err = s.accRepo.FindAccountsBySubtype(ctx, tx, userID, "checking", true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if len(checkingAccounts) == 0 {
			tx.Commit()
			return nil, nil
		}

		accountIDs := make([]int64, len(checkingAccounts))
		for i, a := range checkingAccounts {
			accountIDs[i] = a.ID
		}
		mrows, err = s.repo.FetchMonthlyTotalsCheckingOnly(ctx, tx, userID, accountIDs, year)
	}

	if err != nil {
		tx.Rollback()
		return nil, err
	}

	inflow := decimal.Zero
	outflow := decimal.Zero
	net := decimal.Zero
	for _, mr := range mrows {
		if mr.Month == month {
			inflow, _ = decimal.NewFromString(mr.InflowText)
			outflow, _ = decimal.NewFromString(mr.OutflowText)
			net, _ = decimal.NewFromString(mr.NetText)
			break
		}
	}

	accountIDs := make([]int64, len(checkingAccounts))
	for i, a := range checkingAccounts {
		accountIDs[i] = a.ID
	}

	transfers, err := s.txnRepo.GetMonthlyTransfersFromChecking(ctx, tx, userID, accountIDs, year, month)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	transfers = utils.TransfersWithinNetWorth(transfers)

	monthStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	excludedTransfers, err := s.txnRepo.GetTransfersOutsideNetWorth(ctx, tx, userID, accountIDs, monthStart, monthStart.AddDate(0, 1, 0))
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	savingsTotal := decimal.Zero
	investmentsTotal := decimal.Zero
	debtRepaymentTotal := decimal.Zero

	for _, tr := range transfers {

		isSavings, isInvestment, isDebt := utils.CategorizeTransferDestination(&tr.TransactionInflow.Account.AccountType)

		if isSavings {
			savingsTotal = savingsTotal.Add(tr.Amount)
		}
		if isInvestment {
			investmentsTotal = investmentsTotal.Add(tr.Amount)
		}
		if isDebt {
			debtRepaymentTotal = debtRepaymentTotal.Add(tr.Amount)
		}

	}

	excludedIn, excludedOut := utils.SplitExcludedFlows(excludedTransfers, accountIDs)
	inflow = inflow.Add(excludedIn)
	outflow = outflow.Add(excludedOut)
	net = net.Add(excludedIn).Add(excludedOut)

	savingsRate := decimal.Zero
	investRate := decimal.Zero
	repaymentRate := decimal.Zero
	if !inflow.IsZero() {
		savingsRate = savingsTotal.Div(inflow)
		investRate = investmentsTotal.Div(inflow)
		repaymentRate = debtRepaymentTotal.Div(inflow)
	}

	// Calculate total categorized transfers
	categorizedTransfersTotal := savingsTotal.Add(investmentsTotal).Add(debtRepaymentTotal)

	net = net.Sub(categorizedTransfersTotal)

	// Get expense categories for current month
	var categoryRows []models.YearlyCategoryRow
	if accountID != nil {
		categoryRows, err = s.repo.FetchMonthlyCategoryTotals(ctx, tx, userID, accountID, year, month)
	} else {
		categoryRows, err = s.repo.FetchMonthlyCategoryTotalsCheckingOnly(ctx, tx, userID, accountIDs, year, month)
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	var cats []models.CategoryStat
	for _, cat := range categoryRows {
		outflow, _ := decimal.NewFromString(cat.OutflowText)

		// Only include expenses
		if outflow.LessThan(decimal.Zero) {
			cats = append(cats, models.CategoryStat{
				CategoryID:   cat.CategoryID,
				CategoryName: cat.DisplayName,
				Outflow:      outflow.Abs(),
			})
		}
	}

	monthlySettings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return &models.MonthlyStats{
		UserID:            userID,
		AccountID:         accountID,
		Currency:          monthlySettings.DefaultCurrency,
		Year:              year,
		Month:             month,
		Inflow:            inflow,
		Outflow:           outflow,
		Net:               net,
		Savings:           savingsTotal,
		Investments:       investmentsTotal,
		DebtRepayments:    debtRepaymentTotal,
		SavingsRate:       savingsRate,
		InvestRate:        investRate,
		DebtRepaymentRate: repaymentRate,
		Necessity:         utils.SplitByNecessity(categoryRows),
		GeneratedAt:       time.Now().UTC(),
		Categories:        cats,
	}, nil
}

func (s *AnalyticsService) GetTodayStats(ctx context.Context, userID int64, accountID *int64) (*models.TodayStats, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	today := utils.LocalMidnightUTC(time.Now(), loc)

	var row *models.MonthlyTotalsRow
	var checkingAccounts []models.Account
	var accountIDs []int64

	if accountID != nil {
		// Verify acc is valid
		acc, errAcc := s.accRepo.FindAccountByID(ctx, tx, *accountID, userID, false)
		if errAcc != nil {
			tx.Rollback()
			return nil, errAcc
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
		accountIDs = []int64{acc.ID}
		row, err = s.repo.FetchDailyTotals(ctx, tx, userID, &acc.ID, today)
	} else {
		checkingAccounts, err = s.accRepo.FindAccountsBySubtype(ctx, tx, userID, "checking", true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if len(checkingAccounts) == 0 {
			tx.Commit()
			return nil, nil
		}

		accountIDs = make([]int64, len(checkingAccounts))
		for i, a := range checkingAccounts {
			accountIDs[i] = a.ID
		}
		row, err = s.repo.FetchDailyTotalsCheckingOnly(ctx, tx, userID, accountIDs, today)
	}

	if err != nil {
		tx.Rollback()
		return nil, err
	}

	excludedTransfers, err := s.txnRepo.GetTransfersOutsideNetWorth(ctx, tx, userID, accountIDs, today, today.AddDate(0, 0, 1))
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	excludedIn, excludedOut := utils.SplitExcludedFlows(excludedTransfers, accountIDs)

	inflow, _ := decimal.NewFromString(row.InflowText)
	outflow, _ := decimal.NewFromString(row.OutflowText)
	inflow = inflow.Add(excludedIn)
	outflow = outflow.Add(excludedOut)

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return &models.TodayStats{
		UserID:      userID,
		AccountID:   accountID,
		Currency:    settings.DefaultCurrency,
		Inflow:      inflow,
		Outflow:     outflow,
		GeneratedAt: time.Now().UTC(),
	}, nil
}

func (s *AnalyticsService) GetYearlyAverageForCategory(ctx context.Context, userID int64, accountID int64, categoryID int64, isGroup bool) (float64, error) {
	currentYear := time.Now().UTC().Year()

	if isGroup {
		return s.txnRepo.GetYearlyAverageForCategoryGroup(ctx, nil, userID, accountID, categoryID, currentYear)
	}

	return s.txnRepo.GetYearlyAverageForCategory(ctx, nil, userID, accountID, categoryID, currentYear)
}

func (s *AnalyticsService) GetYearlyBreakdownStats(ctx context.Context, accID *int64, userID int64, year int, comparisonYear *int, checkingOnly bool) (*models.YearlyBreakdownStats, error) {
	currentStats, err := s.getYearStatsWithAllocations(ctx, accID, userID, year, checkingOnly)
	if err != nil {
		return nil, err
	}

	compareYear := year - 1
	if comparisonYear != nil {
		compareYear = *comparisonYear
	}

	var comparisonStats *models.YearStatsWithAllocations
	if compareYear > 0 {
		stats, err := s.getYearStatsWithAllocations(ctx, accID, userID, compareYear, checkingOnly)
		if err == nil {
			comparisonStats = stats
		}
	}

	var categoryChanges *models.CategoryChanges
	if comparisonStats != nil {
		throughMonth := min(utils.CalendarMonths(year), utils.CalendarMonths(compareYear))

		var currentRows, comparisonRows []models.YearlyCategoryRow
		if accID == nil && checkingOnly {
			checkingAccounts, err := s.accRepo.FindAccountsBySubtype(ctx, nil, userID, "checking", true)
			if err != nil {
				return nil, err
			}
			checkingIDs := make([]int64, len(checkingAccounts))
			for i, a := range checkingAccounts {
				checkingIDs[i] = a.ID
			}
			currentRows, err = s.repo.FetchYearlyCategoryTotalsCheckingOnly(ctx, nil, userID, checkingIDs, year, throughMonth)
			if err != nil {
				return nil, err
			}
			comparisonRows, err = s.repo.FetchYearlyCategoryTotalsCheckingOnly(ctx, nil, userID, checkingIDs, compareYear, throughMonth)
			if err != nil {
				return nil, err
			}
		} else {
			currentRows, err = s.repo.FetchYearlyCategoryTotals(ctx, nil, userID, accID, year, throughMonth)
			if err != nil {
				return nil, err
			}
			comparisonRows, err = s.repo.FetchYearlyCategoryTotals(ctx, nil, userID, accID, compareYear, throughMonth)
			if err != nil {
				return nil, err
			}
		}

		categoryChanges = &models.CategoryChanges{
			ThroughMonth: throughMonth,
			Expense:      utils.TopCategoryChanges(currentRows, comparisonRows, false, models.CategoryChangesLimit),
			Income:       utils.TopCategoryChanges(currentRows, comparisonRows, true, models.CategoryChangesLimit),
		}
	}

	return &models.YearlyBreakdownStats{
		CurrentYear:     currentStats,
		ComparisonYear:  comparisonStats,
		CategoryChanges: categoryChanges,
	}, nil
}

func (s *AnalyticsService) getYearStatsWithAllocations(ctx context.Context, accID *int64, userID int64, year int, checkingOnly bool) (*models.YearStatsWithAllocations, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if accID != nil {
		acc, err := s.accRepo.FindAccountByID(ctx, tx, *accID, userID, true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	var shouldSubtractTransfers bool
	var transferAccountIDs []int64

	switch {
	case accID != nil:
		acc, errAcc := s.accRepo.FindAccountByID(ctx, tx, *accID, userID, false)
		if errAcc != nil {
			tx.Rollback()
			return nil, errAcc
		}
		if err := utils.ValidateAccount(acc, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
		if acc.AccountType.Subtype == "checking" {
			shouldSubtractTransfers = true
			transferAccountIDs = []int64{*accID}
		}
	case checkingOnly:
		checkingAccounts, err := s.accRepo.FindAccountsBySubtype(ctx, tx, userID, "checking", true)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		for _, a := range checkingAccounts {
			transferAccountIDs = append(transferAccountIDs, a.ID)
		}
		shouldSubtractTransfers = len(transferAccountIDs) > 0
	default:
		accounts, err := s.accRepo.FindAccountsForUser(ctx, tx, userID)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		for _, a := range accounts {
			transferAccountIDs = append(transferAccountIDs, a.ID)
		}
		shouldSubtractTransfers = len(transferAccountIDs) > 0
	}

	var tot models.YearlyTotalsRow
	var mrows []models.MonthlyTotalsRow
	if accID == nil && checkingOnly {
		tot, err = s.repo.FetchYearlyTotalsCheckingOnly(ctx, tx, userID, transferAccountIDs, year)
		if err == nil {
			mrows, err = s.repo.FetchMonthlyTotalsCheckingOnly(ctx, tx, userID, transferAccountIDs, year)
		}
	} else {
		tot, err = s.repo.FetchYearlyTotals(ctx, tx, userID, accID, year)
		if err == nil {
			mrows, err = s.repo.FetchMonthlyTotals(ctx, tx, userID, accID, year)
		}
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	inflow, _ := decimal.NewFromString(tot.InflowText)
	outflow, _ := decimal.NewFromString(tot.OutflowText)

	net := decimal.Zero

	savingsAllocated := decimal.Zero
	investmentAllocated := decimal.Zero
	debtAllocated := decimal.Zero

	var allTransfers, excludedTransfers []models.Transfer
	if shouldSubtractTransfers {
		allTransfers, err = s.txnRepo.GetYearlyTransfersFromChecking(ctx, tx, userID, transferAccountIDs, year)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		allTransfers = utils.TransfersWithinNetWorth(allTransfers)
		if accID == nil && !checkingOnly {
			allTransfers = utils.TransfersFromSpendingAccounts(allTransfers)
		}

		yearStart := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		excludedTransfers, err = s.txnRepo.GetTransfersOutsideNetWorth(ctx, tx, userID, transferAccountIDs, yearStart, yearStart.AddDate(1, 0, 0))
		if err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	transfersByMonth := make(map[int][]models.Transfer)
	for _, tr := range allTransfers {
		month := int(tr.TransactionOutflow.TxnDate.Month())
		transfersByMonth[month] = append(transfersByMonth[month], tr)
	}

	for _, mr := range mrows {
		inm, _ := decimal.NewFromString(mr.InflowText)
		outm, _ := decimal.NewFromString(mr.OutflowText)
		netm := inm.Add(outm)

		if shouldSubtractTransfers {
			categorizedTransfersTotal := decimal.Zero

			for _, tr := range transfersByMonth[mr.Month] {
				isSavings, isInvestment, isDebt := utils.CategorizeTransferDestination(&tr.TransactionInflow.Account.AccountType)

				if isSavings {
					savingsAllocated = savingsAllocated.Add(tr.Amount)
					categorizedTransfersTotal = categorizedTransfersTotal.Add(tr.Amount)
				}
				if isInvestment {
					investmentAllocated = investmentAllocated.Add(tr.Amount)
					categorizedTransfersTotal = categorizedTransfersTotal.Add(tr.Amount)
				}
				if isDebt {
					debtAllocated = debtAllocated.Add(tr.Amount)
					categorizedTransfersTotal = categorizedTransfersTotal.Add(tr.Amount)
				}
			}

			netm = netm.Sub(categorizedTransfersTotal)
		}

		net = net.Add(netm)
	}

	excludedIn, excludedOut := utils.SplitExcludedFlows(excludedTransfers, transferAccountIDs)
	inflow = inflow.Add(excludedIn)
	outflow = outflow.Add(excludedOut)
	net = net.Add(excludedIn).Add(excludedOut)

	totalAllocated := savingsAllocated.Add(investmentAllocated).Add(debtAllocated)

	var savingsPct, investmentPct, debtPct float64
	if !inflow.IsZero() {
		savingsPct = savingsAllocated.Div(inflow).InexactFloat64() * 100.0
		investmentPct = investmentAllocated.Div(inflow).InexactFloat64() * 100.0
		debtPct = debtAllocated.Div(inflow).InexactFloat64() * 100.0
	}

	divisor := int64(12)
	if year == time.Now().Year() {
		divisor = int64(time.Now().Month())
	}

	avgNet := net.Div(decimal.NewFromInt(divisor))

	avgIn := decimal.Zero
	avgOut := decimal.Zero
	if inflow.GreaterThan(decimal.Zero) {
		avgIn = inflow.Div(decimal.NewFromInt(divisor))
	}
	if !outflow.IsZero() {
		avgOut = outflow.Div(decimal.NewFromInt(divisor))
	}

	var categoryRows []models.YearlyCategoryRow
	if accID == nil && checkingOnly {
		categoryRows, err = s.repo.FetchYearlyCategoryTotalsCheckingOnly(ctx, tx, userID, transferAccountIDs, year, 12)
	} else {
		categoryRows, err = s.repo.FetchYearlyCategoryTotals(ctx, tx, userID, accID, year, 12)
	}
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return &models.YearStatsWithAllocations{
		Year:                year,
		Inflow:              inflow,
		Outflow:             outflow,
		AvgMonthlyInflow:    avgIn,
		AvgMonthlyOutflow:   avgOut,
		Net:                 net,
		AvgMonthlyNet:       avgNet,
		SavingsAllocated:    savingsAllocated,
		InvestmentAllocated: investmentAllocated,
		DebtAllocated:       debtAllocated,
		TotalAllocated:      totalAllocated,
		SavingsPct:          savingsPct,
		InvestmentPct:       investmentPct,
		DebtPct:             debtPct,
		Necessity:           utils.SplitByNecessity(categoryRows),
	}, nil
}

func (s *AnalyticsService) GetYearInReview(ctx context.Context, userID int64, year int, checkingOnly bool) (*models.YearInReview, error) {
	now := time.Now().UTC()
	if year > now.Year() {
		return nil, apperr.New(apperr.Invalid, "year in review is not available for future years")
	}

	start, end, partial := utils.YearInReviewBounds(year, now)
	prevStart, prevEnd := utils.SamePeriodLastYear(start, end)

	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return nil, err
	}

	var accountIDs []int64
	if checkingOnly {
		checkingAccounts, err := s.accRepo.FindAccountsBySubtype(ctx, nil, userID, "checking", true)
		if err != nil {
			return nil, err
		}
		for _, a := range checkingAccounts {
			accountIDs = append(accountIDs, a.ID)
		}
	} else {
		accounts, err := s.accRepo.FindAccountsForUser(ctx, nil, userID)
		if err != nil {
			return nil, err
		}
		for _, a := range accounts {
			accountIDs = append(accountIDs, a.ID)
		}
	}

	current, err := s.getYearInReviewPeriod(ctx, userID, accountIDs, checkingOnly, start, end)
	if err != nil {
		return nil, err
	}
	if err := s.loadYearInReviewCalendar(ctx, userID, current); err != nil {
		return nil, err
	}
	previous, err := s.getYearInReviewPeriod(ctx, userID, accountIDs, checkingOnly, prevStart, prevEnd)
	if err != nil {
		return nil, err
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	mode := utils.YearInReviewOutlookModeFor(year, now)
	balances, err := s.getYearInReviewBalances(ctx, userID, settings.DefaultCurrency, start, end, today, mode)
	if err != nil {
		return nil, err
	}

	// Net worth is a balance, not a checking flow, so it always covers every account.
	points, err := s.repo.FetchNetWorthSeries(ctx, nil, userID, settings.DefaultCurrency, start.AddDate(0, 0, -1), end, "day", nil)
	if err != nil {
		return nil, err
	}

	review := &models.YearInReview{
		Year:         year,
		CheckingOnly: checkingOnly,
		PeriodStart:  start,
		PeriodEnd:    end,
		IsPartial:    partial,
		GeneratedAt:  now,
		Currency:     settings.DefaultCurrency,
		NetWorth:     utils.YearInReviewNetWorth(points),
	}
	utils.FillYearInReview(review, current, previous)
	utils.FillYearInReviewBalances(review, balances, mode, today)

	return review, nil
}

func (s *AnalyticsService) getYearInReviewPeriod(ctx context.Context, userID int64, accountIDs []int64, checkingOnly bool, start, end time.Time) (*models.YearInReviewPeriod, error) {
	p := &models.YearInReviewPeriod{Start: start, End: end, AccountIDs: accountIDs}
	if len(accountIDs) == 0 {
		return p, nil
	}

	to := end.AddDate(0, 0, 1)
	var err error

	if p.Activity, err = s.repo.FetchLedgerActivityBetween(ctx, nil, userID, accountIDs, start, to); err != nil {
		return nil, err
	}
	if p.Months, err = s.repo.FetchMonthlyTotalsBetween(ctx, nil, userID, accountIDs, start, to); err != nil {
		return nil, err
	}
	if p.Categories, err = s.repo.FetchCategoryTotalsBetween(ctx, nil, userID, accountIDs, start, to); err != nil {
		return nil, err
	}

	transfers, err := s.txnRepo.GetTransfersFromAccountsBetween(ctx, nil, userID, accountIDs, start, to)
	if err != nil {
		return nil, err
	}
	transfers = utils.TransfersWithinNetWorth(transfers)
	if !checkingOnly {
		transfers = utils.TransfersFromSpendingAccounts(transfers)
	}
	p.Transfers = transfers

	if p.Excluded, err = s.txnRepo.GetTransfersOutsideNetWorth(ctx, nil, userID, accountIDs, start, to); err != nil {
		return nil, err
	}

	return p, nil
}

func (s *AnalyticsService) loadYearInReviewCalendar(ctx context.Context, userID int64, p *models.YearInReviewPeriod) error {
	if len(p.AccountIDs) == 0 {
		return nil
	}

	to := p.End.AddDate(0, 0, 1)
	var err error
	if p.Weekdays, err = s.repo.FetchWeekdaySpendBetween(ctx, nil, userID, p.AccountIDs, p.Start, to); err != nil {
		return err
	}
	p.Purchase, err = s.repo.FetchLargestExpenseBetween(ctx, nil, userID, p.AccountIDs, p.Start, to)
	return err
}

func (s *AnalyticsService) getYearInReviewBalances(ctx context.Context, userID int64, currency string, start, end, today time.Time, mode models.YearInReviewOutlookMode) (*models.YearInReviewBalances, error) {
	b := &models.YearInReviewBalances{}
	dayBefore := start.AddDate(0, 0, -1)
	to := end.AddDate(0, 0, 1)
	var err error

	if b.Start, err = s.repo.FetchAccountBalancesAt(ctx, nil, userID, currency, dayBefore); err != nil {
		return nil, err
	}
	if b.End, err = s.repo.FetchAccountBalancesAt(ctx, nil, userID, currency, end); err != nil {
		return nil, err
	}
	b.Now = b.End
	if mode == models.OutlookModeAhead && end.Before(today) {
		if b.Now, err = s.repo.FetchAccountBalancesAt(ctx, nil, userID, currency, today); err != nil {
			return nil, err
		}
	}

	if b.InvestmentNetAdded, err = s.repo.FetchInvestmentNetAddedBetween(ctx, nil, userID, start, to); err != nil {
		return nil, err
	}
	if b.Dividends, b.Fees, err = s.investmentRepo.FetchIncomeAndFeesBetween(ctx, nil, userID, currency, start, to); err != nil {
		return nil, err
	}
	if b.AssetPrices, err = s.investmentRepo.FetchAssetPriceMovesBetween(ctx, nil, userID, dayBefore, end); err != nil {
		return nil, err
	}

	if b.Goals, err = s.savingsRepo.FindGoals(ctx, nil, userID); err != nil {
		return nil, err
	}
	if b.GoalContributions, err = s.savingsRepo.FetchContributionTotalsBetween(ctx, nil, userID, start, to); err != nil {
		return nil, err
	}
	if b.GoalsCompleted, err = s.savingsRepo.FetchGoalsCompletedBetween(ctx, nil, userID, start, to); err != nil {
		return nil, err
	}

	switch mode {
	case models.OutlookModeAhead:
		date, value, err := s.repo.FetchLatestNetWorth(ctx, nil, userID, currency, nil)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			v, err := decimal.NewFromString(value)
			if err != nil {
				return nil, err
			}
			b.NetWorthNow = &models.ChartPoint{Date: date, Value: v}
		}
	case models.OutlookModeHindsight:
		yearLater := time.Date(end.Year()+1, time.December, 31, 0, 0, 0, 0, time.UTC)
		points, err := s.repo.FetchNetWorthSeries(ctx, nil, userID, currency, yearLater, yearLater, "day", nil)
		if err != nil {
			return nil, err
		}
		if len(points) > 0 {
			b.NetWorthNextYear = &points[0]
		}
	}

	return b, nil
}

func (s *AnalyticsService) ListReportsPaginated(ctx context.Context, userID int64, p utils.PaginationParams) ([]models.Report, *utils.Paginator, error) {
	p.SortField, p.SortOrder = "created_at", "desc"
	ks, err := utils.NewKeyset(models.ReportSort, p)
	if err != nil {
		return nil, nil, err
	}

	total, err := s.repo.CountReports(ctx, nil, userID)
	if err != nil {
		return nil, nil, err
	}

	records, err := s.repo.FindReports(ctx, nil, userID, ks)
	if err != nil {
		return nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.ReportSort, total)
	return records, paginator, nil
}

func (s *AnalyticsService) FindReportByID(ctx context.Context, id, userID int64) (*models.Report, error) {
	return s.repo.FindReportByID(ctx, nil, id, userID)
}

func (s *AnalyticsService) GenerateCategoryReport(
	ctx context.Context,
	userID int64,
	params models.CategoryReportParams,
) (*models.Report, error) {
	if len(params.OutflowCategoryIDs) > 0 && len(params.InflowCategoryIDs) == 0 {
		return nil, apperr.New(apperr.Validation, "at least one primary category is required when secondary categories are selected")
	}

	name := params.Name
	if name == "" && params.AllTime {
		name = "Category Report - All Time"
	} else if name == "" {
		yearStrs := make([]string, len(params.Years))
		for i, y := range params.Years {
			yearStrs[i] = strconv.Itoa(y)
		}
		name = "Category Report - " + strings.Join(yearStrs, ", ")
	}

	metadata, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}

	record := &models.Report{
		UserID:   userID,
		Name:     name,
		Type:     "category",
		Status:   models.ReportStatusPending,
		Metadata: metadata,
	}
	if err := s.repo.InsertReport(ctx, nil, record); err != nil {
		return nil, err
	}

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.GenerateCategoryReportArgs{
		ReportID: record.ID,
		UserID:   userID,
		Params:   params,
	}); err != nil {
		if uErr := s.MarkReportFailed(ctx, record.ID, apperr.GenericMessage); uErr != nil {
			return nil, uErr
		}
		return nil, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(record.ID, 10), changes, "id")
	utils.CompareChanges("", record.Name, changes, "name")
	utils.CompareChanges("", record.Type, changes, "type")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "report",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return nil, err
	}

	return record, nil
}

func (s *AnalyticsService) RerunReport(ctx context.Context, userID, id int64) (*models.Report, error) {
	report, err := s.repo.FindReportByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.New(apperr.NotFound, "report not found")
		}
		return nil, err
	}

	if !report.Status.IsFinished() {
		return nil, apperr.New(apperr.Conflict, "report is still being generated")
	}

	var params models.CategoryReportParams
	if err := json.Unmarshal(report.Metadata, &params); err != nil {
		return nil, err
	}

	return s.GenerateCategoryReport(ctx, userID, params)
}

func (s *AnalyticsService) UpdateReport(ctx context.Context, userID, id int64, req models.ReportReq) error {
	report, err := s.repo.FindReportByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.New(apperr.NotFound, "report not found")
		}
		return err
	}

	// The job writes the name when it completes, so an earlier rename would be lost.
	if !report.Status.IsFinished() {
		return apperr.New(apperr.Conflict, "report is still being generated")
	}

	var params models.CategoryReportParams
	if err := json.Unmarshal(report.Metadata, &params); err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(report.Name, req.Name, changes, "name")
	utils.CompareChanges(params.Note, req.Description, changes, "description")
	if !changes.HasChanges() {
		return nil
	}

	params.Note = req.Description
	// An unchanged generated name must stay generated, or its timestamp would carry into reruns.
	if req.Name != report.Name {
		params.Name = req.Name
	}

	metadata, err := json.Marshal(params)
	if err != nil {
		return err
	}

	if err := s.repo.UpdateReport(ctx, nil, id, map[string]interface{}{
		"name":     req.Name,
		"metadata": metadata,
	}); err != nil {
		return err
	}

	changes.Stamp("id", strconv.FormatInt(id, 10))
	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "update",
		Category:    "report",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return err
	}

	return nil
}

func (s *AnalyticsService) MarkReportProcessing(ctx context.Context, reportID int64) error {
	return s.repo.UpdateReport(ctx, nil, reportID, map[string]interface{}{"status": models.ReportStatusProcessing})
}

func (s *AnalyticsService) MarkReportCompleted(ctx context.Context, reportID int64, name, filePath string, fileSize int64, completedAt time.Time) error {
	return s.repo.UpdateReport(ctx, nil, reportID, map[string]interface{}{
		"status":       models.ReportStatusCompleted,
		"name":         name,
		"file_path":    filePath,
		"file_size":    fileSize,
		"completed_at": completedAt,
	})
}

func (s *AnalyticsService) MarkReportFailed(ctx context.Context, reportID int64, reason string) error {
	return s.repo.UpdateReport(ctx, nil, reportID, map[string]interface{}{
		"status": models.ReportStatusFailed,
		"error":  reason,
	})
}

func (s *AnalyticsService) FetchCategoryReportData(ctx context.Context, userID int64, params models.CategoryReportParams) ([]models.CategoryReportDataRow, error) {
	return s.repo.FetchCategoryReportData(ctx, nil, userID, params)
}

func (s *AnalyticsService) FetchCategoryReportTransactions(ctx context.Context, userID int64, params models.CategoryReportParams) ([]models.CategoryReportTxn, error) {
	return s.repo.FetchCategoryReportTransactions(ctx, nil, userID, params)
}

func (s *AnalyticsService) FindReportCategoryNames(ctx context.Context, userID int64, ids []int64) (map[int64]string, error) {
	return s.repo.FindReportCategoryNames(ctx, nil, userID, ids)
}

func (s *AnalyticsService) FindReportAccountScope(ctx context.Context, userID, accountID int64) (*models.ReportAccountScope, error) {
	return s.repo.FindReportAccountScope(ctx, nil, userID, accountID)
}

func (s *AnalyticsService) DownloadReport(ctx context.Context, id, userID int64) ([]byte, string, error) {
	report, err := s.repo.FindReportByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", apperr.New(apperr.NotFound, "report not found")
		}
		return nil, "", err
	}

	if report.Status != models.ReportStatusCompleted || report.FilePath == nil {
		return nil, "", apperr.New(apperr.Conflict, "report is not ready for download")
	}

	data, err := os.ReadFile(*report.FilePath)
	if err != nil {
		return nil, "", err
	}

	var params models.CategoryReportParams
	if err := json.Unmarshal(report.Metadata, &params); err != nil {
		return nil, "", err
	}
	data, err = reports.StampCategoryXLSX(data, report.Name, params.Note)
	if err != nil {
		return nil, "", err
	}

	return data, report.Name, nil
}

func (s *AnalyticsService) DeleteReport(ctx context.Context, userID, id int64) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	report, err := s.repo.FindReportByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.New(apperr.NotFound, "report not found")
		}
		return err
	}

	if err := s.repo.DeleteReport(ctx, tx, id, userID); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Remove the file only once the row is gone, so a failed commit cannot leave a report without its file.
	if report.FilePath != nil && *report.FilePath != "" {
		_ = os.Remove(*report.FilePath)
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(report.ID, 10), changes, "id")
	utils.CompareChanges(report.Name, "", changes, "name")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "delete",
		Category:    "report",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return err
	}

	return nil
}

func (s *AnalyticsService) FetchAssetChart(ctx context.Context, userID, assetID int64, rangeKey string) (*models.AssetChartResponse, error) {
	dto := time.Now().UTC().Truncate(24 * time.Hour)
	var dfrom time.Time
	switch rangeKey {
	case "1w":
		dfrom = dto.AddDate(0, 0, -7)
	case "1m":
		dfrom = dto.AddDate(0, -1, 0)
	case "3m":
		dfrom = dto.AddDate(0, -3, 0)
	case "6m":
		dfrom = dto.AddDate(0, -6, 0)
	case "ytd":
		dfrom = time.Date(dto.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	case "1y":
		dfrom = dto.AddDate(-1, 0, 0)
	case "5y":
		dfrom = dto.AddDate(-5, 0, 0)
	default:
		dfrom = dto.AddDate(0, -1, 0)
	}

	days := int(dto.Sub(dfrom).Hours()/24) + 1
	gran := "day"
	if days > 90 && days <= 370 {
		gran = "week"
	}
	if days > 370 {
		gran = "month"
	}

	currency, mv, cb, err := s.repo.FetchAssetChartSeries(ctx, nil, userID, assetID, dfrom, dto, gran)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.New(apperr.NotFound, "asset not found")
		}
		return nil, err
	}

	return &models.AssetChartResponse{
		Currency:          currency,
		MarketValuePoints: mv,
		CostBasisPoints:   cb,
	}, nil
}
