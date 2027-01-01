//go:build integration

package services_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/services"
	"wealth-warden/internal/tests"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/suite"
	"go.uber.org/zap"
)

const vehicleUserID = int64(1)

type VehicleValuationServiceTestSuite struct {
	tests.ServiceIntegrationSuite
	provider   *tests.FakeVehicleValuation
	dispatcher *recordingDispatcher
	service    *services.VehicleValuationService
	carType    models.AccountType
	accountID  int64
}

func TestIntegrationVehicleValuationServiceSuite(t *testing.T) {
	suite.Run(t, new(VehicleValuationServiceTestSuite))
}

func (s *VehicleValuationServiceTestSuite) SetupTest() {
	s.ServiceIntegrationSuite.SetupTest()
	db, app := s.TC.DB, s.TC.App

	app.Config.EncryptionKey = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))
	app.Config.VehicleValuationsWebhookSecret = tests.FakeWebhookSecret
	s.provider = tests.NewFakeVehicleValuation()
	s.T().Cleanup(s.provider.Close)

	s.dispatcher = &recordingDispatcher{}
	s.service = services.NewVehicleValuationService(app.Config, zap.NewNop(),
		repositories.NewVehicleRepository(db), repositories.NewAccountRepository(db), repositories.NewBalanceRepository(db),
		repositories.NewTransactionRepository(db), repositories.NewSavingsRepository(db), repositories.NewSettingsRepository(db),
		repositories.NewFeatureFlagRepository(db), s.dispatcher, app.Hub)

	s.setFlag(models.FeatureFlagOn)
	s.Require().NoError(app.SettingsService.UpdateVehicleValuationProvider(s.Ctx, vehicleUserID, models.VehicleValuationProviderReq{
		Provider: models.VehicleValuationProviderCarPriceEstimator, URL: s.provider.URL + "/",
	}))
	s.saveSettings(true, "5")

	s.carType = s.accountType("vehicle", "car")
	s.accountID = s.addAccount("Golf", s.carType, golf())
}

func (s *VehicleValuationServiceTestSuite) setFlag(mode models.FeatureFlagMode) {
	s.Require().NoError(s.TC.App.FeatureFlagService.UpdateFlag(s.Ctx, vehicleUserID, models.FeatureVehicleValuations, models.FeatureFlagReq{Mode: mode}))
}

func (s *VehicleValuationServiceTestSuite) saveSettings(enabled bool, deduction string) {
	pct := decimal.RequireFromString(deduction)
	s.Require().NoError(s.TC.App.SettingsService.UpdateVehicleValuationSettings(s.Ctx, vehicleUserID, models.VehicleValuationSettingsReq{
		Enabled: enabled, APIKey: new(tests.FakeVehicleValuationKey), DeductionPct: &pct,
	}))
}

func (s *VehicleValuationServiceTestSuite) accountType(kind, subtype string) models.AccountType {
	var t models.AccountType
	s.Require().NoError(s.TC.DB.Where("type = ? AND sub_type = ?", kind, subtype).First(&t).Error)
	return t
}

func golf() *models.VehicleReq {
	return &models.VehicleReq{Make: " Volkswagen ", Model: "Golf", Year: new(2018), Km: new(0), Fuel: "diesel", Gearbox: "manual", HP: new(115), Notes: "New tyres"}
}

func (s *VehicleValuationServiceTestSuite) accountReq(t models.AccountType, vehicle *models.VehicleReq) *models.AccountReq {
	return &models.AccountReq{
		Name: "Golf", AccountTypeID: t.ID, Type: t.Type, Subtype: t.Subtype, Classification: t.Classification, Vehicle: vehicle,
	}
}

func (s *VehicleValuationServiceTestSuite) addAccount(name string, t models.AccountType, vehicle *models.VehicleReq) int64 {
	balance := decimal.NewFromInt(10000)
	req := s.accountReq(t, vehicle)
	req.Name, req.Balance, req.OpenedAt = name, &balance, time.Now().AddDate(0, 0, -30)
	id, err := s.TC.App.AccountService.InsertAccount(s.Ctx, vehicleUserID, req)
	s.Require().NoError(err)
	return id
}

func (s *VehicleValuationServiceTestSuite) update(vehicle *models.VehicleReq) *models.Vehicle {
	_, err := s.TC.App.AccountService.UpdateAccount(s.Ctx, vehicleUserID, s.accountID, s.accountReq(s.carType, vehicle))
	s.Require().NoError(err)
	return s.vehicle()
}

func (s *VehicleValuationServiceTestSuite) vehicle() *models.Vehicle {
	account, err := s.TC.App.AccountService.FetchAccountByID(s.Ctx, vehicleUserID, s.accountID)
	s.Require().NoError(err)
	return account.Vehicle
}

func (s *VehicleValuationServiceTestSuite) balance() string {
	account, err := s.TC.App.AccountService.FetchAccountByID(s.Ctx, vehicleUserID, s.accountID)
	s.Require().NoError(err)
	return account.Balance.Balance.StringFixed(2)
}

func (s *VehicleValuationServiceTestSuite) adjustments() []models.Transaction {
	var txns []models.Transaction
	s.Require().NoError(s.TC.DB.Where("account_id = ? AND transaction_type = ?", s.accountID, models.TxnTypeAdjustment).Order("id").Find(&txns).Error)
	return txns
}

func (s *VehicleValuationServiceTestSuite) startAll() int {
	started, err := s.service.StartVehicleValuations(s.Ctx)
	s.Require().NoError(err)
	return started
}

func (s *VehicleValuationServiceTestSuite) start() models.VehicleValuation {
	s.Require().Equal(1, s.startAll())
	return *s.vehicle().LastValuation
}

func (s *VehicleValuationServiceTestSuite) step(id int64) time.Duration {
	wait, err := s.service.ProcessVehicleValuation(s.Ctx, vehicleUserID, id)
	s.Require().NoError(err)
	return wait
}

// Asks for a price and reads it.
func (s *VehicleValuationServiceTestSuite) sync() models.VehicleValuation {
	id := s.start().ID
	s.Positive(s.step(id))
	s.Zero(s.step(id))
	return *s.vehicle().LastValuation
}

func (s *VehicleValuationServiceTestSuite) TestSyncMovesTheBalance() {
	done := s.sync()
	s.Equal(models.VehicleValuationDone, done.Status)
	s.Equal("14250.00", done.MarketPrice.StringFixed(2))
	s.Equal("13537.50", done.Price.StringFixed(2), "5% is taken off by default")
	s.Equal("high", *done.Confidence)
	s.Equal("13537.50", s.balance())

	txns := s.adjustments()
	s.Require().Len(txns, 1)
	s.Equal("3537.50", txns[0].Amount.StringFixed(2))
	s.Equal(models.TxnDirectionIncome, txns[0].Direction)

	s.Require().Len(s.provider.Cars, 1)
	s.Equal(map[string]any{
		"make": "Volkswagen", "model": "Golf", "year": 2018.0, "km": 0.0, "fuel": "diesel", "gearbox": "manual",
		"hp": 115.0, "notes": "New tyres", "channels": []any{"ww"},
	}, s.provider.Cars[0])

	s.sync()
	s.Len(s.adjustments(), 1, "the same price adds no transaction")

	s.saveSettings(true, "0")
	s.provider.Price = "9000.555"
	s.sync()
	s.Equal("9000.56", s.balance())
	txns = s.adjustments()
	s.Require().Len(txns, 2)
	s.Equal(models.TxnDirectionExpense, txns[1].Direction)
}

func (s *VehicleValuationServiceTestSuite) TestWebhookAndFallbackMoveTheBalanceOnce() {
	id := s.start().ID
	s.step(id)
	for _, err := range s.RunConcurrently(4, func(int) error {
		_, err := s.service.ProcessVehicleValuation(s.Ctx, vehicleUserID, id)
		return err
	}) {
		s.Require().NoError(err)
	}
	s.Len(s.adjustments(), 1)
	s.Equal("13537.50", s.balance())
	s.Equal(models.VehicleValuationDone, s.vehicle().LastValuation.Status)
}

func (s *VehicleValuationServiceTestSuite) TestMissingDetailsTurnTheSyncOff() {
	s.False(s.vehicle().PriceSyncDisabled)

	missing := map[string]func(*models.VehicleReq){
		"make":  func(v *models.VehicleReq) { v.Make = " " },
		"model": func(v *models.VehicleReq) { v.Model = "" },
		"year":  func(v *models.VehicleReq) { v.Year = nil },
		"km":    func(v *models.VehicleReq) { v.Km = nil },
	}
	for name, remove := range missing {
		req := golf()
		remove(req)
		s.True(s.update(req).PriceSyncDisabled, name)
		s.Zero(s.startAll(), name)
	}

	s.False(s.update(golf()).PriceSyncDisabled)
	s.False(s.update(nil).PriceSyncDisabled, "no details in the request keep the saved ones")

	off := golf()
	off.PriceSyncDisabled = true
	s.True(s.update(off).PriceSyncDisabled)
	s.Zero(s.startAll())
}

func (s *VehicleValuationServiceTestSuite) TestInvalidDetails() {
	future := golf()
	future.Year = new(time.Now().Year() + 2)
	_, err := s.TC.App.AccountService.UpdateAccount(s.Ctx, vehicleUserID, s.accountID, s.accountReq(s.carType, future))
	s.Require().ErrorContains(err, "year")

	_, err = s.TC.App.AccountService.UpdateAccount(s.Ctx, vehicleUserID, s.accountID, s.accountReq(s.accountType("vehicle", "boat"), golf()))
	s.Require().ErrorContains(err, "only car accounts")
}

func (s *VehicleValuationServiceTestSuite) TestOnlyAllowedVehiclesSync() {
	s.setFlag(models.FeatureFlagOff)
	s.Zero(s.startAll(), "feature off")
	s.setFlag(models.FeatureFlagOn)

	s.saveSettings(false, "5")
	s.Zero(s.startAll(), "turned off by the user")
	s.saveSettings(true, "5")

	s.TC.App.Config.VehicleValuationsWebhookSecret = ""
	s.Zero(s.startAll(), "no webhook secret")
	s.TC.App.Config.VehicleValuationsWebhookSecret = tests.FakeWebhookSecret

	s.Require().NoError(s.TC.App.AccountService.ToggleAccountActiveState(s.Ctx, vehicleUserID, s.accountID))
	s.Zero(s.startAll(), "inactive account")
	s.Require().NoError(s.TC.App.AccountService.ToggleAccountActiveState(s.Ctx, vehicleUserID, s.accountID))

	s.Equal(1, s.startAll())
	s.Zero(s.startAll(), "the first valuation still runs")
	s.Require().Len(s.dispatcher.jobs, 1)
	s.Equal(jobqueue.VehicleValuationArgs{ValuationID: s.vehicle().LastValuation.ID, UserID: vehicleUserID}, s.dispatcher.jobs[0])

	s.Require().NoError(s.TC.DB.Exec(`UPDATE vehicle_valuations SET started_at = NOW() - INTERVAL '7 hours'`).Error)
	s.Equal(1, s.startAll(), "a lost valuation does not block the vehicle")
}

func (s *VehicleValuationServiceTestSuite) TestSyncNow() {
	now := func() error { return s.service.StartVehicleValuation(s.Ctx, vehicleUserID, s.accountID) }
	other := s.addAccount("Second car", s.carType, golf())

	s.Require().Error(s.service.StartVehicleValuation(s.Ctx, vehicleUserID+1, s.accountID), "another user")
	s.saveSettings(false, "5")
	s.Require().ErrorIs(now(), services.ErrVehicleValuationOff)
	s.saveSettings(true, "5")
	off := golf()
	off.PriceSyncDisabled = true
	s.update(off)
	s.Require().ErrorIs(now(), services.ErrVehicleValuationNotReady)
	s.update(golf())
	s.Empty(s.dispatcher.jobs)

	s.dispatcher.err = errors.New("queue is down")
	s.Require().Error(now())
	s.Equal(models.VehicleValuationFailed, s.vehicle().LastValuation.Status, "it does not block the next try")
	s.dispatcher.err = nil

	s.Require().NoError(now())
	s.Require().ErrorIs(now(), services.ErrVehicleValuationRunning)
	s.Len(s.dispatcher.jobs, 1, "only the chosen vehicle")
	id := s.vehicle().LastValuation.ID
	s.step(id)
	s.Zero(s.step(id))
	s.Equal("13537.50", s.balance())

	s.Require().NoError(now(), "a finished sync can start again")
	s.Equal(1, s.startAll(), "the other vehicle still waits for the daily job")
	s.NotEqual(s.accountID, other)
}

func (s *VehicleValuationServiceTestSuite) TestFailuresKeepTheBalance() {
	failed := func(reason, message string) {
		last := s.vehicle().LastValuation
		s.Equal(models.VehicleValuationFailed, last.Status, reason)
		s.Contains(*last.Error, message, reason)
		s.Equal("10000.00", s.balance(), reason)
		s.Empty(s.adjustments(), reason)
	}

	s.provider.Status, s.provider.ErrorCode = "failed", "no_listings"
	s.sync()
	failed("no price", "No comparable cars")
	s.provider.Status = "done"

	s.provider.Currency = "USD"
	s.sync()
	failed("other currency", "USD")
	s.provider.Currency = "EUR"

	s.provider.Price = "0"
	s.sync()
	failed("no value", "cannot be used")
	s.provider.Price = "14250"

	id := s.start().ID
	s.step(id)
	changed := golf()
	changed.Km = new(50000)
	s.update(changed)
	s.Zero(s.step(id))
	failed("details changed", "details changed")

	id = s.start().ID
	s.step(id)
	changed.PriceSyncDisabled = true
	s.update(changed)
	s.Zero(s.step(id))
	failed("sync turned off", "turned off")
	s.update(golf())

	id = s.start().ID
	s.step(id)
	s.setFlag(models.FeatureFlagOff)
	s.Zero(s.step(id))
	failed("feature turned off", "turned off for this user")
	s.setFlag(models.FeatureFlagOn)

	s.provider.SubmitStatus = http.StatusBadRequest
	s.Zero(s.step(s.start().ID))
	failed("refused", "refused the request")
}

func (s *VehicleValuationServiceTestSuite) TestWaitsForTheProvider() {
	id := s.start().ID
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		s.provider.SubmitStatus = status
		s.Positive(s.step(id))
		s.Equal(models.VehicleValuationQueued, s.vehicle().LastValuation.Status)
	}
	s.provider.SubmitStatus = 0
	s.step(id)

	s.provider.Status = "running"
	s.Positive(s.step(id))
	s.Require().NoError(s.TC.DB.Exec(`UPDATE vehicle_valuations SET started_at = NOW() - INTERVAL '7 hours'`).Error)
	s.Zero(s.step(id))
	s.Contains(*s.vehicle().LastValuation.Error, "did not finish")
}

func (s *VehicleValuationServiceTestSuite) TestWebhook() {
	id := s.start().ID
	send := func(secret, jobID string) error {
		header, body := tests.SignedWebhook(secret, jobID, time.Now())
		return s.service.HandleVehicleValuationWebhook(s.Ctx, header, body)
	}
	kind := func(err error) apperr.Kind {
		var appErr *apperr.Error
		s.Require().ErrorAs(err, &appErr)
		return appErr.Kind
	}

	s.Equal(apperr.Unavailable, kind(send(tests.FakeWebhookSecret, "job-unknown")))
	s.step(id)
	var jobID string
	s.Require().NoError(s.TC.DB.Raw(`SELECT provider_job_id FROM vehicle_valuations WHERE id = ?`, id).Scan(&jobID).Error)
	s.Equal(apperr.Unauthorized, kind(send("whsec_"+base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32))), jobID)))

	s.dispatcher.jobs = nil
	s.Require().NoError(send(tests.FakeWebhookSecret, jobID))
	s.Equal([]jobqueue.Job{jobqueue.VehicleValuationArgs{ValuationID: id, UserID: vehicleUserID}}, s.dispatcher.jobs)

	s.step(id)
	s.dispatcher.jobs = nil
	s.Require().NoError(send(tests.FakeWebhookSecret, jobID))
	s.Empty(s.dispatcher.jobs, "a repeated webhook does nothing")
}

func (s *VehicleValuationServiceTestSuite) TestSettings() {
	settings := s.TC.App.SettingsService
	user, err := settings.FetchUserSettings(s.Ctx, vehicleUserID)
	s.Require().NoError(err)
	s.NotContains(*user.VehicleValuationAPIKey, tests.FakeVehicleValuationKey)

	saved, err := settings.FetchVehicleValuationSettings(s.Ctx, vehicleUserID)
	s.Require().NoError(err)
	s.True(saved.Available && saved.URLSet && saved.Enabled && saved.HasAPIKey)
	for _, v := range []any{user, saved} {
		raw, err := json.Marshal(v)
		s.Require().NoError(err)
		s.NotContains(string(raw), *user.VehicleValuationAPIKey)
	}

	for _, pct := range []string{"-1", "90.01"} {
		value := decimal.RequireFromString(pct)
		s.Require().Error(settings.UpdateVehicleValuationSettings(s.Ctx, vehicleUserID, models.VehicleValuationSettingsReq{DeductionPct: &value}), pct)
	}
	s.Require().ErrorIs(settings.UpdateVehicleValuationSettings(s.Ctx, vehicleUserID, models.VehicleValuationSettingsReq{
		Enabled: true, APIKey: new(""), DeductionPct: &decimal.Zero,
	}), services.ErrVehicleValuationNotSetUp)
}

func (s *VehicleValuationServiceTestSuite) TestConnection() {
	test := func(key *string) error {
		return s.TC.App.SettingsService.TestVehicleValuationConnection(s.Ctx, vehicleUserID, models.VehicleValuationTestReq{APIKey: key})
	}
	s.Require().NoError(test(nil))
	s.Empty(s.provider.Cars, "the test starts no valuation")
	s.Require().ErrorContains(test(new("wrong")), "does not accept the API key")

	s.provider.NoCreate = true
	s.Require().ErrorContains(test(nil), "scopes")
	s.provider.NoCreate = false
	s.provider.NoChannel = true
	s.Require().ErrorContains(test(nil), "channels.yaml")
}
