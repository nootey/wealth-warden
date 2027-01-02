//go:build integration

package services_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/config"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/jobs"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/services"
	"wealth-warden/internal/tests"
	"wealth-warden/pkg/utils"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/suite"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const scanUserID = int64(1)

var jpegPhoto = []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00 receipt")

type ReceiptScanServiceTestSuite struct {
	tests.ServiceIntegrationSuite
	invoicr   *tests.FakeInvoicr
	accountID int64
	groceries models.Category
	other     models.Category
	today     string
}

func TestIntegrationReceiptScanServiceSuite(t *testing.T) {
	suite.Run(t, new(ReceiptScanServiceTestSuite))
}

func (s *ReceiptScanServiceTestSuite) SetupTest() {
	s.ServiceIntegrationSuite.SetupTest()
	// Photos go to ./storage.
	s.T().Chdir(s.T().TempDir())

	s.TC.App.Config.EncryptionKey = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	s.TC.App.Config.ReceiptScanningWebhookSecret = tests.FakeWebhookSecret
	s.invoicr = tests.NewFakeInvoicr()
	s.T().Cleanup(s.invoicr.Close)

	balance := decimal.NewFromInt(1000)
	accountID, err := s.TC.App.AccountService.InsertAccount(s.Ctx, scanUserID, &models.AccountReq{
		Name: "Checking", AccountTypeID: 1, Type: "asset", Subtype: "cash", Classification: "current",
		Balance: &balance, OpenedAt: time.Now().AddDate(0, 0, -30),
	})
	s.Require().NoError(err)
	s.accountID = accountID

	var categories []models.Category
	s.Require().NoError(s.TC.DB.
		Where("user_id = ? AND classification = 'expense' AND parent_id IS NOT NULL AND deleted_at IS NULL", scanUserID).
		Order("id").Limit(2).Find(&categories).Error)
	s.Require().Len(categories, 2)
	s.groceries, s.other = categories[0], categories[1]
	s.today = time.Now().UTC().Format(time.DateOnly)

	settings := s.TC.App.SettingsService
	s.Require().NoError(settings.UpdateReceiptScanProvider(s.Ctx, scanUserID, models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr, URL: s.invoicr.URL + "/"}))
	s.saveSettings(true)
	s.invoicr.Result = s.result("ok", "Spar  Center", "12.34", "EUR", &s.other)
}

func (s *ReceiptScanServiceTestSuite) saveSettings(autoConfirm bool) {
	key := tests.FakeInvoicrKey
	s.Require().NoError(s.TC.App.SettingsService.UpdateReceiptScanSettings(s.Ctx, scanUserID, models.ReceiptScanSettingsReq{
		Enabled: true, APIKey: &key, AccountID: &s.accountID, AutoConfirm: autoConfirm, RetentionDays: 14,
	}))
}

func (s *ReceiptScanServiceTestSuite) result(status, shop, total, currency string, guess *models.Category) string {
	classification := `[]`
	if guess != nil {
		classification = fmt.Sprintf(`[{"id":"receipt","status":"needs_review","category":{"id":"%d","path":%q,"probability":0}}]`, guess.ID, guess.DisplayName)
	}
	return fmt.Sprintf(`{"status":%q,"invoice":{"seller":{"name":%q},"issue_date":%q,"currency":%q,"totals":{"with_vat":%s},"lines":[]},"classification":%s}`,
		status, shop, s.today, currency, total, classification)
}

func (s *ReceiptScanServiceTestSuite) start() models.ReceiptScan {
	id, err := s.TC.App.ReceiptScanService.StartReceiptScan(s.Ctx, scanUserID, jpegPhoto)
	s.Require().NoError(err)
	return s.scan(id)
}

func (s *ReceiptScanServiceTestSuite) scan(id int64) models.ReceiptScan {
	var scan models.ReceiptScan
	s.Require().NoError(s.TC.DB.First(&scan, id).Error)
	return scan
}

func (s *ReceiptScanServiceTestSuite) step(scan models.ReceiptScan) time.Duration {
	wait, err := s.TC.App.ReceiptScanService.ProcessReceiptScan(s.Ctx, scanUserID, scan.ID, scan.IdempotencyKey)
	s.Require().NoError(err)
	return wait
}

// Submits and reads one receipt.
func (s *ReceiptScanServiceTestSuite) read() models.ReceiptScan {
	scan := s.start()
	s.Positive(s.step(scan))
	s.Zero(s.step(scan))
	return s.scan(scan.ID)
}

func (s *ReceiptScanServiceTestSuite) confirmReq(shop, amount string, category *models.Category) *models.ReceiptScanConfirmReq {
	return &models.ReceiptScanConfirmReq{
		AccountID: s.accountID, Shop: shop, ReceiptDate: s.today,
		Amount: decimal.RequireFromString(amount), Currency: "EUR", CategoryID: &category.ID,
	}
}

func (s *ReceiptScanServiceTestSuite) confirm(scan models.ReceiptScan, req *models.ReceiptScanConfirmReq) int64 {
	return s.confirmAll(scan, req)[0]
}

func (s *ReceiptScanServiceTestSuite) confirmAll(scan models.ReceiptScan, req *models.ReceiptScanConfirmReq) []int64 {
	ids, err := s.TC.App.ReceiptScanService.ConfirmReceiptScan(s.Ctx, scanUserID, scan.ID, req)
	s.Require().NoError(err)
	return ids
}

type line struct {
	name, amount string
	guess        *models.Category
}

// A receipt with printed lines, as invoicr returns them.
func (s *ReceiptScanServiceTestSuite) withLines(total string, lines ...line) string {
	var printed, classified []string
	for i, l := range lines {
		printed = append(printed, fmt.Sprintf(`{"id":"%d","kind":"item","name":%q,"quantity":1,"amount_with_vat":%s}`, i+1, l.name, l.amount))
		if l.guess != nil {
			classified = append(classified, fmt.Sprintf(`{"id":"%d","category":{"id":"%d","path":%q}}`, i+1, l.guess.ID, l.guess.DisplayName))
		}
	}
	return fmt.Sprintf(`{"status":"ok","invoice":{"seller":{"name":"dm"},"issue_date":%q,"currency":"EUR","totals":{"with_vat":%s},"lines":[%s]},"classification":[%s]}`,
		s.today, total, strings.Join(printed, ","), strings.Join(classified, ","))
}

func (s *ReceiptScanServiceTestSuite) items(scan models.ReceiptScan) []models.ReceiptScanItem {
	fetched, err := s.TC.App.ReceiptScanService.FetchReceiptScanByID(s.Ctx, scanUserID, scan.ID)
	s.Require().NoError(err)
	return fetched.Items
}

func (s *ReceiptScanServiceTestSuite) itemReq(total string, transactions ...models.ReceiptScanTxnReq) *models.ReceiptScanConfirmReq {
	req := s.confirmReq("dm", total, &s.groceries)
	req.CategoryID = nil
	req.Transactions = transactions
	return req
}

func part(name, amount string, category *models.Category, ids ...int64) models.ReceiptScanTxnReq {
	return models.ReceiptScanTxnReq{ItemIDs: ids, Name: name, Amount: decimal.RequireFromString(amount), CategoryID: &category.ID}
}

func (s *ReceiptScanServiceTestSuite) TestItemsBecomeTransactions() {
	s.saveSettings(false)
	s.invoicr.Result = s.withLines("7.65", line{"Lotte Aloe Vera", "3.30", &s.groceries}, line{"Sportness", "1.90", &s.other}, line{"Barebells", "2.45", nil})
	scan := s.read()
	items := s.items(scan)
	s.Require().Len(items, 3)
	s.Equal("Lotte Aloe Vera", items[0].Name)
	s.Equal("3.30", items[0].Amount.StringFixed(2))
	s.Equal(s.groceries.ID, *items[0].CategoryID)
	s.Equal(s.other.ID, *items[1].CategoryID)
	s.Nil(items[2].CategoryID)

	// Two printed lines are merged and renamed, the third is split with an item that the user adds.
	req := s.itemReq("7.65",
		part("Snacks", "4.35", &s.other, items[1].ID, items[2].ID),
		part("Drink", "3.00", &s.groceries, items[0].ID),
		part("Deposit", "0.30", &s.groceries),
	)
	errs := s.RunConcurrently(4, func(int) error {
		_, err := s.TC.App.ReceiptScanService.ConfirmReceiptScan(s.Ctx, scanUserID, scan.ID, req)
		return err
	})
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
		}
	}
	s.Equal(1, succeeded)
	s.Equal(int64(3), s.expenses())
	s.Nil(s.scan(scan.ID).TransactionID)

	items = s.items(scan)
	s.Require().Len(items, 4)
	s.Equal("Deposit", items[3].Name, "an added item is kept")
	s.Equal(items[1].TransactionID, items[2].TransactionID)
	var txn models.Transaction
	s.Require().NoError(s.TC.DB.First(&txn, *items[1].TransactionID).Error)
	s.Equal("dm - Snacks", *txn.Description)
	s.Equal("4.35", txn.Amount.StringFixed(2))

	next := s.items(s.read())
	s.Equal(s.other.ID, *next[2].CategoryID, "a merged and renamed item is still known by its printed name")
}

func (s *ReceiptScanServiceTestSuite) TestConfirmItemsIsAllOrNothing() {
	s.saveSettings(false)
	s.invoicr.Result = s.withLines("5.00", line{"Bread", "2.00", nil}, line{"Milk", "3.00", nil})
	scan := s.read()
	items := s.items(scan)
	another := s.items(s.read())

	for name, req := range map[string]*models.ReceiptScanConfirmReq{
		"wrong sum":        s.itemReq("5.00", part("Bread", "2.00", &s.groceries, items[0].ID)),
		"negative":         s.itemReq("5.00", part("Bread", "6.00", &s.groceries, items[0].ID), part("Discount", "-1.00", &s.groceries, items[1].ID)),
		"item twice":       s.itemReq("5.00", part("Bread", "2.00", &s.groceries, items[0].ID), part("Milk", "3.00", &s.groceries, items[0].ID)),
		"item of another":  s.itemReq("5.00", part("Bread", "2.00", &s.groceries, items[0].ID), part("Milk", "3.00", &s.groceries, another[1].ID)),
		"over the balance": s.itemReq("5000.00", part("Bread", "2.00", &s.groceries, items[0].ID), part("Milk", "4998.00", &s.groceries, items[1].ID)),
	} {
		_, err := s.TC.App.ReceiptScanService.ConfirmReceiptScan(s.Ctx, scanUserID, scan.ID, req)
		s.Require().Error(err, name)
	}
	s.Zero(s.expenses())
	s.Equal(models.ReceiptScanWaiting, s.scan(scan.ID).Status)
	for _, item := range s.items(scan) {
		s.Nil(item.TransactionID)
	}

	s.Len(s.confirmAll(scan, s.itemReq("2.00", part("Bread", "2.00", &s.groceries, items[0].ID))), 1, "the user can leave an item out")
}

func (s *ReceiptScanServiceTestSuite) TestUnreliableLinesGiveOneAmount() {
	for name, result := range map[string]string{
		"wrong sum":     s.withLines("7.65", line{"Bread", "2.00", nil}),
		"empty name":    s.withLines("2.00", line{" ", "2.00", nil}),
		"null amount":   s.withLines("2.00", line{"Bread", "null", nil}),
		"checks failed": strings.Replace(s.withLines("2.00", line{"Bread", "2.00", nil}), `"status":"ok"`, `"status":"ok","checks":{"line_amounts_match":false}`, 1),
	} {
		s.invoicr.Result = result
		scan := s.read()
		s.Empty(s.items(scan), name)
		s.Equal(models.ReceiptScanWaiting, scan.Status, name)
		s.NotNil(scan.Amount, name)
	}
}

func (s *ReceiptScanServiceTestSuite) TestRetryReplacesTheItems() {
	s.saveSettings(false)
	s.invoicr.Result = s.withLines("2.00", line{"Bread", "2.00", nil})
	scan := s.read()
	s.Len(s.items(scan), 1)

	s.Require().NoError(s.TC.App.ReceiptScanService.RetryReceiptScan(s.Ctx, scanUserID, scan.ID))
	s.Empty(s.items(scan))
	s.invoicr.Result = s.withLines("3.00", line{"Milk", "1.00", nil}, line{"Eggs", "2.00", nil})
	scan = s.scan(scan.ID)
	s.step(scan)
	s.step(scan)
	s.Len(s.items(scan), 2)
}

func (s *ReceiptScanServiceTestSuite) addRule(category *models.Category, needles ...string) {
	req := &models.RuleReq{
		Name: strings.Join(needles, "+"), IsActive: new(true), MatchType: models.RuleMatchAll,
		Actions: []models.RuleActionReq{{ActionType: models.RuleActionSetCategory, Value: strconv.FormatInt(category.ID, 10)}},
	}
	for _, needle := range needles {
		req.Conditions = append(req.Conditions, models.RuleConditionReq{Field: models.RuleFieldDescription, Operator: models.RuleOpContains, Value: needle})
	}
	_, err := s.TC.App.RulesService.InsertRule(s.Ctx, scanUserID, req)
	s.Require().NoError(err)
}

func (s *ReceiptScanServiceTestSuite) TestRulesBeatTheGuess() {
	s.addRule(&s.other, "dm")
	s.addRule(&s.groceries, "barebells")
	s.addRule(&s.groceries, "dm", "milk")
	s.invoicr.Result = s.withLines("10.00",
		line{"Barebells prot.bar", "2.00", &s.other}, line{"Milk", "3.00", &s.other}, line{"Soap", "1.00", &s.groceries}, line{"Unknown", "4.00", nil})
	scan := s.read()
	s.Equal(models.ReceiptScanWaiting, scan.Status, "a rule alone does not auto confirm")
	items := s.items(scan)
	s.Require().Len(items, 4)
	s.Equal(s.groceries.ID, *items[0].CategoryID)
	s.Equal(s.groceries.ID, *items[1].CategoryID, "a rule on the shop and the item")
	s.Equal(s.groceries.ID, *items[2].CategoryID, "a rule on the shop alone does not replace the guess for an item")
	s.Equal(s.other.ID, *items[3].CategoryID, "it does fill an item without a guess")
	s.Equal(s.other.ID, *scan.CategoryID)

	s.confirmAll(scan, s.itemReq("10.00", part("Barebells", "2.00", &s.other, items[0].ID), part("Rest", "8.00", &s.groceries, items[1].ID, items[2].ID, items[3].ID)))
	s.Equal(s.other.ID, *s.items(s.read())[0].CategoryID, "the confirmed category beats the rule")
}

func (s *ReceiptScanServiceTestSuite) TestAutoConfirmItems() {
	s.invoicr.Result = s.withLines("5.00", line{"Bread", "2.00", nil}, line{"Milk", "3.00", nil})
	first := s.read()
	s.Equal(models.ReceiptScanWaiting, first.Status, "new items")
	items := s.items(first)
	s.confirmAll(first, s.itemReq("5.00", part("Bread", "2.00", &s.groceries, items[0].ID), part("Milk", "3.00", &s.other, items[1].ID)))

	s.Equal(models.ReceiptScanWaiting, s.read().Status, "the same receipt again, which no single transaction shows")

	s.invoicr.Result = s.withLines("7.00", line{"BREAD", "4.00", &s.other}, line{"Milk", "3.00", nil})
	scan := s.read()
	s.Equal(models.ReceiptScanConfirmed, scan.Status)
	s.True(scan.AutoConfirmed)
	s.Equal(int64(4), s.expenses())
	s.Equal(s.groceries.ID, *s.items(scan)[0].CategoryID)

	s.invoicr.Result = s.withLines("8.00", line{"Bread", "4.00", nil}, line{"Eggs", "4.00", &s.other})
	s.Equal(models.ReceiptScanWaiting, s.read().Status, "one unknown item")

	s.invoicr.Result = s.withLines("1.50", line{"Bread", "2.00", nil}, line{"Milk", "-0.50", nil})
	s.Equal(models.ReceiptScanWaiting, s.read().Status, "a discount line must be merged by the user")
	s.Equal(int64(4), s.expenses())
}

// The user has confirmed the shop before, with another amount.
func (s *ReceiptScanServiceTestSuite) TestItemReadDifferentlyIsKnown() {
	confirm := func(name string, category *models.Category) {
		s.saveSettings(false)
		s.invoicr.Result = s.withLines("2.85", line{name, "2.85", &s.other})
		scan := s.read()
		s.confirmAll(scan, s.itemReq("2.85", part("Bar", "2.85", category, s.items(scan)[0].ID)))
	}
	confirm("Sportness plo.bel.kris cok 45g", &s.other)
	confirm("Sportness plo.bel.kris cok 459", &s.groceries)

	s.saveSettings(true)
	s.invoicr.Result = s.withLines("1.90", line{"Sportness plo.bel.kris.cok 45g", "1.90", &s.other})
	scan := s.read()
	s.Equal(models.ReceiptScanConfirmed, scan.Status)
	s.Equal(s.groceries.ID, *s.items(scan)[0].CategoryID, "the last confirmed category wins")
}

func (s *ReceiptScanServiceTestSuite) rememberShop() int64 {
	return s.confirm(s.read(), s.confirmReq("SPAR center", "99.00", &s.groceries))
}

func (s *ReceiptScanServiceTestSuite) expenses() int64 {
	var n int64
	s.Require().NoError(s.TC.DB.Model(&models.Transaction{}).Where("user_id = ? AND direction = 'expense' AND deleted_at IS NULL", scanUserID).Count(&n).Error)
	return n
}

func (s *ReceiptScanServiceTestSuite) TestScanWaitsWithTheReadFields() {
	s.invoicr.Pending = 1
	scan := s.start()
	s.Equal(models.ReceiptScanQueued, scan.Status)

	s.Equal(15*time.Minute, s.step(scan))
	s.Equal(models.ReceiptScanProcessing, s.scan(scan.ID).Status)
	s.Equal(15*time.Minute, s.step(scan), "not finished yet")
	s.JSONEq(`[{"id":"ww"}]`, s.invoicr.Channels)
	s.Zero(s.step(scan))

	scan = s.scan(scan.ID)
	s.Equal(models.ReceiptScanWaiting, scan.Status)
	s.Equal("ok", *scan.ResultStatus)
	s.Equal("Spar  Center", *scan.Shop)
	s.Equal(s.today, scan.ReceiptDate.Format(time.DateOnly))
	s.Equal("12.34", scan.Amount.StringFixed(2))
	s.Equal("EUR", *scan.Currency)
	s.Equal(s.other.ID, *scan.CategoryID, "an unknown shop gets invoicr's guess")
	s.Contains(string(scan.Result), "seller")
	s.Equal([]string{*scan.ProviderJobID}, s.invoicr.Deleted)
	s.Contains(s.invoicr.Categories, s.groceries.DisplayName)
	s.NotContains(s.invoicr.Categories, "Expense")
	s.Zero(s.expenses())

	photo, contentType, err := s.TC.App.ReceiptScanService.FetchReceiptScanPhoto(s.Ctx, scanUserID, scan.ID)
	s.Require().NoError(err)
	s.Equal(jpegPhoto, photo)
	s.Equal("image/jpeg", contentType)
}

func (s *ReceiptScanServiceTestSuite) TestAnotherUserCannotReachAScan() {
	scan := s.read()
	svc := s.TC.App.ReceiptScanService

	_, err := svc.FetchReceiptScanByID(s.Ctx, 2, scan.ID)
	s.Require().ErrorIs(err, services.ErrReceiptScanNotFound)
	_, _, err = svc.FetchReceiptScanPhoto(s.Ctx, 2, scan.ID)
	s.Require().ErrorIs(err, services.ErrReceiptScanNotFound)
	s.Require().ErrorIs(svc.RejectReceiptScan(s.Ctx, 2, scan.ID), services.ErrReceiptScanNotFound)
}

// The process can stop after invoicr took the photo and before the job id is saved. A category that
// the user adds in between must not change the repeated request.
func (s *ReceiptScanServiceTestSuite) TestRepeatedSubmitGivesOneJob() {
	scan := s.start()
	s.step(scan)
	first := *s.scan(scan.ID).ProviderJobID

	s.Require().NoError(s.TC.DB.Exec(`UPDATE receipt_scans SET provider_job_id = NULL, status = 'queued' WHERE id = ?`, scan.ID).Error)
	added := models.Category{UserID: new(scanUserID), Name: "scan_probe", DisplayName: "Scan probe", Classification: "expense", ParentID: s.groceries.ParentID, Necessity: s.groceries.Necessity}
	s.Require().NoError(s.TC.DB.Create(&added).Error)
	s.T().Cleanup(func() { s.TC.DB.Exec(`UPDATE categories SET deleted_at = NOW() WHERE id = ?`, added.ID) })

	s.step(scan)
	s.Equal(2, s.invoicr.Submits)
	s.Equal(1, s.invoicr.Jobs())
	s.Equal(first, *s.scan(scan.ID).ProviderJobID)
}

func (s *ReceiptScanServiceTestSuite) TestScanFailsAfterTheTimeLimit() {
	s.invoicr.Pending = 1000
	scan := s.start()
	s.step(scan)
	s.Require().NoError(s.TC.DB.Exec(`UPDATE receipt_scans SET started_at = NOW() - INTERVAL '31 minutes' WHERE id = ?`, scan.ID).Error)

	s.Zero(s.step(scan))
	scan = s.scan(scan.ID)
	s.Equal(models.ReceiptScanFailed, scan.Status)
	s.Contains(*scan.Error, "30 minutes")
	s.Len(s.invoicr.Deleted, 1)

	s.invoicr.Pending = 0
	late := s.start()
	s.step(late)
	s.Require().NoError(s.TC.DB.Exec(`UPDATE receipt_scans SET started_at = NOW() - INTERVAL '31 minutes' WHERE id = ?`, late.ID).Error)
	s.Zero(s.step(late))
	s.Equal(models.ReceiptScanWaiting, s.scan(late.ID).Status, "a finished result still counts")
}

type recordingDispatcher struct {
	jobs []jobqueue.Job
	err  error
}

func (d *recordingDispatcher) Dispatch(_ context.Context, job jobqueue.Job) error {
	if d.err != nil {
		return d.err
	}
	d.jobs = append(d.jobs, job)
	return nil
}

func (s *ReceiptScanServiceTestSuite) serviceWith(dispatcher jobqueue.Dispatcher) *services.ReceiptScanService {
	db, app := s.TC.DB, s.TC.App
	return services.NewReceiptScanService(app.Config, zap.NewNop(),
		repositories.NewReceiptScanRepository(db), repositories.NewSettingsRepository(db), repositories.NewAccountRepository(db),
		repositories.NewBalanceRepository(db), repositories.NewTransactionRepository(db), repositories.NewRulesRepository(db),
		app.TransactionService, dispatcher, app.Hub)
}

func (s *ReceiptScanServiceTestSuite) TestWebhook() {
	dispatcher := &recordingDispatcher{}
	svc := s.serviceWith(dispatcher)
	send := func(secret, jobID string, sent time.Time) int {
		header, body := tests.SignedWebhook(secret, jobID, sent)
		err := svc.HandleReceiptScanWebhook(s.Ctx, header, body)
		if err == nil {
			return http.StatusNoContent
		}
		status, _ := apperr.Resolve(err)
		return status
	}
	now := time.Now()
	scan := s.start()
	s.step(scan)
	jobID := *s.scan(scan.ID).ProviderJobID

	s.Equal(http.StatusUnauthorized, send("whsec_"+strings.Repeat("b3Ro", 10), jobID, now), "another secret")
	s.Equal(http.StatusUnauthorized, send(tests.FakeWebhookSecret, jobID, now.Add(-10*time.Minute)), "a replay")
	header, _ := tests.SignedWebhook(tests.FakeWebhookSecret, jobID, now)
	s.Require().Error(svc.HandleReceiptScanWebhook(s.Ctx, header, []byte(`{"job_id":"other"}`)), "a changed body")
	s.Equal(http.StatusServiceUnavailable, send(tests.FakeWebhookSecret, "unknown", now), "invoicr must send again")
	s.Equal(http.StatusBadRequest, send(tests.FakeWebhookSecret, "", now), "no job id")
	dispatcher.err = errors.New("queue down")
	s.Equal(http.StatusServiceUnavailable, send(tests.FakeWebhookSecret, jobID, now))
	dispatcher.err = nil
	s.Empty(dispatcher.jobs)

	s.Equal(http.StatusNoContent, send(tests.FakeWebhookSecret, jobID, now))
	s.Equal([]jobqueue.Job{jobqueue.ReceiptScanArgs{ScanID: scan.ID, UserID: scanUserID, Attempt: scan.IdempotencyKey}}, dispatcher.jobs)

	s.step(scan)
	s.Equal(http.StatusNoContent, send(tests.FakeWebhookSecret, jobID, now), "a repeated webhook")
	s.Len(dispatcher.jobs, 1)

	s.TC.App.Config.ReceiptScanningWebhookSecret = ""
	s.Equal(http.StatusConflict, send("", jobID, now), "no secret never means no check")
	_, err := svc.StartReceiptScan(s.Ctx, scanUserID, jpegPhoto)
	s.Require().ErrorIs(err, services.ErrReceiptScanNoSecret)
}

func (s *ReceiptScanServiceTestSuite) TestWebhookAndFallbackGiveOneTransaction() {
	s.rememberShop()
	before := s.expenses()
	scan := s.start()
	s.step(scan)
	for _, err := range s.RunConcurrently(4, func(int) error {
		_, err := s.TC.App.ReceiptScanService.ProcessReceiptScan(s.Ctx, scanUserID, scan.ID, scan.IdempotencyKey)
		return err
	}) {
		s.Require().NoError(err)
	}
	s.Equal(models.ReceiptScanConfirmed, s.scan(scan.ID).Status)
	s.Equal(before+1, s.expenses())
}

func (s *ReceiptScanServiceTestSuite) TestInvoicrErrors() {
	s.Run("an outage waits", func() {
		s.invoicr.SubmitStatus = http.StatusServiceUnavailable
		defer func() { s.invoicr.SubmitStatus = 0 }()
		scan := s.start()
		s.Positive(s.step(scan))
		s.Equal(models.ReceiptScanQueued, s.scan(scan.ID).Status)
	})
	s.Run("a refusal fails", func() {
		s.invoicr.SubmitStatus = http.StatusBadRequest
		defer func() { s.invoicr.SubmitStatus = 0 }()
		scan := s.start()
		s.Zero(s.step(scan))
		s.Equal(models.ReceiptScanFailed, s.scan(scan.ID).Status)
	})
	s.Run("a lost job fails", func() {
		s.invoicr.ResultStatus = http.StatusNotFound
		defer func() { s.invoicr.ResultStatus = 0 }()
		scan := s.start()
		s.step(scan)
		s.Zero(s.step(scan))
		s.Equal(models.ReceiptScanFailed, s.scan(scan.ID).Status)
	})
	s.Run("a failed read fails", func() {
		s.invoicr.Result = `{"status":"failed","invoice":null,"checks":null,"error":{"code":"unreadable_file","message":"the image is damaged"}}`
		scan := s.read()
		s.Equal(models.ReceiptScanFailed, scan.Status)
		s.Contains(*scan.Error, "the image is damaged")
	})
	s.Run("empty fields wait for the user", func() {
		s.invoicr.Result = `{"status":"not_an_invoice","invoice":null,"checks":null,"classification":[{"id":"receipt","category":null}]}`
		scan := s.read()
		s.Equal(models.ReceiptScanWaiting, scan.Status)
		s.Nil(scan.Amount)
	})
}

func (s *ReceiptScanServiceTestSuite) TestStartRefusesOtherFiles() {
	for name, photo := range map[string][]byte{"pdf": []byte("%PDF-1.7"), "heic": []byte("\x00\x00\x00\x18ftypheic"), "empty": {}} {
		_, err := s.TC.App.ReceiptScanService.StartReceiptScan(s.Ctx, scanUserID, photo)
		s.Require().ErrorIs(err, services.ErrReceiptScanBadPhoto, name)
	}
}

func (s *ReceiptScanServiceTestSuite) TestConfirmCreatesOneTransaction() {
	scan := s.read()
	errs := s.RunConcurrently(5, func(int) error {
		_, err := s.TC.App.ReceiptScanService.ConfirmReceiptScan(s.Ctx, scanUserID, scan.ID, s.confirmReq("Spar", "10.50", &s.groceries))
		return err
	})

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		s.Require().ErrorIs(err, services.ErrReceiptScanChanged)
	}
	s.Equal(1, succeeded)
	s.Equal(int64(1), s.expenses())

	scan = s.scan(scan.ID)
	s.Equal(models.ReceiptScanConfirmed, scan.Status)
	var txn models.Transaction
	s.Require().NoError(s.TC.DB.First(&txn, *scan.TransactionID).Error)
	s.Equal("10.50", txn.Amount.StringFixed(2))
	s.Equal(s.today, txn.TxnDate.Format(time.DateOnly))
	s.Equal(s.groceries.ID, *txn.CategoryID)
	s.Equal("Spar", *txn.Description)

	s.Require().ErrorIs(s.TC.App.ReceiptScanService.RetryReceiptScan(s.Ctx, scanUserID, scan.ID), services.ErrReceiptScanChanged)
	s.Require().ErrorIs(s.TC.App.ReceiptScanService.RejectReceiptScan(s.Ctx, scanUserID, scan.ID), services.ErrReceiptScanChanged)
}

func (s *ReceiptScanServiceTestSuite) TestFailedConfirmLeavesTheScanWaiting() {
	scan := s.read()
	foreign := s.confirmReq("Spar", "10.00", &s.groceries)
	foreign.Currency = "USD"
	future := s.confirmReq("Spar", "10.00", &s.groceries)
	future.ReceiptDate = time.Now().AddDate(0, 0, 3).Format(time.DateOnly)

	for name, req := range map[string]*models.ReceiptScanConfirmReq{
		"currency": foreign, "future": future, "zero": s.confirmReq("Spar", "0", &s.groceries),
	} {
		_, err := s.TC.App.ReceiptScanService.ConfirmReceiptScan(s.Ctx, scanUserID, scan.ID, req)
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr, name)
		s.Equal(apperr.Validation, appErr.Kind, name)
	}
	s.Equal(models.ReceiptScanWaiting, s.scan(scan.ID).Status)
	s.Zero(s.expenses())
}

// A timezone behind UTC must not move the receipt to the day before.
func (s *ReceiptScanServiceTestSuite) TestConfirmKeepsTheDayInTheUserTimezone() {
	s.Require().NoError(s.TC.DB.Exec(`UPDATE settings_user SET timezone = 'America/New_York' WHERE user_id = ?`, scanUserID).Error)
	s.T().Cleanup(func() { s.TC.DB.Exec(`UPDATE settings_user SET timezone = 'UTC' WHERE user_id = ?`, scanUserID) })

	req := s.confirmReq("Spar", "10.00", &s.groceries)
	req.ReceiptDate = time.Now().AddDate(0, 0, -3).Format(time.DateOnly)
	id := s.confirm(s.read(), req)

	var txn models.Transaction
	s.Require().NoError(s.TC.DB.First(&txn, id).Error)
	s.Equal(req.ReceiptDate, txn.TxnDate.Format(time.DateOnly))
}

func (s *ReceiptScanServiceTestSuite) TestShopCategoryFollowsTheTransaction() {
	s.saveSettings(false)
	first := s.rememberShop()
	s.Equal(s.groceries.ID, *s.read().CategoryID, "the confirmed category wins over the guess, in any letter case")

	s.Require().NoError(s.TC.DB.Exec(`UPDATE transactions SET category_id = ? WHERE id = ?`, s.other.ID, first).Error)
	s.invoicr.Result = s.result("ok", "Spar Center", "12.34", "EUR", &s.groceries)
	s.Equal(s.other.ID, *s.read().CategoryID, "a later edit counts")

	s.Require().NoError(s.TC.App.TransactionService.DeleteTransaction(s.Ctx, scanUserID, first))
	s.Equal(s.groceries.ID, *s.read().CategoryID, "a deleted transaction does not count")
}

func (s *ReceiptScanServiceTestSuite) TestAutoConfirm() {
	s.rememberShop()
	scan := s.read()

	s.Equal(models.ReceiptScanConfirmed, scan.Status)
	s.True(scan.AutoConfirmed)
	s.Equal(s.groceries.ID, *scan.CategoryID)
	s.Equal(int64(2), s.expenses())

	s.Equal(models.ReceiptScanWaiting, s.read().Status, "the same receipt again")
	s.Equal(int64(2), s.expenses())
}

func (s *ReceiptScanServiceTestSuite) TestAutoConfirmConditions() {
	cases := map[string]func(){
		"turned off":     func() { s.saveSettings(false) },
		"needs review":   func() { s.invoicr.Result = s.result("needs_review", "Spar Center", "12.34", "EUR", nil) },
		"other currency": func() { s.invoicr.Result = s.result("ok", "Spar Center", "12.34", "USD", nil) },
		"unknown shop":   func() { s.invoicr.Result = s.result("ok", "Hofer", "12.34", "EUR", &s.groceries) },
		"refund":         func() { s.invoicr.Result = s.result("ok", "Spar Center", "-12.34", "EUR", nil) },
		"no account": func() {
			s.Require().NoError(s.TC.DB.Exec(`UPDATE settings_user SET receipt_scan_account_id = NULL WHERE user_id = ?`, scanUserID).Error)
		},
		"account is too low": func() { s.invoicr.Result = s.result("ok", "Spar Center", "5000", "EUR", nil) },
		"similar transaction": func() {
			_, err := s.TC.App.TransactionService.InsertTransaction(s.Ctx, scanUserID, &models.TransactionReq{
				AccountID: s.accountID, Direction: "expense", Amount: decimal.RequireFromString("12.34"), TxnDate: time.Now(),
			})
			s.Require().NoError(err)
		},
	}
	s.rememberShop()
	for name, change := range cases {
		s.Run(name, func() {
			s.saveSettings(true)
			s.invoicr.Result = s.result("ok", "Spar Center", "12.34", "EUR", nil)
			s.Require().NoError(s.TC.DB.Exec(`UPDATE transactions SET deleted_at = NOW() WHERE amount = 12.34 AND deleted_at IS NULL`).Error)
			change()
			before := s.expenses()

			s.Equal(models.ReceiptScanWaiting, s.read().Status)
			s.Equal(before, s.expenses())
		})
	}
}

func (s *ReceiptScanServiceTestSuite) TestCopiesOfOneReceiptCannotBothPass() {
	s.rememberShop()
	scans := make([]models.ReceiptScan, 4)
	for i := range scans {
		scans[i] = s.start()
		s.step(scans[i])
	}
	for _, err := range s.RunConcurrently(len(scans), func(i int) error {
		_, err := s.TC.App.ReceiptScanService.ProcessReceiptScan(s.Ctx, scanUserID, scans[i].ID, scans[i].IdempotencyKey)
		return err
	}) {
		s.Require().NoError(err)
	}
	s.Equal(int64(2), s.expenses())
}

func (s *ReceiptScanServiceTestSuite) TestRejectAndRetry() {
	dispatcher := &recordingDispatcher{}
	svc := s.serviceWith(dispatcher)
	scan := s.start()
	s.step(scan)
	s.Require().NoError(svc.RejectReceiptScan(s.Ctx, scanUserID, scan.ID))
	s.Len(dispatcher.jobs, 1, "the job in invoicr is removed now")
	s.Zero(s.step(scan), "the job stops")
	s.Len(s.invoicr.Deleted, 1)

	s.Require().NoError(svc.RetryReceiptScan(s.Ctx, scanUserID, scan.ID))
	retried := s.scan(scan.ID)
	s.Equal(models.ReceiptScanQueued, retried.Status)
	s.NotEqual(scan.IdempotencyKey, retried.IdempotencyKey)

	s.Zero(s.step(scan), "a job of the first attempt does nothing")
	s.Equal(models.ReceiptScanQueued, s.scan(scan.ID).Status)
	s.Positive(s.step(retried))
	s.Equal(2, s.invoicr.Jobs())
}

func (s *ReceiptScanServiceTestSuite) TestCleanUp() {
	s.saveSettings(false)
	service := s.TC.App.ReceiptScanService
	age := func(scan models.ReceiptScan, days int) {
		// The trigger would set updated_at to now.
		s.Require().NoError(s.TC.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec(`SET LOCAL session_replication_role = replica`).Error; err != nil {
				return err
			}
			return tx.Exec(`UPDATE receipt_scans SET updated_at = NOW() - make_interval(days => ?),
				confirmed_at = CASE WHEN confirmed_at IS NULL THEN NULL ELSE NOW() - make_interval(days => ?) END
				WHERE id = ?`, days, days, scan.ID).Error
		}))
	}
	photo := func(scan models.ReceiptScan) string {
		return filepath.Join(utils.ReceiptScanDir(scanUserID), scan.PhotoName)
	}
	exists := func(scan models.ReceiptScan) bool {
		var count int64
		s.Require().NoError(s.TC.DB.Model(&models.ReceiptScan{}).Where("id = ?", scan.ID).Count(&count).Error)
		return count == 1
	}

	confirmed := s.read()
	s.confirm(confirmed, s.confirmReq("Spar Center", "12.34", &s.groceries))
	rejected, recent, waiting, failed := s.read(), s.read(), s.read(), s.start()
	s.Require().NoError(service.RejectReceiptScan(s.Ctx, scanUserID, rejected.ID))
	s.Require().NoError(service.RejectReceiptScan(s.Ctx, scanUserID, recent.ID))
	s.Require().NoError(service.FailReceiptScan(s.Ctx, scanUserID, failed.ID, failed.IdempotencyKey))
	for _, scan := range []models.ReceiptScan{confirmed, rejected, waiting, failed} {
		age(scan, 15)
	}
	age(recent, 13)

	setDays := func(days int) {
		s.Require().NoError(s.TC.DB.Exec(`UPDATE settings_user SET receipt_scan_retention_days = ? WHERE user_id = ?`, days, scanUserID).Error)
	}
	setDays(0)
	cleaned, err := service.CleanUpReceiptScans(s.Ctx)
	s.Require().NoError(err)
	s.Zero(cleaned, "0 keeps everything")

	setDays(14)
	cleaned, err = service.CleanUpReceiptScans(s.Ctx)
	s.Require().NoError(err)
	s.Equal(3, cleaned)

	s.NotNil(s.scan(confirmed.ID).PhotoRemovedAt)
	s.NoFileExists(photo(confirmed))
	for _, scan := range []models.ReceiptScan{rejected, failed} {
		s.False(exists(scan))
		s.NoFileExists(photo(scan))
	}
	for _, scan := range []models.ReceiptScan{recent, waiting} {
		s.True(exists(scan))
		s.FileExists(photo(scan))
	}
	s.Equal(s.groceries.ID, *s.read().CategoryID, "the shop category survives the cleanup")

	cleaned, err = service.CleanUpReceiptScans(s.Ctx)
	s.Require().NoError(err)
	s.Zero(cleaned, "a second run finds nothing")
}

func (s *ReceiptScanServiceTestSuite) TestDeleteReceiptScan() {
	s.saveSettings(false)
	service := s.TC.App.ReceiptScanService
	s.invoicr.Result = s.withLines("6.00", line{"Soap", "1.00", nil}, line{"Bread", "2.00", nil}, line{"Milk", "3.00", nil})
	confirmed := func() (models.ReceiptScan, []int64) {
		scan := s.read()
		items := s.items(scan)
		s.Require().Len(items, 3)
		return scan, s.confirmAll(scan, s.itemReq("6.00",
			part("Soap", "1.00", &s.other, items[0].ID), part("Food", "5.00", &s.groceries, items[1].ID, items[2].ID)))
	}
	requireGone := func(scan models.ReceiptScan) {
		_, err := service.FetchReceiptScanByID(s.Ctx, scanUserID, scan.ID)
		s.Require().ErrorIs(err, services.ErrReceiptScanNotFound)
		s.NoFileExists(filepath.Join(utils.ReceiptScanDir(scanUserID), scan.PhotoName))
	}

	kept, _ := confirmed()
	s.Require().ErrorIs(service.DeleteReceiptScan(s.Ctx, scanUserID+1, kept.ID, true), services.ErrReceiptScanNotFound)
	s.Require().NoError(service.DeleteReceiptScan(s.Ctx, scanUserID, kept.ID, false))
	requireGone(kept)
	s.Equal(int64(2), s.expenses(), "the transactions stay")

	all, _ := confirmed()
	s.Require().NoError(service.DeleteReceiptScan(s.Ctx, scanUserID, all.ID, true))
	requireGone(all)
	s.Equal(int64(2), s.expenses(), "only the transactions of this scan go")

	for deletedBefore := 1; deletedBefore <= 2; deletedBefore++ {
		scan, ids := confirmed()
		for _, id := range ids[:deletedBefore] {
			s.Require().NoError(s.TC.App.TransactionService.DeleteTransaction(s.Ctx, scanUserID, id))
		}
		s.Require().NoError(service.DeleteReceiptScan(s.Ctx, scanUserID, scan.ID, true), "%d deleted before", deletedBefore)
		requireGone(scan)
		s.Equal(int64(2), s.expenses())
	}

	active := s.start()
	s.Require().ErrorIs(service.DeleteReceiptScan(s.Ctx, scanUserID, active.ID, false), services.ErrReceiptScanChanged, "queued")
	s.step(active)
	s.Require().ErrorIs(service.DeleteReceiptScan(s.Ctx, scanUserID, active.ID, false), services.ErrReceiptScanChanged, "processing")
	s.FileExists(filepath.Join(utils.ReceiptScanDir(scanUserID), active.PhotoName))

	s.Require().NoError(service.RejectReceiptScan(s.Ctx, scanUserID, active.ID))
	s.Require().NoError(service.DeleteReceiptScan(s.Ctx, scanUserID, active.ID, false))
	requireGone(active)
}

func (s *ReceiptScanServiceTestSuite) TestSettingsNeverReturnTheKey() {
	settings := s.TC.App.SettingsService
	user, err := settings.FetchUserSettings(s.Ctx, scanUserID)
	s.Require().NoError(err)
	s.NotContains(*user.ReceiptScanAPIKey, tests.FakeInvoicrKey)

	scanSettings, err := settings.FetchReceiptScanSettings(s.Ctx, scanUserID)
	s.Require().NoError(err)
	s.True(scanSettings.HasAPIKey)
	for _, v := range []any{user, scanSettings} {
		raw, err := json.Marshal(v)
		s.Require().NoError(err)
		s.NotContains(string(raw), tests.FakeInvoicrKey)
		s.NotContains(string(raw), *user.ReceiptScanAPIKey)
	}

	s.Require().NoError(settings.UpdateReceiptScanSettings(s.Ctx, scanUserID, models.ReceiptScanSettingsReq{Enabled: true}))
	kept, err := settings.FetchUserSettings(s.Ctx, scanUserID)
	s.Require().NoError(err)
	s.Equal(user.ReceiptScanAPIKey, kept.ReceiptScanAPIKey, "no key in the request keeps the saved one")

	s.Require().ErrorIs(settings.UpdateReceiptScanSettings(s.Ctx, scanUserID, models.ReceiptScanSettingsReq{Enabled: true, APIKey: new("")}),
		services.ErrReceiptScanNotSetUp)
}

func (s *ReceiptScanServiceTestSuite) TestConnection() {
	settings := s.TC.App.SettingsService
	s.Require().NoError(settings.TestReceiptScanConnection(s.Ctx, scanUserID, models.ReceiptScanTestReq{}))

	err := settings.TestReceiptScanConnection(s.Ctx, scanUserID, models.ReceiptScanTestReq{APIKey: new("wrong")})
	s.Require().ErrorContains(err, "does not accept the API key")

	s.invoicr.NoChannel = true
	s.Require().ErrorContains(settings.TestReceiptScanConnection(s.Ctx, scanUserID, models.ReceiptScanTestReq{}), "channels.yaml")
	s.invoicr.NoChannel = false

	s.Require().NoError(settings.UpdateReceiptScanProvider(s.Ctx, scanUserID, models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr}))
	s.Require().ErrorIs(settings.TestReceiptScanConnection(s.Ctx, scanUserID, models.ReceiptScanTestReq{}), services.ErrReceiptScanNotSetUp)

	redirect := httptest.NewServer(http.RedirectHandler(s.invoicr.URL+"/v1/channels", http.StatusFound))
	defer redirect.Close()
	s.Require().NoError(settings.UpdateReceiptScanProvider(s.Ctx, scanUserID, models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr, URL: redirect.URL}))
	s.Require().Error(settings.TestReceiptScanConnection(s.Ctx, scanUserID, models.ReceiptScanTestReq{}))

	for _, url := range []string{"ftp://invoicr", "invoicr:8080", "http://user:pass@invoicr"} {
		s.Require().Error(settings.UpdateReceiptScanProvider(s.Ctx, scanUserID, models.ReceiptScanProviderReq{Provider: models.ReceiptScanningProviderInvoicr, URL: url}), url)
	}
}

// The real queue: the job snoozes until the webhook, and the metrics do not call that a failure.
func (s *ReceiptScanServiceTestSuite) TestScanRunsThroughRiver() {
	reader := sdkmetric.NewManualReader()
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	defer otel.SetMeterProvider(previous)

	pool, err := pgxpool.New(s.Ctx, s.TC.DSN)
	s.Require().NoError(err)
	defer pool.Close()
	client, workers, err := jobs.NewClient(pool, zap.NewNop(), config.QueueConfig{Workers: 1, MaxAttempts: 2, PollIntervalMs: 100}, "test", nil)
	s.Require().NoError(err)
	s.Require().NoError(jobs.RegisterWorkers(workers, s.TC.App, zap.NewNop()))
	dispatcher, err := jobqueue.NewRiverDispatcher(client, otel.GetMeterProvider().Meter("test"))
	s.Require().NoError(err)

	events, unsubscribe := client.Subscribe(river.EventKindJobCompleted, river.EventKindJobSnoozed, river.EventKindJobFailed)
	defer unsubscribe()

	scan := s.start()
	s.Require().NoError(dispatcher.Dispatch(s.Ctx, jobqueue.ReceiptScanArgs{ScanID: scan.ID, UserID: scanUserID, Attempt: scan.IdempotencyKey}))
	s.Require().NoError(client.Start(s.Ctx))
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.Stop(ctx)
	}()

	timeout := time.After(30 * time.Second)
	for done := false; !done; {
		select {
		case event := <-events:
			s.Require().NotEqual(river.EventKindJobFailed, event.Kind)
			done = event.Kind == river.EventKindJobCompleted
			if event.Kind == river.EventKindJobSnoozed {
				header, body := tests.SignedWebhook(tests.FakeWebhookSecret, *s.scan(scan.ID).ProviderJobID, time.Now())
				s.Require().NoError(s.serviceWith(dispatcher).HandleReceiptScanWebhook(s.Ctx, header, body))
			}
		case <-timeout:
			s.FailNow("the scan job did not complete")
		}
	}
	s.Equal(models.ReceiptScanWaiting, s.scan(scan.ID).Status)
	s.Equal(1, s.invoicr.Jobs())

	statuses := map[string]int64{}
	var data metricdata.ResourceMetrics
	s.Require().NoError(reader.Collect(s.Ctx, &data))
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "queue_job_runs_total" {
				continue
			}
			for _, point := range m.Data.(metricdata.Sum[int64]).DataPoints {
				status, _ := point.Attributes.Value("status")
				statuses[status.AsString()] += point.Value
			}
		}
	}
	s.Equal(map[string]int64{"snoozed": 1, "success": 1}, statuses)
}

func (s *ReceiptScanServiceTestSuite) TestFetchReceiptScansPaginated_CursorWalk() {
	for range 7 {
		s.start()
	}
	tests.AssertCursorWalk(&s.ServiceIntegrationSuite, models.ReceiptScanSort, utils.PaginationParams{},
		func(p utils.PaginationParams) ([]models.ReceiptScan, *utils.Paginator, error) {
			return s.TC.App.ReceiptScanService.FetchReceiptScansPaginated(s.Ctx, scanUserID, p)
		})
}
