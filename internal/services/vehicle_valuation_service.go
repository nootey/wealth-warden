package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/config"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/ws"
	"wealth-warden/pkg/utils"
	"wealth-warden/pkg/vehiclevaluation"
	"wealth-warden/pkg/webhook"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// The provider prices one car at a time, and each can take minutes.
	vehicleValuationTimeLimit  = 6 * time.Hour
	vehicleValuationRetryDelay = time.Minute
	// A lost webhook delays the price by this time at most.
	vehicleValuationFallback = 15 * time.Minute
)

var (
	ErrVehicleValuationNotSetUp  = apperr.New(apperr.Conflict, "Vehicle valuations need a URL and an API key in the settings")
	ErrVehicleValuationNoSecret  = apperr.New(apperr.Conflict, "Vehicle valuations are not set up on this server")
	ErrVehicleValuationBadCipher = apperr.New(apperr.Conflict, "The saved API key cannot be read, enter it again in the settings")
	ErrVehicleValuationDisabled  = apperr.New(apperr.Conflict, "The price sync was turned off before the price arrived")
	ErrVehicleValuationNoFeature = apperr.New(apperr.Conflict, "Vehicle valuations are turned off for this user")
	ErrVehicleValuationOff       = apperr.New(apperr.Conflict, "Turn on the vehicle price sync in the settings first")
	ErrVehicleValuationRunning   = apperr.New(apperr.Conflict, "A price sync already runs for this vehicle")
	ErrVehicleValuationNotReady  = apperr.New(apperr.Conflict, "The price sync is off for this account, or details are missing")
	ErrVehicleValuationChanged   = apperr.New(apperr.Conflict, "The vehicle details changed before the price arrived")

	errValuationEnded = errors.New("the valuation has already ended")

	vehicleValuationTimeout = fmt.Sprintf("The provider did not finish within %.0f hours", vehicleValuationTimeLimit.Hours())
)

type VehicleValuationServiceInterface interface {
	StartVehicleValuation(ctx context.Context, userID, accountID int64) error
	HandleVehicleValuationWebhook(ctx context.Context, header http.Header, body []byte) error
}

type VehicleValuationService struct {
	cfg           *config.Config
	logger        *zap.Logger
	repo          repositories.VehicleRepositoryInterface
	accRepo       repositories.AccountRepositoryInterface
	balanceRepo   repositories.BalanceRepositoryInterface
	txnRepo       repositories.TransactionRepositoryInterface
	savingsRepo   repositories.SavingsRepositoryInterface
	settingsRepo  repositories.SettingsRepositoryInterface
	flagRepo      repositories.FeatureFlagRepositoryInterface
	jobDispatcher jobqueue.Dispatcher
	broadcaster   ws.Broadcaster
}

func NewVehicleValuationService(
	cfg *config.Config,
	logger *zap.Logger,
	repo *repositories.VehicleRepository,
	accRepo *repositories.AccountRepository,
	balanceRepo *repositories.BalanceRepository,
	txnRepo *repositories.TransactionRepository,
	savingsRepo *repositories.SavingsRepository,
	settingsRepo *repositories.SettingsRepository,
	flagRepo *repositories.FeatureFlagRepository,
	jobDispatcher jobqueue.Dispatcher,
	broadcaster ws.Broadcaster,
) *VehicleValuationService {
	return &VehicleValuationService{
		cfg:           cfg,
		logger:        logger,
		repo:          repo,
		accRepo:       accRepo,
		balanceRepo:   balanceRepo,
		txnRepo:       txnRepo,
		savingsRepo:   savingsRepo,
		settingsRepo:  settingsRepo,
		flagRepo:      flagRepo,
		jobDispatcher: jobDispatcher,
		broadcaster:   broadcaster,
	}
}

var _ VehicleValuationServiceInterface = (*VehicleValuationService)(nil)

// StartVehicleValuations asks for a price for each vehicle that syncs its price.
func (s *VehicleValuationService) StartVehicleValuations(ctx context.Context) (int, error) {
	// A valuation whose job was cancelled would block its vehicle forever.
	if err := s.repo.FailStaleValuations(ctx, nil, time.Now().UTC().Add(-vehicleValuationTimeLimit), vehicleValuationTimeout); err != nil {
		return 0, err
	}
	if s.cfg.VehicleValuationsWebhookSecret == "" {
		return 0, nil
	}

	vehicles, err := s.repo.FindVehiclesToSync(ctx, nil, nil)
	if err != nil {
		return 0, err
	}

	started := 0
	var failures []error
	for _, vehicle := range vehicles {
		enabled, err := s.flagRepo.IsEnabled(ctx, nil, models.FeatureVehicleValuations, vehicle.UserID)
		if err == nil && !enabled {
			continue
		}
		if err == nil {
			err = s.start(ctx, vehicle)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("vehicle account %d: %w", vehicle.AccountID, err))
			continue
		}
		started++
	}
	return started, errors.Join(failures...)
}

// StartVehicleValuation asks for the price of one vehicle now. The feature gate is on the route.
func (s *VehicleValuationService) StartVehicleValuation(ctx context.Context, userID, accountID int64) error {
	if s.cfg.VehicleValuationsWebhookSecret == "" {
		return ErrVehicleValuationNoSecret
	}
	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return err
	}
	if !settings.VehicleValuationEnabled {
		return ErrVehicleValuationOff
	}
	if _, err := s.client(ctx, userID); err != nil {
		return err
	}
	if _, err := s.accRepo.FindAccountByID(ctx, nil, accountID, userID, false); err != nil {
		return err
	}
	if err := s.repo.FailStaleValuations(ctx, nil, time.Now().UTC().Add(-vehicleValuationTimeLimit), vehicleValuationTimeout); err != nil {
		return err
	}

	vehicles, err := s.repo.FindVehiclesToSync(ctx, nil, &accountID)
	if err != nil {
		return err
	}
	if len(vehicles) == 0 {
		latest, err := s.repo.FindLatestValuation(ctx, nil, accountID, userID)
		if err != nil {
			return err
		}
		if latest != nil && latest.Status.IsActive() {
			return ErrVehicleValuationRunning
		}
		return ErrVehicleValuationNotReady
	}
	err = s.start(ctx, vehicles[0])
	if utils.IsUniqueViolation(err) {
		return ErrVehicleValuationRunning
	}
	return err
}

func (s *VehicleValuationService) start(ctx context.Context, vehicle models.VehicleToSync) error {
	details, err := json.Marshal(vehicleCar(vehicle.Vehicle))
	if err != nil {
		return err
	}
	id, err := s.repo.InsertValuation(ctx, nil, &models.VehicleValuation{
		AccountID:      vehicle.AccountID,
		UserID:         vehicle.UserID,
		Status:         models.VehicleValuationQueued,
		IdempotencyKey: uuid.NewString(),
		Details:        details,
		StartedAt:      time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.VehicleValuationArgs{ValuationID: id, UserID: vehicle.UserID}); err != nil {
		// Without a job, the valuation would block its vehicle until the time limit.
		return errors.Join(err, s.fail(ctx, vehicle.UserID, id, apperr.GenericMessage))
	}
	return nil
}

func (s *VehicleValuationService) HandleVehicleValuationWebhook(ctx context.Context, header http.Header, body []byte) error {
	if s.cfg.VehicleValuationsWebhookSecret == "" {
		return ErrVehicleValuationNoSecret
	}
	jobID, err := webhook.ReadJobID(s.cfg.VehicleValuationsWebhookSecret, header, body)
	if err != nil {
		if errors.Is(err, webhook.ErrBadSignature) {
			return apperr.Wrap(apperr.Unauthorized, "The signature is not valid", err)
		}
		return apperr.Wrap(apperr.Invalid, "The webhook is not valid", err)
	}

	valuation, err := s.repo.FindValuationByJobID(ctx, nil, jobID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// The webhook can arrive before the submit has saved the job id. The provider sends it again.
			return apperr.New(apperr.Unavailable, "No valuation has this job yet")
		}
		return apperr.Wrap(apperr.Unavailable, "The valuation could not be read", err)
	}
	if valuation.Status != models.VehicleValuationProcessing {
		return nil
	}
	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.VehicleValuationArgs{ValuationID: valuation.ID, UserID: valuation.UserID}); err != nil {
		return apperr.Wrap(apperr.Unavailable, "The valuation could not continue", err)
	}
	return nil
}

// ProcessVehicleValuation does one step and returns how long to wait for the next one, or 0 if there is none.
func (s *VehicleValuationService) ProcessVehicleValuation(ctx context.Context, userID, id int64) (time.Duration, error) {
	valuation, err := s.repo.FindValuationByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, nil
		}
		return 0, err
	}
	if !valuation.Status.IsActive() {
		return 0, nil
	}
	expired := time.Since(valuation.StartedAt) > vehicleValuationTimeLimit
	if expired && valuation.ProviderJobID == nil {
		return 0, s.fail(ctx, userID, id, vehicleValuationTimeout)
	}

	client, err := s.client(ctx, userID)
	if err != nil {
		return 0, s.failOrRetry(ctx, userID, id, err)
	}
	if valuation.ProviderJobID == nil {
		return s.submit(ctx, client, valuation)
	}

	result, err := client.Result(ctx, *valuation.ProviderJobID)
	var failed *vehiclevaluation.FailedError
	switch {
	case err == nil:
		return 0, s.failOrRetry(ctx, userID, id, s.apply(ctx, valuation, result))
	case errors.As(err, &failed):
		return 0, s.fail(ctx, userID, id, vehiclevaluation.ErrorMessage(err))
	case expired && ctx.Err() == nil:
		return 0, s.fail(ctx, userID, id, vehicleValuationTimeout)
	case errors.Is(err, vehiclevaluation.ErrNotFinished):
		return vehicleValuationFallback, nil
	}
	return s.waitOrFail(ctx, valuation, err)
}

// FailVehicleValuation ends a valuation whose job has no attempts left.
func (s *VehicleValuationService) FailVehicleValuation(ctx context.Context, userID, id int64) error {
	return s.fail(ctx, userID, id, apperr.GenericMessage)
}

func (s *VehicleValuationService) submit(ctx context.Context, client *vehiclevaluation.Client, valuation models.VehicleValuation) (time.Duration, error) {
	var car vehiclevaluation.Car
	if err := json.Unmarshal(valuation.Details, &car); err != nil {
		return 0, err
	}
	jobID, err := client.Submit(ctx, valuation.IdempotencyKey, car)
	if err != nil {
		return s.waitOrFail(ctx, valuation, err)
	}
	// If this fails, the next run sends the same key and gets the same job.
	if _, err := s.repo.UpdateActiveValuation(ctx, nil, valuation.ID, map[string]any{
		"status":          models.VehicleValuationProcessing,
		"provider_job_id": jobID,
	}); err != nil {
		return 0, err
	}
	return vehicleValuationFallback, nil
}

// waitOrFail tries again later if that can help. The time limit of the valuation ends the tries.
func (s *VehicleValuationService) waitOrFail(ctx context.Context, valuation models.VehicleValuation, cause error) (time.Duration, error) {
	if ctx.Err() != nil {
		return 0, cause
	}
	fields := []zap.Field{zap.Int64("valuation_id", valuation.ID), zap.Error(cause)}

	delay := vehicleValuationRetryDelay
	var apiErr *vehiclevaluation.Error
	if errors.As(cause, &apiErr) {
		switch {
		case apiErr.Status == http.StatusTooManyRequests:
			delay = min(apiErr.RetryAfter, vehicleValuationFallback)
		case apiErr.Status >= http.StatusInternalServerError:
		default:
			s.logger.Warn("provider refused a vehicle valuation", fields...)
			return 0, s.fail(ctx, valuation.UserID, valuation.ID, vehiclevaluation.ErrorMessage(cause))
		}
	}
	s.logger.Warn("provider is not available, the vehicle valuation waits", fields...)
	return delay, nil
}

// apply moves the balance of the account to the new price with an adjustment, as a manual change does.
func (s *VehicleValuationService) apply(ctx context.Context, valuation models.VehicleValuation, result *vehiclevaluation.Valuation) error {
	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, valuation.UserID)
	if err != nil {
		return err
	}
	hundred := decimal.NewFromInt(100)
	price := result.FairPrice.Mul(hundred.Sub(settings.VehicleValuationDeductionPct)).Div(hundred).Round(2)
	// The balance column holds 15 digits before the point.
	if !price.IsPositive() || price.GreaterThanOrEqual(decimal.New(1, 15)) {
		return apperr.New(apperr.Validation, "The provider returned a price that cannot be used")
	}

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

	account, change, err := s.applyTx(ctx, tx, valuation, result, settings.VehicleValuationDeductionPct, price)
	if err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit().Error; err != nil {
		return err
	}
	s.notify(valuation.UserID)
	if change.IsZero() {
		return nil
	}

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "update",
		Category:    "balance",
		Description: nil,
		Payload:     utils.BalanceUpdateChanges(account, change, price),
		Causer:      &valuation.UserID,
	}); err != nil {
		s.logger.Warn("vehicle valuation activity log failed", zap.Int64("valuation_id", valuation.ID), zap.Error(err))
	}
	return nil
}

func (s *VehicleValuationService) applyTx(ctx context.Context, tx *gorm.DB, valuation models.VehicleValuation, result *vehiclevaluation.Valuation, deductionPct, price decimal.Decimal) (*models.Account, decimal.Decimal, error) {
	// An account update holds the same lock, so the details cannot change below.
	balances, err := s.balanceRepo.LockBalances(ctx, tx, valuation.UserID, valuation.AccountID)
	if err != nil {
		return nil, decimal.Zero, err
	}
	account, err := s.accRepo.FindAccountByID(ctx, tx, valuation.AccountID, valuation.UserID, false)
	if err != nil {
		return nil, decimal.Zero, err
	}
	if err := utils.ValidateAccount(account, ""); err != nil {
		return nil, decimal.Zero, err
	}
	if err := s.checkVehicle(ctx, tx, account, valuation); err != nil {
		return nil, decimal.Zero, err
	}
	if !strings.EqualFold(result.Currency, account.Currency) {
		return nil, decimal.Zero, apperr.New(apperr.Validation, fmt.Sprintf(
			"The price is in %s, but the account is in %s", result.Currency, account.Currency,
		))
	}

	change := price.Sub(balances[account.ID])
	updates := map[string]any{
		"status":        models.VehicleValuationDone,
		"market_price":  result.FairPrice,
		"deduction_pct": deductionPct,
		"price":         price,
		"confidence":    result.Estimate.Confidence,
	}
	if !change.IsZero() {
		transactionID, err := s.adjust(ctx, tx, account, change)
		if err != nil {
			return nil, decimal.Zero, err
		}
		updates["transaction_id"] = transactionID
	}

	updated, err := s.repo.UpdateActiveValuation(ctx, tx, valuation.ID, updates)
	if err != nil {
		return nil, decimal.Zero, err
	}
	if !updated {
		// The webhook and the fallback can both get here. The lock lets one of them finish first.
		return nil, decimal.Zero, errValuationEnded
	}
	return account, change, nil
}

func (s *VehicleValuationService) checkVehicle(ctx context.Context, tx *gorm.DB, account *models.Account, valuation models.VehicleValuation) error {
	vehicle, err := s.repo.FindVehicle(ctx, tx, account.ID, account.UserID)
	if err != nil {
		return err
	}
	if vehicle == nil || vehicle.PriceSyncDisabled || !account.AccountType.IsCar() {
		return ErrVehicleValuationDisabled
	}

	// The column does not keep the order of the keys, so the values are compared.
	var priced vehiclevaluation.Car
	if err := json.Unmarshal(valuation.Details, &priced); err != nil {
		return err
	}
	if priced != vehicleCar(*vehicle) {
		return ErrVehicleValuationChanged
	}
	return nil
}

func (s *VehicleValuationService) adjust(ctx context.Context, tx *gorm.DB, account *models.Account, change decimal.Decimal) (int64, error) {
	direction := models.TxnDirectionIncome
	if change.IsNegative() {
		direction = models.TxnDirectionExpense
		if account.CreditLimit == nil {
			free, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, account.ID, account.UserID)
			if err != nil {
				return 0, err
			}
			if err := utils.CheckGoalAllocation(change.Neg(), free, account.AccountType.Classification); err != nil {
				return 0, err
			}
		}
	}
	category, err := s.txnRepo.EnsureRootCategory(ctx, tx, "adjustment", account.UserID)
	if err != nil {
		return 0, fmt.Errorf("can't find adjustment category: %w", err)
	}

	description := "Vehicle price sync"
	txn := &models.Transaction{
		UserID:          account.UserID,
		AccountID:       account.ID,
		CategoryID:      &category.ID,
		Direction:       direction,
		Amount:          change.Abs(),
		Currency:        account.Currency,
		TxnDate:         time.Now().UTC(),
		Description:     &description,
		TransactionType: models.TxnTypeAdjustment,
	}
	id, err := s.txnRepo.InsertTransaction(ctx, tx, txn)
	if err != nil {
		return 0, fmt.Errorf("failed to post adjustment transaction: %w", err)
	}
	return id, s.balanceRepo.RebuildBalances(ctx, tx, account.UserID, account.ID, account.Currency, txn.TxnDate)
}

// failOrRetry ends the valuation if the user can read the reason. Other errors go back to the queue.
func (s *VehicleValuationService) failOrRetry(ctx context.Context, userID, id int64, cause error) error {
	if cause == nil || errors.Is(cause, errValuationEnded) {
		return nil
	}
	var appErr *apperr.Error
	if errors.As(cause, &appErr) {
		return s.fail(ctx, userID, id, appErr.Message)
	}
	return cause
}

func (s *VehicleValuationService) fail(ctx context.Context, userID, id int64, message string) error {
	updated, err := s.repo.UpdateActiveValuation(ctx, nil, id, map[string]any{
		"status": models.VehicleValuationFailed,
		"error":  message,
	})
	if updated {
		s.notify(userID)
	}
	return err
}

func (s *VehicleValuationService) notify(userID int64) {
	s.broadcaster.Send(userID, ws.Event{Type: ws.TypeVehicleValuationUpdated})
}

func (s *VehicleValuationService) client(ctx context.Context, userID int64) (*vehiclevaluation.Client, error) {
	allowed, err := s.flagRepo.IsEnabled(ctx, nil, models.FeatureVehicleValuations, userID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrVehicleValuationNoFeature
	}
	general, err := s.settingsRepo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return nil, err
	}
	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return nil, err
	}
	if !settings.VehicleValuationEnabled {
		return nil, ErrVehicleValuationDisabled
	}
	if general.VehicleValuationProviderURL == nil || settings.VehicleValuationAPIKey == nil || s.cfg.EncryptionKey == "" {
		return nil, ErrVehicleValuationNotSetUp
	}
	key, err := utils.DecryptString(s.cfg.EncryptionKey, *settings.VehicleValuationAPIKey, utils.VehicleValuationKeyPurpose(userID))
	if err != nil {
		return nil, ErrVehicleValuationBadCipher
	}
	return vehiclevaluation.NewClient(*general.VehicleValuationProviderURL, key), nil
}

// vehicleCar needs a vehicle with the required details. A vehicle that syncs its price always has them.
func vehicleCar(v models.Vehicle) vehiclevaluation.Car {
	car := vehiclevaluation.Car{
		Make:    *v.Make,
		Model:   *v.Model,
		Year:    *v.Year,
		Km:      *v.Km,
		Fuel:    v.Fuel,
		Gearbox: v.Gearbox,
	}
	if v.HP != nil {
		car.HP = *v.HP
	}
	if v.Notes != nil {
		car.Notes = *v.Notes
	}
	return car
}
