//go:build integration

package services_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/reports"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/services"
	"wealth-warden/internal/tests"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/suite"
	"github.com/xuri/excelize/v2"
)

type AnalyticsServiceTestSuite struct {
	tests.ServiceIntegrationSuite
}

func TestIntegrationAnalyticsServiceSuite(t *testing.T) {
	suite.Run(t, new(AnalyticsServiceTestSuite))
}

type failingDispatcher struct{}

func (failingDispatcher) Dispatch(context.Context, jobqueue.Job) error {
	return errors.New("queue unavailable")
}

type activityLogRecorder struct {
	logs []jobqueue.ActivityLogArgs
}

func (r *activityLogRecorder) Dispatch(_ context.Context, job jobqueue.Job) error {
	if log, ok := job.(jobqueue.ActivityLogArgs); ok {
		r.logs = append(r.logs, log)
	}
	return nil
}

func (s *AnalyticsServiceTestSuite) serviceWith(dispatcher jobqueue.Dispatcher) *services.AnalyticsService {
	return services.NewAnalyticsService(
		repositories.NewAnalyticsRepository(s.TC.DB),
		repositories.NewAccountRepository(s.TC.DB),
		repositories.NewTransactionRepository(s.TC.DB),
		repositories.NewSettingsRepository(s.TC.DB),
		repositories.NewSavingsRepository(s.TC.DB),
		repositories.NewInvestmentRepository(s.TC.DB),
		dispatcher,
	)
}

// closedAccount creates and immediately closes an empty account, returning its id.
func (s *AnalyticsServiceTestSuite) closedAccount(userID int64) int64 {
	accSvc := s.TC.App.AccountService
	zero := decimal.Zero

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:           "Closed Analytics Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &zero,
		OpenedAt:       time.Now(),
	})
	s.Require().NoError(err)
	s.Require().NoError(accSvc.CloseAccount(s.Ctx, userID, accID))

	return accID
}

func (s *AnalyticsServiceTestSuite) checkingWithIncome(userID int64, amount int64, dates ...time.Time) int64 {
	zero := decimal.Zero
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Analytics Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &zero,
		OpenedAt:      time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	s.Require().NoError(err)

	for _, d := range dates {
		_, err := s.TC.App.TransactionService.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accID,
			Direction: "income",
			Amount:    decimal.NewFromInt(amount),
			TxnDate:   d,
		})
		s.Require().NoError(err)
	}

	return accID
}

func (s *AnalyticsServiceTestSuite) TestGenerateCategoryReport_ValidationError_RequiresPrimaryWhenSecondarySet() {
	svc := s.TC.App.AnalyticsService
	_, err := svc.GenerateCategoryReport(s.Ctx, 1, models.CategoryReportParams{
		OutflowCategoryIDs: []int64{1},
		InflowCategoryIDs:  nil,
	})
	s.Require().Error(err)
	s.Contains(err.Error(), "primary category")
}

func (s *AnalyticsServiceTestSuite) TestGenerateCategoryReport_CreatesReportWithPendingStatus() {
	svc := s.TC.App.AnalyticsService
	params := models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
	}
	report, err := svc.GenerateCategoryReport(s.Ctx, 1, params)
	s.Require().NoError(err)
	s.Require().NotNil(report)
	s.Equal(models.ReportStatusPending, report.Status)
	s.Equal("category", report.Type)
	s.Positive(report.ID)
}

func (s *AnalyticsServiceTestSuite) TestGenerateCategoryReport_FailedDispatchMarksReportFailed() {
	svc := s.serviceWith(failingDispatcher{})

	_, err := svc.GenerateCategoryReport(s.Ctx, 1, models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
	})
	s.Require().Error(err)

	var report models.Report
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("user_id = ?", 1).Order("id DESC").First(&report).Error)
	s.Equal(models.ReportStatusFailed, report.Status)
	s.Require().NotNil(report.Error)
	s.Equal(apperr.GenericMessage, *report.Error)
}

func (s *AnalyticsServiceTestSuite) TestGenerateCategoryReport_DescriptionDoesNotOverrideName() {
	svc := s.TC.App.AnalyticsService
	params := models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
		Description:       "monster",
	}
	report, err := svc.GenerateCategoryReport(s.Ctx, 1, params)
	s.Require().NoError(err)
	s.Contains(report.Name, "2024")
	s.NotEqual("monster", report.Name)
}

func (s *AnalyticsServiceTestSuite) TestGenerateCategoryReport_NameFromYears() {
	svc := s.TC.App.AnalyticsService
	params := models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2023, 2024},
	}
	report, err := svc.GenerateCategoryReport(s.Ctx, 1, params)
	s.Require().NoError(err)
	s.Contains(report.Name, "2023")
	s.Contains(report.Name, "2024")
}

func (s *AnalyticsServiceTestSuite) TestGenerateCategoryReport_UsesChosenName() {
	svc := s.TC.App.AnalyticsService
	report, err := svc.GenerateCategoryReport(s.Ctx, 1, models.CategoryReportParams{
		Name:              "Salary history",
		InflowCategoryIDs: []int64{1},
		AllTime:           true,
	})
	s.Require().NoError(err)
	s.Equal("Salary history", report.Name)
}

func (s *AnalyticsServiceTestSuite) TestUpdateReport_KeepsSettingsAndCarriesIntoRerun() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)

	report, err := svc.GenerateCategoryReport(s.Ctx, userID, models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
		Description:       "rent",
	})
	s.Require().NoError(err)
	s.Require().NoError(svc.MarkReportFailed(s.Ctx, report.ID, "failed"))

	s.Require().NoError(svc.UpdateReport(s.Ctx, userID, report.ID, models.ReportReq{Name: "Rent 2024", Description: "For the landlord"}))

	renamed, err := svc.FindReportByID(s.Ctx, report.ID, userID)
	s.Require().NoError(err)
	s.Equal("Rent 2024", renamed.Name)

	rerun, err := svc.RerunReport(s.Ctx, userID, report.ID)
	s.Require().NoError(err)
	s.NotEqual(report.ID, rerun.ID)
	s.Equal("Rent 2024", rerun.Name)
	s.Equal(models.ReportStatusPending, rerun.Status)

	var params models.CategoryReportParams
	s.Require().NoError(json.Unmarshal(rerun.Metadata, &params))
	s.Equal(models.CategoryReportParams{
		Name:              "Rent 2024",
		Note:              "For the landlord",
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
		Description:       "rent",
	}, params)
}

// saving the generated name back must not freeze its timestamp into later reruns
func (s *AnalyticsServiceTestSuite) TestUpdateReport_SameNameStaysGenerated() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)

	report, err := svc.GenerateCategoryReport(s.Ctx, userID, models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
	})
	s.Require().NoError(err)
	s.Require().NoError(svc.MarkReportFailed(s.Ctx, report.ID, "failed"))
	s.Require().NoError(svc.UpdateReport(s.Ctx, userID, report.ID, models.ReportReq{Name: report.Name, Description: "note"}))

	found, err := svc.FindReportByID(s.Ctx, report.ID, userID)
	s.Require().NoError(err)
	var params models.CategoryReportParams
	s.Require().NoError(json.Unmarshal(found.Metadata, &params))
	s.Empty(params.Name)
	s.Equal("note", params.Note)
}

func (s *AnalyticsServiceTestSuite) TestReportActivityLogs() {
	recorder := &activityLogRecorder{}
	svc := s.serviceWith(recorder)
	userID := int64(1)

	report, err := svc.GenerateCategoryReport(s.Ctx, userID, models.CategoryReportParams{
		Name:              "Rent",
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
	})
	s.Require().NoError(err)
	s.Require().NoError(svc.MarkReportFailed(s.Ctx, report.ID, "failed"))

	req := models.ReportReq{Name: "Rent 2024", Description: "note"}
	s.Require().NoError(svc.UpdateReport(s.Ctx, userID, report.ID, req))
	s.Require().NoError(svc.UpdateReport(s.Ctx, userID, report.ID, req), "an edit without changes writes no log")
	s.Require().NoError(svc.DeleteReport(s.Ctx, userID, report.ID))

	id := strconv.FormatInt(report.ID, 10)
	want := []struct {
		event    string
		old, new map[string]string
	}{
		{"create", map[string]string{}, map[string]string{"id": id, "name": "Rent", "type": "category"}},
		{"update", map[string]string{"name": "Rent"}, map[string]string{"id": id, "name": "Rent 2024", "description": "note"}},
		{"delete", map[string]string{"name": "Rent 2024"}, map[string]string{"id": id}},
	}
	s.Require().Len(recorder.logs, len(want))
	for i, w := range want {
		log := recorder.logs[i]
		s.Equal(w.event, log.Event)
		s.Equal("report", log.Category)
		s.Equal(userID, *log.Causer)
		s.Equal(w.old, log.Payload.Old)
		s.Equal(w.new, log.Payload.New)
	}
}

// The listed transactions must add up to the totals, whichever filters are set.
func (s *AnalyticsServiceTestSuite) TestCategoryReport_TransactionsMatchTotals() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.checkingWithIncome(userID, 1)

	var categories []models.Category
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).
		Where("user_id = ? AND parent_id IS NOT NULL AND deleted_at IS NULL", userID).Order("id").Limit(3).Find(&categories).Error)
	s.Require().Len(categories, 3)

	insert := func(category int, year int, amount int64, description string) {
		_, err := s.TC.App.TransactionService.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accID, CategoryID: &categories[category].ID, Direction: "income",
			Amount: decimal.NewFromInt(amount), TxnDate: time.Date(year, 3, 10, 0, 0, 0, 0, time.UTC), Description: &description,
		})
		s.Require().NoError(err)
	}
	insert(0, 2024, 100, "acme march")
	insert(1, 2024, 40, "acme fee")
	insert(0, 2024, 7, "other")
	insert(0, 2025, 9, "acme later")
	insert(2, 2024, 11, "acme unselected")

	params := models.CategoryReportParams{
		InflowCategoryIDs:  []int64{categories[0].ID},
		OutflowCategoryIDs: []int64{categories[1].ID},
		Years:              []int{2024},
		Description:        "ACME",
		AccountID:          &accID,
	}
	rows, err := svc.FetchCategoryReportData(s.Ctx, userID, params)
	s.Require().NoError(err)
	txns, err := svc.FetchCategoryReportTransactions(s.Ctx, userID, params)
	s.Require().NoError(err)

	totals := map[string]string{}
	for _, r := range rows {
		totals[r.Classification] = r.Total.StringFixed(2)
	}
	listed := map[string]string{}
	for _, t := range txns {
		listed[t.Classification] = t.Amount.StringFixed(2)
		s.Equal("Analytics Checking", t.AccountName)
		s.NotEmpty(t.Currency)
	}
	s.Len(txns, 2)
	s.Equal(map[string]string{"inflow": "100.00", "outflow": "40.00"}, totals)
	s.Equal(totals, listed)

	names, err := svc.FindReportCategoryNames(s.Ctx, userID, []int64{categories[0].ID, 999999})
	s.Require().NoError(err)
	s.Len(names, 1)
	s.NotEmpty(names[categories[0].ID])
}

func (s *AnalyticsServiceTestSuite) TestDownloadReport_CarriesLaterRename() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)

	report, err := svc.GenerateCategoryReport(s.Ctx, userID, models.CategoryReportParams{InflowCategoryIDs: []int64{1}, AllTime: true})
	s.Require().NoError(err)

	built, err := reports.BuildCategoryXLSX(reports.CategoryReportInput{
		Name: "Old name",
		Rows: []models.CategoryReportDataRow{{Year: 2024, Month: 1, CategoryName: "Salary", Classification: "inflow", Total: decimal.NewFromInt(5)}},
	})
	s.Require().NoError(err)
	path := filepath.Join(s.T().TempDir(), "report.xlsx")
	s.Require().NoError(os.WriteFile(path, built, 0o600))
	s.Require().NoError(svc.MarkReportCompleted(s.Ctx, report.ID, "Old name", path, int64(len(built)), time.Now()))
	s.Require().NoError(svc.UpdateReport(s.Ctx, userID, report.ID, models.ReportReq{Name: "New name", Description: "note"}))

	data, name, err := svc.DownloadReport(s.Ctx, report.ID, userID)
	s.Require().NoError(err)
	s.Equal("New name", name)

	f, err := excelize.OpenReader(bytes.NewReader(data))
	s.Require().NoError(err)
	defer func() { _ = f.Close() }()
	title, err := f.GetCellValue("Summary", "A1")
	s.Require().NoError(err)
	s.Equal("New name", title)
}

func (s *AnalyticsServiceTestSuite) TestUpdateAndRerunReport_Rejections() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)

	report, err := svc.GenerateCategoryReport(s.Ctx, userID, models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
	})
	s.Require().NoError(err)

	cases := map[string]struct {
		userID int64
		kind   apperr.Kind
	}{
		"still pending": {userID, apperr.Conflict},
		"other user":    {99999, apperr.NotFound},
	}
	for name, tc := range cases {
		s.Run(name, func() {
			var appErr *apperr.Error

			s.Require().ErrorAs(svc.UpdateReport(s.Ctx, tc.userID, report.ID, models.ReportReq{Name: "x"}), &appErr)
			s.Equal(tc.kind, appErr.Kind)

			_, err := svc.RerunReport(s.Ctx, tc.userID, report.ID)
			s.Require().ErrorAs(err, &appErr)
			s.Equal(tc.kind, appErr.Kind)
		})
	}
}

func (s *AnalyticsServiceTestSuite) TestListReportsPaginated_EmptyForUnknownUser() {
	svc := s.TC.App.AnalyticsService
	reports, paginator, err := svc.ListReportsPaginated(s.Ctx, 99999, utils.PaginationParams{
		RowsPerPage: 10,
	})
	s.Require().NoError(err)
	s.Empty(reports)
	s.Equal(0, paginator.TotalRecords)
}

func (s *AnalyticsServiceTestSuite) TestListReportsPaginated_PaginatorFields() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)

	for range 3 {
		_, err := svc.GenerateCategoryReport(s.Ctx, userID, models.CategoryReportParams{
			InflowCategoryIDs: []int64{1},
			Years:             []int{2024},
		})
		s.Require().NoError(err)
	}

	reports, paginator, err := svc.ListReportsPaginated(s.Ctx, userID, utils.PaginationParams{
		RowsPerPage: 2,
	})
	s.Require().NoError(err)
	s.Len(reports, 2)
	s.Equal(2, paginator.RowsPerPage)
	s.GreaterOrEqual(paginator.TotalRecords, 3)
	s.Nil(paginator.PrevCursor)
	s.Require().NotNil(paginator.NextCursor)

	next, paginator, err := svc.ListReportsPaginated(s.Ctx, userID, utils.PaginationParams{
		RowsPerPage: 2,
		Cursor:      *paginator.NextCursor,
	})
	s.Require().NoError(err)
	s.NotEmpty(next)
	s.NotNil(paginator.PrevCursor)
	s.Less(next[0].ID, reports[1].ID, "the next page continues below the newest reports")
}

func (s *AnalyticsServiceTestSuite) TestDeleteReport_RemovesRecord() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)

	report, err := svc.GenerateCategoryReport(s.Ctx, userID, models.CategoryReportParams{
		InflowCategoryIDs: []int64{1},
		Years:             []int{2024},
	})
	s.Require().NoError(err)

	err = svc.DeleteReport(s.Ctx, userID, report.ID)
	s.Require().NoError(err)

	_, err = svc.FindReportByID(s.Ctx, report.ID, userID)
	s.Require().Error(err)
}

func (s *AnalyticsServiceTestSuite) TestDeleteReport_NotFound_ReturnsError() {
	svc := s.TC.App.AnalyticsService
	err := svc.DeleteReport(s.Ctx, 1, 99999)
	s.Require().Error(err)
}

func (s *AnalyticsServiceTestSuite) TestGetYearlyCashFlowBreakdown_RejectsClosedAccount() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.closedAccount(userID)

	_, err := svc.GetYearlyCashFlowBreakdown(s.Ctx, userID, time.Now().Year(), &accID, true)

	s.Require().Error(err)
	s.Contains(err.Error(), "closed")
}

func (s *AnalyticsServiceTestSuite) TestGetYearlySankeyData_RejectsClosedAccount() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.closedAccount(userID)

	_, err := svc.GetYearlySankeyData(s.Ctx, userID, &accID, time.Now().Year(), true)

	s.Require().Error(err)
	s.Contains(err.Error(), "closed")
}

func (s *AnalyticsServiceTestSuite) TestGetAccountBasicStatistics_RejectsClosedAccount() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.closedAccount(userID)

	_, err := svc.GetAccountBasicStatistics(s.Ctx, &accID, userID, time.Now().Year(), true)

	s.Require().Error(err)
	s.Contains(err.Error(), "closed")
}

func (s *AnalyticsServiceTestSuite) TestGetMonthlyStats_RejectsClosedAccount() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.closedAccount(userID)

	now := time.Now()
	_, err := svc.GetMonthlyStats(s.Ctx, userID, &accID, now.Year(), int(now.Month()))

	s.Require().Error(err)
	s.Contains(err.Error(), "closed")
}

func (s *AnalyticsServiceTestSuite) TestGetTodayStats_RejectsClosedAccount() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.closedAccount(userID)

	_, err := svc.GetTodayStats(s.Ctx, userID, &accID)

	s.Require().Error(err)
	s.Contains(err.Error(), "closed")
}

// Exercises getYearStatsWithAllocations, which is unexported and only reachable
// through this wrapper.
func (s *AnalyticsServiceTestSuite) TestGetYearlyBreakdownStats_RejectsClosedAccount() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.closedAccount(userID)

	_, err := svc.GetYearlyBreakdownStats(s.Ctx, &accID, userID, time.Now().Year(), nil, true)

	s.Require().Error(err)
	s.Contains(err.Error(), "closed")
}

func (s *AnalyticsServiceTestSuite) TestExcludedAccount_LeavesNetWorthAndCountsAsCashFlow() {
	accSvc := s.TC.App.AccountService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	openedAt := today.AddDate(0, 0, -3)

	opening := decimal.NewFromInt(10000)
	checkingID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Lending Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &opening,
		OpenedAt:      openedAt,
	})
	s.Require().NoError(err)

	zero := decimal.Zero
	excluded := false
	loanID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:              "Loan To Joe",
		AccountTypeID:     personalLoanTypeID,
		Balance:           &zero,
		IncludeInNetWorth: &excluded,
		OpenedAt:          openedAt,
	})
	s.Require().NoError(err)

	netWorth := func() decimal.Decimal {
		var total decimal.Decimal
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).
			Raw(`SELECT COALESCE(SUM(end_balance), 0)
			     FROM v_user_networth_snapshots
			     WHERE user_id = ? AND as_of = ?`, userID, today).
			Scan(&total).Error)
		return total
	}
	before := netWorth()

	transfer := func(from, to, amount int64) {
		_, err := txnSvc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
			SourceID:      from,
			DestinationID: to,
			Amount:        decimal.NewFromInt(amount),
			CreatedAt:     time.Now(),
		})
		s.Require().NoError(err)
	}
	transfer(checkingID, loanID, 5000)
	transfer(loanID, checkingID, 2000)

	after := netWorth()
	s.True(before.Sub(decimal.NewFromInt(3000)).Equal(after),
		"net worth should drop by the 3000 still owed: %s before, %s after", before, after)

	res, err := s.TC.App.AnalyticsService.GetYearlyCashFlowBreakdown(s.Ctx, userID, today.Year(), &checkingID, true)
	s.Require().NoError(err)
	month := res.Months[int(today.Month())-1].Categories
	s.True(month.Outflows.Equal(decimal.NewFromInt(-5000)), "outflows %s", month.Outflows)
	s.True(month.Inflows.Equal(decimal.NewFromInt(2000)), "inflows %s", month.Inflows)
	s.True(month.DebtRepayments.IsZero(), "debt repayments %s", month.DebtRepayments)
	s.True(month.Net.Equal(decimal.NewFromInt(-3000)), "net %s", month.Net)
}

func (s *AnalyticsServiceTestSuite) TestGetAccountBasicStatistics_AveragesNetOverActiveMonths() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	accID := s.checkingWithIncome(userID, 1000,
		time.Date(2024, 3, 10, 0, 0, 0, 0, time.UTC),
		time.Date(2024, 4, 10, 0, 0, 0, 0, time.UTC),
	)

	stats, err := svc.GetAccountBasicStatistics(s.Ctx, &accID, userID, 2024, true)

	s.Require().NoError(err)
	s.True(stats.AvgMonthlyNet.Equal(decimal.NewFromInt(1000)), "got %s", stats.AvgMonthlyNet)
	s.True(stats.AvgMonthlyNet.Equal(stats.AvgMonthlyInflow))
}

func (s *AnalyticsServiceTestSuite) TestGetYearlyBreakdownStats_AveragesNetOverElapsedMonths() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	accID := s.checkingWithIncome(userID, 1200, today)

	res, err := svc.GetYearlyBreakdownStats(s.Ctx, &accID, userID, today.Year(), nil, true)

	s.Require().NoError(err)
	cur := res.CurrentYear
	s.True(cur.AvgMonthlyNet.Equal(cur.AvgMonthlyInflow), "net %s, inflow %s", cur.AvgMonthlyNet, cur.AvgMonthlyInflow)
}

func (s *AnalyticsServiceTestSuite) TestGetYearlyBreakdownStats_CategoryChangesCapBothYearsAtCurrentMonth() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	lastYear := today.Year() - 1
	accID := s.checkingWithIncome(userID, 1000, time.Date(lastYear, 1, 10, 0, 0, 0, 0, time.UTC))

	for amount, date := range map[int64]time.Time{
		5000: time.Date(lastYear, 12, 10, 0, 0, 0, 0, time.UTC),
		1200: today,
	} {
		_, err := s.TC.App.TransactionService.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accID,
			Direction: "income",
			Amount:    decimal.NewFromInt(amount),
			TxnDate:   date,
		})
		s.Require().NoError(err)
	}

	res, err := svc.GetYearlyBreakdownStats(s.Ctx, &accID, userID, today.Year(), nil, true)

	s.Require().NoError(err)
	s.Require().NotNil(res.CategoryChanges)
	s.Equal(int(today.Month()), res.CategoryChanges.ThroughMonth)
	s.Empty(res.CategoryChanges.Expense)
	s.Require().Len(res.CategoryChanges.Income, 1)

	wantComparison := decimal.NewFromInt(1000)
	if today.Month() == time.December {
		wantComparison = decimal.NewFromInt(6000)
	}
	inc := res.CategoryChanges.Income[0]
	s.True(inc.Current.Equal(decimal.NewFromInt(1200)), "current %s", inc.Current)
	s.True(inc.Comparison.Equal(wantComparison), "comparison %s", inc.Comparison)
}

func (s *AnalyticsServiceTestSuite) TestNecessitySplit_InBasicMonthlyAndBreakdownStats() {
	svc := s.TC.App.AnalyticsService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)
	date := time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC)
	accID := s.checkingWithIncome(userID, 5000, date)

	need := models.CategoryNecessityNeed
	needID, err := txnSvc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Split Rent", Classification: "expense", Necessity: &need})
	s.Require().NoError(err)
	wantID, err := txnSvc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Split Concerts", Classification: "expense"})
	s.Require().NoError(err)

	for catID, amount := range map[int64]int64{needID: 750, wantID: 250} {
		_, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID:  accID,
			CategoryID: &catID,
			Direction:  "expense",
			Amount:     decimal.NewFromInt(amount),
			TxnDate:    date,
		})
		s.Require().NoError(err)
	}

	assertSplit := func(split models.NecessitySplit) {
		s.True(split.Needs.Equal(decimal.NewFromInt(750)), "needs %s", split.Needs)
		s.True(split.Wants.Equal(decimal.NewFromInt(250)), "wants %s", split.Wants)
		s.True(split.Other.IsZero(), "other %s", split.Other)
		s.InDelta(75.0, split.NeedsPct, 0.001)
		s.InDelta(25.0, split.WantsPct, 0.001)
	}

	basic, err := svc.GetAccountBasicStatistics(s.Ctx, &accID, userID, 2024, true)
	s.Require().NoError(err)
	assertSplit(basic.Necessity)

	monthly, err := svc.GetMonthlyStats(s.Ctx, userID, &accID, 2024, 5)
	s.Require().NoError(err)
	assertSplit(monthly.Necessity)

	breakdown, err := svc.GetYearlyBreakdownStats(s.Ctx, &accID, userID, 2024, nil, true)
	s.Require().NoError(err)
	assertSplit(breakdown.CurrentYear.Necessity)
}

func (s *AnalyticsServiceTestSuite) TestAllocations_CheckingOnlyVsAllAccounts() {
	svc := s.TC.App.AnalyticsService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)
	date := time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC)

	account := func(name string, typeID int64) int64 {
		zero := decimal.Zero
		id, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
			Name:          name,
			AccountTypeID: typeID,
			Balance:       &zero,
			OpenedAt:      time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		})
		s.Require().NoError(err)
		return id
	}
	ledger := func(accID int64, direction models.TransactionDirection, amount int64) {
		_, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accID,
			Direction: direction,
			Amount:    decimal.NewFromInt(amount),
			TxnDate:   date,
		})
		s.Require().NoError(err)
	}
	transfer := func(from, to, amount int64) {
		_, err := txnSvc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
			SourceID:      from,
			DestinationID: to,
			Amount:        decimal.NewFromInt(amount),
			CreatedAt:     date,
		})
		s.Require().NoError(err)
	}

	checkingID := account("Mixed Checking", checkingTypeID)
	savingsID := account("Mixed Savings", savingsTypeID)
	brokerageID := account("Mixed Brokerage", brokerageTypeID)
	cardID := account("Mixed Card", creditCardTypeID)

	ledger(checkingID, models.TxnDirectionIncome, 1000)
	ledger(savingsID, models.TxnDirectionIncome, 50)
	ledger(cardID, models.TxnDirectionExpense, 100)
	transfer(checkingID, savingsID, 300)
	transfer(savingsID, brokerageID, 200)
	transfer(checkingID, cardID, 100)

	cases := map[string]struct {
		checkingOnly                        bool
		inflow, outflow, savings, debt, net int64
	}{
		"checking only": {checkingOnly: true, inflow: 1000, outflow: 0, savings: 300, debt: 100, net: 600},
		"all accounts":  {checkingOnly: false, inflow: 1050, outflow: -100, savings: 300, debt: 0, net: 650},
	}

	for name, tc := range cases {
		s.Run(name, func() {
			eq := func(want int64, got decimal.Decimal, label string) {
				s.True(decimal.NewFromInt(want).Equal(got), "%s: want %d, got %s", label, want, got)
			}

			cashFlow, err := svc.GetYearlyCashFlowBreakdown(s.Ctx, userID, 2024, nil, tc.checkingOnly)
			s.Require().NoError(err)
			month := cashFlow.Months[4].Categories
			eq(tc.inflow, month.Inflows, "cash flow inflows")
			eq(tc.outflow, month.Outflows, "cash flow outflows")
			eq(tc.savings, month.Savings, "cash flow savings")
			eq(0, month.Investments, "cash flow investments")
			eq(tc.debt, month.DebtRepayments, "cash flow debt")
			eq(tc.net, month.Net, "cash flow net")

			sankey, err := svc.GetYearlySankeyData(s.Ctx, userID, nil, 2024, tc.checkingOnly)
			s.Require().NoError(err)
			s.Require().NotNil(sankey)
			eq(tc.inflow, sankey.TotalIncome, "sankey income")
			eq(tc.outflow, sankey.Expenses, "sankey expenses")
			eq(tc.savings, sankey.Savings, "sankey savings")
			eq(0, sankey.Investments, "sankey investments")
			eq(tc.debt, sankey.DebtRepayments, "sankey debt")

			basic, err := svc.GetAccountBasicStatistics(s.Ctx, nil, userID, 2024, tc.checkingOnly)
			s.Require().NoError(err)
			eq(tc.inflow, basic.Inflow, "basic inflow")
			eq(tc.outflow, basic.Outflow, "basic outflow")
			eq(tc.net, basic.Net, "basic net")

			breakdown, err := svc.GetYearlyBreakdownStats(s.Ctx, nil, userID, 2024, nil, tc.checkingOnly)
			s.Require().NoError(err)
			cur := breakdown.CurrentYear
			eq(tc.inflow, cur.Inflow, "breakdown inflow")
			eq(tc.savings, cur.SavingsAllocated, "breakdown savings")
			eq(0, cur.InvestmentAllocated, "breakdown investments")
			eq(tc.debt, cur.DebtAllocated, "breakdown debt")
			eq(tc.net, cur.Net, "breakdown net")
		})
	}
}

func (s *AnalyticsServiceTestSuite) TestGetYearlySankeyData_AllAccountsWorksWithoutChecking() {
	svc := s.TC.App.AnalyticsService
	userID := int64(1)
	zero := decimal.Zero
	savingsID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Only Savings",
		AccountTypeID: savingsTypeID,
		Balance:       &zero,
		OpenedAt:      time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	s.Require().NoError(err)
	_, err = s.TC.App.TransactionService.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: savingsID,
		Direction: "income",
		Amount:    decimal.NewFromInt(50),
		TxnDate:   time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC),
	})
	s.Require().NoError(err)

	checkingOnly, err := svc.GetYearlySankeyData(s.Ctx, userID, nil, 2024, true)
	s.Require().NoError(err)
	s.Nil(checkingOnly)

	all, err := svc.GetYearlySankeyData(s.Ctx, userID, nil, 2024, false)
	s.Require().NoError(err)
	s.Require().NotNil(all)
	s.True(all.TotalIncome.Equal(decimal.NewFromInt(50)), "income %s", all.TotalIncome)
}

func (s *AnalyticsServiceTestSuite) openAccount(userID int64, name string, typeID int64) int64 {
	zero := decimal.Zero
	id, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          name,
		AccountTypeID: typeID,
		Balance:       &zero,
		OpenedAt:      time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
	})
	s.Require().NoError(err)
	return id
}

func (s *AnalyticsServiceTestSuite) ledger(userID, accID int64, direction models.TransactionDirection, amount int64, date time.Time) {
	_, err := s.TC.App.TransactionService.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: direction,
		Amount:    decimal.NewFromInt(amount),
		TxnDate:   date,
	})
	s.Require().NoError(err)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_FirstYearHasNoComparison() {
	userID := int64(1)
	accID := s.checkingWithIncome(userID, 3000, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	s.ledger(userID, accID, models.TxnDirectionExpense, 1000, time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC))

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, 2024, true)

	s.Require().NoError(err)
	s.False(review.IsPartial)
	s.True(review.CheckingOnly)
	s.Equal(time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC), review.PeriodEnd)
	s.Nil(review.ComparisonStart)
	s.Require().NotNil(review.MoneyIn)
	s.Nil(review.MoneyIn.Comparison)
	s.Require().NotNil(review.MoneyOut)
	s.Nil(review.MoneyOut.Comparison)
	s.Empty(review.Movers)
	s.Require().NotNil(review.SavingsRate)
	s.Nil(review.SavingsRate.PreviousRate)
	s.InDelta(66.666, review.SavingsRate.Rate, 0.01)
	s.True(review.MoneyOut.AvgPerMonth.Mul(decimal.NewFromInt(12)).Round(2).Equal(decimal.NewFromInt(1000)),
		"a full year averages over 12 months, got %s", review.MoneyOut.AvgPerMonth)
	s.Equal(int64(2), review.Intro.TransactionCount)
	s.Equal(2, review.Intro.ActiveMonths)
	s.Len(review.Months, 12)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_CurrentYearComparesSamePeriod() {
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	lastYear := today.Year() - 1
	accID := s.checkingWithIncome(userID, 1200, today)
	s.ledger(userID, accID, models.TxnDirectionIncome, 1000, time.Date(lastYear, 1, 1, 0, 0, 0, 0, time.UTC))
	s.ledger(userID, accID, models.TxnDirectionIncome, 5000, time.Date(lastYear, 12, 31, 0, 0, 0, 0, time.UTC))

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, today.Year(), true)

	s.Require().NoError(err)
	s.True(review.IsPartial)
	s.Equal(today, review.PeriodEnd)
	s.Len(review.Months, int(today.Month()))
	s.Require().NotNil(review.ComparisonEnd)

	wantPrevious := decimal.NewFromInt(1000)
	if today.Month() == time.December && today.Day() == 31 {
		wantPrevious = decimal.NewFromInt(6000)
	}
	s.Require().NotNil(review.MoneyIn)
	s.Require().NotNil(review.MoneyIn.Comparison)
	s.True(review.MoneyIn.Total.Equal(decimal.NewFromInt(1200)), "total %s", review.MoneyIn.Total)
	s.True(review.MoneyIn.Comparison.Previous.Equal(wantPrevious), "previous %s", review.MoneyIn.Comparison.Previous)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_SkipsEmptySlides() {
	userID := int64(1)
	s.checkingWithIncome(userID, 1000,
		time.Date(2024, 3, 10, 0, 0, 0, 0, time.UTC),
		time.Date(2024, 4, 10, 0, 0, 0, 0, time.UTC),
	)

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, 2024, true)

	s.Require().NoError(err)
	s.NotNil(review.MoneyIn)
	s.Nil(review.MoneyOut)
	s.Empty(review.TopCategories)
	s.Nil(review.Necessity)
	s.Require().NotNil(review.SavingsRate)
	s.InDelta(100.0, review.SavingsRate.Rate, 0.001)
	s.Require().NotNil(review.SavingsRate.LongestRun)
	s.Equal(models.YearInReviewRun{Months: 2, StartMonth: 3, EndMonth: 4}, *review.SavingsRate.LongestRun)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_CheckingOnlyVsAllAccounts() {
	svc := s.TC.App.AnalyticsService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)
	date := time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC)

	checkingID := s.openAccount(userID, "Review Checking", checkingTypeID)
	savingsID := s.openAccount(userID, "Review Savings", savingsTypeID)
	cardID := s.openAccount(userID, "Review Card", creditCardTypeID)

	s.ledger(userID, checkingID, models.TxnDirectionIncome, 1000, date)
	s.ledger(userID, checkingID, models.TxnDirectionExpense, 200, date)
	s.ledger(userID, savingsID, models.TxnDirectionIncome, 50, date)
	s.ledger(userID, cardID, models.TxnDirectionExpense, 100, date)
	for to, amount := range map[int64]int64{savingsID: 300, cardID: 100} {
		_, err := txnSvc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
			SourceID:      checkingID,
			DestinationID: to,
			Amount:        decimal.NewFromInt(amount),
			CreatedAt:     date,
		})
		s.Require().NoError(err)
	}

	cases := map[string]struct {
		checkingOnly                  bool
		txns                          int64
		accounts                      int
		moneyIn, moneyOut, debt, kept int64
	}{
		"checking only": {checkingOnly: true, txns: 2, accounts: 1, moneyIn: 1000, moneyOut: 200, debt: 100, kept: 800},
		"all accounts":  {checkingOnly: false, txns: 4, accounts: 3, moneyIn: 1050, moneyOut: 300, debt: 0, kept: 750},
	}

	for name, tc := range cases {
		s.Run(name, func() {
			eq := func(want int64, got decimal.Decimal, label string) {
				s.True(decimal.NewFromInt(want).Equal(got), "%s: want %d, got %s", label, want, got)
			}

			review, err := svc.GetYearInReview(s.Ctx, userID, 2024, tc.checkingOnly)
			s.Require().NoError(err)
			s.Equal(tc.checkingOnly, review.CheckingOnly)
			s.Equal(tc.txns, review.Intro.TransactionCount)
			s.Equal(tc.accounts, review.Intro.AccountsUsed)
			s.Require().NotNil(review.MoneyIn)
			s.Require().NotNil(review.MoneyOut)
			s.Require().NotNil(review.Flow)
			s.Require().NotNil(review.SavingsRate)
			eq(tc.moneyIn, review.MoneyIn.Total, "money in")
			eq(tc.moneyOut, review.MoneyOut.Total, "money out")
			eq(tc.kept, review.SavingsRate.Kept, "kept")
			eq(tc.moneyIn, review.Flow.TotalIncome, "flow income")
			eq(-tc.moneyOut, review.Flow.Expenses, "flow expenses")
			eq(300, review.Flow.Savings, "flow savings")
			eq(tc.debt, review.Flow.DebtRepayments, "flow debt")
		})
	}
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_NoCheckingAccountsKeepsNetWorth() {
	userID := int64(1)
	savingsID := s.openAccount(userID, "Review Only Savings", savingsTypeID)
	s.ledger(userID, savingsID, models.TxnDirectionIncome, 50, time.Date(2024, 5, 10, 0, 0, 0, 0, time.UTC))

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, 2024, true)

	s.Require().NoError(err)
	s.Zero(review.Intro.TransactionCount)
	s.Nil(review.MoneyIn)
	s.Nil(review.MoneyOut)
	s.Nil(review.Flow)
	s.Nil(review.SavingsRate)
	s.Require().NotNil(review.NetWorth, "net worth covers every account, even with the checking filter on")
	s.True(review.NetWorth.End.Value.Equal(decimal.NewFromInt(50)), "end %s", review.NetWorth.End.Value)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_RejectsFutureYear() {
	_, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, 1, time.Now().UTC().Year()+1, true)

	var appErr *apperr.Error
	s.Require().ErrorAs(err, &appErr)
	s.Equal(apperr.Invalid, appErr.Kind)
}

func (s *AnalyticsServiceTestSuite) transfer(userID, from, to, amount int64, date time.Time) {
	_, err := s.TC.App.TransactionService.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID:      from,
		DestinationID: to,
		Amount:        decimal.NewFromInt(amount),
		CreatedAt:     date,
	})
	s.Require().NoError(err)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_Calendar() {
	userID := int64(1)
	day := func(m time.Month, d int) time.Time { return time.Date(2024, m, d, 0, 0, 0, 0, time.UTC) }

	checkingID := s.openAccount(userID, "Calendar Checking", checkingTypeID)
	s.ledger(userID, checkingID, models.TxnDirectionIncome, 5000, day(time.January, 5))

	s.ledger(userID, checkingID, models.TxnDirectionExpense, 100, day(time.January, 8))
	s.ledger(userID, checkingID, models.TxnDirectionExpense, 100, day(time.February, 5))
	s.ledger(userID, checkingID, models.TxnDirectionExpense, 900, day(time.February, 9))
	s.ledger(userID, checkingID, models.TxnDirectionExpense, 50, day(time.March, 4))

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, 2024, true)
	s.Require().NoError(err)

	cal := review.Calendar
	s.Require().NotNil(cal)
	s.Require().NotNil(cal.BusiestWeekday)
	s.Equal(int(time.Monday), cal.BusiestWeekday.Weekday)
	s.Equal(int64(3), cal.BusiestWeekday.Count)
	s.Require().NotNil(cal.BiggestPurchase)
	s.True(cal.BiggestPurchase.Amount.Equal(decimal.NewFromInt(900)), "biggest %s", cal.BiggestPurchase.Amount)
	s.Equal(362, cal.DaysCounted, "Jan 5 to Dec 31 of a leap year")
	s.Equal(358, cal.NoSpendDays)
	s.Require().NotNil(cal.PriciestMonth)
	s.Equal(2, cal.PriciestMonth.Month)
	s.Require().NotNil(cal.QuietestMonth)
	s.Equal(4, cal.QuietestMonth.Month)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_CountsQuietJanuaryDaysAfterEarlierYears() {
	userID := int64(1)
	checkingID := s.openAccount(userID, "Calendar Established", checkingTypeID)
	s.ledger(userID, checkingID, models.TxnDirectionIncome, 5000, time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC))
	s.ledger(userID, checkingID, models.TxnDirectionExpense, 730, time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC))

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, 2025, true)

	s.Require().NoError(err)
	s.Require().NotNil(review.Calendar)
	s.Equal(365, review.Calendar.DaysCounted)
	s.Equal(364, review.Calendar.NoSpendDays)
	s.Require().NotNil(review.MoneyOut)
	s.True(review.MoneyOut.AvgPerDay.Equal(decimal.NewFromInt(2)), "avg per day %s", review.MoneyOut.AvgPerDay)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_InvestmentsDebtAndGoals() {
	userID := int64(1)
	day := func(m time.Month, d int) time.Time { return time.Date(2024, m, d, 0, 0, 0, 0, time.UTC) }

	checkingID := s.openAccount(userID, "Balances Checking", checkingTypeID)
	brokerageID := s.openAccount(userID, "Balances Brokerage", brokerageTypeID)
	cardID := s.openAccount(userID, "Balances Card", creditCardTypeID)
	savingsID := s.openAccount(userID, "Balances Savings", savingsTypeID)

	s.ledger(userID, checkingID, models.TxnDirectionIncome, 10000, day(time.January, 5))
	s.ledger(userID, cardID, models.TxnDirectionExpense, 1000, day(time.February, 1))
	s.transfer(userID, checkingID, savingsID, 2000, day(time.February, 1))
	s.transfer(userID, checkingID, brokerageID, 3000, day(time.March, 1))
	s.transfer(userID, checkingID, cardID, 400, day(time.April, 1))
	s.ledger(userID, brokerageID, models.TxnDirectionIncome, 300, day(time.June, 1))

	goalID, err := s.TC.App.SavingsService.InsertGoal(s.Ctx, userID, &models.SavingGoalReq{
		AccountID:    savingsID,
		Name:         "Review Goal",
		TargetAmount: decimal.NewFromInt(1500),
	})
	s.Require().NoError(err)
	for month, amount := range map[string]int64{"2024-03-01": 1000, "2024-05-01": 500} {
		_, err := s.TC.App.SavingsService.InsertContribution(s.Ctx, userID, goalID, &models.SavingContributionReq{
			Amount: decimal.NewFromInt(amount),
			Month:  month,
		})
		s.Require().NoError(err)
	}

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, 2024, true)
	s.Require().NoError(err)

	eq := func(want int64, got decimal.Decimal, label string) {
		s.True(decimal.NewFromInt(want).Equal(got), "%s: want %d, got %s", label, want, got)
	}

	inv := review.Investments
	s.Require().NotNil(inv)
	eq(3000, inv.PutIn, "put in")
	eq(0, inv.StartValue, "start value")
	eq(3300, inv.EndValue, "end value")
	eq(3000, inv.NetAdded, "net added")
	eq(300, inv.Growth, "growth")
	s.Require().NotNil(inv.ReturnPct)
	s.InDelta(20.0, *inv.ReturnPct, 0.001, "growth over half the money added")

	debt := review.Debt
	s.Require().NotNil(debt)
	eq(400, debt.Repaid, "repaid")
	eq(0, debt.StartBalance, "debt at the start")
	eq(600, debt.EndBalance, "debt at the end")

	goals := review.Goals
	s.Require().NotNil(goals)
	eq(1500, goals.Contributed, "contributed")
	s.Require().Len(goals.Completed, 1)
	s.Equal("Review Goal", goals.Completed[0].Name)
	s.Equal(day(time.May, 1), goals.Completed[0].CompletedOn.UTC())
	s.Nil(goals.Closest, "today's goal amounts do not belong in an older year")

	s.Require().NotNil(review.Outlook)
	s.Equal(models.OutlookModeHindsight, review.Outlook.Mode)
	s.Require().NotNil(review.Outlook.Hindsight)
	eq(9300, review.Outlook.Hindsight.Actual, "net worth a year later")
	s.Nil(review.Outlook.Milestone)
}

func (s *AnalyticsServiceTestSuite) TestGetYearInReview_LastYearLooksAhead() {
	userID := int64(1)
	lastYear := time.Now().UTC().Year() - 1

	checkingID := s.openAccount(userID, "Outlook Checking", checkingTypeID)
	for m := time.January; m <= time.December; m++ {
		s.ledger(userID, checkingID, models.TxnDirectionIncome, 1000, time.Date(lastYear, m, 10, 0, 0, 0, 0, time.UTC))
	}

	review, err := s.TC.App.AnalyticsService.GetYearInReview(s.Ctx, userID, lastYear, true)
	s.Require().NoError(err)

	o := review.Outlook
	s.Require().NotNil(o)
	s.Equal(models.OutlookModeAhead, o.Mode)
	s.Nil(o.Hindsight)
	s.Require().NotNil(o.MonthlyPace)
	s.True(o.MonthlyPace.Equal(decimal.NewFromInt(1000)), "pace is the typical month kept, got %s", o.MonthlyPace)
	s.Require().NotNil(o.NetWorthNow)
	s.Require().NotNil(o.In12Months)
	s.True(o.In12Months.GreaterThan(*o.NetWorthNow))
	s.Require().NotNil(o.Milestone)
	s.True(o.Milestone.Amount.GreaterThan(*o.NetWorthNow), "milestone %s, now %s", o.Milestone.Amount, o.NetWorthNow)
	s.Equal(models.MoneyTypeSteadySaver, review.MoneyType, "every month kept money, at a 100%% rate")
}
