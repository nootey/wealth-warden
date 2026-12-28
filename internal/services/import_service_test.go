//go:build integration

package services_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/services"
	"wealth-warden/internal/tests"
	"wealth-warden/pkg/finance"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
)

type ImportServiceSuite struct {
	tests.ServiceIntegrationSuite
}

func TestIntegrationImportServiceSuite(t *testing.T) {
	suite.Run(t, new(ImportServiceSuite))
}

func (s *ImportServiceSuite) bankPayload(identifier string, ids ...string) models.TxnImportPayload {
	lastYear := time.Date(time.Now().Year()-1, 3, 10, 0, 0, 0, 0, time.UTC)
	p := models.TxnImportPayload{Identifier: identifier, GeneratedAt: time.Now().UTC()}
	for i, id := range ids {
		extID := id
		p.Txns = append(p.Txns, models.JSONTxn{
			TransactionType: "expense",
			Amount:          "10.00",
			Currency:        "EUR",
			TxnDate:         lastYear.AddDate(0, 0, i),
			Category:        "(uncategorized)",
			Description:     "SHOP " + id,
			ExternalTxnID:   &extID,
		})
	}
	return p
}

func (s *ImportServiceSuite) TestTradeImportFee() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })
	prices := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"chart":{"result":[{"meta":{"symbol":"IWDA.AS","currency":"EUR"},"timestamp":[1700000000],"indicators":{"quote":[{"close":[100]}]}}]}}`))
	}))
	s.T().Cleanup(prices.Close)
	s.T().Setenv("FINANCE_API_BASE_URL", prices.URL)

	day := time.Date(time.Now().Year()-1, 3, 12, 0, 0, 0, 0, time.UTC)
	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name: "Broker", AccountTypeID: 5, Balance: &balance, OpenedAt: day.AddDate(0, 0, -5),
	})
	s.Require().NoError(err)
	mappings := []models.TransferMapping{{Name: "IWDA", AccountID: accID}}

	run := func(identifier string, fee *string) (models.Import, error) {
		price := "110"
		payload, err := json.Marshal(models.TxnImportPayload{
			Identifier: identifier, GeneratedAt: time.Now().UTC(),
			TradeTransfers: []models.JSONTxn{{TransactionType: "buy", Category: "IWDA", Amount: "1", Currency: "EUR", TxnDate: day, Fee: fee, TradePrice: &price}},
		})
		s.Require().NoError(err)
		s.Require().NoError(s.TC.App.ImportService.TransferInvestmentsTrades(s.Ctx, seedUserID, payload, models.InvestmentTradesPayload{TradeMappings: mappings}))

		var imp models.Import
		s.Require().NoError(s.TC.DB.Where("user_id = ? AND sub_type = 'trades'", seedUserID).Last(&imp).Error)
		runErr := s.TC.App.ImportService.RunTransferTrades(s.Ctx, seedUserID, imp.ID, mappings)
		s.Require().NoError(s.TC.DB.First(&imp, imp.ID).Error)
		return imp, runErr
	}

	badFee := "free"
	imp, err := run("badfee", &badFee)
	s.Require().Error(err)
	s.Equal(models.ImportStatusFailed, imp.Status)
	s.Require().NotNil(imp.Error)
	s.Contains(*imp.Error, `invalid fee: "free"`)

	imp, err = run("nofee", nil)
	s.Require().NoError(err, "the fee is optional")
	s.Equal(models.ImportStatusSuccess, imp.Status)

	var trade models.InvestmentTrade
	s.Require().NoError(s.TC.DB.Where("import_id = ?", imp.ID).First(&trade).Error)
	s.True(trade.Fee.IsZero(), "got fee %s", trade.Fee)

	var bal models.Balance
	s.Require().NoError(s.TC.DB.Where("account_id = ?", accID).First(&bal).Error)
	s.True(decimal.NewFromInt(890).Equal(bal.Balance), "got balance %s", bal.Balance)
}

// Re-importing a statement must skip rows the account already holds and keep the bank's description.
func (s *ImportServiceSuite) TestBankImportSkipsKnownExternalIDs() {
	// The service writes the payload under ./storage relative to the test's cwd.
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-2, 0, 0),
	})
	s.Require().NoError(err)

	id1, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, s.bankPayload("nlb_a", "TX1", "TX2"))
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, id1, accID, models.ImportTypeBank))

	id2, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, s.bankPayload("nlb_b", "TX2", "TX3"))
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, id2, accID, models.ImportTypeBank))

	// TX2 repeats across both imports, so only three unique rows must land.
	var txns []models.Transaction
	s.Require().NoError(s.TC.DB.Where("account_id = ? AND external_txn_id IS NOT NULL", accID).Order("external_txn_id").Find(&txns).Error)
	s.Require().Len(txns, 3)
	s.Equal("TX1", *txns[0].ExternalTxnID)
	s.Equal("SHOP TX1", *txns[0].Description)

	var imp models.Import
	s.Require().NoError(s.TC.DB.Where("name LIKE ?", "txns_nlb_b%").First(&imp).Error)
	s.Equal(models.ImportTypeBank, imp.Type)
}

// A rule import that references a missing category must fail and store the
// client-facing reason, so the client can show why it failed.
func (s *ImportServiceSuite) TestFailedRuleImportStoresClientFacingError() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	payload := models.RuleImportPayload{
		GeneratedAt: time.Now().UTC(),
		Rules: []models.RuleExport{{
			Name:      "missing category rule",
			IsActive:  true,
			MatchType: models.RuleMatchAll,
			Conditions: []models.RuleConditionExport{
				{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "spar"},
			},
			Actions: []models.RuleActionExport{
				{ActionType: models.RuleActionSetCategory, Value: "no such category"},
			},
		}},
	}

	impID, err := s.TC.App.ImportService.ImportRules(s.Ctx, seedUserID, payload)
	s.Require().NoError(err)

	err = s.TC.App.ImportService.RunImportRules(s.Ctx, seedUserID, impID)
	s.Require().Error(err)

	var imp models.Import
	s.Require().NoError(s.TC.DB.Where("id = ?", impID).First(&imp).Error)
	s.Equal(models.ImportStatusFailed, imp.Status)
	s.Require().NotNil(imp.Error)
	s.Equal(`The category "no such category" from the rule "missing category rule" was not found`, *imp.Error)
}

// A bank row with a manual category id that does not exist must record the
// client-facing reason, not the raw gorm error it fails on.
func (s *ImportServiceSuite) TestFailedTxnImportStoresClientFacingError() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-2, 0, 0),
	})
	s.Require().NoError(err)

	payload := s.bankPayload("nlb_badcat", "TXB1")
	badCategory := int64(999999)
	payload.Txns[0].CategoryID = &badCategory

	impID, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, payload)
	s.Require().NoError(err)

	err = s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, impID, accID, models.ImportTypeBank)
	s.Require().Error(err)

	var imp models.Import
	s.Require().NoError(s.TC.DB.Where("id = ?", impID).First(&imp).Error)
	s.Equal(models.ImportStatusFailed, imp.Status)
	s.Require().NotNil(imp.Error)
	s.Equal("The selected category does not exist", *imp.Error)
}

// A transaction dated on the account's opening day must be allowed, not just the day after.
func (s *ImportServiceSuite) TestBankImportAllowsTxnOnAccountOpenDate() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	openedAt := time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC)
	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      openedAt,
	})
	s.Require().NoError(err)

	extID := "TX1"
	payload := models.TxnImportPayload{
		Identifier:  "nlb_open_day",
		GeneratedAt: time.Now().UTC(),
		Txns: []models.JSONTxn{{
			TransactionType: "expense",
			Amount:          "10.00",
			Currency:        "EUR",
			TxnDate:         openedAt,
			Category:        "(uncategorized)",
			Description:     "SHOP TX1",
			ExternalTxnID:   &extID,
		}},
	}

	impID, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, payload)
	s.Require().NoError(err, "a txn dated the same day the account opened must be allowed")
	s.Require().NoError(s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, impID, accID, models.ImportTypeBank))
}

// The earliest txn_date must be found across all rows, not just the first one in the array,
// since a bank export or a hand-edited custom import isn't guaranteed to arrive sorted.
func (s *ImportServiceSuite) TestBankImportRejectsOutOfOrderTxnBeforeAccountOpen() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	openedAt := time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC)
	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      openedAt,
	})
	s.Require().NoError(err)

	extID1, extID2 := "TX1", "TX2"
	payload := models.TxnImportPayload{
		Identifier:  "nlb_unsorted",
		GeneratedAt: time.Now().UTC(),
		Txns: []models.JSONTxn{
			{
				TransactionType: "expense",
				Amount:          "10.00",
				Currency:        "EUR",
				TxnDate:         openedAt.AddDate(0, 0, 5),
				Description:     "SHOP TX1",
				ExternalTxnID:   &extID1,
			},
			{
				TransactionType: "expense",
				Amount:          "10.00",
				Currency:        "EUR",
				TxnDate:         openedAt.AddDate(0, 0, -1),
				Description:     "SHOP TX2",
				ExternalTxnID:   &extID2,
			},
		},
	}

	_, err = s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, payload)
	s.Require().Error(err, "a later row dated before the account opened must still be caught")
	status, _ := apperr.Resolve(err)
	s.Equal(http.StatusConflict, status)
}

// Re-importing the custom accounts export must not re-create an account the user already has.
func (s *ImportServiceSuite) TestImportAccountsSkipsDuplicateName() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	balance := decimal.NewFromInt(500)
	_, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-1, 0, 0),
	})
	s.Require().NoError(err)

	payload := models.AccImportPayload{
		GeneratedAt: time.Now().UTC(),
		Accounts: []models.AccountExport{
			{Name: "Checking", Balance: decimal.NewFromInt(999), Currency: "EUR", OpenedAt: time.Now().UTC()},
			{Name: "Savings", Balance: decimal.NewFromInt(200), Currency: "EUR", OpenedAt: time.Now().UTC()},
		},
	}
	payload.Accounts[0].AccountType.Type, payload.Accounts[0].AccountType.SubType = "cash", "checking"
	payload.Accounts[1].AccountType.Type, payload.Accounts[1].AccountType.SubType = "cash", "checking"

	accImpID, err := s.TC.App.ImportService.ImportAccounts(s.Ctx, seedUserID, payload, true)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportAccounts(s.Ctx, seedUserID, accImpID, true))

	var checkingCount int64
	s.Require().NoError(s.TC.DB.Model(&models.Account{}).Where("user_id = ? AND name = ?", seedUserID, "Checking").Count(&checkingCount).Error)
	s.Equal(int64(1), checkingCount, "the duplicate account must not be re-created")

	var savingsCount int64
	s.Require().NoError(s.TC.DB.Model(&models.Account{}).Where("user_id = ? AND name = ?", seedUserID, "Savings").Count(&savingsCount).Error)
	s.Equal(int64(1), savingsCount, "the new account must still be created")
}

// Re-importing the custom categories export must not re-create, or touch, a category the user already has.
func (s *ImportServiceSuite) TestImportCategoriesSkipsDuplicateNameAndClassification() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	_, err := s.TC.App.TransactionService.InsertCategory(s.Ctx, seedUserID, &models.CategoryReq{DisplayName: "Household", Classification: "expense"})
	s.Require().NoError(err)

	payload := models.CategoryImportPayload{
		GeneratedAt: time.Now().UTC(),
		Categories: []models.CategoryExport{
			{Name: "household", DisplayName: "Household Renamed", Classification: "expense"},
			{Name: "utilities", DisplayName: "Utilities", Classification: "expense"},
		},
	}

	catImpID, err := s.TC.App.ImportService.ImportCategories(s.Ctx, seedUserID, payload)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportCategories(s.Ctx, seedUserID, catImpID))

	var household models.Category
	s.Require().NoError(s.TC.DB.Where("user_id = ? AND name = ?", seedUserID, "household").First(&household).Error)
	s.Equal("Household", household.DisplayName, "the existing category must not be overwritten by the duplicate import row")

	var householdCount int64
	s.Require().NoError(s.TC.DB.Model(&models.Category{}).Where("user_id = ? AND name = ?", seedUserID, "household").Count(&householdCount).Error)
	s.Equal(int64(1), householdCount, "no duplicate household category must be created")

	var utilCount int64
	s.Require().NoError(s.TC.DB.Model(&models.Category{}).Where("user_id = ? AND name = ?", seedUserID, "utilities").Count(&utilCount).Error)
	s.Equal(int64(1), utilCount, "the new category must still be created")
}

func (s *ImportServiceSuite) TestImportCategoriesKeepsNecessity() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	need, want := models.CategoryNecessityNeed, models.CategoryNecessityWant
	payload := models.CategoryImportPayload{
		GeneratedAt: time.Now().UTC(),
		Categories: []models.CategoryExport{
			{Name: "pharmacy", DisplayName: "Pharmacy", Classification: "expense", Necessity: &need},
			{Name: "concerts", DisplayName: "Concerts", Classification: "expense"},
		},
	}

	catImpID, err := s.TC.App.ImportService.ImportCategories(s.Ctx, seedUserID, payload)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportCategories(s.Ctx, seedUserID, catImpID))

	var pharmacy, concerts models.Category
	s.Require().NoError(s.TC.DB.Where("user_id = ? AND name = ?", seedUserID, "pharmacy").First(&pharmacy).Error)
	s.Require().NoError(s.TC.DB.Where("user_id = ? AND name = ?", seedUserID, "concerts").First(&concerts).Error)
	s.Equal(&need, pharmacy.Necessity)
	s.Equal(&want, concerts.Necessity)
}

const nlbCSVHeader = "Opis/Description;Kategorija/Category;+/-;Znesek/Amount;Valuta/Currency;Datum placila/Value date;Naziv/Counter party name;Racun/Counter party Account;Status/Status;BIC koda/BIC Code;Tecaj/Foreign Exchange rate;Referenca/Creditor Reference;Datum poravnave/Settlement date;Stroski/Additional Charges;Naslov/Counter party Address;ID transakcije/Transaction ID;Namen/Purpose"

func nlbCSV(rows ...string) *strings.Reader {
	return strings.NewReader("\xEF\xBB\xBF" + nlbCSVHeader + "\r\n" + strings.Join(rows, "\r\n") + "\r\n")
}

// An inflow and an outflow export overlap on the bank ID; the merged payload must hold each row once and span both months.
func (s *ImportServiceSuite) TestParseBankStatementsMergesFiles() {
	files := []models.BankStatementFile{
		{Name: "inflow.csv", Reader: nlbCSV(
			"PLACA;;+;1000,00;EUR;10/01/2017;ACME;SI56;;;;NRC;10/01/2017;;;TX1;PLACA",
			"NADOMESTILO;;-;0,26;EUR;15/02/2017;;;;;;NRC;15/02/2017;;;TX2;NADOMESTILO",
		)},
		{Name: "outflow.csv", Reader: nlbCSV(
			"NADOMESTILO;;-;0,26;EUR;15/02/2017;;;;;;NRC;15/02/2017;;;TX2;NADOMESTILO",
			"TRGOVINA;;-;19,90;EUR;03/03/2017;SPAR;;;;;NRC;03/03/2017;;;TX3;TRGOVINA",
		)},
	}

	payload, err := s.TC.App.ImportService.ParseBankStatements("nlb", files)
	s.Require().NoError(err)
	s.Equal("nlb_2017-01_2017-03", payload.Identifier)
	s.Require().Len(payload.Txns, 3)
	s.Equal("TX1", *payload.Txns[0].ExternalTxnID)
	s.Equal("TX3", *payload.Txns[2].ExternalTxnID)
}

// Snapshots are rebuilt once per account at the end, so every day must still match the
// transactions, in the account's own currency, and a delete must undo it all.
func (s *ImportServiceSuite) TestImportTransferAndDeleteKeepSnapshotsRight() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })
	svc := s.TC.App.ImportService
	first := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -20)

	open := func(name string, typeID, amount int64) int64 {
		balance := decimal.NewFromInt(amount)
		id, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
			Name: name, AccountTypeID: typeID, Balance: &balance, OpenedAt: first.AddDate(0, 0, -5),
		})
		s.Require().NoError(err)
		return id
	}
	checkingID, brokerID := open("Checking", checkingTypeID, 1000), open("Broker", 5, 100)
	s.Require().NoError(s.TC.DB.Exec("UPDATE accounts SET currency = 'USD' WHERE id = ?", brokerID).Error)

	row := func(kind, category, amount string, day int) models.JSONTxn {
		return models.JSONTxn{TransactionType: kind, Category: category, Amount: amount, Currency: "EUR", TxnDate: first.AddDate(0, 0, day)}
	}
	impID, err := svc.ImportTransactions(s.Ctx, seedUserID, checkingID, "custom", models.TxnImportPayload{
		Identifier:          "snapshots",
		GeneratedAt:         time.Now().UTC(),
		Txns:                []models.JSONTxn{row("expense", "food", "30", 10), row("income", "pay", "200", 2)},
		InvestmentTransfers: []models.JSONTxn{row("investments", "etf", "50", 8), row("investments", "etf", "20", 4)},
	})
	s.Require().NoError(err)
	s.Require().NoError(svc.RunImportTransactions(s.Ctx, seedUserID, impID, checkingID, "custom"))
	s.Require().NoError(svc.RunTransferInvestments(s.Ctx, seedUserID, impID, checkingID,
		[]models.TransferMapping{{Name: "etf", AccountID: brokerID}}))

	assertDays := func(accID int64, currency string, want map[int]int64) {
		for day, amount := range want {
			var snap models.BalanceSnapshot
			s.Require().NoError(s.TC.DB.Where("account_id = ? AND as_of = ?", accID, first.AddDate(0, 0, day)).First(&snap).Error)
			s.True(decimal.NewFromInt(amount).Equal(snap.EndBalance), "account %d day %d: want %d, got %s", accID, day, amount, snap.EndBalance)
			s.Equal(currency, snap.Currency, "account %d day %d", accID, day)
		}
	}
	assertBalance := func(accID, want int64) {
		var bal models.Balance
		s.Require().NoError(s.TC.DB.Where("account_id = ?", accID).First(&bal).Error)
		s.True(decimal.NewFromInt(want).Equal(bal.Balance), "account %d: want %d, got %s", accID, want, bal.Balance)
	}

	assertDays(checkingID, "EUR", map[int]int64{1: 1000, 2: 1200, 4: 1180, 8: 1130, 10: 1100, 20: 1100})
	assertDays(brokerID, "USD", map[int]int64{4: 120, 8: 170, 20: 170})
	assertBalance(checkingID, 1100)
	assertBalance(brokerID, 170)

	s.Require().NoError(svc.RunImportDelete(s.Ctx, seedUserID, impID))

	assertDays(checkingID, "EUR", map[int]int64{1: 1000, 2: 1000, 8: 1000, 20: 1000})
	assertDays(brokerID, "USD", map[int]int64{4: 100, 8: 100, 20: 100})
	assertBalance(checkingID, 1000)
	assertBalance(brokerID, 100)
}

// Bank imports are listed next to custom ones, so deleting one must remove its rows and the import itself.
func (s *ImportServiceSuite) TestDeleteBankImport() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-2, 0, 0),
	})
	s.Require().NoError(err)

	delImpID, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, s.bankPayload("nlb_del", "TX1", "TX2"))
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, delImpID, accID, models.ImportTypeBank))

	var imp models.Import
	s.Require().NoError(s.TC.DB.Where("name LIKE ?", "txns_nlb_del%").First(&imp).Error)

	s.Require().NoError(s.TC.App.ImportService.DeleteImport(s.Ctx, seedUserID, imp.ID))
	s.Require().NoError(s.TC.App.ImportService.RunImportDelete(s.Ctx, seedUserID, imp.ID))

	var count int64
	s.Require().NoError(s.TC.DB.Model(&models.Transaction{}).Where("import_id = ?", imp.ID).Count(&count).Error)
	s.Equal(int64(0), count)
	s.Require().NoError(s.TC.DB.Model(&models.Import{}).Where("id = ?", imp.ID).Count(&count).Error)
	s.Equal(int64(0), count)

	err = s.TC.App.ImportService.DeleteImport(s.Ctx, seedUserID, imp.ID)
	s.Require().Error(err)
	status, _ := apperr.Resolve(err)
	s.Equal(http.StatusNotFound, status)
}

func (s *ImportServiceSuite) TestImportIdentifierCannotEscapeUserFolder() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-2, 0, 0),
	})
	s.Require().NoError(err)

	_, err = s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeCustom, s.bankPayload("/../../escape", "TX1"))
	status, _ := apperr.Resolve(err)
	s.Equal(http.StatusUnprocessableEntity, status)

	err = s.TC.App.ImportService.TransferInvestmentsTrades(s.Ctx, seedUserID, []byte(`{"identifier":"/../../escape"}`), models.InvestmentTradesPayload{})
	status, _ = apperr.Resolve(err)
	s.Equal(http.StatusUnprocessableEntity, status)

	today := time.Now().UTC().Format("2006-01-02")
	s.NoFileExists(filepath.Join("storage", "imports", "escape_generated_"+today+".json"))
}

// A category set by hand on a row wins over a rule, a rule wins over the fallback, and the rest stay uncategorized.
func (s *ImportServiceSuite) TestBankImportRowCategoryThenRules() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	mappedCat, err := s.TC.App.TransactionService.InsertCategory(s.Ctx, seedUserID, &models.CategoryReq{DisplayName: "Mapped", Classification: "expense"})
	s.Require().NoError(err)
	ruleCat, err := s.TC.App.TransactionService.InsertCategory(s.Ctx, seedUserID, &models.CategoryReq{DisplayName: "Ruled", Classification: "expense"})
	s.Require().NoError(err)
	_, err = s.TC.App.RulesService.InsertRule(s.Ctx, seedUserID, &models.RuleReq{
		Name:       "spar",
		MatchType:  models.RuleMatchAll,
		Conditions: []models.RuleConditionReq{{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "spar"}},
		Actions:    []models.RuleActionReq{{ActionType: models.RuleActionSetCategory, Value: strconv.FormatInt(ruleCat, 10)}},
	})
	s.Require().NoError(err)

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-2, 0, 0),
	})
	s.Require().NoError(err)

	payload := s.bankPayload("nlb_rules", "TX1", "TX2", "TX3")
	payload.Txns[0].CategoryID = &mappedCat
	payload.Txns[0].Description = "SPAR by hand"
	payload.Txns[1].Description = "SPAR ruled"
	payload.Txns[2].Description = "PETROL"

	rulesImpID, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, payload)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, rulesImpID, accID, models.ImportTypeBank))

	var txns []models.Transaction
	s.Require().NoError(s.TC.DB.Where("account_id = ? AND external_txn_id IS NOT NULL", accID).Order("external_txn_id").Find(&txns).Error)
	s.Require().Len(txns, 3)
	s.Equal(mappedCat, *txns[0].CategoryID)
	s.Equal(ruleCat, *txns[1].CategoryID)

	var uncategorized models.Category
	s.Require().NoError(s.TC.DB.Where("classification = ?", "uncategorized").First(&uncategorized).Error)
	s.Equal(uncategorized.ID, *txns[2].CategoryID)
}

// Parsing runs rules so the preview carries the same category the commit would resolve; unmatched rows stay blank.
func (s *ImportServiceSuite) TestApplyRulesToBankPayloadFillsGuess() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	ruleCat, err := s.TC.App.TransactionService.InsertCategory(s.Ctx, seedUserID, &models.CategoryReq{DisplayName: "Parse Guess Groceries", Classification: "expense"})
	s.Require().NoError(err)
	_, err = s.TC.App.RulesService.InsertRule(s.Ctx, seedUserID, &models.RuleReq{
		Name:       "parse-guess",
		MatchType:  models.RuleMatchAll,
		Conditions: []models.RuleConditionReq{{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "zzparseguess"}},
		Actions:    []models.RuleActionReq{{ActionType: models.RuleActionSetCategory, Value: strconv.FormatInt(ruleCat, 10)}},
	})
	s.Require().NoError(err)

	payload := s.bankPayload("nlb_guess", "TX1", "TX2")
	payload.Txns[0].Description = "ZZPARSEGUESS ruled"
	payload.Txns[1].Description = "PETROL"

	s.Require().NoError(s.TC.App.ImportService.ApplyRulesToBankPayload(s.Ctx, seedUserID, &payload))

	s.Require().NotNil(payload.Txns[0].CategoryID)
	s.Equal(ruleCat, *payload.Txns[0].CategoryID)
	s.Nil(payload.Txns[1].CategoryID)
}

// Re-applying rules recomputes from scratch, so a stale guess is cleared when no active rule matches.
func (s *ImportServiceSuite) TestApplyRulesToBankPayloadClearsStaleGuess() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	stale := int64(999999)
	payload := s.bankPayload("nlb_stale", "TX1")
	payload.Txns[0].Description = "NO ACTIVE RULE MATCHES THIS"
	payload.Txns[0].CategoryID = &stale

	s.Require().NoError(s.TC.App.ImportService.ApplyRulesToBankPayload(s.Ctx, seedUserID, &payload))
	s.Nil(payload.Txns[0].CategoryID)
}

// A rule matching on direction must only apply to rows on that side, even when the description matches too.
func (s *ImportServiceSuite) TestBankImportRuleMatchesOnDirection() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	refundCat, err := s.TC.App.TransactionService.InsertCategory(s.Ctx, seedUserID, &models.CategoryReq{DisplayName: "Amazon Refunds", Classification: "income"})
	s.Require().NoError(err)
	_, err = s.TC.App.RulesService.InsertRule(s.Ctx, seedUserID, &models.RuleReq{
		Name:      "amazon refunds",
		MatchType: models.RuleMatchAll,
		Conditions: []models.RuleConditionReq{
			{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "amazon"},
			{Field: models.RuleFieldDirection, Operator: models.RuleOpEquals, Value: "income"},
		},
		Actions: []models.RuleActionReq{{ActionType: models.RuleActionSetCategory, Value: strconv.FormatInt(refundCat, 10)}},
	})
	s.Require().NoError(err)

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-2, 0, 0),
	})
	s.Require().NoError(err)

	payload := s.bankPayload("nlb_direction", "TX1", "TX2")
	payload.Txns[0].Description = "AMAZON order"
	payload.Txns[0].TransactionType = "expense"
	payload.Txns[1].Description = "AMAZON refund"
	payload.Txns[1].TransactionType = "income"

	dirImpID, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, payload)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, dirImpID, accID, models.ImportTypeBank))

	var txns []models.Transaction
	s.Require().NoError(s.TC.DB.Where("account_id = ? AND external_txn_id IS NOT NULL", accID).Order("external_txn_id").Find(&txns).Error)
	s.Require().Len(txns, 2)

	var uncategorized models.Category
	s.Require().NoError(s.TC.DB.Where("classification = ?", "uncategorized").First(&uncategorized).Error)
	s.Equal(uncategorized.ID, *txns[0].CategoryID)
	s.Equal(refundCat, *txns[1].CategoryID)
}

// A parsed bank row that matches an existing transaction on amount, direction and currency,
// within the date window but not exactly, is flagged as a partial duplicate for the preview.
// Exact duplicates, out-of-window dates and different amounts must not be flagged.
func (s *ImportServiceSuite) TestDetectPartialDuplicatesFlagsNearMatches() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name:          "Checking",
		AccountTypeID: checkingTypeID,
		Balance:       &balance,
		OpenedAt:      time.Now().UTC().AddDate(-2, 0, 0),
	})
	s.Require().NoError(err)

	// Seed one existing expense: 39.90 EUR described "Health".
	existingDay := time.Date(time.Now().Year()-1, 9, 20, 0, 0, 0, 0, time.UTC)
	seed := models.TxnImportPayload{
		Identifier:  "nlb_partial_seed",
		GeneratedAt: time.Now().UTC(),
		Txns: []models.JSONTxn{{
			TransactionType: "expense",
			Amount:          "39.90",
			Currency:        "EUR",
			TxnDate:         existingDay,
			Category:        "(uncategorized)",
			Description:     "Health",
		}},
	}
	seedImpID, err := s.TC.App.ImportService.ImportTransactions(s.Ctx, seedUserID, accID, models.ImportTypeBank, seed)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportTransactions(s.Ctx, seedUserID, seedImpID, accID, models.ImportTypeBank))

	parsedTxn := func(d time.Time, amount, desc string) models.JSONTxn {
		return models.JSONTxn{TransactionType: "expense", Amount: amount, Currency: "EUR", TxnDate: d, Description: desc}
	}
	parsed := []models.JSONTxn{
		parsedTxn(existingDay, "39.90", "Health"),                      // exact duplicate -> not flagged
		parsedTxn(existingDay.AddDate(0, 0, 1), "39.90", "CF Fitness"), // +1 day, description differs -> flagged
		parsedTxn(existingDay.AddDate(0, 0, 3), "39.90", "CF Fitness"), // outside window -> not flagged
		parsedTxn(existingDay, "40.00", "CF Fitness"),                  // different amount -> not flagged
	}

	out, err := s.TC.App.ImportService.DetectPartialDuplicates(s.Ctx, seedUserID, accID, parsed)
	s.Require().NoError(err)
	s.Require().Len(out, 4)

	s.Nil(out[0].PartialMatch, "an exact duplicate must not be flagged as partial")
	s.Require().NotNil(out[1].PartialMatch, "a near match within the window must be flagged")
	s.Equal(existingDay.Format("2006-01-02"), out[1].PartialMatch.ExistingDate)
	s.Equal("Health", out[1].PartialMatch.ExistingDescription)
	s.Equal("(Uncategorized)", out[1].PartialMatch.ExistingCategory)
	s.Nil(out[2].PartialMatch, "a match outside the window must not be flagged")
	s.Nil(out[3].PartialMatch, "a different amount must not be flagged")
}

func (s *ImportServiceSuite) TestParseBankStatementsRejectsMixedKinds() {
	files := []models.BankStatementFile{
		{Name: "a.csv", Reader: strings.NewReader("")},
		{Name: "b.pdf", Reader: strings.NewReader("")},
	}
	_, err := s.TC.App.ImportService.ParseBankStatements("nlb", files)
	s.Require().Error(err)
	s.Contains(err.Error(), "not both")
}

// A rule with a nested condition group must round-trip through export and import: conditions
// come back as the same tree, and the set_category action resolves by category name, not id.
func (s *ImportServiceSuite) TestExportThenImportRulesRoundTrip() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	groceriesCat, err := s.TC.App.TransactionService.InsertCategory(s.Ctx, seedUserID, &models.CategoryReq{DisplayName: "Groceries", Classification: "expense"})
	s.Require().NoError(err)

	isActive := true
	originalRuleID, err := s.TC.App.RulesService.InsertRule(s.Ctx, seedUserID, &models.RuleReq{
		Name:      "grocery stores",
		IsActive:  &isActive,
		MatchType: models.RuleMatchAll,
		Conditions: []models.RuleConditionReq{
			{IsGroup: true, MatchType: models.RuleMatchAny, Conditions: []models.RuleConditionReq{
				{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "MERCATOR"},
				{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "SPAR"},
			}},
		},
		Actions: []models.RuleActionReq{
			{ActionType: models.RuleActionSetCategory, Value: strconv.FormatInt(groceriesCat, 10)},
		},
	})
	s.Require().NoError(err)

	export, err := s.TC.App.ExportService.CreateExport(s.Ctx, seedUserID)
	s.Require().NoError(err)
	err = s.TC.App.ExportService.RunExport(s.Ctx, export.ID, seedUserID)
	s.Require().NoError(err)
	zipData, err := s.TC.App.ExportService.DownloadExport(s.Ctx, export.ID, seedUserID)
	s.Require().NoError(err)

	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	s.Require().NoError(err)
	var rulesJSON []byte
	for _, f := range zr.File {
		if f.Name != "rules.json" {
			continue
		}
		rc, err := f.Open()
		s.Require().NoError(err)
		rulesJSON, err = io.ReadAll(rc)
		s.Require().NoError(err)
		_ = rc.Close()
	}
	s.Require().NotEmpty(rulesJSON)

	var payload models.RuleImportPayload
	s.Require().NoError(json.Unmarshal(rulesJSON, &payload))

	var exported *models.RuleExport
	for i, r := range payload.Rules {
		if r.Name == "grocery stores" {
			exported = &payload.Rules[i]
		}
	}
	s.Require().NotNil(exported, "the rule created for this test must be in the export")
	s.Require().Len(exported.Conditions, 1)
	s.True(exported.Conditions[0].IsGroup)
	s.Require().Len(exported.Conditions[0].Conditions, 2)
	s.Require().Len(exported.Actions, 1)
	s.Equal("groceries", exported.Actions[0].Value) // category name, not id

	// The dedup guard skips a rule with the same conditions and actions as one that already
	// exists, so drop the original before importing its export back in.
	s.Require().NoError(s.TC.App.RulesService.DeleteRule(s.Ctx, seedUserID, originalRuleID))

	importPayload := models.RuleImportPayload{GeneratedAt: payload.GeneratedAt, Rules: []models.RuleExport{*exported}}
	ruleImpID, err := s.TC.App.ImportService.ImportRules(s.Ctx, seedUserID, importPayload)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportRules(s.Ctx, seedUserID, ruleImpID))

	var imported models.Rule
	s.Require().NoError(s.TC.DB.
		Preload("Conditions").
		Preload("Actions").
		Where("user_id = ? AND name = ? AND import_id IS NOT NULL", seedUserID, "grocery stores").
		First(&imported).Error)

	s.Require().Len(imported.Actions, 1)
	s.Equal(strconv.FormatInt(groceriesCat, 10), imported.Actions[0].Value)

	s.Require().Len(imported.Conditions, 3)
	var group models.RuleCondition
	leafCount := 0
	for _, c := range imported.Conditions {
		if c.IsGroup {
			group = c
		}
	}
	s.Require().NotZero(group.ID)
	for _, c := range imported.Conditions {
		if c.ParentID != nil && *c.ParentID == group.ID {
			leafCount++
		}
	}
	s.Equal(2, leafCount)
}

// A rule with the same conditions and actions as an existing one must be skipped on import,
// even under a different name; a genuinely different rule must still be imported.
func (s *ImportServiceSuite) TestImportRulesSkipsDuplicateConditionsAndActions() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	fuelCat, err := s.TC.App.TransactionService.InsertCategory(s.Ctx, seedUserID, &models.CategoryReq{DisplayName: "Fuel", Classification: "expense"})
	s.Require().NoError(err)

	_, err = s.TC.App.RulesService.InsertRule(s.Ctx, seedUserID, &models.RuleReq{
		Name:       "spar rule",
		MatchType:  models.RuleMatchAll,
		Conditions: []models.RuleConditionReq{{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "spar"}},
		Actions:    []models.RuleActionReq{{ActionType: models.RuleActionSetCategory, Value: strconv.FormatInt(fuelCat, 10)}},
	})
	s.Require().NoError(err)

	payload := models.RuleImportPayload{
		GeneratedAt: time.Now().UTC(),
		Rules: []models.RuleExport{
			{
				Name:       "duplicate spar rule",
				IsActive:   true,
				MatchType:  models.RuleMatchAll,
				Conditions: []models.RuleConditionExport{{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "spar"}},
				Actions:    []models.RuleActionExport{{ActionType: models.RuleActionSetCategory, Value: "fuel"}},
			},
			{
				Name:       "petrol rule",
				IsActive:   true,
				MatchType:  models.RuleMatchAll,
				Conditions: []models.RuleConditionExport{{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: "petrol"}},
				Actions:    []models.RuleActionExport{{ActionType: models.RuleActionSetCategory, Value: "fuel"}},
			},
		},
	}

	dupRuleImpID, err := s.TC.App.ImportService.ImportRules(s.Ctx, seedUserID, payload)
	s.Require().NoError(err)
	s.Require().NoError(s.TC.App.ImportService.RunImportRules(s.Ctx, seedUserID, dupRuleImpID))

	var dupCount int64
	s.Require().NoError(s.TC.DB.Model(&models.Rule{}).Where("user_id = ? AND name = ?", seedUserID, "duplicate spar rule").Count(&dupCount).Error)
	s.Zero(dupCount, "a rule with the same conditions and actions must not be imported again")

	var newCount int64
	s.Require().NoError(s.TC.DB.Model(&models.Rule{}).Where("user_id = ? AND name = ?", seedUserID, "petrol rule").Count(&newCount).Error)
	s.Equal(int64(1), newCount, "a genuinely new rule must still be imported")
}

// An imported rule with a malformed condition must fail the same validation the API
// enforces on InsertRule, not silently persist a rule that can never match.
// tradePriceFetcher counts the lookups and can fail the rate into one currency
type tradePriceFetcher struct {
	tests.MockPriceFetcher
	calls      int
	failRateTo string
}

func (f *tradePriceFetcher) GetAssetPrice(ctx context.Context, ticker string, investmentType models.InvestmentType) (*finance.PriceData, error) {
	f.calls++
	return f.MockPriceFetcher.GetAssetPrice(ctx, ticker, investmentType)
}

func (f *tradePriceFetcher) GetAssetPriceOnDate(ctx context.Context, ticker string, investmentType models.InvestmentType, date time.Time) (*finance.PriceData, error) {
	f.calls++
	return f.MockPriceFetcher.GetAssetPriceOnDate(ctx, ticker, investmentType, date)
}

func (f *tradePriceFetcher) GetExchangeRateOnDate(ctx context.Context, from, to string, date time.Time) (float64, error) {
	f.calls++
	if to == f.failRateTo {
		return 0, errors.New("rate unavailable")
	}
	return f.MockPriceFetcher.GetExchangeRateOnDate(ctx, from, to, date)
}

func (s *ImportServiceSuite) runTradeImport(fetcher *tradePriceFetcher) (int64, int64, error) {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })
	db := s.TC.DB
	svc := services.NewImportService(zap.NewNop(), repositories.NewImportRepository(db), repositories.NewTransactionRepository(db),
		repositories.NewAccountRepository(db), repositories.NewBalanceRepository(db), repositories.NewInvestmentRepository(db),
		repositories.NewSettingsRepository(db), repositories.NewRulesRepository(db), s.TC.App.JobDispatcher, fetcher)

	day := time.Date(time.Now().Year()-1, 3, 12, 0, 0, 0, 0, time.UTC)
	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name: "Broker", AccountTypeID: 5, Balance: &balance, OpenedAt: day.AddDate(0, 0, -5),
	})
	s.Require().NoError(err)

	fee, price := "0", "110"
	buy := models.JSONTxn{TransactionType: "buy", Category: "IWDA", Amount: "1", Currency: "USD", TxnDate: day, Fee: &fee, TradePrice: &price}
	mappings := []models.TransferMapping{{Name: "IWDA", AccountID: accID}}
	payload, err := json.Marshal(models.TxnImportPayload{
		Identifier: "trades", GeneratedAt: time.Now().UTC(), TradeTransfers: []models.JSONTxn{buy, buy, buy},
	})
	s.Require().NoError(err)
	s.Require().NoError(svc.TransferInvestmentsTrades(s.Ctx, seedUserID, payload, models.InvestmentTradesPayload{TradeMappings: mappings}))

	var imp models.Import
	s.Require().NoError(db.Where("user_id = ? AND sub_type = 'trades'", seedUserID).Last(&imp).Error)
	return accID, imp.ID, svc.RunTransferTrades(s.Ctx, seedUserID, imp.ID, mappings)
}

func (s *ImportServiceSuite) TestTradeImportFetchesEachPriceOnce() {
	fetcher := &tradePriceFetcher{}
	accID, impID, err := s.runTradeImport(fetcher)
	s.Require().NoError(err)

	s.Equal(3, fetcher.calls, "one dated price, one current price and one USD to EUR rate for three equal rows")

	var trades []models.InvestmentTrade
	s.Require().NoError(s.TC.DB.Where("import_id = ?", impID).Find(&trades).Error)
	s.Len(trades, 3)

	var bal models.Balance
	s.Require().NoError(s.TC.DB.Where("account_id = ?", accID).First(&bal).Error)
	s.True(decimal.NewFromInt(700).Equal(bal.Balance.Round(2)), "three buys of 110 USD cost 300 EUR, got balance %s", bal.Balance)
}

func (s *ImportServiceSuite) TestTradeImportFailsWithoutExchangeRate() {
	accID, impID, err := s.runTradeImport(&tradePriceFetcher{failRateTo: "EUR"})
	s.Require().Error(err, "a missing rate must not book the trade at 1.0")
	s.Contains(err.Error(), "USD to EUR")
	var appErr *apperr.Error
	s.Require().NotErrorAs(err, &appErr, "an apperr makes the job delete the file, so a retry would fail")

	var trades int64
	s.Require().NoError(s.TC.DB.Model(&models.InvestmentTrade{}).Where("import_id = ?", impID).Count(&trades).Error)
	s.Zero(trades)

	var bal models.Balance
	s.Require().NoError(s.TC.DB.Where("account_id = ?", accID).First(&bal).Error)
	s.True(decimal.NewFromInt(1000).Equal(bal.Balance), "got balance %s", bal.Balance)

	var imp models.Import
	s.Require().NoError(s.TC.DB.First(&imp, impID).Error)
	s.Equal(models.ImportStatusFailed, imp.Status)
	s.Require().NotNil(imp.Error)
	s.Contains(*imp.Error, "No exchange rate from USD to EUR", "the user must see the reason")
}

func (s *ImportServiceSuite) TestImportRulesRejectsInvalidCondition() {
	s.T().Cleanup(func() { _ = os.RemoveAll("storage") })

	payload := models.RuleImportPayload{
		GeneratedAt: time.Now().UTC(),
		Rules: []models.RuleExport{
			{
				Name:      "bad amount rule",
				IsActive:  true,
				MatchType: models.RuleMatchAll,
				Conditions: []models.RuleConditionExport{
					{Field: models.RuleFieldAmount, Operator: models.RuleOpEquals, Value: "not-a-number"},
				},
			},
		},
	}

	badRuleImpID, err := s.TC.App.ImportService.ImportRules(s.Ctx, seedUserID, payload)
	s.Require().NoError(err, "the invalid condition is caught when the job runs, not at stage time")
	err = s.TC.App.ImportService.RunImportRules(s.Ctx, seedUserID, badRuleImpID)
	s.Require().Error(err)
	status, _ := apperr.Resolve(err)
	s.Equal(http.StatusUnprocessableEntity, status)

	var count int64
	s.Require().NoError(s.TC.DB.Model(&models.Rule{}).
		Where("user_id = ? AND name = ?", seedUserID, "bad amount rule").
		Count(&count).Error)
	s.Zero(count, "an invalid rule must not be persisted")
}

// Deleting a trades import must take the cash of its trades and dividends with it, and nothing else.
func (s *ImportServiceSuite) TestDeleteTradesImportRemovesCash() {
	inv := s.TC.App.InvestmentService
	day := time.Now().UTC().Truncate(24 * time.Hour)

	balance := decimal.NewFromInt(1000)
	accID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, seedUserID, &models.AccountReq{
		Name: "Brokerage", AccountTypeID: 5, Balance: &balance, OpenedAt: day,
	})
	s.Require().NoError(err)

	imp := models.Import{Name: "trades_del", UserID: seedUserID, Type: "custom", SubType: "trades", Status: models.ImportStatusSuccess, Currency: "EUR"}
	s.Require().NoError(s.TC.DB.Create(&imp).Error)

	newAsset := func(ticker string, kind models.InvestmentType) int64 {
		id, err := inv.InsertAsset(s.Ctx, seedUserID, &models.InvestmentAssetReq{
			AccountID: accID, InvestmentType: kind, Name: ticker, Ticker: ticker, Currency: "EUR", Quantity: decimal.Zero,
		})
		s.Require().NoError(err)
		return id
	}
	buy := func(assetID, price int64) int64 {
		id, err := inv.InsertInvestmentTrade(s.Ctx, seedUserID, &models.InvestmentTradeReq{
			AssetID: assetID, TxnDate: day, TradeType: models.InvestmentBuy,
			Quantity: decimal.NewFromInt(1), PricePerUnit: decimal.NewFromInt(price), Currency: "EUR",
		})
		s.Require().NoError(err)
		return id
	}

	imported, existing := newAsset("IWDA.AS", models.InvestmentStock), newAsset("BTC-EUR", models.InvestmentCrypto)
	importedTrades := []int64{buy(imported, 100), buy(existing, 50)}
	buy(imported, 30)
	buy(existing, 20)
	dividend := decimal.NewFromInt(5)
	_, err = inv.CreateInvestmentIncome(s.Ctx, seedUserID, &models.InvestmentIncomeReq{
		AssetID: imported, TxnDate: day, IncomeType: models.IncomeTypeDividend, Amount: &dividend, Currency: "EUR",
	})
	s.Require().NoError(err)

	s.Require().NoError(s.TC.DB.Model(&models.InvestmentAsset{}).Where("id = ?", imported).Update("import_id", imp.ID).Error)
	s.Require().NoError(s.TC.DB.Model(&models.InvestmentTrade{}).Where("id IN ?", importedTrades).Update("import_id", imp.ID).Error)

	s.Require().NoError(s.TC.App.ImportService.RunImportDelete(s.Ctx, seedUserID, imp.ID))

	var cashRows int64
	s.Require().NoError(s.TC.DB.Model(&models.Transaction{}).
		Where("account_id = ? AND deleted_at IS NULL AND transaction_type IN ?", accID,
			[]models.TransactionType{models.TxnTypeTrade, models.TxnTypeInvestmentIncome}).
		Count(&cashRows).Error)
	s.Equal(int64(1), cashRows, "only the trade added by hand to the existing asset stays")

	var bal models.Balance
	s.Require().NoError(s.TC.DB.Where("account_id = ?", accID).First(&bal).Error)
	s.True(decimal.NewFromInt(980).Equal(bal.Balance), "want 980, got %s", bal.Balance)
}
