//go:build integration

package services_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"
	"wealth-warden/internal/services"
	"wealth-warden/internal/tests"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/suite"
)

type TransactionServiceTestSuite struct {
	tests.ServiceIntegrationSuite
}

func TestIntegrationTransactionServiceSuite(t *testing.T) {
	suite.Run(t, new(TransactionServiceTestSuite))
}

// Tests transaction creation on the current date
func (s *TransactionServiceTestSuite) TestInsertTransaction_CurrentDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account first
	initialBalance := decimal.NewFromInt(50000)
	accReq := &models.AccountReq{
		Name:           "Test Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       time.Now(),
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err, "failed to create account")

	desc := "Test transaction"
	amount := decimal.NewFromInt(10000)
	now := time.Now()

	req := &models.TransactionReq{
		AccountID:   accID,
		CategoryID:  nil,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     now,
		Description: &desc,
	}

	txn, err := svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Positive(txn.ID)

	// Verify transaction was inserted
	var transaction models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ? AND user_id = ?", txn.ID, userID).
		First(&transaction).Error
	s.Require().NoError(err)
	s.Equal(accID, transaction.AccountID)
	s.Equal(models.TxnDirectionExpense, transaction.Direction)
	s.True(amount.Equal(transaction.Amount))
	s.Equal(desc, *transaction.Description)

	// Verify balance record exists for today
	todayMidnight := now.UTC().Truncate(24 * time.Hour)

	// Verify snapshot exists for today
	var snapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshot).Error
	s.Require().NoError(err, "snapshot should exist for today")
	s.Equal(userID, snapshot.UserID)
	s.Equal(accID, snapshot.AccountID)
}

// Tests transaction creation on a past date
// and verifies that snapshots are created for all days from that date to today
func (s *TransactionServiceTestSuite) TestInsertTransaction_PastDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account with opening balance 10 days ago
	daysInPast := 10
	openDate := time.Now().AddDate(0, 0, -daysInPast)
	initialBalance := decimal.NewFromInt(100000)

	accReq := &models.AccountReq{
		Name:           "Past Transaction Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err, "failed to create account")

	// Create transaction 5 days in the past
	txnDaysAgo := 5
	txnDate := time.Now().AddDate(0, 0, -txnDaysAgo)
	amount := decimal.NewFromInt(15000)
	desc := "Past transaction"

	req := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amount,
		TxnDate:     txnDate,
		Description: &desc,
	}

	txn, err := svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Positive(txn.ID)

	// Verify transaction and related records were inserted
	var transaction models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", txn.ID).
		First(&transaction).Error
	s.Require().NoError(err)

	txnMidnight := txnDate.UTC().Truncate(24 * time.Hour)

	// Verify snapshots exist for all days from transaction date to today
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)
	var snapshots []models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of >= ? AND as_of <= ?",
			accID, txnMidnight, todayMidnight).
		Order("as_of ASC").
		Find(&snapshots).Error
	s.Require().NoError(err)

	expectedSnapshotCount := txnDaysAgo + 1
	s.Len(snapshots, expectedSnapshotCount,
		"should have snapshot for each day from transaction date to today (inclusive)")

	// Verify snapshots are consecutive days
	for i, snapshot := range snapshots {
		expectedDate := txnMidnight.AddDate(0, 0, i)
		s.Equal(expectedDate, snapshot.AsOf.UTC().Truncate(24*time.Hour),
			"snapshot %d should be for date %s", i, expectedDate.Format("2006-01-02"))
		s.Equal(userID, snapshot.UserID)
		s.Equal(accID, snapshot.AccountID)
	}
}

// Tests multiple transactions on the same day
func (s *TransactionServiceTestSuite) TestInsertTransaction_SameDayMultiple() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	openDate := time.Now().AddDate(0, 0, -5)
	initialBalance := decimal.NewFromInt(100000)

	accReq := &models.AccountReq{
		Name:           "Same Day Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Create multiple transactions on the same day
	txnDate := time.Now().AddDate(0, 0, -2)

	amt1 := decimal.NewFromInt(1000)
	desc1 := "Expense 1"
	req1 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt1,
		TxnDate:     txnDate,
		Description: &desc1,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req1)
	s.Require().NoError(err)

	amt2 := decimal.NewFromInt(2000)
	desc2 := "Expense 2"
	req2 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     txnDate,
		Description: &desc2,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req2)
	s.Require().NoError(err)

	amt3 := decimal.NewFromInt(5000)
	desc3 := "Income"
	req3 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt3,
		TxnDate:     txnDate,
		Description: &desc3,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req3)
	s.Require().NoError(err)

	txnMidnight := txnDate.UTC().Truncate(24 * time.Hour)

	// Verify all 3 transactions were inserted
	var txnCount int64
	err = s.TC.DB.WithContext(s.Ctx).
		Model(&models.Transaction{}).
		Where("account_id = ? AND txn_date >= ? AND txn_date < ?",
			accID, txnMidnight, txnMidnight.AddDate(0, 0, 1)).
		Count(&txnCount).Error
	s.Require().NoError(err)
	s.Equal(int64(3), txnCount, "should have 3 transactions for that day")
}

// Tests that transactions before opening date are rejected
func (s *TransactionServiceTestSuite) TestInsertTransaction_BeforeOpeningDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	openDate := time.Now().AddDate(0, 0, -5)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Date Check Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Try to create transaction 2 days before opening date
	txnDate := openDate.AddDate(0, 0, -2)
	amount := decimal.NewFromInt(1000)
	desc := "Too early transaction"

	req := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     txnDate,
		Description: &desc,
	}

	_, err = svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().Error(err, "should reject transaction before opening date")
	s.Contains(err.Error(), "cannot be before account opening date",
		"error should mention opening date restriction")

	// Verify no transaction was created
	var txnCount int64
	err = s.TC.DB.WithContext(s.Ctx).
		Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&txnCount).Error
	s.Require().NoError(err)
	s.Equal(int64(0), txnCount, "no transaction should have been inserted")
}

// Tests that future transactions are rejected
func (s *TransactionServiceTestSuite) TestInsertTransaction_FutureDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(10000)
	accReq := &models.AccountReq{
		Name:           "Future Test Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       time.Now(),
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Try to create transaction 5 days in the future
	futureDate := time.Now().AddDate(0, 0, 5)
	amount := decimal.NewFromInt(1000)
	desc := "Future transaction"

	req := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     futureDate,
		Description: &desc,
	}

	_, err = svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().Error(err, "should reject future transaction")
	s.Contains(err.Error(), "cannot be in the future",
		"error should mention future date restriction")

	// Verify no transaction was created
	var txnCount int64
	err = s.TC.DB.WithContext(s.Ctx).
		Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&txnCount).Error
	s.Require().NoError(err)
	s.Equal(int64(0), txnCount, "no transaction should have been inserted")
}

func (s *TransactionServiceTestSuite) TestInsertTransaction_RejectsNonPositiveAmount() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))

	for _, amount := range []decimal.Decimal{decimal.Zero, decimal.NewFromInt(-50)} {
		_, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accID,
			Direction: "expense",
			Amount:    amount,
			TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
		})
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr, "amount %s", amount)
		s.Equal(apperr.Validation, appErr.Kind)
		s.Equal("amount must be greater than zero", appErr.Message)
	}

	var txnCount int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&txnCount).Error)
	s.Zero(txnCount)
	s.assertBalance(accID, decimal.NewFromInt(1000), "balance after rejected amounts")
}

func (s *TransactionServiceTestSuite) TestUpdateTransaction_RejectsNonPositiveAmount() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))
	txnID := s.insertLedgerTxn(userID, accID, models.TxnDirectionExpense, decimal.NewFromInt(100), "update amount guard")

	for _, amount := range []decimal.Decimal{decimal.Zero, decimal.NewFromInt(-50)} {
		_, err := svc.UpdateTransaction(s.Ctx, userID, txnID, &models.TransactionReq{
			AccountID: accID,
			Direction: "expense",
			Amount:    amount,
			TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
		})
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr, "amount %s", amount)
		s.Equal(apperr.Validation, appErr.Kind)
		s.Equal("amount must be greater than zero", appErr.Message)
	}

	var tr models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&tr, txnID).Error)
	s.True(decimal.NewFromInt(100).Equal(tr.Amount), "amount must be unchanged, got %s", tr.Amount)
	s.assertBalance(accID, decimal.NewFromInt(900), "balance after rejected updates")
}

func (s *TransactionServiceTestSuite) TestTransfer_RejectsNonPositiveAmount() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	srcID := s.newNamedAccount(userID, "Transfer Guard Source", decimal.NewFromInt(500))
	dstID := s.newNamedAccount(userID, "Transfer Guard Destination", decimal.NewFromInt(100))

	tr, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID: srcID, DestinationID: dstID, Amount: decimal.NewFromInt(50), CreatedAt: today,
	})
	s.Require().NoError(err)

	for _, amount := range []decimal.Decimal{decimal.Zero, decimal.NewFromInt(-50)} {
		_, insertErr := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
			SourceID: srcID, DestinationID: dstID, Amount: amount, CreatedAt: today,
		})
		updateErr := svc.UpdateTransfer(s.Ctx, userID, tr.ID, &models.UpdateTransferReq{
			Amount: amount, CreatedAt: today,
		})
		for _, err := range []error{insertErr, updateErr} {
			var appErr *apperr.Error
			s.Require().ErrorAs(err, &appErr, "amount %s", amount)
			s.Equal(apperr.Validation, appErr.Kind)
			s.Equal("amount must be greater than zero", appErr.Message)
		}
	}

	var stored models.Transfer
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&stored, tr.ID).Error)
	s.True(decimal.NewFromInt(50).Equal(stored.Amount), "amount must be unchanged, got %s", stored.Amount)
	s.assertBalance(srcID, decimal.NewFromInt(450), "source after rejected transfers")
	s.assertBalance(dstID, decimal.NewFromInt(150), "destination after rejected transfers")
}

func (s *TransactionServiceTestSuite) TestTransactionTemplate_RejectsNonPositiveAmount() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newNamedAccount(userID, "Template Guard Account", decimal.NewFromInt(1000))
	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	direction := models.TxnDirectionExpense

	template := models.TransactionTemplate{
		Name:         "Rent",
		UserID:       userID,
		AccountID:    accID,
		TemplateType: "transaction",
		Direction:    &direction,
		Amount:       decimal.NewFromInt(300),
		Frequency:    "monthly",
		DayOfMonth:   nextRun.Day(),
		NextRunAt:    nextRun,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)

	for _, amount := range []decimal.Decimal{decimal.Zero, decimal.NewFromInt(-50)} {
		req := &models.TransactionTemplateReq{
			Name:         "Rent",
			TemplateType: "transaction",
			AccountID:    accID,
			Direction:    &direction,
			Amount:       amount,
			Frequency:    "monthly",
			NextRunAt:    nextRun,
			IsActive:     true,
		}
		_, insertErr := svc.InsertTransactionTemplate(s.Ctx, userID, req)
		_, updateErr := svc.UpdateTransactionTemplate(s.Ctx, userID, template.ID, req)
		for _, err := range []error{insertErr, updateErr} {
			var appErr *apperr.Error
			s.Require().ErrorAs(err, &appErr, "amount %s", amount)
			s.Equal(apperr.Validation, appErr.Kind)
			s.Equal("amount must be greater than zero", appErr.Message)
		}
	}

	var count int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.TransactionTemplate{}).
		Where("account_id = ?", accID).Count(&count).Error)
	s.Equal(int64(1), count, "no template should be created")

	var stored models.TransactionTemplate
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&stored, template.ID).Error)
	s.True(decimal.NewFromInt(300).Equal(stored.Amount), "amount must be unchanged, got %s", stored.Amount)
}

func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_RejectsNonPositiveAmount() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	srcID := s.newNamedAccount(userID, "Template Run Guard Source", decimal.NewFromInt(1000))
	dstID := s.newNamedAccount(userID, "Template Run Guard Destination", decimal.NewFromInt(100))
	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	direction := models.TxnDirectionExpense

	templates := []models.TransactionTemplate{
		{Name: "Zero rent", TemplateType: "transaction", Direction: &direction, Amount: decimal.Zero},
		{Name: "Negative rent", TemplateType: "transaction", Direction: &direction, Amount: decimal.NewFromInt(-50)},
		{Name: "Zero savings", TemplateType: "transfer", ToAccountID: &dstID, Amount: decimal.Zero},
		{Name: "Negative savings", TemplateType: "transfer", ToAccountID: &dstID, Amount: decimal.NewFromInt(-50)},
	}
	for _, template := range templates {
		template.UserID = userID
		template.AccountID = srcID
		template.Frequency = "monthly"
		template.DayOfMonth = nextRun.Day()
		template.NextRunAt = nextRun
		template.IsActive = true
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)

		err := svc.ExecuteTemplateEarly(s.Ctx, userID, template.ID)
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr, template.Name)
		s.Equal(apperr.Validation, appErr.Kind)
		s.Equal("amount must be greater than zero", appErr.Message)

		var stored models.TransactionTemplate
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&stored, template.ID).Error)
		s.Zero(stored.RunCount, "%s must not advance run_count", template.Name)
	}

	var txnCount int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id IN ? AND transaction_type <> ?", []int64{srcID, dstID}, models.TxnTypeOpening).
		Count(&txnCount).Error)
	s.Zero(txnCount)

	var transferCount int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transfer{}).
		Where("user_id = ?", userID).Count(&transferCount).Error)
	s.Zero(transferCount)
	s.assertBalance(srcID, decimal.NewFromInt(1000), "source balance after rejected runs")
	s.assertBalance(dstID, decimal.NewFromInt(100), "destination balance after rejected runs")
}

func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_TransferUsesCreditLimit() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	srcID := s.newGoalBackedOverdraftAccount(userID, decimal.NewFromInt(1000), decimal.NewFromInt(800))
	dstID := s.newNamedAccount(userID, "Template Limit Destination", decimal.Zero)

	intoGoalMoney := s.newTransferTemplate(userID, srcID, dstID, "Into goal money", decimal.NewFromInt(600))
	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, intoGoalMoney), "credit limit should take precedence over goal allocations")
	s.assertBalance(srcID, decimal.NewFromInt(400), "source balance after the first run")

	intoOverdraft := s.newTransferTemplate(userID, srcID, dstID, "Into overdraft", decimal.NewFromInt(800))
	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, intoOverdraft), "a run within the credit limit should go below zero")
	s.assertBalance(srcID, decimal.NewFromInt(-400), "source balance after the overdraft run")

	overLimit := s.newTransferTemplate(userID, srcID, dstID, "Over limit", decimal.NewFromInt(200))
	err := svc.ExecuteTemplateEarly(s.Ctx, userID, overLimit)
	var appErr *apperr.Error
	s.Require().ErrorAs(err, &appErr)
	s.Equal(apperr.Validation, appErr.Kind)
	s.Equal("insufficient funds: 100.00 over credit limit", appErr.Message)
	s.assertBalance(srcID, decimal.NewFromInt(-400), "source balance after the rejected run")
	s.assertBalance(dstID, decimal.NewFromInt(1400), "destination balance after the rejected run")
}

func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_TransferBlockedByGoalAllocation() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	srcID := s.newNamedAccount(userID, "Template Goal Source", decimal.NewFromInt(1000))
	dstID := s.newNamedAccount(userID, "Template Goal Destination", decimal.Zero)

	goalID, err := s.TC.App.SavingsService.InsertGoal(s.Ctx, userID, &models.SavingGoalReq{
		AccountID:    srcID,
		Name:         "Emergency Fund",
		TargetAmount: decimal.NewFromInt(5000),
	})
	s.Require().NoError(err)
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).
		Exec("UPDATE saving_goals SET current_amount = 800 WHERE id = ?", goalID).Error)

	templateID := s.newTransferTemplate(userID, srcID, dstID, "Into goal money", decimal.NewFromInt(500))
	err = svc.ExecuteTemplateEarly(s.Ctx, userID, templateID)
	var appErr *apperr.Error
	s.Require().ErrorAs(err, &appErr)
	s.Equal(apperr.Validation, appErr.Kind)
	s.Contains(appErr.Message, "insufficient free balance: 200.00 available")

	var transferCount int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transfer{}).
		Where("user_id = ?", userID).Count(&transferCount).Error)
	s.Zero(transferCount)
	s.assertBalance(srcID, decimal.NewFromInt(1000), "source balance after the rejected run")
}

func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_TransferFromLiability() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	debt := decimal.NewFromInt(5000)
	srcID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:           "Template Loan Source",
		AccountTypeID:  19,
		Type:           "loan",
		Subtype:        "personal",
		Classification: "liability",
		Balance:        &debt,
		OpenedAt:       time.Now().AddDate(0, 0, -30),
	})
	s.Require().NoError(err)
	dstID := s.newNamedAccount(userID, "Template Loan Destination", decimal.Zero)

	templateID := s.newTransferTemplate(userID, srcID, dstID, "Loan draw", decimal.NewFromInt(200))
	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, templateID), "a liability source has no balance floor, as with a manual transfer")
	s.assertBalance(srcID, decimal.NewFromInt(-5200), "liability balance after the run")
	s.assertBalance(dstID, decimal.NewFromInt(200), "destination balance after the run")
}

// Tests that snapshot end_balance values are correctly calculated
// and forward-filled when transactions are added
func (s *TransactionServiceTestSuite) TestInsertTransaction_SnapshotValuesCorrect() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account 10 days ago with initial balance of 10,000
	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Snapshot Test Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Transaction 1: Add income of 5,000 on day -8 (8 days ago)
	// Expected balance after: 10,000 + 5,000 = 15,000
	txn1Date := time.Now().AddDate(0, 0, -8)
	amt1 := decimal.NewFromInt(5000)
	desc1 := "Income 8 days ago"
	req1 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt1,
		TxnDate:     txn1Date,
		Description: &desc1,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// Transaction 2: Add expense of 2,000 on day -5 (5 days ago)
	// Expected balance after: 15,000 - 2,000 = 13,000
	txn2Date := time.Now().AddDate(0, 0, -5)
	amt2 := decimal.NewFromInt(2000)
	desc2 := "Expense 5 days ago"
	req2 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     txn2Date,
		Description: &desc2,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// Transaction 3: Add income of 3,000 on day -2 (2 days ago)
	// Expected balance after: 13,000 + 3,000 = 16,000
	txn3Date := time.Now().AddDate(0, 0, -2)
	amt3 := decimal.NewFromInt(3000)
	desc3 := "Income 2 days ago"
	req3 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt3,
		TxnDate:     txn3Date,
		Description: &desc3,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req3)
	s.Require().NoError(err)

	// Now verify snapshot values are correct for key dates
	openMidnight := openDate.UTC().Truncate(24 * time.Hour)
	txn1Midnight := txn1Date.UTC().Truncate(24 * time.Hour)
	txn2Midnight := txn2Date.UTC().Truncate(24 * time.Hour)
	txn3Midnight := txn3Date.UTC().Truncate(24 * time.Hour)
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	// Check snapshot on opening day (day -10): should be 10,000
	var snapshot1 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, openMidnight).
		First(&snapshot1).Error
	s.Require().NoError(err)
	s.True(initialBalance.Equal(snapshot1.EndBalance),
		"Opening day snapshot should be %s, got %s",
		initialBalance.String(), snapshot1.EndBalance.String())

	// Check snapshot on txn1 day (day -8): should be 15,000
	var snapshot2 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn1Midnight).
		First(&snapshot2).Error
	s.Require().NoError(err)
	expectedAfterTxn1 := initialBalance.Add(amt1)
	s.True(expectedAfterTxn1.Equal(snapshot2.EndBalance),
		"Day -8 snapshot should be %s, got %s",
		expectedAfterTxn1.String(), snapshot2.EndBalance.String())

	// Check snapshot on day -7 (between txn1 and txn2): should still be 15,000
	day7Midnight := txn1Midnight.AddDate(0, 0, 1)
	var snapshot3 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, day7Midnight).
		First(&snapshot3).Error
	s.Require().NoError(err)
	s.True(expectedAfterTxn1.Equal(snapshot3.EndBalance),
		"Day -7 snapshot (no txn) should be forward-filled to %s, got %s",
		expectedAfterTxn1.String(), snapshot3.EndBalance.String())

	// Check snapshot on txn2 day (day -5): should be 13,000
	var snapshot4 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshot4).Error
	s.Require().NoError(err)
	expectedAfterTxn2 := expectedAfterTxn1.Sub(amt2)
	s.True(expectedAfterTxn2.Equal(snapshot4.EndBalance),
		"Day -5 snapshot should be %s, got %s",
		expectedAfterTxn2.String(), snapshot4.EndBalance.String())

	// Check snapshot on txn3 day (day -2): should be 16,000
	var snapshot5 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshot5).Error
	s.Require().NoError(err)
	expectedAfterTxn3 := expectedAfterTxn2.Add(amt3)
	s.True(expectedAfterTxn3.Equal(snapshot5.EndBalance),
		"Day -2 snapshot should be %s, got %s",
		expectedAfterTxn3.String(), snapshot5.EndBalance.String())

	// Check snapshot today: should still be 16,000
	var snapshot6 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshot6).Error
	s.Require().NoError(err)
	s.True(expectedAfterTxn3.Equal(snapshot6.EndBalance),
		"Today's snapshot should be forward-filled to %s, got %s",
		expectedAfterTxn3.String(), snapshot6.EndBalance.String())
}

// Tests inserting an older transaction after newer transactions already exist,
// verifying backward updates work correctly
func (s *TransactionServiceTestSuite) TestInsertTransaction_BackfillBehavior() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account 10 days ago with initial balance of 10,000
	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Backfill Test Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Insert transaction on day -3 - expense of 2,000
	// Expected balance after: 8,000
	txn1Date := time.Now().AddDate(0, 0, -3)
	amt1 := decimal.NewFromInt(2000)
	desc1 := "Recent expense"
	req1 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt1,
		TxnDate:     txn1Date,
		Description: &desc1,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req1)
	s.Require().NoError(err)

	txn1Midnight := txn1Date.UTC().Truncate(24 * time.Hour)
	var snapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn1Midnight).
		First(&snapshotBefore).Error
	s.Require().NoError(err)
	expectedAfterTxn1 := initialBalance.Sub(amt1)
	s.True(expectedAfterTxn1.Equal(snapshotBefore.EndBalance),
		"Before backfill: day -3 should be %s, got %s",
		expectedAfterTxn1.String(), snapshotBefore.EndBalance.String())

	// Insert older transaction on day -7 - income of 5,000
	// This should backfill and update all snapshots from day -7 onwards
	// Day -10: 10,000 (opening)
	// Day -7: 10,000 + 5,000 = 15,000 (new transaction)
	// Day -3: 15,000 - 2,000 = 13,000 (existing transaction, should be recalculated)
	txn2Date := time.Now().AddDate(0, 0, -7)
	amt2 := decimal.NewFromInt(5000)
	desc2 := "Backdated income"
	req2 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt2,
		TxnDate:     txn2Date,
		Description: &desc2,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req2)
	s.Require().NoError(err)

	txn2Midnight := txn2Date.UTC().Truncate(24 * time.Hour)

	var snapshot2 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshot2).Error
	s.Require().NoError(err)
	expectedAfterTxn2 := initialBalance.Add(amt2)
	s.True(expectedAfterTxn2.Equal(snapshot2.EndBalance),
		"After backfill: day -7 should be %s, got %s",
		expectedAfterTxn2.String(), snapshot2.EndBalance.String())

	// Verify snapshot on day -3 was updated to 13,000 (not still 8,000)
	var snapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn1Midnight).
		First(&snapshotAfter).Error
	s.Require().NoError(err)
	expectedAfterBackfill := expectedAfterTxn2.Sub(amt1)
	s.True(expectedAfterBackfill.Equal(snapshotAfter.EndBalance),
		"After backfill: day -3 should be updated to %s, got %s",
		expectedAfterBackfill.String(), snapshotAfter.EndBalance.String())

	// Verify a day between the two transactions (day -5) was also updated
	day5Midnight := txn2Midnight.AddDate(0, 0, 2)
	var snapshot5 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, day5Midnight).
		First(&snapshot5).Error
	s.Require().NoError(err)
	s.True(expectedAfterTxn2.Equal(snapshot5.EndBalance),
		"Day -5 (between transactions) should be %s, got %s",
		expectedAfterTxn2.String(), snapshot5.EndBalance.String())

	// Verify today's snapshot is also updated correctly
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)
	var snapshotToday models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotToday).Error
	s.Require().NoError(err)
	s.True(expectedAfterBackfill.Equal(snapshotToday.EndBalance),
		"Today should reflect all transactions: %s, got %s",
		expectedAfterBackfill.String(), snapshotToday.EndBalance.String())
}

// Tests deleting a transaction on the current date
func (s *TransactionServiceTestSuite) TestDeleteTransaction_CurrentDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(10000)
	accReq := &models.AccountReq{
		Name:           "Delete Test Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       time.Now(),
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	amount := decimal.NewFromInt(3000)
	desc := "Expense to delete"
	req := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     time.Now(),
		Description: &desc,
	}
	txn, err := svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().NoError(err)

	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	var snapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotBefore).Error
	s.Require().NoError(err)
	expectedBefore := initialBalance.Sub(amount)
	s.True(expectedBefore.Equal(snapshotBefore.EndBalance),
		"Before delete: snapshot should be %s, got %s",
		expectedBefore.String(), snapshotBefore.EndBalance.String())

	// delete the transaction
	err = svc.DeleteTransaction(s.Ctx, userID, txn.ID)
	s.Require().NoError(err)

	// Verify transaction is soft-deleted
	var deletedTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Unscoped().
		Where("id = ?", txn.ID).
		First(&deletedTxn).Error
	s.Require().NoError(err)
	s.NotNil(deletedTxn.DeletedAt, "transaction should be soft-deleted")

	// Verify snapshot is back to initial balance of 10,000
	var snapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotAfter).Error
	s.Require().NoError(err)
	s.True(initialBalance.Equal(snapshotAfter.EndBalance),
		"After delete: snapshot should be back to %s, got %s",
		initialBalance.String(), snapshotAfter.EndBalance.String())
}

// Tests deleting a transaction in the past that sits between other transactions,
// verifying snapshots are recalculated
func (s *TransactionServiceTestSuite) TestDeleteTransaction_PastDateMiddle() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account 10 days ago with initial balance of 10,000
	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Delete Middle Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Insert 3 transactions at different dates
	// Transaction 1: Day -8, income of 5,000 -> balance = 15,000
	txn1Date := time.Now().AddDate(0, 0, -8)
	amt1 := decimal.NewFromInt(5000)
	desc1 := "Income day -8"
	req1 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt1,
		TxnDate:     txn1Date,
		Description: &desc1,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// Transaction 2: Day -5, expense of 2,000 -> balance = 13,000
	txn2Date := time.Now().AddDate(0, 0, -5)
	amt2 := decimal.NewFromInt(2000)
	desc2 := "Expense day -5 (to delete)"
	req2 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     txn2Date,
		Description: &desc2,
	}
	txn2, err := svc.InsertTransaction(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// Transaction 3: Day -2, income of 3,000 -> balance = 16,000
	txn3Date := time.Now().AddDate(0, 0, -2)
	amt3 := decimal.NewFromInt(3000)
	desc3 := "Income day -2"
	req3 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt3,
		TxnDate:     txn3Date,
		Description: &desc3,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req3)
	s.Require().NoError(err)

	// Verify snapshots before deletion
	txn1Midnight := txn1Date.UTC().Truncate(24 * time.Hour)
	txn2Midnight := txn2Date.UTC().Truncate(24 * time.Hour)
	txn3Midnight := txn3Date.UTC().Truncate(24 * time.Hour)
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	// Before delete: verify day -5 snapshot is 13,000
	var snapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotBefore).Error
	s.Require().NoError(err)
	expectedBeforeDelete := initialBalance.Add(amt1).Sub(amt2)
	s.True(expectedBeforeDelete.Equal(snapshotBefore.EndBalance),
		"Before delete: day -5 should be %s, got %s",
		expectedBeforeDelete.String(), snapshotBefore.EndBalance.String())

	// Before delete: verify day -2 snapshot is 16,000
	var snapshot3Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshot3Before).Error
	s.Require().NoError(err)
	expectedDay2Before := expectedBeforeDelete.Add(amt3)
	s.True(expectedDay2Before.Equal(snapshot3Before.EndBalance),
		"Before delete: day -2 should be %s, got %s",
		expectedDay2Before.String(), snapshot3Before.EndBalance.String())

	// Delete the middle transaction (day -5)
	err = svc.DeleteTransaction(s.Ctx, userID, txn2.ID)
	s.Require().NoError(err)

	// Verify transaction 2 is soft-deleted
	var deletedTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Unscoped().
		Where("id = ?", txn2.ID).
		First(&deletedTxn).Error
	s.Require().NoError(err)
	s.NotNil(deletedTxn.DeletedAt)

	// After delete: verify day -5 snapshot is now 15,000
	var snapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotAfter).Error
	s.Require().NoError(err)
	expectedAfterDelete := initialBalance.Add(amt1)
	s.True(expectedAfterDelete.Equal(snapshotAfter.EndBalance),
		"After delete: day -5 should be %s, got %s",
		expectedAfterDelete.String(), snapshotAfter.EndBalance.String())

	// Verify day -2 snapshot was also updated to 18,000
	var snapshot3After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshot3After).Error
	s.Require().NoError(err)
	expectedDay2After := expectedAfterDelete.Add(amt3)
	s.True(expectedDay2After.Equal(snapshot3After.EndBalance),
		"After delete: day -2 should be updated to %s, got %s",
		expectedDay2After.String(), snapshot3After.EndBalance.String())

	// Verify today's snapshot is also updated to 18,000
	var snapshotToday models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotToday).Error
	s.Require().NoError(err)
	s.True(expectedDay2After.Equal(snapshotToday.EndBalance),
		"After delete: today should be %s, got %s",
		expectedDay2After.String(), snapshotToday.EndBalance.String())

	// Verify day -8 snapshot remains unchanged at 15,000 (transaction before deleted one)
	var snapshot1After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn1Midnight).
		First(&snapshot1After).Error
	s.Require().NoError(err)
	s.True(expectedAfterDelete.Equal(snapshot1After.EndBalance),
		"After delete: day -8 should remain %s, got %s",
		expectedAfterDelete.String(), snapshot1After.EndBalance.String())
}

// Tests updating a transaction's amount while keeping it on the same date,
// verifying snapshots recalculate correctly
func (s *TransactionServiceTestSuite) TestUpdateTransaction_SameDateAmountChange() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account 10 days ago with initial balance of 10,000
	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Update Test Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Insert 3 transactions
	// Transaction 1: Day -8, income of 5,000 -> balance = 15,000
	txn1Date := time.Now().AddDate(0, 0, -8)
	amt1 := decimal.NewFromInt(5000)
	desc1 := "Income day -8"
	req1 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt1,
		TxnDate:     txn1Date,
		Description: &desc1,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// Transaction 2: Day -5, expense of 2,000 -> balance = 13,000
	txn2Date := time.Now().AddDate(0, 0, -5)
	amt2 := decimal.NewFromInt(2000)
	desc2 := "Expense day -5 (to update)"
	req2 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     txn2Date,
		Description: &desc2,
	}
	txn2, err := svc.InsertTransaction(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// Transaction 3: Day -2, income of 3,000 -> balance = 16,000
	txn3Date := time.Now().AddDate(0, 0, -2)
	amt3 := decimal.NewFromInt(3000)
	desc3 := "Income day -2"
	req3 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt3,
		TxnDate:     txn3Date,
		Description: &desc3,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req3)
	s.Require().NoError(err)

	// Verify snapshots before update
	txn2Midnight := txn2Date.UTC().Truncate(24 * time.Hour)
	txn3Midnight := txn3Date.UTC().Truncate(24 * time.Hour)
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	// Before update: day -5 should be 13,000
	var snapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotBefore).Error
	s.Require().NoError(err)
	expectedBefore := initialBalance.Add(amt1).Sub(amt2)
	s.True(expectedBefore.Equal(snapshotBefore.EndBalance),
		"Before update: day -5 should be %s, got %s",
		expectedBefore.String(), snapshotBefore.EndBalance.String())

	// Before update: day -2 should be 16,000
	var snapshot3Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshot3Before).Error
	s.Require().NoError(err)
	expectedDay2Before := expectedBefore.Add(amt3)
	s.True(expectedDay2Before.Equal(snapshot3Before.EndBalance),
		"Before update: day -2 should be %s, got %s",
		expectedDay2Before.String(), snapshot3Before.EndBalance.String())

	// update transaction 2: change amount from 2,000 to 4,000 (still expense, same date)
	newAmt2 := decimal.NewFromInt(4000)
	newDesc2 := "Updated expense day -5"
	updateReq := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      newAmt2,
		TxnDate:     txn2Date,
		Description: &newDesc2,
	}
	_, err = svc.UpdateTransaction(s.Ctx, userID, txn2.ID, updateReq)
	s.Require().NoError(err)

	// Verify transaction was updated
	var updatedTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", txn2.ID).
		First(&updatedTxn).Error
	s.Require().NoError(err)
	s.True(newAmt2.Equal(updatedTxn.Amount),
		"Transaction amount should be updated to %s", newAmt2.String())
	s.Equal(newDesc2, *updatedTxn.Description)

	// After update: day -5 snapshot should be 11,000 (15,000 - 4,000)
	var snapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotAfter).Error
	s.Require().NoError(err)
	expectedAfter := initialBalance.Add(amt1).Sub(newAmt2)
	s.True(expectedAfter.Equal(snapshotAfter.EndBalance),
		"After update: day -5 should be %s, got %s",
		expectedAfter.String(), snapshotAfter.EndBalance.String())

	// Verify day -2 snapshot was updated to 14,000 (11,000 + 3,000) not 16,000
	var snapshot3After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshot3After).Error
	s.Require().NoError(err)
	expectedDay2After := expectedAfter.Add(amt3)
	s.True(expectedDay2After.Equal(snapshot3After.EndBalance),
		"After update: day -2 should be updated to %s, got %s",
		expectedDay2After.String(), snapshot3After.EndBalance.String())

	// Verify today's snapshot is also updated to 14,000
	var snapshotToday models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotToday).Error
	s.Require().NoError(err)
	s.True(expectedDay2After.Equal(snapshotToday.EndBalance),
		"After update: today should be %s, got %s",
		expectedDay2After.String(), snapshotToday.EndBalance.String())
}

// Tests moving a transaction to a later date and verifying that old date snapshots
// revert and new date gets the transaction
func (s *TransactionServiceTestSuite) TestUpdateTransaction_ChangeDateToLater() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account 10 days ago with initial balance of 10,000
	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Date Change Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Insert 3 transactions
	// Transaction 1: Day -8, income of 5,000 -> balance becomes 15,000
	txn1Date := time.Now().AddDate(0, 0, -8)
	amt1 := decimal.NewFromInt(5000)
	desc1 := "Income day -8"
	req1 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt1,
		TxnDate:     txn1Date,
		Description: &desc1,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// Transaction 2: Day -5, expense of 2,000 -> balance becomes 13,000
	txn2Date := time.Now().AddDate(0, 0, -5)
	amt2 := decimal.NewFromInt(2000)
	desc2 := "Expense to move"
	req2 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     txn2Date,
		Description: &desc2,
	}
	txn2, err := svc.InsertTransaction(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// Transaction 3: Day -3, income of 3,000 -> balance becomes 16,000
	txn3Date := time.Now().AddDate(0, 0, -3)
	amt3 := decimal.NewFromInt(3000)
	desc3 := "Income day -3"
	req3 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt3,
		TxnDate:     txn3Date,
		Description: &desc3,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req3)
	s.Require().NoError(err)

	// Before update: verify timeline is 10k -> 15k -> 13k -> 16k
	txn2Midnight := txn2Date.UTC().Truncate(24 * time.Hour)
	txn3Midnight := txn3Date.UTC().Truncate(24 * time.Hour)

	var snapshotDay5Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotDay5Before).Error
	s.Require().NoError(err)
	expectedDay5Before := initialBalance.Add(amt1).Sub(amt2)
	s.True(expectedDay5Before.Equal(snapshotDay5Before.EndBalance),
		"Before update: day -5 should be %s", expectedDay5Before.String())

	var snapshotDay3Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshotDay3Before).Error
	s.Require().NoError(err)
	expectedDay3Before := expectedDay5Before.Add(amt3)
	s.True(expectedDay3Before.Equal(snapshotDay3Before.EndBalance),
		"Before update: day -3 should be %s", expectedDay3Before.String())

	// Move transaction 2 from day -5 to day -2 (later)
	newTxn2Date := time.Now().AddDate(0, 0, -2)
	updateReq := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     newTxn2Date,
		Description: &desc2,
	}
	_, err = svc.UpdateTransaction(s.Ctx, userID, txn2.ID, updateReq)
	s.Require().NoError(err)

	// Verify transaction date was updated
	var updatedTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", txn2.ID).
		First(&updatedTxn).Error
	s.Require().NoError(err)
	newTxn2Midnight := newTxn2Date.UTC().Truncate(24 * time.Hour)
	s.Equal(newTxn2Midnight, updatedTxn.TxnDate.UTC().Truncate(24*time.Hour))

	// After update: verify snapshots
	// New timeline: 10k -> 15k (day -8) -> 15k (day -5, no txn) -> 18k (day -3, +3k) -> 16k (day -2, -2k)

	// Day -5: should now be 15,000 (no longer has the -2k expense)
	var snapshotDay5After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotDay5After).Error
	s.Require().NoError(err)
	expectedDay5After := initialBalance.Add(amt1)
	s.True(expectedDay5After.Equal(snapshotDay5After.EndBalance),
		"After update: day -5 should revert to %s, got %s",
		expectedDay5After.String(), snapshotDay5After.EndBalance.String())

	// Day -3: should be 18,000 (15,000 + 3,000, expense moved away)
	var snapshotDay3After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshotDay3After).Error
	s.Require().NoError(err)
	expectedDay3After := expectedDay5After.Add(amt3)
	s.True(expectedDay3After.Equal(snapshotDay3After.EndBalance),
		"After update: day -3 should be %s, got %s",
		expectedDay3After.String(), snapshotDay3After.EndBalance.String())

	// Day -2 (new date): should be 16,000 (18,000 - 2,000)
	var snapshotDay2After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, newTxn2Midnight).
		First(&snapshotDay2After).Error
	s.Require().NoError(err)
	expectedDay2After := expectedDay3After.Sub(amt2)
	s.True(expectedDay2After.Equal(snapshotDay2After.EndBalance),
		"After update: day -2 (new date) should be %s, got %s",
		expectedDay2After.String(), snapshotDay2After.EndBalance.String())

	// Today: should be 16,000 (forward-filled from day -2)
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)
	var snapshotToday models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotToday).Error
	s.Require().NoError(err)
	s.True(expectedDay2After.Equal(snapshotToday.EndBalance),
		"After update: today should be %s, got %s",
		expectedDay2After.String(), snapshotToday.EndBalance.String())
}

// Tests moving a transaction to an earlier date and verifying that snapshots shift backwards correctly
func (s *TransactionServiceTestSuite) TestUpdateTransaction_ChangeDateToEarlier() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account 10 days ago with initial balance of 10,000
	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Date Earlier Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Insert 3 transactions
	// Transaction 1: Day -8, income of 5,000 -> balance becomes 15,000
	txn1Date := time.Now().AddDate(0, 0, -8)
	amt1 := decimal.NewFromInt(5000)
	desc1 := "Income day -8"
	req1 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt1,
		TxnDate:     txn1Date,
		Description: &desc1,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// Transaction 2: Day -5, expense of 2,000 -> balance becomes 13,000
	txn2Date := time.Now().AddDate(0, 0, -5)
	amt2 := decimal.NewFromInt(2000)
	desc2 := "Expense to move earlier"
	req2 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     txn2Date,
		Description: &desc2,
	}
	txn2, err := svc.InsertTransaction(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// Transaction 3: Day -3, income of 3,000 -> balance becomes 16,000
	txn3Date := time.Now().AddDate(0, 0, -3)
	amt3 := decimal.NewFromInt(3000)
	desc3 := "Income day -3"
	req3 := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amt3,
		TxnDate:     txn3Date,
		Description: &desc3,
	}
	_, err = svc.InsertTransaction(s.Ctx, userID, req3)
	s.Require().NoError(err)

	// Before update: verify timeline is 10k -> 15k -> 13k -> 16k
	txn2Midnight := txn2Date.UTC().Truncate(24 * time.Hour)

	var snapshotDay5Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotDay5Before).Error
	s.Require().NoError(err)
	expectedDay5Before := initialBalance.Add(amt1).Sub(amt2)
	s.True(expectedDay5Before.Equal(snapshotDay5Before.EndBalance),
		"Before update: day -5 should be %s", expectedDay5Before.String())

	// Move transaction 2 from day -5 to day -7 (earlier, between day -8 and day -5)
	newTxn2Date := time.Now().AddDate(0, 0, -7)
	updateReq := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amt2,
		TxnDate:     newTxn2Date,
		Description: &desc2,
	}
	_, err = svc.UpdateTransaction(s.Ctx, userID, txn2.ID, updateReq)
	s.Require().NoError(err)

	// Verify transaction date was updated
	var updatedTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", txn2.ID).
		First(&updatedTxn).Error
	s.Require().NoError(err)
	newTxn2Midnight := newTxn2Date.UTC().Truncate(24 * time.Hour)
	s.Equal(newTxn2Midnight, updatedTxn.TxnDate.UTC().Truncate(24*time.Hour))

	// After update: verify snapshots
	// New timeline: 10k -> 15k (day -8) -> 13k (day -7, -2k) -> 13k (day -5, no txn) -> 16k (day -3, +3k)

	txn1Midnight := txn1Date.UTC().Truncate(24 * time.Hour)
	txn3Midnight := txn3Date.UTC().Truncate(24 * time.Hour)

	// Day -8: should still be 15,000 (unchanged)
	var snapshotDay8After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn1Midnight).
		First(&snapshotDay8After).Error
	s.Require().NoError(err)
	expectedDay8After := initialBalance.Add(amt1)
	s.True(expectedDay8After.Equal(snapshotDay8After.EndBalance),
		"After update: day -8 should remain %s, got %s",
		expectedDay8After.String(), snapshotDay8After.EndBalance.String())

	// Day -7 (new date): should be 13,000 (15,000 - 2,000)
	var snapshotDay7After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, newTxn2Midnight).
		First(&snapshotDay7After).Error
	s.Require().NoError(err)
	expectedDay7After := expectedDay8After.Sub(amt2)
	s.True(expectedDay7After.Equal(snapshotDay7After.EndBalance),
		"After update: day -7 (new date) should be %s, got %s",
		expectedDay7After.String(), snapshotDay7After.EndBalance.String())

	// Day -5 (old date): should be 13,000 (forward-filled, no transaction here anymore)
	var snapshotDay5After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn2Midnight).
		First(&snapshotDay5After).Error
	s.Require().NoError(err)
	s.True(expectedDay7After.Equal(snapshotDay5After.EndBalance),
		"After update: day -5 should be forward-filled to %s, got %s",
		expectedDay7After.String(), snapshotDay5After.EndBalance.String())

	// Day -3: should be 16,000 (13,000 + 3,000)
	var snapshotDay3After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txn3Midnight).
		First(&snapshotDay3After).Error
	s.Require().NoError(err)
	expectedDay3After := expectedDay7After.Add(amt3)
	s.True(expectedDay3After.Equal(snapshotDay3After.EndBalance),
		"After update: day -3 should be %s, got %s",
		expectedDay3After.String(), snapshotDay3After.EndBalance.String())

	// Today: should be 16,000 (forward-filled)
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)
	var snapshotToday models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotToday).Error
	s.Require().NoError(err)
	s.True(expectedDay3After.Equal(snapshotToday.EndBalance),
		"After update: today should be %s, got %s",
		expectedDay3After.String(), snapshotToday.EndBalance.String())
}

// Tests changing transaction type from expense to income and verifying
// that balance columns flip correctly
func (s *TransactionServiceTestSuite) TestUpdateTransaction_ChangeType() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create account 10 days ago with initial balance of 10,000
	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(10000)

	accReq := &models.AccountReq{
		Name:           "Type Change Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       openDate,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Insert transaction as expense on day -5
	txnDate := time.Now().AddDate(0, 0, -5)
	amount := decimal.NewFromInt(3000)
	desc := "Transaction to flip"
	req := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     txnDate,
		Description: &desc,
	}
	txn, err := svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().NoError(err)

	txnMidnight := txnDate.UTC().Truncate(24 * time.Hour)

	// Before update: verify it's an expense with cash_outflows = 3,000

	// Before update: snapshot should be 7,000 (10,000 - 3,000)
	var snapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txnMidnight).
		First(&snapshotBefore).Error
	s.Require().NoError(err)
	expectedBefore := initialBalance.Sub(amount)
	s.True(expectedBefore.Equal(snapshotBefore.EndBalance),
		"Before update: snapshot should be %s, got %s",
		expectedBefore.String(), snapshotBefore.EndBalance.String())

	// Change from expense to income (flip the type)
	updateReq := &models.TransactionReq{
		AccountID:   accID,
		Direction:   "income",
		Amount:      amount,
		TxnDate:     txnDate,
		Description: &desc,
	}
	_, err = svc.UpdateTransaction(s.Ctx, userID, txn.ID, updateReq)
	s.Require().NoError(err)

	// Verify transaction type was updated
	var updatedTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", txn.ID).
		First(&updatedTxn).Error
	s.Require().NoError(err)
	s.Equal(models.TxnDirectionIncome, updatedTxn.Direction)

	// After update: snapshot should be 13,000 (10,000 + 3,000)
	var snapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, txnMidnight).
		First(&snapshotAfter).Error
	s.Require().NoError(err)
	expectedAfter := initialBalance.Add(amount)
	s.True(expectedAfter.Equal(snapshotAfter.EndBalance),
		"After update: snapshot should be %s, got %s",
		expectedAfter.String(), snapshotAfter.EndBalance.String())

	// Verify today's snapshot is also updated to 13,000
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)
	var snapshotToday models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshotToday).Error
	s.Require().NoError(err)
	s.True(expectedAfter.Equal(snapshotToday.EndBalance),
		"After update: today should be %s, got %s",
		expectedAfter.String(), snapshotToday.EndBalance.String())
}

// TestInsertTransfer_CurrentDate tests creating a transfer today between two accounts
func (s *TransactionServiceTestSuite) TestInsertTransfer_CurrentDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create source account with balance of 20,000
	srcBalance := decimal.NewFromInt(20000)
	sourceReq := &models.AccountReq{
		Name:           "Source Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &srcBalance,
		OpenedAt:       time.Now(),
	}
	sourceID, err := accSvc.InsertAccount(s.Ctx, userID, sourceReq)
	s.Require().NoError(err)

	// Create destination account with balance of 5,000
	destBalance := decimal.NewFromInt(5000)
	destReq := &models.AccountReq{
		Name:           "Destination Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &destBalance,
		OpenedAt:       time.Now(),
	}
	destID, err := accSvc.InsertAccount(s.Ctx, userID, destReq)
	s.Require().NoError(err)

	// Transfer 3,000 from source to destination
	transferAmount := decimal.NewFromInt(3000)
	notes := "Test transfer"
	transferReq := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        transferAmount,
		Notes:         &notes,
		CreatedAt:     time.Now(),
	}

	tr, err := svc.InsertTransfer(s.Ctx, userID, transferReq)
	s.Require().NoError(err)
	s.Positive(tr.ID)

	// Verify transfer was created
	var transfer models.Transfer
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", tr.ID).
		First(&transfer).Error
	s.Require().NoError(err)
	s.Equal(userID, transfer.UserID)
	s.True(transferAmount.Equal(transfer.Amount))
	s.Equal(models.TransferStatusSuccess, transfer.Status)

	// Verify two transactions were created (outflow and inflow)
	var outflowTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ? AND transaction_type = ?", transfer.TransactionOutflowID, models.TxnTypeTransfer).
		First(&outflowTxn).Error
	s.Require().NoError(err)
	s.Equal(sourceID, outflowTxn.AccountID)
	s.Equal(models.TxnDirectionExpense, outflowTxn.Direction)
	s.True(transferAmount.Equal(outflowTxn.Amount))

	var inflowTxn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ? AND transaction_type = ?", transfer.TransactionInflowID, models.TxnTypeTransfer).
		First(&inflowTxn).Error
	s.Require().NoError(err)
	s.Equal(destID, inflowTxn.AccountID)
	s.Equal(models.TxnDirectionIncome, inflowTxn.Direction)
	s.True(transferAmount.Equal(inflowTxn.Amount))

	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	// Verify source account snapshot: 20,000 - 3,000 = 17,000
	var sourceSnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, todayMidnight).
		First(&sourceSnapshot).Error
	s.Require().NoError(err)
	expectedSourceBalance := srcBalance.Sub(transferAmount)
	s.True(expectedSourceBalance.Equal(sourceSnapshot.EndBalance),
		"Source snapshot should be %s, got %s",
		expectedSourceBalance.String(), sourceSnapshot.EndBalance.String())

	// Verify destination account snapshot: 5,000 + 3,000 = 8,000
	var destSnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, todayMidnight).
		First(&destSnapshot).Error
	s.Require().NoError(err)
	expectedDestBalance := destBalance.Add(transferAmount)
	s.True(expectedDestBalance.Equal(destSnapshot.EndBalance),
		"Destination snapshot should be %s, got %s",
		expectedDestBalance.String(), destSnapshot.EndBalance.String())
}

// Tests creating a transfer in the past and verifying
// that snapshots are created for both accounts from transfer date to today
func (s *TransactionServiceTestSuite) TestInsertTransfer_PastDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create accounts 10 days ago
	openDate := time.Now().AddDate(0, 0, -10)

	// Source account with balance of 30,000
	srcBalance := decimal.NewFromInt(30000)
	sourceReq := &models.AccountReq{
		Name:           "Source Account Past",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &srcBalance,
		OpenedAt:       openDate,
	}
	sourceID, err := accSvc.InsertAccount(s.Ctx, userID, sourceReq)
	s.Require().NoError(err)

	// Destination account with balance of 10,000
	destBalance := decimal.NewFromInt(10000)
	destReq := &models.AccountReq{
		Name:           "Destination Account Past",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &destBalance,
		OpenedAt:       openDate,
	}
	destID, err := accSvc.InsertAccount(s.Ctx, userID, destReq)
	s.Require().NoError(err)

	// Create transfer 5 days in the past
	transferDaysAgo := 5
	transferDate := time.Now().AddDate(0, 0, -transferDaysAgo)
	transferAmount := decimal.NewFromInt(4000)
	notes := "Past transfer"

	transferReq := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        transferAmount,
		Notes:         &notes,
		CreatedAt:     transferDate,
	}

	tr, err := svc.InsertTransfer(s.Ctx, userID, transferReq)
	s.Require().NoError(err)
	s.Positive(tr.ID)

	// Verify transfer was created
	var transfer models.Transfer
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", tr.ID).
		First(&transfer).Error
	s.Require().NoError(err)

	transferMidnight := transferDate.UTC().Truncate(24 * time.Hour)
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	// Verify snapshots exist for source account from transfer date to today
	var sourceSnapshots []models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of >= ? AND as_of <= ?",
			sourceID, transferMidnight, todayMidnight).
		Order("as_of ASC").
		Find(&sourceSnapshots).Error
	s.Require().NoError(err)

	expectedSnapshotCount := transferDaysAgo + 1
	s.Len(sourceSnapshots, expectedSnapshotCount,
		"source should have %d snapshots from transfer date to today", expectedSnapshotCount)

	// Verify snapshots exist for destination account from transfer date to today
	var destSnapshots []models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of >= ? AND as_of <= ?",
			destID, transferMidnight, todayMidnight).
		Order("as_of ASC").
		Find(&destSnapshots).Error
	s.Require().NoError(err)

	s.Len(destSnapshots, expectedSnapshotCount,
		"dest should have %d snapshots from transfer date to today", expectedSnapshotCount)

	// Verify snapshot values on transfer date
	var sourceSnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transferMidnight).
		First(&sourceSnapshot).Error
	s.Require().NoError(err)
	expectedSourceBalance := srcBalance.Sub(transferAmount)
	s.True(expectedSourceBalance.Equal(sourceSnapshot.EndBalance),
		"source snapshot on transfer date should be %s, got %s",
		expectedSourceBalance.String(), sourceSnapshot.EndBalance.String())

	var destSnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transferMidnight).
		First(&destSnapshot).Error
	s.Require().NoError(err)
	expectedDestBalance := destBalance.Add(transferAmount)
	s.True(expectedDestBalance.Equal(destSnapshot.EndBalance),
		"dest snapshot on transfer date should be %s, got %s",
		expectedDestBalance.String(), destSnapshot.EndBalance.String())

	// Verify today's snapshots are forward-filled correctly
	var sourceTodaySnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, todayMidnight).
		First(&sourceTodaySnapshot).Error
	s.Require().NoError(err)
	s.True(expectedSourceBalance.Equal(sourceTodaySnapshot.EndBalance),
		"source snapshot today should be forward-filled to %s, got %s",
		expectedSourceBalance.String(), sourceTodaySnapshot.EndBalance.String())

	var destTodaySnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, todayMidnight).
		First(&destTodaySnapshot).Error
	s.Require().NoError(err)
	s.True(expectedDestBalance.Equal(destTodaySnapshot.EndBalance),
		"dest snapshot today should be forward-filled to %s, got %s",
		expectedDestBalance.String(), destTodaySnapshot.EndBalance.String())
}

// Tests inserting an older transfer after newer transfers already exist,
// verifying snapshots backfill correctly
func (s *TransactionServiceTestSuite) TestInsertTransfer_BetweenMultipleTransfers() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create accounts 10 days ago
	openDate := time.Now().AddDate(0, 0, -10)

	// Source account with balance of 50,000
	srcBalance := decimal.NewFromInt(50000)
	sourceReq := &models.AccountReq{
		Name:           "Source Backfill",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &srcBalance,
		OpenedAt:       openDate,
	}
	sourceID, err := accSvc.InsertAccount(s.Ctx, userID, sourceReq)
	s.Require().NoError(err)

	// Destination account with balance of 10,000
	destBalance := decimal.NewFromInt(10000)
	destReq := &models.AccountReq{
		Name:           "Dest Backfill",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &destBalance,
		OpenedAt:       openDate,
	}
	destID, err := accSvc.InsertAccount(s.Ctx, userID, destReq)
	s.Require().NoError(err)

	// Insert first transfer on day -3 (3 days ago) - transfer 5,000
	transfer1Date := time.Now().AddDate(0, 0, -3)
	amt1 := decimal.NewFromInt(5000)
	notes1 := "First transfer"

	req1 := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        amt1,
		Notes:         &notes1,
		CreatedAt:     transfer1Date,
	}
	_, err = svc.InsertTransfer(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// After first transfer: source = 45,000, dest = 15,000
	transfer1Midnight := transfer1Date.UTC().Truncate(24 * time.Hour)

	var sourceSnapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transfer1Midnight).
		First(&sourceSnapshotBefore).Error
	s.Require().NoError(err)
	expectedSourceBefore := srcBalance.Sub(amt1)
	s.True(expectedSourceBefore.Equal(sourceSnapshotBefore.EndBalance),
		"Before backfill: source on day -3 should be %s", expectedSourceBefore.String())

	var destSnapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transfer1Midnight).
		First(&destSnapshotBefore).Error
	s.Require().NoError(err)
	expectedDestBefore := destBalance.Add(amt1)
	s.True(expectedDestBefore.Equal(destSnapshotBefore.EndBalance),
		"Before backfill: dest on day -3 should be %s", expectedDestBefore.String())

	// Insert older transfer on day -6 (6 days ago) - transfer 3,000
	// This should trigger backfill and update all snapshots from day -6 forward
	transfer2Date := time.Now().AddDate(0, 0, -6)
	amt2 := decimal.NewFromInt(3000)
	notes2 := "Backdated transfer"

	req2 := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        amt2,
		Notes:         &notes2,
		CreatedAt:     transfer2Date,
	}
	_, err = svc.InsertTransfer(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// After backfill, the timeline should be:
	// Day -10 (opening): source = 50k, dest = 10k
	// Day -6: source = 47k (50k - 3k), dest = 13k (10k + 3k)
	// Day -3: source = 42k (47k - 5k), dest = 18k (13k + 5k)
	// Today: source = 42k, dest = 18k

	transfer2Midnight := transfer2Date.UTC().Truncate(24 * time.Hour)

	// Verify snapshot on day -6
	var sourceSnapshot6 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transfer2Midnight).
		First(&sourceSnapshot6).Error
	s.Require().NoError(err)
	expectedSource6 := srcBalance.Sub(amt2)
	s.True(expectedSource6.Equal(sourceSnapshot6.EndBalance),
		"After backfill: source on day -6 should be %s, got %s",
		expectedSource6.String(), sourceSnapshot6.EndBalance.String())

	var destSnapshot6 models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transfer2Midnight).
		First(&destSnapshot6).Error
	s.Require().NoError(err)
	expectedDest6 := destBalance.Add(amt2)
	s.True(expectedDest6.Equal(destSnapshot6.EndBalance),
		"After backfill: dest on day -6 should be %s, got %s",
		expectedDest6.String(), destSnapshot6.EndBalance.String())

	// Verify snapshot on day -3 was updated (not 45k/15k anymore)
	var sourceSnapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transfer1Midnight).
		First(&sourceSnapshotAfter).Error
	s.Require().NoError(err)
	expectedSource3 := expectedSource6.Sub(amt1)
	s.True(expectedSource3.Equal(sourceSnapshotAfter.EndBalance),
		"After backfill: source on day -3 should be updated to %s, got %s",
		expectedSource3.String(), sourceSnapshotAfter.EndBalance.String())

	var destSnapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transfer1Midnight).
		First(&destSnapshotAfter).Error
	s.Require().NoError(err)
	expectedDest3 := expectedDest6.Add(amt1) // 13,000 + 5,000 = 18,000
	s.True(expectedDest3.Equal(destSnapshotAfter.EndBalance),
		"After backfill: dest on day -3 should be updated to %s, got %s",
		expectedDest3.String(), destSnapshotAfter.EndBalance.String())

	// Verify today's snapshots reflect all transfers
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	var sourceTodaySnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, todayMidnight).
		First(&sourceTodaySnapshot).Error
	s.Require().NoError(err)
	s.True(expectedSource3.Equal(sourceTodaySnapshot.EndBalance),
		"Today: source should be %s, got %s",
		expectedSource3.String(), sourceTodaySnapshot.EndBalance.String())

	var destTodaySnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, todayMidnight).
		First(&destTodaySnapshot).Error
	s.Require().NoError(err)
	s.True(expectedDest3.Equal(destTodaySnapshot.EndBalance),
		"Today: dest should be %s, got %s",
		expectedDest3.String(), destTodaySnapshot.EndBalance.String())
}

// Tests multiple transfers on the same day
// and verifying that balances accumulate correctly
func (s *TransactionServiceTestSuite) TestInsertTransfer_SameDay() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create three accounts
	openDate := time.Now().AddDate(0, 0, -5)

	// Account A with balance of 100,000
	balanceA := decimal.NewFromInt(100000)
	reqA := &models.AccountReq{
		Name:           "Account A",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &balanceA,
		OpenedAt:       openDate,
	}
	accountAID, err := accSvc.InsertAccount(s.Ctx, userID, reqA)
	s.Require().NoError(err)

	// Account B with balance of 20,000
	balanceB := decimal.NewFromInt(20000)
	reqB := &models.AccountReq{
		Name:           "Account B",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &balanceB,
		OpenedAt:       openDate,
	}
	accountBID, err := accSvc.InsertAccount(s.Ctx, userID, reqB)
	s.Require().NoError(err)

	// Account C with balance of 5,000
	balanceC := decimal.NewFromInt(5000)
	reqC := &models.AccountReq{
		Name:           "Account C",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &balanceC,
		OpenedAt:       openDate,
	}
	accountCID, err := accSvc.InsertAccount(s.Ctx, userID, reqC)
	s.Require().NoError(err)

	// Create multiple transfers on the same day (day -2)
	transferDate := time.Now().AddDate(0, 0, -2)

	// Transfer 1: A -> B (10,000)
	amt1 := decimal.NewFromInt(10000)
	notes1 := "Transfer 1: A to B"
	req1 := &models.TransferReq{
		SourceID:      accountAID,
		DestinationID: accountBID,
		Amount:        amt1,
		Notes:         &notes1,
		CreatedAt:     transferDate,
	}
	_, err = svc.InsertTransfer(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// Transfer 2: A -> C (15,000)
	amt2 := decimal.NewFromInt(15000)
	notes2 := "Transfer 2: A to C"
	req2 := &models.TransferReq{
		SourceID:      accountAID,
		DestinationID: accountCID,
		Amount:        amt2,
		Notes:         &notes2,
		CreatedAt:     transferDate,
	}
	_, err = svc.InsertTransfer(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// Transfer 3: B -> C (5,000)
	amt3 := decimal.NewFromInt(5000)
	notes3 := "Transfer 3: B to C"
	req3 := &models.TransferReq{
		SourceID:      accountBID,
		DestinationID: accountCID,
		Amount:        amt3,
		Notes:         &notes3,
		CreatedAt:     transferDate,
	}
	_, err = svc.InsertTransfer(s.Ctx, userID, req3)
	s.Require().NoError(err)

	// Expected balances after all transfers:
	// Account A: 100,000 - 10,000 - 15,000 = 75,000
	// Account B: 20,000 + 10,000 - 5,000 = 25,000
	// Account C: 5,000 + 15,000 + 5,000 = 25,000

	transferMidnight := transferDate.UTC().Truncate(24 * time.Hour)

	// Verify snapshots on transfer date
	var snapshotA models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accountAID, transferMidnight).
		First(&snapshotA).Error
	s.Require().NoError(err)
	expectedBalanceA := balanceA.Sub(amt1).Sub(amt2)
	s.True(expectedBalanceA.Equal(snapshotA.EndBalance),
		"Account A snapshot should be %s, got %s",
		expectedBalanceA.String(), snapshotA.EndBalance.String())

	var snapshotB models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accountBID, transferMidnight).
		First(&snapshotB).Error
	s.Require().NoError(err)
	expectedBalanceB := balanceB.Add(amt1).Sub(amt3)
	s.True(expectedBalanceB.Equal(snapshotB.EndBalance),
		"Account B snapshot should be %s, got %s",
		expectedBalanceB.String(), snapshotB.EndBalance.String())

	var snapshotC models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accountCID, transferMidnight).
		First(&snapshotC).Error
	s.Require().NoError(err)
	expectedBalanceC := balanceC.Add(amt2).Add(amt3)
	s.True(expectedBalanceC.Equal(snapshotC.EndBalance),
		"Account C snapshot should be %s, got %s",
		expectedBalanceC.String(), snapshotC.EndBalance.String())
}

// Tests deleting a transfer on the current date
func (s *TransactionServiceTestSuite) TestDeleteTransfer_CurrentDate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create source account with balance of 40,000
	srcBalance := decimal.NewFromInt(40000)
	sourceReq := &models.AccountReq{
		Name:           "Source Delete",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &srcBalance,
		OpenedAt:       time.Now(),
	}
	sourceID, err := accSvc.InsertAccount(s.Ctx, userID, sourceReq)
	s.Require().NoError(err)

	// Create destination account with balance of 10,000
	destBalance := decimal.NewFromInt(10000)
	destReq := &models.AccountReq{
		Name:           "Dest Delete",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &destBalance,
		OpenedAt:       time.Now(),
	}
	destID, err := accSvc.InsertAccount(s.Ctx, userID, destReq)
	s.Require().NoError(err)

	// Create transfer of 8,000 today
	transferAmount := decimal.NewFromInt(8000)
	notes := "Transfer to delete"
	transferReq := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        transferAmount,
		Notes:         &notes,
		CreatedAt:     time.Now(),
	}

	tr, err := svc.InsertTransfer(s.Ctx, userID, transferReq)
	s.Require().NoError(err)

	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	// Before delete: verify snapshots (source: 32k, dest: 18k)
	var sourceSnapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, todayMidnight).
		First(&sourceSnapshotBefore).Error
	s.Require().NoError(err)
	expectedSourceBefore := srcBalance.Sub(transferAmount)
	s.True(expectedSourceBefore.Equal(sourceSnapshotBefore.EndBalance),
		"Before delete: source snapshot should be %s", expectedSourceBefore.String())

	var destSnapshotBefore models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, todayMidnight).
		First(&destSnapshotBefore).Error
	s.Require().NoError(err)
	expectedDestBefore := destBalance.Add(transferAmount)
	s.True(expectedDestBefore.Equal(destSnapshotBefore.EndBalance),
		"Before delete: dest snapshot should be %s", expectedDestBefore.String())

	// Delete the transfer
	err = svc.DeleteTransfer(s.Ctx, userID, tr.ID)
	s.Require().NoError(err)

	// Verify transfer is soft-deleted
	var deletedTransfer models.Transfer
	err = s.TC.DB.WithContext(s.Ctx).
		Unscoped().
		Where("id = ?", tr.ID).
		First(&deletedTransfer).Error
	s.Require().NoError(err)
	s.NotNil(deletedTransfer.DeletedAt, "transfer should be soft-deleted")

	// Verify both transactions are soft-deleted
	var deletedInflow models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Unscoped().
		Where("id = ?", deletedTransfer.TransactionInflowID).
		First(&deletedInflow).Error
	s.Require().NoError(err)
	s.NotNil(deletedInflow.DeletedAt, "inflow transaction should be soft-deleted")

	var deletedOutflow models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Unscoped().
		Where("id = ?", deletedTransfer.TransactionOutflowID).
		First(&deletedOutflow).Error
	s.Require().NoError(err)
	s.NotNil(deletedOutflow.DeletedAt, "outflow transaction should be soft-deleted")

	// After delete: verify snapshots reverted to original balances
	var sourceSnapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, todayMidnight).
		First(&sourceSnapshotAfter).Error
	s.Require().NoError(err)
	s.True(srcBalance.Equal(sourceSnapshotAfter.EndBalance),
		"After delete: source snapshot should revert to %s, got %s",
		srcBalance.String(), sourceSnapshotAfter.EndBalance.String())

	var destSnapshotAfter models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, todayMidnight).
		First(&destSnapshotAfter).Error
	s.Require().NoError(err)
	s.True(destBalance.Equal(destSnapshotAfter.EndBalance),
		"After delete: dest snapshot should revert to %s, got %s",
		destBalance.String(), destSnapshotAfter.EndBalance.String())
}

// Tests deleting a middle transfer in the past
// and verifying that both accounts' snapshots recalculate correctly
func (s *TransactionServiceTestSuite) TestDeleteTransfer_PastDateMiddle() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	// Create accounts 10 days ago
	openDate := time.Now().AddDate(0, 0, -10)

	// Source account with balance of 100,000
	srcBalance := decimal.NewFromInt(100000)
	sourceReq := &models.AccountReq{
		Name:           "Source Middle Delete",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &srcBalance,
		OpenedAt:       openDate,
	}
	sourceID, err := accSvc.InsertAccount(s.Ctx, userID, sourceReq)
	s.Require().NoError(err)

	// Destination account with balance of 20,000
	destBalance := decimal.NewFromInt(20000)
	destReq := &models.AccountReq{
		Name:           "Dest Middle Delete",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &destBalance,
		OpenedAt:       openDate,
	}
	destID, err := accSvc.InsertAccount(s.Ctx, userID, destReq)
	s.Require().NoError(err)

	// Create 3 transfers at different dates
	// Transfer 1: Day -8, transfer 10,000
	transfer1Date := time.Now().AddDate(0, 0, -8)
	amt1 := decimal.NewFromInt(10000)
	notes1 := "Transfer 1"
	req1 := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        amt1,
		Notes:         &notes1,
		CreatedAt:     transfer1Date,
	}
	_, err = svc.InsertTransfer(s.Ctx, userID, req1)
	s.Require().NoError(err)

	// Transfer 2: Day -5, transfer 5,000
	transfer2Date := time.Now().AddDate(0, 0, -5)
	amt2 := decimal.NewFromInt(5000)
	notes2 := "Transfer 2 to delete"
	req2 := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        amt2,
		Notes:         &notes2,
		CreatedAt:     transfer2Date,
	}
	tr2, err := svc.InsertTransfer(s.Ctx, userID, req2)
	s.Require().NoError(err)

	// Transfer 3: Day -2, transfer 8,000
	transfer3Date := time.Now().AddDate(0, 0, -2)
	amt3 := decimal.NewFromInt(8000)
	notes3 := "Transfer 3"
	req3 := &models.TransferReq{
		SourceID:      sourceID,
		DestinationID: destID,
		Amount:        amt3,
		Notes:         &notes3,
		CreatedAt:     transfer3Date,
	}
	_, err = svc.InsertTransfer(s.Ctx, userID, req3)
	s.Require().NoError(err)

	// Before delete, verify timeline:
	// Day -10: source = 100k, dest = 20k
	// Day -8: source = 90k, dest = 30k (after transfer 1: -10k/+10k)
	// Day -5: source = 85k, dest = 35k (after transfer 2: -5k/+5k)
	// Day -2: source = 77k, dest = 43k (after transfer 3: -8k/+8k)

	transfer2Midnight := transfer2Date.UTC().Truncate(24 * time.Hour)
	transfer3Midnight := transfer3Date.UTC().Truncate(24 * time.Hour)

	// Before delete: verify day -5 snapshots
	var sourceSnapshot5Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transfer2Midnight).
		First(&sourceSnapshot5Before).Error
	s.Require().NoError(err)
	expectedSource5Before := srcBalance.Sub(amt1).Sub(amt2) // 100k - 10k - 5k = 85k
	s.True(expectedSource5Before.Equal(sourceSnapshot5Before.EndBalance),
		"Before delete: source day -5 should be %s", expectedSource5Before.String())

	var destSnapshot5Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transfer2Midnight).
		First(&destSnapshot5Before).Error
	s.Require().NoError(err)
	expectedDest5Before := destBalance.Add(amt1).Add(amt2) // 20k + 10k + 5k = 35k
	s.True(expectedDest5Before.Equal(destSnapshot5Before.EndBalance),
		"Before delete: dest day -5 should be %s", expectedDest5Before.String())

	// Before delete: verify day -2 snapshots
	var sourceSnapshot2Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transfer3Midnight).
		First(&sourceSnapshot2Before).Error
	s.Require().NoError(err)
	expectedSource2Before := expectedSource5Before.Sub(amt3) // 85k - 8k = 77k
	s.True(expectedSource2Before.Equal(sourceSnapshot2Before.EndBalance),
		"Before delete: source day -2 should be %s", expectedSource2Before.String())

	var destSnapshot2Before models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transfer3Midnight).
		First(&destSnapshot2Before).Error
	s.Require().NoError(err)
	expectedDest2Before := expectedDest5Before.Add(amt3) // 35k + 8k = 43k
	s.True(expectedDest2Before.Equal(destSnapshot2Before.EndBalance),
		"Before delete: dest day -2 should be %s", expectedDest2Before.String())

	// Delete transfer 2 (middle transfer on day -5)
	err = svc.DeleteTransfer(s.Ctx, userID, tr2.ID)
	s.Require().NoError(err)

	// After delete, timeline should be:
	// Day -10: source = 100k, dest = 20k
	// Day -8: source = 90k, dest = 30k (transfer 1)
	// Day -5: source = 90k, dest = 30k (no transfer, forward-filled)
	// Day -2: source = 82k, dest = 38k (transfer 3, recalculated)

	// Verify transfer 2 is soft-deleted
	var deletedTransfer models.Transfer
	err = s.TC.DB.WithContext(s.Ctx).
		Unscoped().
		Where("id = ?", tr2.ID).
		First(&deletedTransfer).Error
	s.Require().NoError(err)
	s.NotNil(deletedTransfer.DeletedAt)

	// After delete: verify day -5 snapshots (should be 90k/30k, no longer 85k/35k)
	var sourceSnapshot5After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transfer2Midnight).
		First(&sourceSnapshot5After).Error
	s.Require().NoError(err)
	expectedSource5After := srcBalance.Sub(amt1)
	s.True(expectedSource5After.Equal(sourceSnapshot5After.EndBalance),
		"After delete: source day -5 should be %s, got %s",
		expectedSource5After.String(), sourceSnapshot5After.EndBalance.String())

	var destSnapshot5After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transfer2Midnight).
		First(&destSnapshot5After).Error
	s.Require().NoError(err)
	expectedDest5After := destBalance.Add(amt1)
	s.True(expectedDest5After.Equal(destSnapshot5After.EndBalance),
		"After delete: dest day -5 should be %s, got %s",
		expectedDest5After.String(), destSnapshot5After.EndBalance.String())

	// After delete: verify day -2 snapshots were updated (not 77k/43k anymore)
	var sourceSnapshot2After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, transfer3Midnight).
		First(&sourceSnapshot2After).Error
	s.Require().NoError(err)
	expectedSource2After := expectedSource5After.Sub(amt3)
	s.True(expectedSource2After.Equal(sourceSnapshot2After.EndBalance),
		"After delete: source day -2 should be updated to %s, got %s",
		expectedSource2After.String(), sourceSnapshot2After.EndBalance.String())

	var destSnapshot2After models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, transfer3Midnight).
		First(&destSnapshot2After).Error
	s.Require().NoError(err)
	expectedDest2After := expectedDest5After.Add(amt3)
	s.True(expectedDest2After.Equal(destSnapshot2After.EndBalance),
		"After delete: dest day -2 should be updated to %s, got %s",
		expectedDest2After.String(), destSnapshot2After.EndBalance.String())

	// Verify today's snapshots are also updated correctly
	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)

	var sourceTodaySnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", sourceID, todayMidnight).
		First(&sourceTodaySnapshot).Error
	s.Require().NoError(err)
	s.True(expectedSource2After.Equal(sourceTodaySnapshot.EndBalance),
		"After delete: source today should be %s, got %s",
		expectedSource2After.String(), sourceTodaySnapshot.EndBalance.String())

	var destTodaySnapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", destID, todayMidnight).
		First(&destTodaySnapshot).Error
	s.Require().NoError(err)
	s.True(expectedDest2After.Equal(destTodaySnapshot.EndBalance),
		"After delete: dest today should be %s, got %s",
		expectedDest2After.String(), destTodaySnapshot.EndBalance.String())
}

func (s *TransactionServiceTestSuite) TestInsertTransaction_BlockedByInvestments() {
	accSvc := s.TC.App.AccountService
	invSvc := s.TC.App.InvestmentService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(100000)

	accReq := &models.AccountReq{
		Name:          "Investment Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	assetReq := &models.InvestmentAssetReq{
		AccountID:      accID,
		InvestmentType: models.InvestmentCrypto,
		Name:           "Bitcoin",
		Ticker:         "BTC-USD",
		Quantity:       decimal.NewFromInt(0),
	}

	ctx, cancel := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel()

	assetID, err := invSvc.InsertAsset(ctx, userID, assetReq)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	ctx2, cancel2 := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel2()

	_, err = invSvc.InsertInvestmentTrade(ctx2, userID, &models.InvestmentTradeReq{
		AssetID:      assetID,
		TxnDate:      today,
		TradeType:    models.InvestmentBuy,
		Quantity:     decimal.NewFromInt(1),
		PricePerUnit: decimal.NewFromInt(60000),
		Currency:     "EUR",
	})
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	var trade models.InvestmentTrade
	err = s.TC.DB.WithContext(s.Ctx).
		Where("asset_id = ?", assetID).
		First(&trade).Error
	s.Require().NoError(err)

	// After buying 60k of BTC, cash_outflows reduces available balance to 40k.
	// An expense of 55k should be blocked because 55k > 40k available balance.
	expenseAmount := decimal.NewFromInt(55000)

	txnReq := &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    expenseAmount,
		TxnDate:   today,
	}

	_, err = txnSvc.InsertTransaction(s.Ctx, userID, txnReq)
	s.Require().Error(err, "should block expense that would drop cash balance below cash invested")

	// The buy writes its own system transaction, so only user rows are counted.
	var txnCount int64
	err = s.TC.DB.WithContext(s.Ctx).
		Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type NOT IN ?", accID, []models.TransactionType{models.TxnTypeTrade, models.TxnTypeInvestmentIncome, models.TxnTypeOpening}).
		Count(&txnCount).Error
	s.Require().NoError(err)
	s.Equal(int64(0), txnCount, "no transaction should be created")

	var balanceAfter models.Balance
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ?", accID).
		First(&balanceAfter).Error
	s.Require().NoError(err)
	expectedBalance := initialBalance.Sub(decimal.NewFromInt(60000)) // 40k after buy
	s.True(expectedBalance.Equal(balanceAfter.Balance),
		"balance should remain at %s after failed transaction", expectedBalance.String())
}

func (s *TransactionServiceTestSuite) TestDeleteTransaction_BlockedByInvestments() {
	accSvc := s.TC.App.AccountService
	invSvc := s.TC.App.InvestmentService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(50000)

	accReq := &models.AccountReq{
		Name:          "Investment Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	incomeReq := &models.TransactionReq{
		AccountID: accID,
		Direction: "income",
		Amount:    decimal.NewFromInt(50000),
		TxnDate:   today,
	}

	income, err := txnSvc.InsertTransaction(s.Ctx, userID, incomeReq)
	s.Require().NoError(err)

	assetReq := &models.InvestmentAssetReq{
		AccountID:      accID,
		InvestmentType: models.InvestmentCrypto,
		Name:           "Bitcoin",
		Ticker:         "BTC-USD",
		Quantity:       decimal.NewFromInt(0),
	}

	ctx, cancel := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel()

	assetID, err := invSvc.InsertAsset(ctx, userID, assetReq)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	ctx2, cancel2 := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel2()

	_, err = invSvc.InsertInvestmentTrade(ctx2, userID, &models.InvestmentTradeReq{
		AssetID:      assetID,
		TxnDate:      today,
		TradeType:    models.InvestmentBuy,
		Quantity:     decimal.NewFromInt(1),
		PricePerUnit: decimal.NewFromInt(60000),
		Currency:     "EUR",
	})
	if err != nil {
		if errors.Is(ctx2.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	// After buy of 60k, available balance is 40k.
	// Deleting the 50k income would drop balance by 50k → negative → should be blocked.
	err = txnSvc.DeleteTransaction(s.Ctx, userID, income.ID)
	s.Require().Error(err, "should block deleting income that would drop balance below zero")

	var txn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", income.ID).
		First(&txn).Error
	s.Require().NoError(err)
	s.True(decimal.NewFromInt(50000).Equal(txn.Amount),
		"income transaction should still exist")
}

func (s *TransactionServiceTestSuite) TestInsertTransfer_BlockedByInvestments() {
	accSvc := s.TC.App.AccountService
	invSvc := s.TC.App.InvestmentService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(100000)

	accReq := &models.AccountReq{
		Name:          "Investment Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	}
	sourceAccID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	destReq := &models.AccountReq{
		Name:          "Checking Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      today,
	}
	destAccID, err := accSvc.InsertAccount(s.Ctx, userID, destReq)
	s.Require().NoError(err)

	assetReq := &models.InvestmentAssetReq{
		AccountID:      sourceAccID,
		InvestmentType: models.InvestmentCrypto,
		Name:           "Bitcoin",
		Ticker:         "BTC-USD",
		Quantity:       decimal.NewFromInt(0),
	}

	ctx, cancel := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel()

	assetID, err := invSvc.InsertAsset(ctx, userID, assetReq)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	ctx2, cancel2 := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel2()

	_, err = invSvc.InsertInvestmentTrade(ctx2, userID, &models.InvestmentTradeReq{
		AssetID:      assetID,
		TxnDate:      today,
		TradeType:    models.InvestmentBuy,
		Quantity:     decimal.NewFromInt(1),
		PricePerUnit: decimal.NewFromInt(90000),
		Currency:     "EUR",
	})
	if err != nil {
		if errors.Is(ctx2.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	// After 90k buy, available balance is 10k.
	// Transferring 50k would drop balance below zero — should be blocked.
	transferReq := &models.TransferReq{
		SourceID:      sourceAccID,
		DestinationID: destAccID,
		Amount:        decimal.NewFromInt(50000),
		CreatedAt:     today,
	}

	_, err = txnSvc.InsertTransfer(s.Ctx, userID, transferReq)
	s.Require().Error(err, "should block transfer that would drop source balance below zero")

	var transferCount int64
	err = s.TC.DB.WithContext(s.Ctx).
		Model(&models.Transfer{}).
		Where("user_id = ?", userID).
		Count(&transferCount).Error
	s.Require().NoError(err)
	s.Equal(int64(0), transferCount, "no transfer should be created")
}

func (s *TransactionServiceTestSuite) TestDeleteTransfer_BlockedByInvestments() {
	accSvc := s.TC.App.AccountService
	invSvc := s.TC.App.InvestmentService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(50000)

	sourceReq := &models.AccountReq{
		Name:          "Checking Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      today,
	}
	sourceAccID, err := accSvc.InsertAccount(s.Ctx, userID, sourceReq)
	s.Require().NoError(err)

	invReq := &models.AccountReq{
		Name:          "Investment Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	}
	invAccID, err := accSvc.InsertAccount(s.Ctx, userID, invReq)
	s.Require().NoError(err)

	// Transfer 50k from checking to investment — investment account now has 100k
	transferReq := &models.TransferReq{
		SourceID:      sourceAccID,
		DestinationID: invAccID,
		Amount:        decimal.NewFromInt(50000),
		CreatedAt:     today,
	}

	tr, err := txnSvc.InsertTransfer(s.Ctx, userID, transferReq)
	s.Require().NoError(err)

	assetReq := &models.InvestmentAssetReq{
		AccountID:      invAccID,
		InvestmentType: models.InvestmentCrypto,
		Name:           "Bitcoin",
		Ticker:         "BTC-USD",
		Quantity:       decimal.NewFromInt(0),
	}

	ctx, cancel := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel()

	assetID, err := invSvc.InsertAsset(ctx, userID, assetReq)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	ctx2, cancel2 := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel2()

	// Buy 90k of BTC — investment account balance drops to 10k
	_, err = invSvc.InsertInvestmentTrade(ctx2, userID, &models.InvestmentTradeReq{
		AssetID:      assetID,
		TxnDate:      today,
		TradeType:    models.InvestmentBuy,
		Quantity:     decimal.NewFromInt(1),
		PricePerUnit: decimal.NewFromInt(90000),
		Currency:     "EUR",
	})
	if err != nil {
		if errors.Is(ctx2.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	// Deleting the transfer would remove 50k from investment account (10k → -40k) — should be blocked.
	err = txnSvc.DeleteTransfer(s.Ctx, userID, tr.ID)
	s.Require().Error(err, "should block deleting transfer that would drop destination balance below zero")

	var transfer models.Transfer
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", tr.ID).
		First(&transfer).Error
	s.Require().NoError(err)
	s.True(decimal.NewFromInt(50000).Equal(transfer.Amount),
		"transfer should still exist")
}

func (s *TransactionServiceTestSuite) TestRestoreTransaction_BlockedByInvestments() {
	accSvc := s.TC.App.AccountService
	invSvc := s.TC.App.InvestmentService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(100000)

	accReq := &models.AccountReq{
		Name:          "Investment Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err)

	// Create and immediately delete a 50k expense
	expenseReq := &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(50000),
		TxnDate:   today,
	}

	expense, err := txnSvc.InsertTransaction(s.Ctx, userID, expenseReq)
	s.Require().NoError(err)

	err = txnSvc.DeleteTransaction(s.Ctx, userID, expense.ID)
	s.Require().NoError(err)

	// Buy 60k of BTC — balance drops to 40k
	assetReq := &models.InvestmentAssetReq{
		AccountID:      accID,
		InvestmentType: models.InvestmentCrypto,
		Name:           "Bitcoin",
		Ticker:         "BTC-USD",
		Quantity:       decimal.NewFromInt(0),
	}

	ctx, cancel := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel()

	assetID, err := invSvc.InsertAsset(ctx, userID, assetReq)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	ctx2, cancel2 := context.WithTimeout(s.Ctx, 5*time.Second)
	defer cancel2()

	_, err = invSvc.InsertInvestmentTrade(ctx2, userID, &models.InvestmentTradeReq{
		AssetID:      assetID,
		TxnDate:      today,
		TradeType:    models.InvestmentBuy,
		Quantity:     decimal.NewFromInt(1),
		PricePerUnit: decimal.NewFromInt(60000),
		Currency:     "EUR",
	})
	if err != nil {
		if errors.Is(ctx2.Err(), context.DeadlineExceeded) {
			s.T().Skip("Skipping test: price fetch timed out")
		}
		s.Require().NoError(err)
	}

	// Restoring the 50k expense would drop balance from 40k to -10k — should be blocked.
	err = txnSvc.RestoreTransaction(s.Ctx, userID, expense.ID)
	s.Require().Error(err, "should block restoring expense that would drop balance below zero")

	var txn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).Unscoped().
		Where("id = ?", expense.ID).
		First(&txn).Error
	s.Require().NoError(err)
	s.NotNil(txn.DeletedAt, "transaction should still be deleted")
}

func (s *TransactionServiceTestSuite) TestInsertTransaction_BlockedByGoalAllocation() {
	accSvc := s.TC.App.AccountService
	savSvc := s.TC.App.SavingsService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(1000)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Savings Account",
		AccountTypeID: 2,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	alloc := decimal.NewFromInt(500)
	goalID, err := savSvc.InsertGoal(s.Ctx, userID, &models.SavingGoalReq{
		AccountID:         accID,
		Name:              "Holiday Fund",
		TargetAmount:      decimal.NewFromInt(5000),
		MonthlyAllocation: &alloc,
	})
	s.Require().NoError(err)

	goalWithProgress, err := savSvc.FetchGoalByID(s.Ctx, userID, goalID)
	s.Require().NoError(err)

	// Fund goal so $500 is allocated — uncategorized balance = $500
	_, _, err = savSvc.AutoFundGoal(s.Ctx, goalWithProgress.SavingGoal, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))
	s.Require().NoError(err)

	// Expense of $600 should be blocked — only $500 is free
	_, err = txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(600),
		TxnDate:   today,
	})
	s.Require().Error(err, "should block expense that would eat into goal allocations")

	var txnCount int64
	err = s.TC.DB.WithContext(s.Ctx).
		Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&txnCount).Error
	s.Require().NoError(err)
	s.Equal(int64(0), txnCount, "no transaction should be created")
}

func (s *TransactionServiceTestSuite) TestInsertTransaction_CreditLimitOverridesGoalAllocation() {
	accSvc := s.TC.App.AccountService
	savSvc := s.TC.App.SavingsService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(1000)
	creditLimit := decimal.NewFromInt(500)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Overdraft Savings Account",
		AccountTypeID: 2,
		Balance:       &initialBalance,
		CreditLimit:   &creditLimit,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	alloc := decimal.NewFromInt(800)
	goalID, err := savSvc.InsertGoal(s.Ctx, userID, &models.SavingGoalReq{
		AccountID:         accID,
		Name:              "Holiday Fund",
		TargetAmount:      decimal.NewFromInt(5000),
		MonthlyAllocation: &alloc,
	})
	s.Require().NoError(err)

	goalWithProgress, err := savSvc.FetchGoalByID(s.Ctx, userID, goalID)
	s.Require().NoError(err)
	_, _, err = savSvc.AutoFundGoal(s.Ctx, goalWithProgress.SavingGoal, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))
	s.Require().NoError(err)

	_, err = txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(600),
		TxnDate:   today,
	})
	s.Require().NoError(err, "credit limit should take precedence over goal allocations")

	_, err = txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(1000),
		TxnDate:   today,
	})
	s.Require().Error(err, "should still block expenses past the credit limit")
}

func (s *TransactionServiceTestSuite) newGoalBackedOverdraftAccount(userID int64, balance, goalAmount decimal.Decimal) int64 {
	creditLimit := decimal.NewFromInt(500)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Overdraft Savings Account",
		AccountTypeID: 2,
		Balance:       &balance,
		CreditLimit:   &creditLimit,
		OpenedAt:      time.Now().UTC().Truncate(24 * time.Hour),
	})
	s.Require().NoError(err)

	goalID, err := s.TC.App.SavingsService.InsertGoal(s.Ctx, userID, &models.SavingGoalReq{
		AccountID:    accID,
		Name:         "Holiday Fund",
		TargetAmount: decimal.NewFromInt(5000),
	})
	s.Require().NoError(err)
	err = s.TC.DB.WithContext(s.Ctx).
		Exec("UPDATE saving_goals SET current_amount = ? WHERE id = ?", goalAmount, goalID).Error
	s.Require().NoError(err)
	return accID
}

func (s *TransactionServiceTestSuite) TestInsertTransfer_CreditLimitOverridesGoalAllocation() {
	svc := s.TC.App.TransactionService
	userID := int64(1)

	srcID := s.newGoalBackedOverdraftAccount(userID, decimal.NewFromInt(1000), decimal.NewFromInt(800))
	destBal := decimal.Zero
	destID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Destination Account", AccountTypeID: 1, Balance: &destBal, OpenedAt: time.Now().UTC().Truncate(24 * time.Hour),
	})
	s.Require().NoError(err)

	_, err = svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID: srcID, DestinationID: destID, Amount: decimal.NewFromInt(600), CreatedAt: time.Now(),
	})
	s.Require().NoError(err, "credit limit should take precedence over goal allocations")
}

func (s *TransactionServiceTestSuite) TestDeleteTransaction_CreditLimitOverridesGoalAllocation() {
	svc := s.TC.App.TransactionService
	userID := int64(1)

	accID := s.newGoalBackedOverdraftAccount(userID, decimal.NewFromInt(100), decimal.NewFromInt(200))
	income, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID, Direction: "income", Amount: decimal.NewFromInt(150), TxnDate: time.Now().UTC().Truncate(24 * time.Hour),
	})
	s.Require().NoError(err)

	err = svc.DeleteTransaction(s.Ctx, userID, income.ID)
	s.Require().NoError(err, "credit limit should take precedence over goal allocations")
}

func (s *TransactionServiceTestSuite) TestDeleteTransaction_BlockedByGoalAllocation() {
	accSvc := s.TC.App.AccountService
	savSvc := s.TC.App.SavingsService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(100)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Savings Account",
		AccountTypeID: 2,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	goalID, err := savSvc.InsertGoal(s.Ctx, userID, &models.SavingGoalReq{
		AccountID:    accID,
		Name:         "Emergency Fund",
		TargetAmount: decimal.NewFromInt(5000),
	})
	s.Require().NoError(err)

	// Simulate past contributions: set current_amount to $200 directly.
	// This represents previously accumulated allocations exceeding the opening balance,
	// which is the state that makes deleting income dangerous.
	err = s.TC.DB.WithContext(s.Ctx).
		Exec("UPDATE saving_goals SET current_amount = 200 WHERE id = ?", goalID).Error
	s.Require().NoError(err)

	// Add $150 income — balance becomes $250, uncategorized = $250 - $200 = $50
	income, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "income",
		Amount:    decimal.NewFromInt(150),
		TxnDate:   today,
	})
	s.Require().NoError(err)

	// Deleting $150 income: check is $150 > uncategorized ($50) — should be blocked
	err = txnSvc.DeleteTransaction(s.Ctx, userID, income.ID)
	s.Require().Error(err, "should block deleting income that would eat into goal allocations")

	var txn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("id = ?", income.ID).
		First(&txn).Error
	s.Require().NoError(err)
	s.True(decimal.NewFromInt(150).Equal(txn.Amount), "income transaction should still exist")
}

func (s *TransactionServiceTestSuite) TestInsertTransaction_IdempotencyKey_DeduplicatesOnRetry() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:           "Idempotency Txn Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       time.Now(),
	})
	s.Require().NoError(err)

	key := "test-idempotency-key-txn-001"
	req := &models.TransactionReq{
		AccountID:      accID,
		Direction:      "expense",
		Amount:         decimal.NewFromInt(1000),
		TxnDate:        time.Now(),
		IdempotencyKey: &key,
	}

	first, err := svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Positive(first.ID)
	s.False(first.IsDuplicate)

	// Simulate a retry with the same key
	second, err := svc.InsertTransaction(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Equal(first.ID, second.ID, "retry with same idempotency key should return the original transaction ID")
	s.True(second.IsDuplicate)

	// Confirm only one record exists with this key
	var count int64
	s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("idempotency_key = ? AND user_id = ?", key, userID).
		Count(&count)
	s.Equal(int64(1), count, "only one transaction should exist for a given idempotency key")
}

func (s *TransactionServiceTestSuite) TestInsertTransfer_IdempotencyKey_DeduplicatesOnRetry() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	srcBalance := decimal.NewFromInt(20000)
	sourceID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:           "Idempotency Transfer Source",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &srcBalance,
		OpenedAt:       time.Now(),
	})
	s.Require().NoError(err)

	destBalance := decimal.NewFromInt(5000)
	destID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:           "Idempotency Transfer Dest",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &destBalance,
		OpenedAt:       time.Now(),
	})
	s.Require().NoError(err)

	key := "test-idempotency-key-transfer-001"
	req := &models.TransferReq{
		SourceID:       sourceID,
		DestinationID:  destID,
		Amount:         decimal.NewFromInt(3000),
		CreatedAt:      time.Now(),
		IdempotencyKey: &key,
	}

	first, err := svc.InsertTransfer(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Positive(first.ID)
	s.False(first.IsDuplicate)

	// Simulate a retry with the same key
	second, err := svc.InsertTransfer(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Equal(first.ID, second.ID, "retry with same idempotency key should return the original transfer ID")
	s.True(second.IsDuplicate)

	// Confirm only one transfer record exists with this key
	var transferCount int64
	s.TC.DB.WithContext(s.Ctx).Model(&models.Transfer{}).
		Where("idempotency_key = ? AND user_id = ?", key, userID).
		Count(&transferCount)
	s.Equal(int64(1), transferCount, "only one transfer should exist for a given idempotency key")

	// Confirm only two child transactions were created (not four)
	var transfer models.Transfer
	s.TC.DB.WithContext(s.Ctx).Where("id = ?", first.ID).First(&transfer)
	var txnCount int64
	s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("id IN ?", []int64{transfer.TransactionInflowID, transfer.TransactionOutflowID}).
		Count(&txnCount)
	s.Equal(int64(2), txnCount, "only two child transactions should exist for the transfer")
}

func (s *TransactionServiceTestSuite) assertSnapshot(accountID int64, asOf time.Time, expected decimal.Decimal, label string) {
	var snap models.BalanceSnapshot
	err := s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accountID, asOf.UTC().Truncate(24*time.Hour)).
		First(&snap).Error
	s.Require().NoError(err, "%s snapshot not found", label)
	s.True(expected.Equal(snap.EndBalance),
		"%s snapshot: expected %s, got %s", label, expected.String(), snap.EndBalance.String())
}

func (s *TransactionServiceTestSuite) assertBalance(accountID int64, expected decimal.Decimal, label string) {
	var bal models.Balance
	err := s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ?", accountID).
		First(&bal).Error
	s.Require().NoError(err, "%s balance row not found", label)
	s.True(expected.Equal(bal.Balance),
		"%s balance: expected %s, got %s", label, expected.String(), bal.Balance.String())
}

// TestUpdateTransfer_SameValues verifies that re-saving a transfer with identical
// amount and date leaves both account balances unchanged.
func (s *TransactionServiceTestSuite) TestUpdateTransfer_SameValues() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	srcBal := decimal.NewFromInt(500)
	dstBal := decimal.NewFromInt(100)
	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Source Account", AccountTypeID: 1, Balance: &srcBal, OpenedAt: today,
	})
	s.Require().NoError(err)
	dstID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Destination Account", AccountTypeID: 1, Balance: &dstBal, OpenedAt: today,
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(50)
	notes := "original"
	tr, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID: srcID, DestinationID: dstID, Amount: amount, Notes: &notes, CreatedAt: today,
	})
	s.Require().NoError(err)

	// Update with identical values
	err = svc.UpdateTransfer(s.Ctx, userID, tr.ID, &models.UpdateTransferReq{
		Amount: amount, Notes: &notes, CreatedAt: today,
	})
	s.Require().NoError(err)

	// Source: 500 - 50 = 450
	s.assertSnapshot(srcID, today, srcBal.Sub(amount), "source")
	// Destination: 100 + 50 = 150
	s.assertSnapshot(dstID, today, dstBal.Add(amount), "destination")

	// The balances must not drift on a no-op update
	s.assertBalance(srcID, srcBal.Sub(amount), "source balance")
	s.assertBalance(dstID, dstBal.Add(amount), "destination balance")
}

// TestUpdateTransfer_AmountChange verifies that updating the amount correctly
// adjusts both account balances.
func (s *TransactionServiceTestSuite) TestUpdateTransfer_AmountChange() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	srcBal := decimal.NewFromInt(500)
	dstBal := decimal.NewFromInt(100)
	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Source Account", AccountTypeID: 1, Balance: &srcBal, OpenedAt: today,
	})
	s.Require().NoError(err)
	dstID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Destination Account", AccountTypeID: 1, Balance: &dstBal, OpenedAt: today,
	})
	s.Require().NoError(err)

	original := decimal.NewFromInt(10)
	tr, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID: srcID, DestinationID: dstID, Amount: original, CreatedAt: today,
	})
	s.Require().NoError(err)

	updated := decimal.NewFromInt(40)
	err = svc.UpdateTransfer(s.Ctx, userID, tr.ID, &models.UpdateTransferReq{
		Amount: updated, CreatedAt: today,
	})
	s.Require().NoError(err)

	// Source: 500 - 40 = 460
	s.assertSnapshot(srcID, today, srcBal.Sub(updated), "source")
	// Destination: 100 + 40 = 140
	s.assertSnapshot(dstID, today, dstBal.Add(updated), "destination")

	s.assertBalance(srcID, srcBal.Sub(updated), "source balance")
	s.assertBalance(dstID, dstBal.Add(updated), "destination balance")

	// Transfer record should reflect the new amount
	var updatedTransfer models.Transfer
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", tr.ID).First(&updatedTransfer).Error)
	s.True(updated.Equal(updatedTransfer.Amount), "transfer record amount should be updated")
}

// TestUpdateTransfer_DateChange verifies that moving a transfer to a different date
// recalculates snapshots correctly for both the old and new dates.
func (s *TransactionServiceTestSuite) TestUpdateTransfer_DateChange() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	yesterday := today.AddDate(0, 0, -1)

	srcBal := decimal.NewFromInt(500)
	dstBal := decimal.NewFromInt(100)

	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Transfer Source Date", AccountTypeID: 1, Balance: &srcBal, OpenedAt: yesterday,
	})
	s.Require().NoError(err)
	dstID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Transfer Destination Date", AccountTypeID: 1, Balance: &dstBal, OpenedAt: yesterday,
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(50)
	tr, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID: srcID, DestinationID: dstID, Amount: amount, CreatedAt: yesterday,
	})
	s.Require().NoError(err)

	// Move transfer to today
	err = svc.UpdateTransfer(s.Ctx, userID, tr.ID, &models.UpdateTransferReq{
		Amount: amount, CreatedAt: today,
	})
	s.Require().NoError(err)

	// Moving the date must not change what either account holds
	s.assertBalance(srcID, srcBal.Sub(amount), "source balance")
	s.assertBalance(dstID, dstBal.Add(amount), "destination balance")

	// Today snapshot: 500 - 50 = 450 for source, 100 + 50 = 150 for destination
	s.assertSnapshot(srcID, today, srcBal.Sub(amount), "source today")
	s.assertSnapshot(dstID, today, dstBal.Add(amount), "destination today")
}

// TestUpdateTransfer_NotesOnly verifies that updating only notes leaves balances untouched.
func (s *TransactionServiceTestSuite) TestUpdateTransfer_NotesOnly() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	srcBal := decimal.NewFromInt(300)
	dstBal := decimal.NewFromInt(50)
	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Source Account", AccountTypeID: 1, Balance: &srcBal, OpenedAt: today,
	})
	s.Require().NoError(err)
	dstID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Destination Account", AccountTypeID: 1, Balance: &dstBal, OpenedAt: today,
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(100)
	oldNotes := "old notes"
	tr, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID: srcID, DestinationID: dstID, Amount: amount, Notes: &oldNotes, CreatedAt: today,
	})
	s.Require().NoError(err)

	newNotes := "updated notes"
	err = svc.UpdateTransfer(s.Ctx, userID, tr.ID, &models.UpdateTransferReq{
		Amount: amount, Notes: &newNotes, CreatedAt: today,
	})
	s.Require().NoError(err)

	// Balances must not drift
	s.assertSnapshot(srcID, today, srcBal.Sub(amount), "source")
	s.assertSnapshot(dstID, today, dstBal.Add(amount), "destination")
	s.assertBalance(srcID, srcBal.Sub(amount), "source balance")
	s.assertBalance(dstID, dstBal.Add(amount), "destination balance")

	// Notes updated on transfer and both transactions
	var updatedTransfer models.Transfer
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", tr.ID).First(&updatedTransfer).Error)
	s.Require().NotNil(updatedTransfer.Notes)
	s.Equal(newNotes, *updatedTransfer.Notes)

	var outflow models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", updatedTransfer.TransactionOutflowID).First(&outflow).Error)
	s.Require().NotNil(outflow.Description)
	s.Equal(newNotes, *outflow.Description)
}

// TestUpdateTransfer_InsufficientFunds verifies that increasing the transfer amount
// beyond the source account balance is rejected.
func (s *TransactionServiceTestSuite) TestUpdateTransfer_InsufficientFunds() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	srcBal := decimal.NewFromInt(100)
	dstBal := decimal.NewFromInt(50)
	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Source Account", AccountTypeID: 1, Balance: &srcBal, OpenedAt: today,
	})
	s.Require().NoError(err)
	dstID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Destination Account", AccountTypeID: 1, Balance: &dstBal, OpenedAt: today,
	})
	s.Require().NoError(err)

	original := decimal.NewFromInt(50)
	tr, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID: srcID, DestinationID: dstID, Amount: original, CreatedAt: today,
	})
	s.Require().NoError(err)

	// Try to increase to 200 — only 50 remains after the original transfer
	tooMuch := decimal.NewFromInt(200)
	err = svc.UpdateTransfer(s.Ctx, userID, tr.ID, &models.UpdateTransferReq{
		Amount: tooMuch, CreatedAt: today,
	})
	s.Require().Error(err, "should reject update that would overdraft source account")

	// Transfer amount must be unchanged
	var unchanged models.Transfer
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", tr.ID).First(&unchanged).Error)
	s.True(original.Equal(unchanged.Amount), "transfer amount should be unchanged after rejected update")

	// Source balance must be unchanged: 100 - 50 = 50
	s.assertSnapshot(srcID, today, srcBal.Sub(original), "source")
}

func (s *TransactionServiceTestSuite) TestUpdateTransaction_MoveExpense_InsufficientFunds() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	fullBal := decimal.NewFromInt(1000)
	emptyBal := decimal.NewFromInt(50)
	fullID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Full Account", AccountTypeID: 1, Balance: &fullBal, OpenedAt: today,
	})
	s.Require().NoError(err)
	emptyID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Empty Account", AccountTypeID: 1, Balance: &emptyBal, OpenedAt: today,
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(200)
	txn, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: fullID, Direction: "expense", Amount: amount, TxnDate: today,
	})
	s.Require().NoError(err)

	_, err = svc.UpdateTransaction(s.Ctx, userID, txn.ID, &models.TransactionReq{
		AccountID: emptyID, Direction: "expense", Amount: amount, TxnDate: today,
	})
	s.Require().Error(err, "should reject moving an expense to an account that can't cover it")

	s.assertSnapshot(fullID, today, fullBal.Sub(amount), "original")
	s.assertSnapshot(emptyID, today, emptyBal, "target")
}

func (s *TransactionServiceTestSuite) TestUpdateTransaction_MoveIncome_InsufficientFunds() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	zero := decimal.Zero
	otherBal := decimal.NewFromInt(1000)
	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Income Account", AccountTypeID: 1, Balance: &zero, OpenedAt: today,
	})
	s.Require().NoError(err)
	otherID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name: "Other Account", AccountTypeID: 1, Balance: &otherBal, OpenedAt: today,
	})
	s.Require().NoError(err)

	income := decimal.NewFromInt(500)
	txn, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: srcID, Direction: "income", Amount: income, TxnDate: today,
	})
	s.Require().NoError(err)
	_, err = svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: srcID, Direction: "expense", Amount: decimal.NewFromInt(400), TxnDate: today,
	})
	s.Require().NoError(err)

	_, err = svc.UpdateTransaction(s.Ctx, userID, txn.ID, &models.TransactionReq{
		AccountID: otherID, Direction: "income", Amount: income, TxnDate: today,
	})
	s.Require().Error(err, "should reject moving income away when the old account would go negative")

	s.assertSnapshot(srcID, today, decimal.NewFromInt(100), "original")
}

// Tests that an expense bringing balance into negative territory within the credit limit succeeds
func (s *TransactionServiceTestSuite) TestInsertTransaction_Expense_WithinCreditLimit() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	creditLimit := decimal.NewFromInt(1000)
	zero := decimal.Zero
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Overdraft Account",
		AccountTypeID: 1,
		CreditLimit:   &creditLimit,
		Balance:       &zero,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(500)
	txn, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    amount,
		TxnDate:   time.Now(),
	})
	s.Require().NoError(err)
	s.Positive(txn.ID)

	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)
	var snapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, todayMidnight).
		First(&snapshot).Error
	s.Require().NoError(err)
	expected := decimal.NewFromInt(-500)
	s.True(expected.Equal(snapshot.EndBalance),
		"balance should be %s, got %s", expected.String(), snapshot.EndBalance.String())
}

// Tests that an expense exceeding the credit limit is rejected
func (s *TransactionServiceTestSuite) TestInsertTransaction_Expense_ExceedsCreditLimit() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	creditLimit := decimal.NewFromInt(1000)
	zero := decimal.Zero
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Overdraft Account",
		AccountTypeID: 1,
		CreditLimit:   &creditLimit,
		Balance:       &zero,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(1500)
	_, err = svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    amount,
		TxnDate:   time.Now(),
	})
	s.Require().Error(err)
	s.Contains(err.Error(), "insufficient funds")

	var txnCount int64
	err = s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).Count(&txnCount).Error
	s.Require().NoError(err)
	s.Equal(int64(0), txnCount, "no transaction should be created")
}

// Tests that a transfer from an account within its credit limit succeeds
func (s *TransactionServiceTestSuite) TestInsertTransfer_Source_WithinCreditLimit() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	creditLimit := decimal.NewFromInt(1000)
	zero := decimal.Zero
	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Overdraft Source",
		AccountTypeID: 1,
		CreditLimit:   &creditLimit,
		Balance:       &zero,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	dstID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Destination",
		AccountTypeID: 1,
		Balance:       &zero,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(500)
	tr, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID:      srcID,
		DestinationID: dstID,
		Amount:        amount,
		CreatedAt:     time.Now(),
	})
	s.Require().NoError(err)
	s.Positive(tr.ID)

	todayMidnight := time.Now().UTC().Truncate(24 * time.Hour)
	var srcSnap models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", srcID, todayMidnight).
		First(&srcSnap).Error
	s.Require().NoError(err)
	expected := decimal.NewFromInt(-500)
	s.True(expected.Equal(srcSnap.EndBalance),
		"source balance should be %s, got %s", expected.String(), srcSnap.EndBalance.String())
}

// Tests that a transfer from an account exceeding its credit limit is rejected
func (s *TransactionServiceTestSuite) TestInsertTransfer_Source_ExceedsCreditLimit() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	creditLimit := decimal.NewFromInt(1000)
	zero := decimal.Zero
	srcID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Overdraft Source",
		AccountTypeID: 1,
		CreditLimit:   &creditLimit,
		Balance:       &zero,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	dstID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Destination",
		AccountTypeID: 1,
		Balance:       &zero,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	amount := decimal.NewFromInt(1500)
	_, err = svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID:      srcID,
		DestinationID: dstID,
		Amount:        amount,
		CreatedAt:     time.Now(),
	})
	s.Require().Error(err)
	s.Contains(err.Error(), "insufficient funds")

	var txnCount int64
	err = s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type = ?", srcID, models.TxnTypeTransfer).Count(&txnCount).Error
	s.Require().NoError(err)
	s.Equal(int64(0), txnCount, "no transfer transaction should be created on source account")
}

// Executing a template early should date the transaction today, but still advance next_run_at
// from the template's original schedule rather than from today.
func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_Success() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Template Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	originalNextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	txnType := models.TxnDirectionIncome
	amount := decimal.NewFromInt(5000)

	template := models.TransactionTemplate{
		Name:         "Salary",
		UserID:       userID,
		AccountID:    accID,
		TemplateType: "transaction",
		Direction:    &txnType,
		Amount:       amount,
		Frequency:    "monthly",
		DayOfMonth:   originalNextRun.Day(),
		NextRunAt:    originalNextRun,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)

	err = svc.ExecuteTemplateEarly(s.Ctx, userID, template.ID)
	s.Require().NoError(err)

	var txn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND user_id = ? AND transaction_type <> ?", accID, userID, models.TxnTypeOpening).
		First(&txn).Error
	s.Require().NoError(err)
	today := utils.LocalMidnightUTC(time.Now(), time.UTC)
	s.True(txn.TxnDate.Equal(today), "transaction should be dated today, not the template's scheduled date")
	s.True(amount.Equal(txn.Amount))

	var updated models.TransactionTemplate
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", template.ID).First(&updated).Error)
	s.Equal(1, updated.RunCount)
	s.True(updated.IsActive)

	expectedNextRun := utils.CalculateNextRun(originalNextRun, "monthly", originalNextRun.Day(), time.UTC)
	s.True(updated.NextRunAt.Equal(expectedNextRun), "next run should be calculated from the original schedule, not from today")
}

func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_BlockedWhenAlreadyExecutedToday() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Double Click Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	originalNextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	txnType := models.TxnDirectionIncome

	template := models.TransactionTemplate{
		Name:         "Salary",
		UserID:       userID,
		AccountID:    accID,
		TemplateType: "transaction",
		Direction:    &txnType,
		Amount:       decimal.NewFromInt(5000),
		Frequency:    "monthly",
		DayOfMonth:   originalNextRun.Day(),
		NextRunAt:    originalNextRun,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)

	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, template.ID))

	err = svc.ExecuteTemplateEarly(s.Ctx, userID, template.ID)
	s.Require().Error(err)
	s.Contains(err.Error(), "already executed today")

	var txnCount int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).Count(&txnCount).Error)
	s.Equal(int64(1), txnCount, "second execution should not create another transaction")

	var updated models.TransactionTemplate
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", template.ID).First(&updated).Error)
	s.Equal(1, updated.RunCount, "second execution should not advance run_count")
}

func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_BlockedWhenInactive() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Paused Template Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	txnType := models.TxnDirectionExpense

	template := models.TransactionTemplate{
		Name:         "Paused rent",
		UserID:       userID,
		AccountID:    accID,
		TemplateType: "transaction",
		Direction:    &txnType,
		Amount:       decimal.NewFromInt(2500),
		Frequency:    "monthly",
		DayOfMonth:   nextRun.Day(),
		NextRunAt:    nextRun,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)
	// IsActive is a `default:true` column, so GORM omits an explicit `false` on Create; flip it
	// with a follow-up update instead.
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.TransactionTemplate{}).
		Where("id = ?", template.ID).UpdateColumn("is_active", false).Error)

	err = svc.ExecuteTemplateEarly(s.Ctx, userID, template.ID)
	s.Require().Error(err)

	var txnCount int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).Count(&txnCount).Error)
	s.Equal(int64(0), txnCount, "no transaction should be created for a blocked execution")
}

func (s *TransactionServiceTestSuite) TestExecuteTemplateEarly_LastRunCompletesTemplate() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "One-off Template Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now(),
	})
	s.Require().NoError(err)

	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	txnType := models.TxnDirectionExpense
	maxRuns := 1

	template := models.TransactionTemplate{
		Name:         "One-off fee",
		UserID:       userID,
		AccountID:    accID,
		TemplateType: "transaction",
		Direction:    &txnType,
		Amount:       decimal.NewFromInt(100),
		Frequency:    "monthly",
		DayOfMonth:   nextRun.Day(),
		NextRunAt:    nextRun,
		MaxRuns:      &maxRuns,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)

	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, template.ID))

	fetched, err := svc.FetchTransactionTemplateByID(s.Ctx, userID, template.ID)
	s.Require().NoError(err)
	s.False(fetched.IsActive)
	s.Equal(models.TemplateStateCompleted, fetched.State)

	err = svc.ToggleTransactionTemplateActiveState(s.Ctx, userID, template.ID)
	s.Require().Error(err)
	s.Contains(err.Error(), "max runs reached")
}

func (s *TransactionServiceTestSuite) TestFetchTransactionTemplate_PastEndDateIsExpired() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Expired Template Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now().AddDate(-1, 0, 0),
	})
	s.Require().NoError(err)

	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	endDate := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, -1), time.UTC)
	txnType := models.TxnDirectionExpense

	template := models.TransactionTemplate{
		Name:         "Ended gym",
		UserID:       userID,
		AccountID:    accID,
		TemplateType: "transaction",
		Direction:    &txnType,
		Amount:       decimal.NewFromInt(40),
		Frequency:    "monthly",
		DayOfMonth:   nextRun.Day(),
		NextRunAt:    nextRun,
		EndDate:      &endDate,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)

	fetched, err := svc.FetchTransactionTemplateByID(s.Ctx, userID, template.ID)
	s.Require().NoError(err)
	s.True(fetched.IsActive)
	s.Equal(models.TemplateStateExpired, fetched.State)
}

func (s *TransactionServiceTestSuite) TestOnceTemplate_RunsOnceAndEndsExecuted() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newNamedAccount(userID, "Once Template Account", decimal.NewFromInt(5000))
	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	endDate := nextRun.AddDate(0, 6, 0)
	direction := models.TxnDirectionExpense
	one, five := 1, 5

	req := &models.TransactionTemplateReq{
		Name:         "Car registration",
		TemplateType: "transaction",
		ScheduleType: models.TemplateScheduleOnce,
		AccountID:    accID,
		Direction:    &direction,
		Amount:       decimal.NewFromInt(150),
		Frequency:    "annually",
		NextRunAt:    nextRun,
		MaxRuns:      &one,
		IsActive:     true,
	}

	assertRejected := func(err error) {
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr)
		s.Equal(apperr.Validation, appErr.Kind)
		s.Equal("a once template runs one time and has no end date", appErr.Message)
	}

	tooManyRuns, noRunLimit, withEndDate := *req, *req, *req
	tooManyRuns.MaxRuns = &five
	noRunLimit.MaxRuns = nil
	withEndDate.EndDate = &endDate
	for _, bad := range []models.TransactionTemplateReq{tooManyRuns, noRunLimit, withEndDate} {
		_, err := svc.InsertTransactionTemplate(s.Ctx, userID, &bad)
		assertRejected(err)
	}

	id, err := svc.InsertTransactionTemplate(s.Ctx, userID, req)
	s.Require().NoError(err)

	fetched, err := svc.FetchTransactionTemplateByID(s.Ctx, userID, id)
	s.Require().NoError(err)
	s.Equal(models.TemplateScheduleOnce, fetched.ScheduleType)
	s.Equal(models.TemplateStateActive, fetched.State)

	badUpdate := *req
	badUpdate.ScheduleType = models.TemplateScheduleRecurring
	badUpdate.MaxRuns = &five
	_, err = svc.UpdateTransactionTemplate(s.Ctx, userID, id, &badUpdate)
	assertRejected(err)

	_, err = svc.UpdateTransactionTemplate(s.Ctx, userID, id, req)
	s.Require().NoError(err)

	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, id))

	fetched, err = svc.FetchTransactionTemplateByID(s.Ctx, userID, id)
	s.Require().NoError(err)
	s.False(fetched.IsActive)
	s.Equal(models.TemplateStateExecuted, fetched.State)

	err = svc.ToggleTransactionTemplateActiveState(s.Ctx, userID, id)
	s.Require().Error(err)
	s.Contains(err.Error(), "already ran")

	_, err = svc.UpdateTransactionTemplate(s.Ctx, userID, id, req)
	s.Require().Error(err)
	s.Contains(err.Error(), "already ran")
}

func (s *TransactionServiceTestSuite) TestFetchTransactionTemplatesPaginated_HidesInactiveUnlessIncluded() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Template Visibility Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now().AddDate(-1, 0, 0),
	})
	s.Require().NoError(err)

	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	pastEnd := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, -1), time.UTC)
	txnType := models.TxnDirectionExpense
	oneRun := 1

	newTemplate := func(name string, isActive bool, endDate *time.Time, maxRuns *int, runCount int) int64 {
		tp := models.TransactionTemplate{
			Name:         name,
			UserID:       userID,
			AccountID:    accID,
			TemplateType: "transaction",
			Direction:    &txnType,
			Amount:       decimal.NewFromInt(25),
			Frequency:    "monthly",
			DayOfMonth:   nextRun.Day(),
			NextRunAt:    nextRun,
			EndDate:      endDate,
			MaxRuns:      maxRuns,
			RunCount:     runCount,
			IsActive:     isActive,
		}
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&tp).Error)
		if !isActive {
			s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&tp).Update("is_active", false).Error)
		}
		return tp.ID
	}

	activeID := newTemplate("Visible rent", true, nil, nil, 0)
	pausedID := newTemplate("Paused gym", false, nil, nil, 0)
	expiredID := newTemplate("Expired lease", true, &pastEnd, nil, 0)
	completedID := newTemplate("Paid once", true, nil, &oneRun, 1)

	idsOf := func(includeInactive bool) []int64 {
		records, _, err := svc.FetchTransactionTemplatesPaginated(s.Ctx, userID, utils.PaginationParams{RowsPerPage: 100}, "transaction", includeInactive)
		s.Require().NoError(err)
		ids := make([]int64, 0, len(records))
		for _, r := range records {
			ids = append(ids, r.ID)
		}
		return ids
	}

	visible := idsOf(false)
	s.Contains(visible, activeID)
	s.NotContains(visible, pausedID)
	s.NotContains(visible, expiredID)
	s.NotContains(visible, completedID)

	all := idsOf(true)
	s.Subset(all, []int64{activeID, pausedID, expiredID, completedID})
}

func (s *TransactionServiceTestSuite) TestProcessTemplate_SkipsCycleAlreadyRunEarly() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Early Run Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now().AddDate(0, -2, 0),
	})
	s.Require().NoError(err)

	overdue := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, -21), time.UTC)
	txnType := models.TxnDirectionIncome

	template := models.TransactionTemplate{
		Name:         "Salary",
		UserID:       userID,
		AccountID:    accID,
		TemplateType: "transaction",
		Direction:    &txnType,
		Amount:       decimal.NewFromInt(5000),
		Frequency:    "weekly",
		DayOfMonth:   overdue.Day(),
		NextRunAt:    overdue,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)

	staleCopy := template

	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, template.ID))

	err = svc.ProcessTemplate(s.Ctx, &staleCopy)
	s.Require().Error(err, "the scheduled run should refuse a cycle that already ran today")
	s.Require().ErrorIs(err, services.ErrTemplateAlreadyRanToday, "got: %v", err)

	var txnCount int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).Count(&txnCount).Error)
	s.Equal(int64(1), txnCount, "the cycle must produce a single transaction")

	var updated models.TransactionTemplate
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", template.ID).First(&updated).Error)
	s.Equal(1, updated.RunCount, "the scheduled run must not advance run_count a second time")
}

func (s *TransactionServiceTestSuite) TestMergeCategories_MovesTransactionsAndArchivesSource() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Merge Category Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      time.Now().AddDate(0, -1, 0),
	})
	s.Require().NoError(err)

	srcID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Merge Source Cat", Classification: "expense"})
	s.Require().NoError(err)
	dstID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Merge Dest Cat", Classification: "expense"})
	s.Require().NoError(err)

	_, err = svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID:  accID,
		CategoryID: &srcID,
		Direction:  "expense",
		Amount:     decimal.NewFromInt(1200),
		TxnDate:    time.Now(),
	})
	s.Require().NoError(err)

	moved, err := svc.MergeCategories(s.Ctx, userID, srcID, dstID)
	s.Require().NoError(err)
	s.Equal(int64(1), moved)

	var count int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("category_id = ? AND deleted_at IS NULL", dstID).Count(&count).Error)
	s.Equal(int64(1), count, "the transaction should sit on the destination category")

	var src models.Category
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Where("id = ?", srcID).First(&src).Error)
	s.NotNil(src.DeletedAt, "the source category should be archived")
}

func (s *TransactionServiceTestSuite) TestMergeCategories_RejectsClassificationMismatch() {
	svc := s.TC.App.TransactionService
	userID := int64(1)

	srcID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Merge Income Cat", Classification: "income"})
	s.Require().NoError(err)
	dstID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Merge Expense Cat", Classification: "expense"})
	s.Require().NoError(err)

	_, err = svc.MergeCategories(s.Ctx, userID, srcID, dstID)
	s.Require().Error(err)
	s.Contains(err.Error(), "share a classification")
}

func (s *TransactionServiceTestSuite) TestQueueCategoryMerge_ValidatesWithoutTransaction() {
	svc := s.TC.App.TransactionService
	userID := int64(1)

	srcID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Queue Source Cat", Classification: "expense"})
	s.Require().NoError(err)
	dstID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Queue Dest Cat", Classification: "expense"})
	s.Require().NoError(err)

	s.Require().NoError(svc.QueueCategoryMerge(s.Ctx, userID, srcID, dstID))
}

// Tests that the paginated transaction list returns only ledger and adjustment rows
func (s *TransactionServiceTestSuite) TestFetchTransactionsPaginated_OnlyClientVisibleTypes() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	invSvc := s.TC.App.InvestmentService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)

	cashBalance := decimal.NewFromInt(50000)
	cashReq := &models.AccountReq{
		Name:           "Visible Cash",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &cashBalance,
		OpenedAt:       today,
	}
	cashID, err := accSvc.InsertAccount(s.Ctx, userID, cashReq)
	s.Require().NoError(err)

	destBalance := decimal.NewFromInt(10000)
	destReq := &models.AccountReq{
		Name:           "Transfer Destination",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &destBalance,
		OpenedAt:       today,
	}
	destID, err := accSvc.InsertAccount(s.Ctx, userID, destReq)
	s.Require().NoError(err)

	// ledger
	desc := "Groceries"
	ledgerTxn, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID:   cashID,
		Direction:   "expense",
		Amount:      decimal.NewFromInt(100),
		TxnDate:     today,
		Description: &desc,
	})
	s.Require().NoError(err)

	// transfer legs
	notes := "Move money"
	_, err = svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID:      cashID,
		DestinationID: destID,
		Amount:        decimal.NewFromInt(500),
		Notes:         &notes,
		CreatedAt:     today,
	})
	s.Require().NoError(err)

	// adjustment, posted by a balance change on the cash account
	newBalance := decimal.NewFromInt(60000)
	_, err = accSvc.UpdateAccount(s.Ctx, userID, cashID, &models.AccountReq{
		Name:           "Visible Cash",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &newBalance,
		OpenedAt:       today,
	})
	s.Require().NoError(err)

	// trade, which posts a cash leg on the investment account
	invBalance := decimal.NewFromInt(100000)
	invID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Investment Account",
		AccountTypeID: 5,
		Balance:       &invBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	assetID, err := invSvc.InsertAsset(s.Ctx, userID, &models.InvestmentAssetReq{
		AccountID:      invID,
		InvestmentType: models.InvestmentCrypto,
		Name:           "Bitcoin",
		Ticker:         "BTC-USD",
		Currency:       "EUR",
		Quantity:       decimal.NewFromInt(0),
	})
	s.Require().NoError(err)

	_, err = invSvc.InsertInvestmentTrade(s.Ctx, userID, &models.InvestmentTradeReq{
		AssetID:      assetID,
		TxnDate:      today,
		TradeType:    models.InvestmentBuy,
		Quantity:     decimal.NewFromInt(1),
		PricePerUnit: decimal.NewFromInt(50000),
		Currency:     "EUR",
	})
	s.Require().NoError(err)

	p := utils.PaginationParams{RowsPerPage: 50, SortField: "id", SortOrder: "asc"}

	// Three accounts, so three opening rows, plus the ledger and the adjustment.
	records, totals, paginator, err := svc.FetchTransactionsPaginated(s.Ctx, userID, p, false, nil)
	s.Require().NoError(err)
	s.Require().Len(records, 5, "list should hold the openings, the ledger and the adjustment")
	s.Equal(5, paginator.TotalRecords)
	s.Equal(int64(5), totals.Count)
	s.Equal(models.TxnTypeOpening, records[0].TransactionType)
	s.Equal(ledgerTxn.ID, records[2].ID)
	s.Equal(models.TxnTypeLedger, records[2].TransactionType)
	s.Equal(models.TxnTypeAdjustment, records[3].TransactionType)

	// same rule per account
	accRecords, _, accPaginator, err := svc.FetchTransactionsPaginated(s.Ctx, userID, p, false, &cashID)
	s.Require().NoError(err)
	s.Require().Len(accRecords, 3)
	s.Equal(3, accPaginator.TotalRecords)

	invRecords, _, invPaginator, err := svc.FetchTransactionsPaginated(s.Ctx, userID, p, false, &invID)
	s.Require().NoError(err)
	s.Require().Len(invRecords, 1, "the trade cash leg must stay hidden")
	s.Equal(models.TxnTypeOpening, invRecords[0].TransactionType)
	s.Equal(1, invPaginator.TotalRecords)
}

// Every sort must page through the list without skipping or repeating a row, and walking
// back must rebuild the same pages. Ties, a nullable column and joined columns are the
// cases a keyset gets wrong first.
func (s *TransactionServiceTestSuite) TestFetchTransactionsPaginated_CursorWalk() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)

	var accountIDs []int64
	for _, name := range []string{"Cursor Cash", "Cursor Savings"} {
		balance := decimal.NewFromInt(10000)
		id, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
			Name:           name,
			AccountTypeID:  1,
			Type:           "asset",
			Subtype:        "cash",
			Classification: "current",
			Balance:        &balance,
			OpenedAt:       today.AddDate(0, 0, -30),
		})
		s.Require().NoError(err)
		accountIDs = append(accountIDs, id)
	}

	var categoryIDs []int64
	for _, name := range []string{"Cursor Alpha", "Cursor Beta"} {
		id, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: name, Classification: "expense"})
		s.Require().NoError(err)
		categoryIDs = append(categoryIDs, id)
	}

	desc := "Shared description"
	for i := range 13 {
		req := &models.TransactionReq{
			AccountID: accountIDs[i%2],
			Direction: "expense",
			Amount:    decimal.NewFromInt(int64(10 + i%3)),
			TxnDate:   today.AddDate(0, 0, -(i % 4)),
		}
		if i%2 == 0 {
			req.Description = &desc
		}
		if i%3 != 0 {
			req.CategoryID = &categoryIDs[i%2]
		}
		_, err := svc.InsertTransaction(s.Ctx, userID, req)
		s.Require().NoError(err)
	}

	fetch := func(p utils.PaginationParams) ([]models.Transaction, *utils.Paginator, error) {
		records, _, paginator, err := svc.FetchTransactionsPaginated(s.Ctx, userID, p, false, nil)
		return records, paginator, err
	}
	byCategory := []utils.Filter{{Source: "transactions", Field: "category", Operator: "=", Value: strconv.FormatInt(categoryIDs[0], 10)}}

	tests.AssertCursorWalk(&s.ServiceIntegrationSuite, models.TransactionSort, utils.PaginationParams{}, fetch)
	tests.AssertCursorWalk(&s.ServiceIntegrationSuite, models.TransactionSort, utils.PaginationParams{Filters: byCategory}, fetch)
}

// Every total covers checking accounts only, and templates that already ran this month count what
// they posted. Projected net is the checking projection plus every checking row or transfer leg
// that no recurring template already covers. A past month counts only what its templates
// actually ran, and its net matches its rows.
func (s *TransactionServiceTestSuite) TestGetTemplateSummary_CheckingTotalsAndNet() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	now := time.Now().UTC()
	today := now.Truncate(24 * time.Hour)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	openedAt := monthStart.AddDate(0, 0, -10)

	balance := decimal.NewFromInt(50000)
	newAccount := func(name string, typeID int64) int64 {
		id, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
			Name:          name,
			AccountTypeID: typeID,
			Balance:       &balance,
			OpenedAt:      openedAt,
		})
		s.Require().NoError(err)
		return id
	}
	checkingID := newAccount("Summary Checking", 1)
	secondCheckingID := newAccount("Summary Checking 2", 1)
	savingsID := newAccount("Summary Savings", 2)
	secondSavingsID := newAccount("Summary Savings 2", 2)

	insert := func(accountID int64, direction models.TransactionDirection, amount int64, date time.Time) int64 {
		res, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accountID,
			Direction: direction,
			Amount:    decimal.NewFromInt(amount),
			TxnDate:   date,
		})
		s.Require().NoError(err)
		return res.ID
	}

	newTemplate := func(name, templateType string, accountID int64, toAccountID *int64, direction *models.TransactionDirection, amount int64, maxRuns *int) int64 {
		nextRun := utils.LocalMidnightUTC(now.AddDate(0, 0, 10), time.UTC)
		t := models.TransactionTemplate{
			Name:         name,
			UserID:       userID,
			AccountID:    accountID,
			ToAccountID:  toAccountID,
			TemplateType: templateType,
			Direction:    direction,
			Amount:       decimal.NewFromInt(amount),
			Frequency:    "monthly",
			DayOfMonth:   nextRun.Day(),
			NextRunAt:    nextRun,
			MaxRuns:      maxRuns,
			IsActive:     true,
		}
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&t).Error)
		return t.ID
	}

	income := models.TxnDirectionIncome
	expense := models.TxnDirectionExpense
	once := 1

	salaryID := newTemplate("Salary", "transaction", checkingID, nil, &income, 3000, nil)
	rentID := newTemplate("Rent", "transaction", checkingID, nil, &expense, 1000, nil)
	toSavingsID := newTemplate("To savings", "transfer", checkingID, &savingsID, nil, 500, nil)
	newTemplate("Savings fee", "transaction", savingsID, nil, &expense, 200, nil)
	newTemplate("Savings interest", "transaction", savingsID, nil, &income, 20, nil)
	newTemplate("Savings sweep", "transfer", savingsID, &secondSavingsID, nil, 30, nil)
	repairID := newTemplate("Car repair", "transaction", checkingID, nil, &expense, 250, &once)
	moveID := newTemplate("Move to second checking", "transfer", checkingID, &secondCheckingID, nil, 60, &once)

	// The salary run is covered by its recurring projection. The one-off repair deactivates
	// after its run, so its row is no longer projected and must count as spent.
	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, salaryID))
	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, repairID))
	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, toSavingsID))
	s.Require().NoError(svc.ExecuteTemplateEarly(s.Ctx, userID, moveID))

	transfer := func(sourceID, destinationID int64, amount int64) {
		_, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
			SourceID:      sourceID,
			DestinationID: destinationID,
			Amount:        decimal.NewFromInt(amount),
			CreatedAt:     today,
		})
		s.Require().NoError(err)
	}
	transfer(checkingID, savingsID, 300)
	transfer(savingsID, checkingID, 100)
	transfer(checkingID, secondCheckingID, 70)

	insertRun := func(templateID, amount int64, date time.Time) {
		_, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID:  checkingID,
			Direction:  expense,
			Amount:     decimal.NewFromInt(amount),
			TxnDate:    date,
			TemplateID: &templateID,
		})
		s.Require().NoError(err)
	}
	insertRun(rentID, 980, today)

	insert(checkingID, income, 150, today)
	insert(checkingID, expense, 80, today)
	insert(checkingID, expense, 60, monthStart.AddDate(0, 0, -3))
	insert(savingsID, expense, 40, today)
	archivedID := insert(checkingID, expense, 75, today)
	s.Require().NoError(svc.DeleteTransaction(s.Ctx, userID, archivedID))

	summary, err := svc.GetTemplateSummary(s.Ctx, userID, now.Year(), int(now.Month()), now)
	s.Require().NoError(err)

	s.True(decimal.NewFromInt(3150).Equal(summary.CurrentIncome), "current income: got %s", summary.CurrentIncome)
	s.True(decimal.NewFromInt(1310).Equal(summary.CurrentExpense), "current expense: got %s", summary.CurrentExpense)
	s.True(decimal.NewFromInt(3000).Equal(summary.MonthlyIncome), "projected income leaves out savings interest: got %s", summary.MonthlyIncome)
	s.True(decimal.NewFromInt(1000).Equal(summary.MonthlyExpense), "projected expense leaves out the savings fee: got %s", summary.MonthlyExpense)
	s.True(decimal.NewFromInt(230).Equal(summary.ThisMonthExpense), "the 250 repair that ran, and rent posted 20 under its usual amount: got %s", summary.ThisMonthExpense)
	s.True(decimal.NewFromInt(60).Equal(summary.ThisMonthTransfer), "the checking-to-checking one-off counts one leg: got %s", summary.ThisMonthTransfer)
	s.True(decimal.NewFromInt(500).Equal(summary.MonthlyTransfer), "projected transfers leave out the savings sweep: got %s", summary.MonthlyTransfer)

	// 3000 salary - 980 posted rent - 500 to savings + 150 income - 80 expense - 250 repair
	// - 300 out to savings + 100 in from savings; the checking-to-checking 70 and 60 cancel out
	s.True(decimal.NewFromInt(1140).Equal(summary.ProjectedNet), "projected net: got %s", summary.ProjectedNet)

	gymID := newTemplate("Gym", "transaction", checkingID, nil, &expense, 40, nil)
	insertRun(rentID, 950, monthStart.AddDate(0, 0, -5))
	insertRun(gymID, 40, monthStart.AddDate(0, 0, -4))
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.TransactionTemplate{}).
		Where("id = ?", gymID).Update("is_active", false).Error)

	savingsRunDate := monthStart.AddDate(0, 0, -6)
	_, err = svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
		SourceID:      checkingID,
		DestinationID: savingsID,
		Amount:        decimal.NewFromInt(400),
		CreatedAt:     savingsRunDate,
	})
	s.Require().NoError(err)
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("user_id = ? AND transaction_type = ? AND txn_date = ?", userID, models.TxnTypeTransfer, savingsRunDate).
		Update("template_id", toSavingsID).Error)

	prevMonth := monthStart.AddDate(0, -1, 0)
	prev, err := svc.GetTemplateSummary(s.Ctx, userID, prevMonth.Year(), int(prevMonth.Month()), now)
	s.Require().NoError(err)

	s.True(prev.CurrentIncome.IsZero(), "previous month income: got %s", prev.CurrentIncome)
	s.True(decimal.NewFromInt(1050).Equal(prev.CurrentExpense), "previous month expense: got %s", prev.CurrentExpense)
	s.True(prev.MonthlyIncome.IsZero(), "salary did not run last month: got %s", prev.MonthlyIncome)
	s.True(decimal.NewFromInt(400).Equal(prev.MonthlyTransfer), "the savings transfer counts its run once: got %s", prev.MonthlyTransfer)
	s.True(decimal.NewFromInt(990).Equal(prev.MonthlyExpense), "rent and the now inactive gym at their run amounts: got %s", prev.MonthlyExpense)

	// -950 rent - 40 gym - 60 expense - 400 to savings
	s.True(decimal.NewFromInt(-1450).Equal(prev.ProjectedNet), "previous month net: got %s", prev.ProjectedNet)
}

func (s *TransactionServiceTestSuite) TestRestoreTransaction_BlockedForNonEditableTypes() {
	accSvc := s.TC.App.AccountService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(100000)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Restore Guard Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	expense, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(500),
		TxnDate:   today,
	})
	s.Require().NoError(err)

	// The trigger rejects any update of an already soft-deleted row, so retype and
	// delete in one statement.
	err = s.TC.DB.WithContext(s.Ctx).Exec(
		"UPDATE transactions SET transaction_type = ?, deleted_at = NOW() WHERE id = ?",
		models.TxnTypeTrade, expense.ID).Error
	s.Require().NoError(err)

	err = txnSvc.RestoreTransaction(s.Ctx, userID, expense.ID)
	s.Require().Error(err, "should block restoring a trade transaction")

	var txn models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).Unscoped().
		Where("id = ?", expense.ID).
		First(&txn).Error
	s.Require().NoError(err)
	s.NotNil(txn.DeletedAt, "transaction should still be deleted")
}

// Regression test: the first early return in UpdateTransaction (rejecting a
// non-user-editable transaction type) used to return without rolling back
// the open transaction. A leaked transaction here would hold row locks that
// block the write below, so this fails by hanging/erroring rather than by
// a simple assertion if the rollback is ever dropped again.
func (s *TransactionServiceTestSuite) TestUpdateTransaction_RejectsNonEditableType_ReleasesTransaction() {
	accSvc := s.TC.App.AccountService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(100000)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Update Guard Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	expense, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(500),
		TxnDate:   today,
	})
	s.Require().NoError(err)

	err = s.TC.DB.WithContext(s.Ctx).Exec(
		"UPDATE transactions SET transaction_type = ? WHERE id = ?",
		models.TxnTypeTrade, expense.ID).Error
	s.Require().NoError(err)

	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, expense.ID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(600),
		TxnDate:   today,
	})
	s.Require().Error(err, "should block editing a trade transaction")

	// If the earlier call leaked its transaction, this row would still be
	// locked and this insert would hang or fail.
	_, err = txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "expense",
		Amount:    decimal.NewFromInt(100),
		TxnDate:   today,
	})
	s.Require().NoError(err, "the account row should not still be locked by the rejected update")
}

// A manual balance adjustment may have its amount and date corrected, and the
// account's balance history must reflect the corrected value.
func (s *TransactionServiceTestSuite) TestUpdateTransaction_AdjustmentAllowsAmountAndDateChange() {
	accSvc := s.TC.App.AccountService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	openDate := time.Now().AddDate(0, 0, -5)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(10000)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Adjustment Edit Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      openDate,
	})
	s.Require().NoError(err)

	// Manual balance adjustment: bump balance from 10,000 to 11,000
	newBalance := decimal.NewFromInt(11000)
	_, err = accSvc.UpdateAccount(s.Ctx, userID, accID, &models.AccountReq{
		Name:          "Adjustment Edit Account",
		AccountTypeID: 5,
		Balance:       &newBalance,
		OpenedAt:      openDate,
	})
	s.Require().NoError(err)

	var adj models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND transaction_type = ?", accID, models.TxnTypeAdjustment).
		First(&adj).Error
	s.Require().NoError(err)

	newAmt := decimal.NewFromInt(1500)
	newDate := today.AddDate(0, 0, -2)
	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, adj.ID, &models.TransactionReq{
		AccountID:  adj.AccountID,
		CategoryID: adj.CategoryID,
		Direction:  adj.Direction,
		Amount:     newAmt,
		TxnDate:    newDate,
	})
	s.Require().NoError(err, "should allow changing amount and date on an adjustment transaction")

	var updated models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).Where("id = ?", adj.ID).First(&updated).Error
	s.Require().NoError(err)
	s.True(newAmt.Equal(updated.Amount), "amount should be updated to %s", newAmt.String())
	s.Equal(newDate.UTC().Truncate(24*time.Hour), updated.TxnDate.UTC().Truncate(24*time.Hour))

	var snapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, newDate.UTC().Truncate(24*time.Hour)).
		First(&snapshot).Error
	s.Require().NoError(err)
	expected := initialBalance.Add(newAmt)
	s.True(expected.Equal(snapshot.EndBalance),
		"balance at the new date should be %s, got %s", expected.String(), snapshot.EndBalance.String())
}

// An adjustment is tied to the account and category it reconciled, so account,
// category, and direction must stay fixed even though amount and date can change.
func (s *TransactionServiceTestSuite) TestUpdateTransaction_AdjustmentRejectsAccountCategoryOrDirectionChange() {
	accSvc := s.TC.App.AccountService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(10000)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Adjustment Guard Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	otherAccID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Other Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	newBalance := decimal.NewFromInt(11000)
	_, err = accSvc.UpdateAccount(s.Ctx, userID, accID, &models.AccountReq{
		Name:          "Adjustment Guard Account",
		AccountTypeID: 5,
		Balance:       &newBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	var adj models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND transaction_type = ?", accID, models.TxnTypeAdjustment).
		First(&adj).Error
	s.Require().NoError(err)

	var otherCategory models.Category
	err = s.TC.DB.WithContext(s.Ctx).Where("classification = ?", "uncategorized").First(&otherCategory).Error
	s.Require().NoError(err)

	otherDirection := models.TxnDirectionExpense
	if adj.Direction == models.TxnDirectionExpense {
		otherDirection = models.TxnDirectionIncome
	}

	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, adj.ID, &models.TransactionReq{
		AccountID:  otherAccID,
		CategoryID: adj.CategoryID,
		Direction:  adj.Direction,
		Amount:     adj.Amount,
		TxnDate:    adj.TxnDate,
	})
	s.Require().Error(err, "should block changing the account on an adjustment transaction")

	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, adj.ID, &models.TransactionReq{
		AccountID:  adj.AccountID,
		CategoryID: &otherCategory.ID,
		Direction:  adj.Direction,
		Amount:     adj.Amount,
		TxnDate:    adj.TxnDate,
	})
	s.Require().Error(err, "should block changing the category on an adjustment transaction")

	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, adj.ID, &models.TransactionReq{
		AccountID:  adj.AccountID,
		CategoryID: adj.CategoryID,
		Direction:  otherDirection,
		Amount:     adj.Amount,
		TxnDate:    adj.TxnDate,
	})
	s.Require().Error(err, "should block changing the direction on an adjustment transaction")

	var unchanged models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).Where("id = ?", adj.ID).First(&unchanged).Error
	s.Require().NoError(err)
	s.Equal(adj.AccountID, unchanged.AccountID)
	s.Equal(*adj.CategoryID, *unchanged.CategoryID)
	s.Equal(adj.Direction, unchanged.Direction)
}

// An opening transaction may have its amount corrected, but its date, account,
// category and direction are all locked - the date moves only when the account's
// own opened-at date is changed instead.
func (s *TransactionServiceTestSuite) TestUpdateTransaction_OpeningAllowsAmountOnly() {
	accSvc := s.TC.App.AccountService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	openDate := time.Now().AddDate(0, 0, -10)
	initialBalance := decimal.NewFromInt(5000)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Opening Edit Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      openDate,
	})
	s.Require().NoError(err)

	otherAccID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Other Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      openDate,
	})
	s.Require().NoError(err)

	var opening models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND transaction_type = ?", accID, models.TxnTypeOpening).
		First(&opening).Error
	s.Require().NoError(err)

	// Amount can be corrected.
	newAmt := decimal.NewFromInt(6000)
	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, opening.ID, &models.TransactionReq{
		AccountID:  opening.AccountID,
		CategoryID: opening.CategoryID,
		Direction:  opening.Direction,
		Amount:     newAmt,
		TxnDate:    opening.TxnDate,
	})
	s.Require().NoError(err, "should allow changing the amount on an opening transaction")

	// Date is locked - only the account's own opened-at date can move it.
	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, opening.ID, &models.TransactionReq{
		AccountID:  opening.AccountID,
		CategoryID: opening.CategoryID,
		Direction:  opening.Direction,
		Amount:     newAmt,
		TxnDate:    opening.TxnDate.AddDate(0, 0, -1),
	})
	s.Require().Error(err, "should block changing the date on an opening transaction")

	// Account stays fixed, like any other partially-editable transaction.
	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, opening.ID, &models.TransactionReq{
		AccountID:  otherAccID,
		CategoryID: opening.CategoryID,
		Direction:  opening.Direction,
		Amount:     newAmt,
		TxnDate:    opening.TxnDate,
	})
	s.Require().Error(err, "should block changing the account on an opening transaction")

	var unchanged models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).Where("id = ?", opening.ID).First(&unchanged).Error
	s.Require().NoError(err)
	s.True(newAmt.Equal(unchanged.Amount))
	s.Equal(opening.AccountID, unchanged.AccountID)
	s.Equal(opening.TxnDate.UTC().Truncate(24*time.Hour), unchanged.TxnDate.UTC().Truncate(24*time.Hour))
}

// Deleting an adjustment must be allowed and must reverse its effect on the
// account's balance history, the same as deleting any other user transaction.
func (s *TransactionServiceTestSuite) TestDeleteTransaction_AdjustmentAllowed() {
	accSvc := s.TC.App.AccountService
	txnSvc := s.TC.App.TransactionService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(10000)

	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Adjustment Delete Account",
		AccountTypeID: 5,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	newBalance := decimal.NewFromInt(11000)
	_, err = accSvc.UpdateAccount(s.Ctx, userID, accID, &models.AccountReq{
		Name:          "Adjustment Delete Account",
		AccountTypeID: 5,
		Balance:       &newBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	var adj models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND transaction_type = ?", accID, models.TxnTypeAdjustment).
		First(&adj).Error
	s.Require().NoError(err)

	err = txnSvc.DeleteTransaction(s.Ctx, userID, adj.ID)
	s.Require().NoError(err, "should allow deleting an adjustment transaction")

	var deleted models.Transaction
	err = s.TC.DB.WithContext(s.Ctx).Unscoped().Where("id = ?", adj.ID).First(&deleted).Error
	s.Require().NoError(err)
	s.NotNil(deleted.DeletedAt)

	var snapshot models.BalanceSnapshot
	err = s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND as_of = ?", accID, today).
		First(&snapshot).Error
	s.Require().NoError(err)
	s.True(initialBalance.Equal(snapshot.EndBalance),
		"balance should revert to %s after deleting the adjustment, got %s",
		initialBalance.String(), snapshot.EndBalance.String())
}

// Regression test: FindCategoryGroupByID used to build its query without
// reassigning the chained gorm calls, so it read .Error off a handle that
// was never executed and could never return an error. A miss silently came
// back as a zero-value group, which let UpdateCategoryGroup and
// DeleteCategoryGroup act on an id that did not exist.
func (s *TransactionServiceTestSuite) TestCategoryGroup_UpdateAndDelete_NotFoundForMissingID() {
	svc := s.TC.App.TransactionService
	userID := int64(1)

	const missingID = int64(999999)

	_, err := svc.UpdateCategoryGroup(s.Ctx, userID, missingID, &models.CategoryGroupReq{
		Name:           "Should not apply",
		Classification: "expense",
	})
	s.Require().Error(err)
	s.Require().ErrorIs(err, services.ErrCategoryGroupNotFound)

	err = svc.DeleteCategoryGroup(s.Ctx, userID, missingID)
	s.Require().Error(err)
	s.Require().ErrorIs(err, services.ErrCategoryGroupNotFound)
}

// Amount is stored as a positive magnitude with the sign held in direction.
// The amount filter matches by magnitude, so a single value returns both the
// income and the expense of that size, and excludes other amounts.
func (s *TransactionServiceTestSuite) TestFetchTransactionsPaginated_AmountFilterMatchesByMagnitude() {
	svc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	userID := int64(1)

	initialBalance := decimal.NewFromInt(50000)
	accReq := &models.AccountReq{
		Name:           "Amount Filter Account",
		AccountTypeID:  1,
		Type:           "asset",
		Subtype:        "cash",
		Classification: "current",
		Balance:        &initialBalance,
		OpenedAt:       time.Now(),
	}
	accID, err := accSvc.InsertAccount(s.Ctx, userID, accReq)
	s.Require().NoError(err, "failed to create account")

	target := decimal.NewFromFloat(42.50)
	other := decimal.NewFromFloat(99.99)
	now := time.Now()

	insert := func(direction models.TransactionDirection, amount decimal.Decimal) {
		_, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accID,
			Direction: direction,
			Amount:    amount,
			TxnDate:   now,
		})
		s.Require().NoError(err)
	}

	insert(models.TxnDirectionIncome, target)
	insert(models.TxnDirectionExpense, target)
	insert(models.TxnDirectionExpense, other)

	params := utils.PaginationParams{
		RowsPerPage: 10,
		SortField:   "created_at",
		SortOrder:   "desc",
		Filters: []utils.Filter{
			{Source: "transactions", Field: "amount", Operator: "=", Value: "42.5000"},
		},
	}

	txns, _, _, err := svc.FetchTransactionsPaginated(s.Ctx, userID, params, false, &accID)
	s.Require().NoError(err)

	s.Require().Len(txns, 2, "positive value should match both income and expense of that magnitude")
	directions := map[models.TransactionDirection]bool{}
	for _, t := range txns {
		s.True(target.Equal(t.Amount), "matched rows must have the filtered magnitude")
		directions[t.Direction] = true
	}
	s.True(directions[models.TxnDirectionIncome], "income row should match")
	s.True(directions[models.TxnDirectionExpense], "expense row should match")
}

// setCategoryRule builds an active rule that matches when the description
// contains the given substring and sets the given category.
func (s *TransactionServiceTestSuite) setCategoryRule(name, contains string, categoryID int64) *models.RuleReq {
	return &models.RuleReq{
		Name:       name,
		MatchType:  models.RuleMatchAll,
		Conditions: []models.RuleConditionReq{{Field: "description", Operator: "contains", Value: contains}},
		Actions:    []models.RuleActionReq{{ActionType: models.RuleActionSetCategory, Value: strconv.FormatInt(categoryID, 10)}},
	}
}

func (s *TransactionServiceTestSuite) uncategorizedCategoryID(userID int64) int64 {
	var c models.Category
	err := s.TC.DB.WithContext(s.Ctx).
		Where("classification = ? AND user_id = ?", "uncategorized", userID).
		First(&c).Error
	s.Require().NoError(err)
	return c.ID
}

// Insert with no category should pick the category of the first matching active
// rule, and fall back to uncategorized when nothing matches.
func (s *TransactionServiceTestSuite) TestInsertTransaction_AutoAssignsCategoryFromRule() {
	txnSvc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	rulesSvc := s.TC.App.RulesService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Auto Assign Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	catID, err := txnSvc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Groceries", Classification: "expense"})
	s.Require().NoError(err)
	_, err = rulesSvc.InsertRule(s.Ctx, userID, s.setCategoryRule("grocery rule", "spar", catID))
	s.Require().NoError(err)

	amount := decimal.NewFromInt(1000)

	// Matching description -> rule category.
	matchDesc := "SPAR market"
	matched, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID:   accID,
		CategoryID:  nil,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     today,
		Description: &matchDesc,
	})
	s.Require().NoError(err)

	var matchedTxn models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&matchedTxn, matched.ID).Error)
	s.Require().NotNil(matchedTxn.CategoryID)
	s.Equal(catID, *matchedTxn.CategoryID, "rule category should win over uncategorized")

	// No match -> uncategorized fallback.
	noMatchDesc := "random shop"
	unmatched, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID:   accID,
		CategoryID:  nil,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     today,
		Description: &noMatchDesc,
	})
	s.Require().NoError(err)

	var unmatchedTxn models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&unmatchedTxn, unmatched.ID).Error)
	s.Require().NotNil(unmatchedTxn.CategoryID)
	s.Equal(s.uncategorizedCategoryID(userID), *unmatchedTxn.CategoryID, "no rule match should stay uncategorized")
}

// Editing a transaction must not run rule matching, even when a rule now matches
// its description. Auto-assign is a create-only behaviour.
func (s *TransactionServiceTestSuite) TestUpdateTransaction_DoesNotApplyRules() {
	txnSvc := s.TC.App.TransactionService
	accSvc := s.TC.App.AccountService
	rulesSvc := s.TC.App.RulesService
	userID := int64(1)

	today := time.Now().UTC().Truncate(24 * time.Hour)
	initialBalance := decimal.NewFromInt(50000)
	accID, err := accSvc.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          "Edit No Rules Account",
		AccountTypeID: 1,
		Balance:       &initialBalance,
		OpenedAt:      today,
	})
	s.Require().NoError(err)

	// Insert uncategorized BEFORE the rule exists, so create does not auto-assign.
	desc := "coffee bar"
	amount := decimal.NewFromInt(500)
	inserted, err := txnSvc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID:   accID,
		CategoryID:  nil,
		Direction:   "expense",
		Amount:      amount,
		TxnDate:     today,
		Description: &desc,
	})
	s.Require().NoError(err)
	uncategorizedID := s.uncategorizedCategoryID(userID)

	// Now add a rule that would match the description.
	catID, err := txnSvc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "Coffee", Classification: "expense"})
	s.Require().NoError(err)
	_, err = rulesSvc.InsertRule(s.Ctx, userID, s.setCategoryRule("coffee rule", "coffee", catID))
	s.Require().NoError(err)

	// Edit keeps the transaction uncategorized; rules must not fire.
	newAmount := decimal.NewFromInt(600)
	_, err = txnSvc.UpdateTransaction(s.Ctx, userID, inserted.ID, &models.TransactionReq{
		AccountID:   accID,
		CategoryID:  &uncategorizedID,
		Direction:   "expense",
		Amount:      newAmount,
		TxnDate:     today,
		Description: &desc,
	})
	s.Require().NoError(err)

	var edited models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&edited, inserted.ID).Error)
	s.Require().NotNil(edited.CategoryID)
	s.Equal(uncategorizedID, *edited.CategoryID, "edit must not auto-assign a rule category")
}

func (s *TransactionServiceTestSuite) newBulkAccount(userID int64, balance decimal.Decimal) int64 {
	return s.newNamedAccount(userID, "Bulk Ops Account", balance)
}

func (s *TransactionServiceTestSuite) insertLedgerTxn(userID, accID int64, dir models.TransactionDirection, amount decimal.Decimal, desc string) int64 {
	d := desc
	res, err := s.TC.App.TransactionService.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID:   accID,
		Direction:   dir,
		Amount:      amount,
		TxnDate:     time.Now().UTC().Truncate(24 * time.Hour),
		Description: &d,
	})
	s.Require().NoError(err)
	return res.ID
}

// Bulk re-categorize updates every eligible ledger row to the target category.
func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_SetCategory() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(100000))

	id1 := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(1000), "a")
	id2 := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(2000), "b")

	catID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "BulkSetCategory", Classification: "expense"})
	s.Require().NoError(err)

	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:        []int64{id1, id2},
		Action:     models.BulkActionSetCategory,
		CategoryID: &catID,
	})
	s.Require().NoError(err)
	s.Equal(int64(2), res.Processed)
	s.Equal(int64(0), res.Skipped)

	for _, id := range []int64{id1, id2} {
		var tr models.Transaction
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&tr, id).Error)
		s.Require().NotNil(tr.CategoryID)
		s.Equal(catID, *tr.CategoryID)
	}
}

// Bulk description sets the same text on every eligible ledger row.
func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_SetDescription() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(100000))

	id1 := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(1000), "old-a")
	id2 := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(2000), "old-b")

	newDesc := "unified"
	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:         []int64{id1, id2},
		Action:      models.BulkActionSetDescription,
		Description: &newDesc,
	})
	s.Require().NoError(err)
	s.Equal(int64(2), res.Processed)

	for _, id := range []int64{id1, id2} {
		var tr models.Transaction
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&tr, id).Error)
		s.Require().NotNil(tr.Description)
		s.Equal(newDesc, *tr.Description)
	}
}

// Ineligible rows (an opening balance) are skipped, not rejected, and reported.
func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_SkipsIneligible() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(100000))

	id1 := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(1000), "a")

	var opening models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND transaction_type = ?", accID, models.TxnTypeOpening).
		First(&opening).Error)

	catID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "BulkSkipCategory", Classification: "expense"})
	s.Require().NoError(err)

	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:        []int64{id1, opening.ID},
		Action:     models.BulkActionSetCategory,
		CategoryID: &catID,
	})
	s.Require().NoError(err)
	s.Equal(int64(1), res.Processed)
	s.Equal(int64(1), res.Skipped)

	var openingAfter models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&openingAfter, opening.ID).Error)
	if openingAfter.CategoryID != nil {
		s.NotEqual(catID, *openingAfter.CategoryID, "opening row must not be re-categorized")
	}
}

// Bulk delete soft-deletes every eligible row.
func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_Delete() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(100000))

	id1 := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(1000), "a")
	id2 := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(2000), "b")

	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:    []int64{id1, id2},
		Action: models.BulkActionDelete,
	})
	s.Require().NoError(err)
	s.Equal(int64(2), res.Processed)

	for _, id := range []int64{id1, id2} {
		var tr models.Transaction
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&tr, id).Error)
		s.NotNil(tr.DeletedAt, "row should be soft-deleted")
	}
}

// A guard breach on any account rolls the whole delete batch back.
func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_DeleteGuardRollsBack() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.Zero)

	incomeID := s.insertLedgerTxn(userID, accID, "income", decimal.NewFromInt(10000), "in")
	expenseID := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(10000), "out")

	// Latest balance is 0; deleting the income would drop it below zero.
	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:    []int64{incomeID, expenseID},
		Action: models.BulkActionDelete,
	})
	s.Require().Error(err)
	s.Nil(res)

	for _, id := range []int64{incomeID, expenseID} {
		var tr models.Transaction
		s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&tr, id).Error)
		s.Nil(tr.DeletedAt, "no row should be deleted when the batch rolls back")
	}
}

func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_DeleteCreditLimitOverridesGoalAllocation() {
	svc := s.TC.App.TransactionService
	userID := int64(1)

	accID := s.newGoalBackedOverdraftAccount(userID, decimal.NewFromInt(1000), decimal.NewFromInt(1200))
	incomeID := s.insertLedgerTxn(userID, accID, "income", decimal.NewFromInt(500), "in")

	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:    []int64{incomeID},
		Action: models.BulkActionDelete,
	})
	s.Require().NoError(err, "credit limit should take precedence over goal allocations")
	s.Equal(int64(1), res.Processed)
}

// Assigning an expense category to an income row overwrites its direction and
// moves the balance accordingly.
func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_SetCategoryFlipsDirection() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(100000))

	incomeID := s.insertLedgerTxn(userID, accID, "income", decimal.NewFromInt(5000), "in")

	catID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "FlipExpense", Classification: "expense"})
	s.Require().NoError(err)

	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:        []int64{incomeID},
		Action:     models.BulkActionSetCategory,
		CategoryID: &catID,
	})
	s.Require().NoError(err)
	s.Equal(int64(1), res.Processed)

	var tr models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&tr, incomeID).Error)
	s.Equal(models.TxnDirectionExpense, tr.Direction)
	s.Require().NotNil(tr.CategoryID)
	s.Equal(catID, *tr.CategoryID)

	// opening 100000 + income 5000 = 105000; flipping to expense = 100000 - 5000.
	s.assertBalance(accID, decimal.NewFromInt(95000), "balance after direction flip")
}

// A direction flip that would push an account past its limit rolls back the
// whole batch, leaving direction and category untouched.
func (s *TransactionServiceTestSuite) TestBulkOperateTransactions_SetCategoryGuardRollsBack() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.Zero)

	incomeID := s.insertLedgerTxn(userID, accID, "income", decimal.NewFromInt(10000), "in")

	catID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "GuardExpense", Classification: "expense"})
	s.Require().NoError(err)

	res, err := svc.BulkOperateTransactions(s.Ctx, userID, &models.BulkTransactionReq{
		IDs:        []int64{incomeID},
		Action:     models.BulkActionSetCategory,
		CategoryID: &catID,
	})
	s.Require().Error(err)
	s.Nil(res)

	var tr models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&tr, incomeID).Error)
	s.Equal(models.TxnDirectionIncome, tr.Direction, "direction must be unchanged on rollback")
}

func (s *TransactionServiceTestSuite) TestBulkInsertTransactions_InsertsEveryRow() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))
	today := time.Now().UTC().Truncate(24 * time.Hour)

	catID, err := svc.InsertCategory(s.Ctx, userID, &models.CategoryReq{DisplayName: "BulkInsertCategory", Classification: "expense"})
	s.Require().NoError(err)

	descA, descB := "a", "b"
	res, err := svc.BulkInsertTransactions(s.Ctx, userID, &models.BulkInsertTransactionReq{
		AccountID: accID,
		TxnDate:   today,
		Rows: []models.BulkInsertRowReq{
			{Direction: "expense", Amount: decimal.NewFromInt(100), CategoryID: &catID, Description: &descA},
			{Direction: "income", Amount: decimal.NewFromInt(250), Description: &descB},
		},
	})
	s.Require().NoError(err)
	s.Equal(int64(2), res.Processed)
	s.Equal(int64(0), res.Skipped)

	var rows []models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Order("id").Find(&rows).Error)
	s.Require().Len(rows, 2)
	s.Equal(models.TxnDirectionExpense, rows[0].Direction)
	s.Require().NotNil(rows[0].CategoryID)
	s.Equal(catID, *rows[0].CategoryID)
	s.Equal(models.TxnDirectionIncome, rows[1].Direction)
	s.Require().NotNil(rows[1].Description)
	s.Equal(descB, *rows[1].Description)

	s.assertBalance(accID, decimal.NewFromInt(1150), "balance after bulk insert")
	s.assertSnapshot(accID, today, decimal.NewFromInt(1150), "today")
}

func (s *TransactionServiceTestSuite) TestBulkInsertTransactions_CumulativeLimitRollsBack() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))

	res, err := svc.BulkInsertTransactions(s.Ctx, userID, &models.BulkInsertTransactionReq{
		AccountID: accID,
		TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
		Rows: []models.BulkInsertRowReq{
			{Direction: "expense", Amount: decimal.NewFromInt(600)},
			{Direction: "expense", Amount: decimal.NewFromInt(600)},
		},
	})
	s.Require().Error(err)
	s.Nil(res)

	var appErr *apperr.Error
	s.Require().ErrorAs(err, &appErr)
	s.Equal(apperr.Validation, appErr.Kind)
	s.Contains(appErr.Message, "row 2: insufficient funds")

	var count int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&count).Error)
	s.Zero(count, "no row should be kept when the batch rolls back")
	s.assertBalance(accID, decimal.NewFromInt(1000), "balance after rollback")
}

func (s *TransactionServiceTestSuite) TestBulkInsertTransactions_RetryIsDeduplicated() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))

	keyA, keyB := "bulk-insert-key-a", "bulk-insert-key-b"
	req := &models.BulkInsertTransactionReq{
		AccountID: accID,
		TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
		Rows: []models.BulkInsertRowReq{
			{Direction: "expense", Amount: decimal.NewFromInt(100), IdempotencyKey: &keyA},
			{Direction: "expense", Amount: decimal.NewFromInt(200), IdempotencyKey: &keyB},
		},
	}

	first, err := svc.BulkInsertTransactions(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Equal(int64(2), first.Processed)

	second, err := svc.BulkInsertTransactions(s.Ctx, userID, req)
	s.Require().NoError(err)
	s.Equal(int64(0), second.Processed)
	s.Equal(int64(2), second.Skipped)

	s.assertBalance(accID, decimal.NewFromInt(700), "balance after retry")
}

func (s *TransactionServiceTestSuite) TestBulkInsertTransactions_ConcurrentRetryIsDeduplicated() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))

	keyA, keyB := "bulk-race-key-a", "bulk-race-key-b"
	req := &models.BulkInsertTransactionReq{
		AccountID: accID,
		TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
		Rows: []models.BulkInsertRowReq{
			{Direction: "expense", Amount: decimal.NewFromInt(100), IdempotencyKey: &keyA},
			{Direction: "expense", Amount: decimal.NewFromInt(200), IdempotencyKey: &keyB},
		},
	}

	start := make(chan struct{})
	results := make([]*models.BulkTransactionResult, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			results[i], errs[i] = svc.BulkInsertTransactions(s.Ctx, userID, req)
		}()
	}
	close(start)
	wg.Wait()

	var processed, skipped int64
	for i := range 2 {
		s.Require().NoError(errs[i], "request %d", i)
		processed += results[i].Processed
		skipped += results[i].Skipped
	}
	s.Equal(int64(2), processed)
	s.Equal(int64(2), skipped)

	var count int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&count).Error)
	s.Equal(int64(2), count)
	s.assertBalance(accID, decimal.NewFromInt(700), "balance after concurrent retry")
}

func (s *TransactionServiceTestSuite) TestBulkInsertTransactions_RejectsNonPositiveAmount() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))

	for _, amount := range []decimal.Decimal{decimal.Zero, decimal.NewFromInt(-50)} {
		_, err := svc.BulkInsertTransactions(s.Ctx, userID, &models.BulkInsertTransactionReq{
			AccountID: accID,
			TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
			Rows: []models.BulkInsertRowReq{
				{Direction: "expense", Amount: decimal.NewFromInt(100)},
				{Direction: "expense", Amount: amount},
			},
		})
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr, "amount %s", amount)
		s.Equal(apperr.Validation, appErr.Kind)
		s.Contains(appErr.Message, "row 2: amount must be greater than zero")
	}

	var count int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&count).Error)
	s.Zero(count)
	s.assertBalance(accID, decimal.NewFromInt(1000), "balance after rejected amounts")
}

func (s *TransactionServiceTestSuite) TestBulkInsertTransactions_RejectsDuplicateKeys() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newBulkAccount(userID, decimal.NewFromInt(1000))

	key := "bulk-duplicate-key"
	_, err := svc.BulkInsertTransactions(s.Ctx, userID, &models.BulkInsertTransactionReq{
		AccountID: accID,
		TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
		Rows: []models.BulkInsertRowReq{
			{Direction: "expense", Amount: decimal.NewFromInt(100), IdempotencyKey: &key},
			{Direction: "expense", Amount: decimal.NewFromInt(200), IdempotencyKey: &key},
		},
	})
	var appErr *apperr.Error
	s.Require().ErrorAs(err, &appErr)
	s.Equal(apperr.Validation, appErr.Kind)
	s.Equal("row 2: duplicate idempotency key", appErr.Message)

	var count int64
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type <> ?", accID, models.TxnTypeOpening).
		Count(&count).Error)
	s.Zero(count)
	s.assertBalance(accID, decimal.NewFromInt(1000), "balance after rejected batch")
}

func (s *TransactionServiceTestSuite) newTransferTemplate(userID, srcID, dstID int64, name string, amount decimal.Decimal) int64 {
	nextRun := utils.LocalMidnightUTC(time.Now().AddDate(0, 0, 10), time.UTC)
	template := models.TransactionTemplate{
		Name:         name,
		UserID:       userID,
		AccountID:    srcID,
		ToAccountID:  &dstID,
		TemplateType: "transfer",
		Amount:       amount,
		Frequency:    "monthly",
		DayOfMonth:   nextRun.Day(),
		NextRunAt:    nextRun,
		IsActive:     true,
	}
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).Create(&template).Error)
	return template.ID
}

func (s *TransactionServiceTestSuite) newNamedAccount(userID int64, name string, balance decimal.Decimal) int64 {
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, userID, &models.AccountReq{
		Name:          name,
		AccountTypeID: 1,
		Balance:       &balance,
		OpenedAt:      time.Now().AddDate(0, 0, -30),
	})
	s.Require().NoError(err)
	return accID
}

func (s *TransactionServiceTestSuite) assertAcceptedWithinLimit(errs []error, want int) {
	accepted := 0
	for _, err := range errs {
		if err == nil {
			accepted++
			continue
		}
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr, "only limit rejections may fail")
		s.Require().Equal(apperr.Validation, appErr.Kind, "unexpected error: %v", err)
	}
	s.Equal(want, accepted, "accepted writes")
}

func (s *TransactionServiceTestSuite) TestInsertTransaction_ConcurrentExpensesStayWithinLimit() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newNamedAccount(userID, "Race Account", decimal.NewFromInt(1000))
	today := time.Now().UTC().Truncate(24 * time.Hour)

	errs := s.RunConcurrently(20, func(int) error {
		_, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
			AccountID: accID,
			Direction: "expense",
			Amount:    decimal.NewFromInt(100),
			TxnDate:   today,
		})
		return err
	})

	s.assertAcceptedWithinLimit(errs, 10)
	s.assertBalance(accID, decimal.Zero, "balance after racing expenses")
	s.assertSnapshot(accID, today, decimal.Zero, "today")
}

func (s *TransactionServiceTestSuite) TestInsertTransfer_ConcurrentTransfersStayWithinLimit() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	srcID := s.newNamedAccount(userID, "Race Source", decimal.NewFromInt(1000))
	destID := s.newNamedAccount(userID, "Race Destination", decimal.Zero)

	errs := s.RunConcurrently(20, func(int) error {
		_, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
			SourceID:      srcID,
			DestinationID: destID,
			Amount:        decimal.NewFromInt(100),
			CreatedAt:     time.Now(),
		})
		return err
	})

	s.assertAcceptedWithinLimit(errs, 10)
	s.assertBalance(srcID, decimal.Zero, "source balance")
	s.assertBalance(destID, decimal.NewFromInt(1000), "destination balance")
}

func (s *TransactionServiceTestSuite) TestConcurrentWrites_OppositeTransfersDoNotDeadlock() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	accounts := []int64{
		s.newNamedAccount(userID, "Churn A", decimal.NewFromInt(100000)),
		s.newNamedAccount(userID, "Churn B", decimal.NewFromInt(100000)),
	}

	// Ten expenses of 10 per account: the first five get edited, the last five deleted
	existing := make(map[int64][]int64)
	for _, accID := range accounts {
		for range 10 {
			existing[accID] = append(existing[accID], s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(10), "churn"))
		}
	}

	errs := s.RunConcurrently(40, func(i int) error {
		acc, other := accounts[i%2], accounts[(i+1)%2]
		slot := i / 2 % 5
		switch i / 2 / 5 {
		case 0:
			_, err := svc.InsertTransfer(s.Ctx, userID, &models.TransferReq{
				SourceID: acc, DestinationID: other, Amount: decimal.NewFromInt(7), CreatedAt: time.Now(),
			})
			return err
		case 1:
			_, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
				AccountID: acc, Direction: "expense", Amount: decimal.NewFromInt(3), TxnDate: today,
			})
			return err
		case 2:
			_, err := svc.UpdateTransaction(s.Ctx, userID, existing[acc][slot], &models.TransactionReq{
				AccountID: acc, Direction: "expense", Amount: decimal.NewFromInt(20), TxnDate: today,
			})
			return err
		default:
			return svc.DeleteTransaction(s.Ctx, userID, existing[acc][5+slot])
		}
	})
	for i, err := range errs {
		s.Require().NoError(err, "call %d", i)
	}

	// 100000 - 10*10 seeded - 5*3 inserted - 5*10 from edits + 5*10 deleted; transfers net to zero
	want := decimal.NewFromInt(99885)
	for _, accID := range accounts {
		s.assertBalance(accID, want, "churned account")
		s.assertSnapshot(accID, today, want, "churned account today")
	}
}

func (s *TransactionServiceTestSuite) TestUpdateTransaction_ConcurrentDeleteReturnsNotFound() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	accID := s.newNamedAccount(userID, "Edit Race Account", decimal.NewFromInt(1000))
	txnID := s.insertLedgerTxn(userID, accID, "expense", decimal.NewFromInt(10), "edit me")

	// An in-flight delete, holding the account lock the way DeleteTransaction does
	deleter := s.LockAccount(accID)
	s.Require().NoError(deleter.Exec(`UPDATE transactions SET deleted_at = NOW() WHERE id = ?`, txnID).Error)

	err := s.WaitsFor(func() error { return deleter.Commit().Error }, func() error {
		_, err := svc.UpdateTransaction(s.Ctx, userID, txnID, &models.TransactionReq{
			AccountID: accID, Direction: "expense", Amount: decimal.NewFromInt(20), TxnDate: today,
		})
		return err
	})
	s.Require().ErrorIs(err, services.ErrTransactionNotFound)
}

func (s *TransactionServiceTestSuite) TestUpdateTransaction_ConcurrentMoveReturnsConflict() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	today := time.Now().UTC().Truncate(24 * time.Hour)
	fromID := s.newNamedAccount(userID, "Move From", decimal.NewFromInt(1000))
	toID := s.newNamedAccount(userID, "Move To", decimal.NewFromInt(1000))
	txnID := s.insertLedgerTxn(userID, fromID, "expense", decimal.NewFromInt(10), "move me")

	mover := s.LockAccount(fromID)
	s.Require().NoError(mover.Exec(`UPDATE transactions SET account_id = ? WHERE id = ?`, toID, txnID).Error)

	err := s.WaitsFor(func() error { return mover.Commit().Error }, func() error {
		_, err := svc.UpdateTransaction(s.Ctx, userID, txnID, &models.TransactionReq{
			AccountID: fromID, Direction: "expense", Amount: decimal.NewFromInt(20), TxnDate: today,
		})
		return err
	})
	s.Require().ErrorIs(err, services.ErrTransactionChanged)

	var moved models.Transaction
	s.Require().NoError(s.TC.DB.WithContext(s.Ctx).First(&moved, txnID).Error)
	s.Equal(toID, moved.AccountID, "the rejected edit must not move the row back")
	s.True(decimal.NewFromInt(10).Equal(moved.Amount), "the rejected edit must not change the amount")
}

func (s *TransactionServiceTestSuite) TestInsertTransaction_CapitalizedExpenseChecksLimit() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newNamedAccount(userID, "Case Account", decimal.NewFromInt(100))

	_, err := svc.InsertTransaction(s.Ctx, userID, &models.TransactionReq{
		AccountID: accID,
		Direction: "Expense",
		Amount:    decimal.NewFromInt(500),
		TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
	})
	s.Require().ErrorContains(err, "insufficient funds")
	s.assertBalance(accID, decimal.NewFromInt(100), "balance after rejected expense")
}

func (s *TransactionServiceTestSuite) TestUpdateTransaction_CapitalizedExpenseChecksLimit() {
	svc := s.TC.App.TransactionService
	userID := int64(1)
	accID := s.newNamedAccount(userID, "Case Account", decimal.NewFromInt(100))
	txnID := s.insertLedgerTxn(userID, accID, "income", decimal.NewFromInt(10), "flip me")

	_, err := svc.UpdateTransaction(s.Ctx, userID, txnID, &models.TransactionReq{
		AccountID: accID,
		Direction: "EXPENSE",
		Amount:    decimal.NewFromInt(500),
		TxnDate:   time.Now().UTC().Truncate(24 * time.Hour),
	})
	s.Require().ErrorContains(err, "insufficient funds")
	s.assertBalance(accID, decimal.NewFromInt(110), "balance after rejected edit")
}
