package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/config"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/sessions"
	"wealth-warden/pkg/invoicr"
	"wealth-warden/pkg/utils"
	"wealth-warden/pkg/vehiclevaluation"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var maxVehicleValuationDeduction = decimal.NewFromInt(90)

type SettingsServiceInterface interface {
	FetchGeneralSettings(ctx context.Context) (*models.SettingsGeneral, error)
	UpdateGeneralSettings(ctx context.Context, userID int64, req models.GeneralSettingsReq) error
	FetchUserSettings(ctx context.Context, userID int64) (*models.SettingsUser, error)
	FetchAvailableTimezones(ctx context.Context) ([]models.TimezoneInfo, error)
	FetchAvailableCurrencies(ctx context.Context) ([]models.CurrencyInfo, error)
	UpdatePreferenceSettings(ctx context.Context, userID int64, req models.PreferenceSettingsReq) error
	UpdateProfileSettings(ctx context.Context, userID int64, req models.ProfileSettingsReq) error
	FetchReceiptScanSettings(ctx context.Context, userID int64) (*models.ReceiptScanSettings, error)
	UpdateReceiptScanSettings(ctx context.Context, userID int64, req models.ReceiptScanSettingsReq) error
	UpdateReceiptScanProvider(ctx context.Context, userID int64, req models.ReceiptScanProviderReq) error
	TestReceiptScanConnection(ctx context.Context, userID int64, req models.ReceiptScanTestReq) error
	FetchVehicleValuationSettings(ctx context.Context, userID int64) (*models.VehicleValuationSettings, error)
	UpdateVehicleValuationSettings(ctx context.Context, userID int64, req models.VehicleValuationSettingsReq) error
	UpdateVehicleValuationProvider(ctx context.Context, userID int64, req models.VehicleValuationProviderReq) error
	TestVehicleValuationConnection(ctx context.Context, userID int64, req models.VehicleValuationTestReq) error
}

type SettingsService struct {
	cfg           *config.Config
	logger        *zap.Logger
	repo          repositories.SettingsRepositoryInterface
	userRepo      repositories.UserRepositoryInterface
	accRepo       repositories.AccountRepositoryInterface
	jobDispatcher jobqueue.Dispatcher
	sessionStore  *sessions.Store
}

func NewSettingsService(
	cfg *config.Config,
	logger *zap.Logger,
	repo *repositories.SettingsRepository,
	userRepo *repositories.UserRepository,
	accRepo *repositories.AccountRepository,
	jobDispatcher jobqueue.Dispatcher,
	sessionStore *sessions.Store,
) *SettingsService {
	return &SettingsService{
		cfg:           cfg,
		logger:        logger,
		repo:          repo,
		userRepo:      userRepo,
		accRepo:       accRepo,
		jobDispatcher: jobDispatcher,
		sessionStore:  sessionStore,
	}
}

var _ SettingsServiceInterface = (*SettingsService)(nil)

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (s *SettingsService) FetchGeneralSettings(ctx context.Context) (*models.SettingsGeneral, error) {
	return s.repo.FetchGeneralSettings(ctx, nil)
}

func (s *SettingsService) UpdateGeneralSettings(ctx context.Context, userID int64, req models.GeneralSettingsReq) error {
	existing, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.Wrap(apperr.NotFound, "Settings not found", err)
		}
		return err
	}

	settings := models.SettingsGeneral{
		ID:              existing.ID,
		DefaultLocale:   req.DefaultLocale,
		DefaultTZ:       req.DefaultTZ,
		MaxUserAccounts: req.MaxUserAccounts,
	}
	if req.SupportEmail != "" {
		settings.SupportEmail = &req.SupportEmail
	}

	if err := s.repo.UpdateGeneralSettings(ctx, nil, settings); err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(utils.SafeString(existing.SupportEmail), utils.SafeString(settings.SupportEmail), changes, "support_email")
	utils.CompareChanges(existing.DefaultLocale, settings.DefaultLocale, changes, "default_locale")
	utils.CompareChanges(existing.DefaultTZ, settings.DefaultTZ, changes, "default_timezone")
	utils.CompareChanges(strconv.Itoa(existing.MaxUserAccounts), strconv.Itoa(settings.MaxUserAccounts), changes, "max_user_accounts")
	if !changes.HasChanges() {
		return nil
	}

	return s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:    "update",
		Category: "general_settings",
		Payload:  changes,
		Causer:   &userID,
	})
}

func (s *SettingsService) FetchUserSettings(ctx context.Context, userID int64) (*models.SettingsUser, error) {
	return s.repo.FetchUserSettings(ctx, nil, userID)
}

func (s *SettingsService) FetchAvailableTimezones(ctx context.Context) ([]models.TimezoneInfo, error) {
	var timezones []models.TimezoneInfo

	// Get all IANA timezone identifiers
	tzNames := utils.GetIANATimezones()

	now := time.Now()

	for _, tzName := range tzNames {
		loc, err := time.LoadLocation(tzName)
		if err != nil {
			continue
		}

		// Get current offset
		_, offset := now.In(loc).Zone()
		offsetHours := offset / 3600
		offsetMinutes := (offset % 3600) / 60

		// Format offset as +05:30 or -08:00
		offsetStr := fmt.Sprintf("%+03d:%02d", offsetHours, abs(offsetMinutes))

		timezones = append(timezones, models.TimezoneInfo{
			Value:       tzName,
			Label:       fmt.Sprintf("(UTC%s) %s", offsetStr, tzName),
			Offset:      offset,
			DisplayName: tzName,
		})
	}

	// Sort by offset, then by name
	sort.Slice(timezones, func(i, j int) bool {
		if timezones[i].Offset != timezones[j].Offset {
			return timezones[i].Offset < timezones[j].Offset
		}
		return timezones[i].Value < timezones[j].Value
	})

	return timezones, nil
}

func (s *SettingsService) FetchAvailableCurrencies(ctx context.Context) ([]models.CurrencyInfo, error) {
	currencies := utils.GetIsoCurrencies()

	result := make([]models.CurrencyInfo, 0, len(currencies))
	for code, name := range currencies {
		result = append(result, models.CurrencyInfo{
			Value: code,
			Label: fmt.Sprintf("%s - %s", code, name),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Value < result[j].Value
	})

	return result, nil
}

func (s *SettingsService) UpdatePreferenceSettings(ctx context.Context, userID int64, req models.PreferenceSettingsReq) error {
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

	// Fetch settings to confirm user is owner
	existingSettings, err := s.repo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.Wrap(apperr.NotFound, "Settings not found", err)
		}
		return err
	}

	if req.DefaultCurrency != "" && req.DefaultCurrency != existingSettings.DefaultCurrency {
		tx.Rollback()
		return apperr.New(apperr.Invalid, "default currency currently cannot be changed after initial setup")
	}

	settings := models.SettingsUser{
		UserID:                userID,
		Theme:                 req.Theme,
		Accent:                req.Accent,
		Timezone:              req.Timezone,
		Language:              req.Language,
		DefaultCurrency:       existingSettings.DefaultCurrency,
		DefaultSheetSeparator: req.DefaultSheetSeparator,
	}

	err = s.repo.UpdateUserSettings(ctx, tx, userID, settings)
	if err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Dispatch activity log
	changes := utils.InitChanges()

	utils.CompareChanges(existingSettings.Theme, settings.Theme, changes, "theme")
	utils.CompareChanges(utils.SafeString(existingSettings.Accent), utils.SafeString(settings.Accent), changes, "accent")
	utils.CompareChanges(existingSettings.Language, settings.Language, changes, "language")
	utils.CompareChanges(existingSettings.Timezone, settings.Timezone, changes, "timezone")
	utils.CompareChanges(existingSettings.DefaultCurrency, settings.DefaultCurrency, changes, "default_currency")
	utils.CompareChanges(existingSettings.DefaultSheetSeparator, settings.DefaultSheetSeparator, changes, "default_sheet_separator")

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "update",
		Category:    "user_settings",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return err
	}

	if req.Timezone != "" && req.Timezone != existingSettings.Timezone {
		err = s.jobDispatcher.Dispatch(ctx, jobqueue.RecalculateTemplateTimezoneArgs{
			UserID:      userID,
			OldTimezone: existingSettings.Timezone,
			NewTimezone: req.Timezone,
		})
		if err != nil {
			s.logger.Warn("Failed to dispatch template timezone recalculation job",
				zap.Error(err), zap.Int64("user_id", userID))
		}
	}

	return nil
}

func (s *SettingsService) UpdateProfileSettings(ctx context.Context, userID int64, req models.ProfileSettingsReq) error {
	var hashedPassword string
	if req.Password != nil && *req.Password != "" {
		if req.PasswordConfirmation == nil || *req.Password != *req.PasswordConfirmation {
			return apperr.New(apperr.Validation, "password confirmation must match provided password")
		}
		password, passwordErr := utils.ValidatePasswordStrength(*req.Password)
		if passwordErr != nil {
			return apperr.Wrap(apperr.Validation, passwordErr.Error(), passwordErr)
		}
		hashed, err := utils.HashAndSaltPassword(password)
		if err != nil {
			return fmt.Errorf("failed to hash password: %w", err)
		}
		hashedPassword = hashed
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

	// Fetch settings to confirm user is owner
	existingUser, err := s.userRepo.FindUserByID(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.Wrap(apperr.NotFound, "User not found", err)
		}
		return err
	}

	u := models.User{
		ID:             existingUser.ID,
		DisplayName:    req.DisplayName,
		RoleID:         existingUser.RoleID,
		EmailConfirmed: existingUser.EmailConfirmed,
	}

	if req.EmailUpdated {
		u.Email = utils.NormalizeEmail(req.Email)

		owner, err := s.userRepo.FindUserByEmail(ctx, tx, u.Email)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			tx.Rollback()
			return err
		}
		if err == nil && owner.ID != existingUser.ID {
			tx.Rollback()
			return ErrEmailTaken
		}
	}

	_, err = s.userRepo.UpdateUser(ctx, tx, u)
	if err != nil {
		tx.Rollback()
		return err
	}

	if hashedPassword != "" {
		if err := s.userRepo.UpdateUserPassword(ctx, tx, existingUser.ID, hashedPassword); err != nil {
			tx.Rollback()
			return err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if hashedPassword != "" {
		if err := s.sessionStore.DeleteAllForUser(ctx, existingUser.ID); err != nil {
			s.logger.Warn("settings password change: old sessions not ended",
				zap.Int64("user_id", existingUser.ID), zap.Error(err))
		}
	}

	// Dispatch activity log
	changes := utils.InitChanges()

	utils.CompareChanges(existingUser.Email, u.Email, changes, "email")
	utils.CompareChanges(existingUser.DisplayName, u.DisplayName, changes, "display_name")

	var description *string
	if req.Password != nil && *req.Password != "" {
		d := "Password changed"
		description = &d
	}

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "update",
		Category:    "user",
		Description: description,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *SettingsService) FetchReceiptScanSettings(ctx context.Context, userID int64) (*models.ReceiptScanSettings, error) {
	general, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return nil, err
	}
	settings, err := s.repo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return nil, err
	}
	return &models.ReceiptScanSettings{
		Available:     s.cfg.EncryptionKey != "" && s.cfg.ReceiptScanningWebhookSecret != "",
		URLSet:        general.ReceiptScanningProviderURL != nil,
		Enabled:       settings.ReceiptScanEnabled,
		HasAPIKey:     settings.ReceiptScanAPIKey != nil,
		AccountID:     settings.ReceiptScanAccountID,
		AutoConfirm:   settings.ReceiptScanAutoConf,
		RetentionDays: settings.ReceiptScanRetention,
	}, nil
}

func (s *SettingsService) UpdateReceiptScanSettings(ctx context.Context, userID int64, req models.ReceiptScanSettingsReq) error {
	general, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return err
	}
	existing, err := s.repo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return err
	}

	record := models.SettingsUser{
		ReceiptScanEnabled:   req.Enabled,
		ReceiptScanAPIKey:    existing.ReceiptScanAPIKey,
		ReceiptScanAccountID: req.AccountID,
		ReceiptScanAutoConf:  req.AutoConfirm,
		ReceiptScanRetention: req.RetentionDays,
	}
	if req.APIKey != nil {
		record.ReceiptScanAPIKey = nil
		if key := strings.TrimSpace(*req.APIKey); key != "" {
			if s.cfg.EncryptionKey == "" {
				return apperr.New(apperr.Conflict, "The server has no encryption key, so it cannot save the API key")
			}
			encrypted, err := utils.EncryptString(s.cfg.EncryptionKey, key, utils.ReceiptScanKeyPurpose(userID))
			if err != nil {
				return err
			}
			record.ReceiptScanAPIKey = &encrypted
		}
	}

	if req.Enabled && (general.ReceiptScanningProviderURL == nil || record.ReceiptScanAPIKey == nil) {
		return ErrReceiptScanNotSetUp
	}
	if req.AutoConfirm && req.AccountID == nil {
		return apperr.New(apperr.Validation, "Auto confirm needs a default account")
	}
	if req.AccountID != nil {
		account, err := s.accRepo.FindAccountByID(ctx, nil, *req.AccountID, userID, false)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrInvalidAccountID
			}
			return err
		}
		if err := utils.ValidateAccount(account, ""); err != nil {
			return err
		}
	}

	if err := s.repo.UpdateReceiptScanSettings(ctx, nil, userID, record); err != nil {
		return err
	}

	accountID := func(id *int64) string {
		if id == nil {
			return ""
		}
		return strconv.FormatInt(*id, 10)
	}
	changes := utils.InitChanges()
	utils.CompareChanges(strconv.FormatBool(existing.ReceiptScanEnabled), strconv.FormatBool(req.Enabled), changes, "receipt_scan_enabled")
	utils.CompareChanges(strconv.FormatBool(existing.ReceiptScanAutoConf), strconv.FormatBool(req.AutoConfirm), changes, "receipt_scan_auto_confirm")
	utils.CompareChanges(accountID(existing.ReceiptScanAccountID), accountID(req.AccountID), changes, "receipt_scan_account_id")
	utils.CompareChanges(strconv.Itoa(existing.ReceiptScanRetention), strconv.Itoa(req.RetentionDays), changes, "receipt_scan_retention_days")
	if req.APIKey != nil {
		// Only the fact that it changed, never the key.
		utils.CompareChanges("", "changed", changes, "receipt_scan_api_key")
	}
	return s.logSettingsChanges(ctx, userID, "user_settings", changes)
}

func (s *SettingsService) UpdateReceiptScanProvider(ctx context.Context, userID int64, req models.ReceiptScanProviderReq) error {
	existing, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return err
	}

	var url *string
	if trimmed := strings.TrimRight(strings.TrimSpace(req.URL), "/"); trimmed != "" {
		if err := utils.ValidateServiceURL(trimmed); err != nil {
			return apperr.Wrap(apperr.Validation, "The URL is not valid: "+err.Error(), err)
		}
		url = &trimmed
	}
	if err := s.repo.UpdateReceiptScanningProvider(ctx, nil, req.Provider, url); err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(string(existing.ReceiptScanningProvider), string(req.Provider), changes, "receipt_scanning_provider")
	utils.CompareChanges(utils.SafeString(existing.ReceiptScanningProviderURL), utils.SafeString(url), changes, "receipt_scanning_provider_url")
	return s.logSettingsChanges(ctx, userID, "general_settings", changes)
}

func (s *SettingsService) logSettingsChanges(ctx context.Context, userID int64, category string, changes *utils.Changes) error {
	if changes.IsEmpty() {
		return nil
	}
	return s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "update",
		Category:    category,
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
}

func (s *SettingsService) TestReceiptScanConnection(ctx context.Context, userID int64, req models.ReceiptScanTestReq) error {
	general, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return err
	}
	url := utils.SafeString(general.ReceiptScanningProviderURL)
	if url == "" {
		return ErrReceiptScanNotSetUp
	}
	if err := utils.ValidateServiceURL(url); err != nil {
		return apperr.Wrap(apperr.Validation, "The URL is not valid: "+err.Error(), err)
	}

	var key string
	if req.APIKey != nil {
		key = strings.TrimSpace(*req.APIKey)
	} else {
		settings, err := s.repo.FetchUserSettings(ctx, nil, userID)
		if err != nil {
			return err
		}
		if settings.ReceiptScanAPIKey != nil {
			if key, err = utils.DecryptString(s.cfg.EncryptionKey, *settings.ReceiptScanAPIKey, utils.ReceiptScanKeyPurpose(userID)); err != nil {
				return ErrReceiptScanBadCipher
			}
		}
	}
	if key == "" {
		return ErrReceiptScanNotSetUp
	}

	if err := invoicr.NewClient(url, key).Check(ctx); err != nil {
		return apperr.Wrap(apperr.Conflict, invoicr.ErrorMessage(err), err)
	}
	return nil
}

func (s *SettingsService) FetchVehicleValuationSettings(ctx context.Context, userID int64) (*models.VehicleValuationSettings, error) {
	general, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return nil, err
	}
	settings, err := s.repo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return nil, err
	}
	return &models.VehicleValuationSettings{
		Available:    s.cfg.EncryptionKey != "" && s.cfg.VehicleValuationsWebhookSecret != "",
		URLSet:       general.VehicleValuationProviderURL != nil,
		Enabled:      settings.VehicleValuationEnabled,
		HasAPIKey:    settings.VehicleValuationAPIKey != nil,
		DeductionPct: settings.VehicleValuationDeductionPct,
	}, nil
}

func (s *SettingsService) UpdateVehicleValuationSettings(ctx context.Context, userID int64, req models.VehicleValuationSettingsReq) error {
	general, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return err
	}
	existing, err := s.repo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return err
	}

	record := models.SettingsUser{
		VehicleValuationEnabled:      req.Enabled,
		VehicleValuationAPIKey:       existing.VehicleValuationAPIKey,
		VehicleValuationDeductionPct: req.DeductionPct.Round(2),
	}
	if record.VehicleValuationDeductionPct.IsNegative() || record.VehicleValuationDeductionPct.GreaterThan(maxVehicleValuationDeduction) {
		return apperr.New(apperr.Validation, fmt.Sprintf("The deduction must be from 0 to %s percent", maxVehicleValuationDeduction))
	}
	if req.APIKey != nil {
		record.VehicleValuationAPIKey = nil
		if key := strings.TrimSpace(*req.APIKey); key != "" {
			if s.cfg.EncryptionKey == "" {
				return apperr.New(apperr.Conflict, "The server has no encryption key, so it cannot save the API key")
			}
			encrypted, err := utils.EncryptString(s.cfg.EncryptionKey, key, utils.VehicleValuationKeyPurpose(userID))
			if err != nil {
				return err
			}
			record.VehicleValuationAPIKey = &encrypted
		}
	}
	if req.Enabled && (general.VehicleValuationProviderURL == nil || record.VehicleValuationAPIKey == nil) {
		return ErrVehicleValuationNotSetUp
	}

	if err := s.repo.UpdateVehicleValuationSettings(ctx, nil, userID, record); err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(strconv.FormatBool(existing.VehicleValuationEnabled), strconv.FormatBool(req.Enabled), changes, "vehicle_valuation_enabled")
	utils.CompareDecimalChange(&existing.VehicleValuationDeductionPct, &record.VehicleValuationDeductionPct, changes, "vehicle_valuation_deduction_pct", 2)
	if req.APIKey != nil {
		// Only the fact that it changed, never the key.
		utils.CompareChanges("", "changed", changes, "vehicle_valuation_api_key")
	}
	return s.logSettingsChanges(ctx, userID, "user_settings", changes)
}

func (s *SettingsService) UpdateVehicleValuationProvider(ctx context.Context, userID int64, req models.VehicleValuationProviderReq) error {
	existing, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return err
	}

	var url *string
	if trimmed := strings.TrimRight(strings.TrimSpace(req.URL), "/"); trimmed != "" {
		if err := utils.ValidateServiceURL(trimmed); err != nil {
			return apperr.Wrap(apperr.Validation, "The URL is not valid: "+err.Error(), err)
		}
		url = &trimmed
	}
	if err := s.repo.UpdateVehicleValuationProvider(ctx, nil, req.Provider, url); err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(string(existing.VehicleValuationProvider), string(req.Provider), changes, "vehicle_valuation_provider")
	utils.CompareChanges(utils.SafeString(existing.VehicleValuationProviderURL), utils.SafeString(url), changes, "vehicle_valuation_provider_url")
	return s.logSettingsChanges(ctx, userID, "general_settings", changes)
}

func (s *SettingsService) TestVehicleValuationConnection(ctx context.Context, userID int64, req models.VehicleValuationTestReq) error {
	general, err := s.repo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return err
	}
	if general.VehicleValuationProviderURL == nil {
		return ErrVehicleValuationNotSetUp
	}

	var key string
	if req.APIKey != nil {
		key = strings.TrimSpace(*req.APIKey)
	} else {
		settings, err := s.repo.FetchUserSettings(ctx, nil, userID)
		if err != nil {
			return err
		}
		if settings.VehicleValuationAPIKey != nil {
			if key, err = utils.DecryptString(s.cfg.EncryptionKey, *settings.VehicleValuationAPIKey, utils.VehicleValuationKeyPurpose(userID)); err != nil {
				return ErrVehicleValuationBadCipher
			}
		}
	}
	if key == "" {
		return ErrVehicleValuationNotSetUp
	}

	if err := vehiclevaluation.NewClient(*general.VehicleValuationProviderURL, key).Check(ctx); err != nil {
		return apperr.Wrap(apperr.Conflict, vehiclevaluation.ErrorMessage(err), err)
	}
	return nil
}
