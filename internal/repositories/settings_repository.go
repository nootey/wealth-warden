package repositories

import (
	"context"
	"time"
	"wealth-warden/internal/models"

	"gorm.io/gorm"
)

type SettingsRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	FetchMaxAccountsForUser(ctx context.Context, tx *gorm.DB) (int64, error)
	FetchGeneralSettings(ctx context.Context, tx *gorm.DB) (*models.SettingsGeneral, error)
	UpdateGeneralSettings(ctx context.Context, tx *gorm.DB, record models.SettingsGeneral) error
	FetchUserSettings(ctx context.Context, tx *gorm.DB, userID int64) (*models.SettingsUser, error)
	UpdateUserSettings(ctx context.Context, tx *gorm.DB, userID int64, record models.SettingsUser) error
	UpdateReceiptScanSettings(ctx context.Context, tx *gorm.DB, userID int64, record models.SettingsUser) error
	UpdateReceiptScanningProvider(ctx context.Context, tx *gorm.DB, provider models.ReceiptScanningProvider, url *string) error
	UpdateVehicleValuationSettings(ctx context.Context, tx *gorm.DB, userID int64, record models.SettingsUser) error
	UpdateVehicleValuationProvider(ctx context.Context, tx *gorm.DB, provider models.VehicleValuationProvider, url *string) error
}

type SettingsRepository struct {
	db *gorm.DB
}

func NewSettingsRepository(db *gorm.DB) *SettingsRepository {
	return &SettingsRepository{db: db}
}

var _ SettingsRepositoryInterface = (*SettingsRepository)(nil)

func (r *SettingsRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

func (r *SettingsRepository) FetchMaxAccountsForUser(ctx context.Context, tx *gorm.DB) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var maxAccounts int64
	err := db.Model(&models.SettingsGeneral{}).Select("max_accounts_per_user").First(&maxAccounts).Error
	if err != nil {
		return 0, err
	}

	return maxAccounts, nil
}

func (r *SettingsRepository) FetchGeneralSettings(ctx context.Context, tx *gorm.DB) (*models.SettingsGeneral, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var settings models.SettingsGeneral
	err := db.First(&settings).Error
	if err != nil {
		return nil, err
	}

	return &settings, err
}

func (r *SettingsRepository) UpdateGeneralSettings(ctx context.Context, tx *gorm.DB, record models.SettingsGeneral) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(&models.SettingsGeneral{}).
		Where("id = ?", record.ID).
		Updates(map[string]any{
			"support_email":         record.SupportEmail,
			"default_locale":        record.DefaultLocale,
			"default_timezone":      record.DefaultTZ,
			"max_accounts_per_user": record.MaxUserAccounts,
		}).Error
}

func (r *SettingsRepository) FetchUserSettings(ctx context.Context, tx *gorm.DB, userID int64) (*models.SettingsUser, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var settings models.SettingsUser
	err := db.
		Where("user_id = ?", userID).
		First(&settings).
		Error
	if err != nil {
		return nil, err
	}

	return &settings, err
}

func (r *SettingsRepository) UpdateUserSettings(ctx context.Context, tx *gorm.DB, userID int64, record models.SettingsUser) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	updates := map[string]any{
		"theme":      record.Theme,
		"accent":     record.Accent,
		"language":   record.Language,
		"timezone":   record.Timezone,
		"updated_at": time.Now().UTC(),
	}

	if record.DefaultCurrency != "" {
		updates["default_currency"] = record.DefaultCurrency
	}

	if record.DefaultSheetSeparator != "" {
		updates["default_sheet_separator"] = record.DefaultSheetSeparator
	}

	res := db.Model(&models.SettingsUser{}).
		Where("user_id = ?", userID).
		Updates(updates)

	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *SettingsRepository) UpdateReceiptScanSettings(ctx context.Context, tx *gorm.DB, userID int64, record models.SettingsUser) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.SettingsUser{}).
		Where("user_id = ?", userID).
		Updates(map[string]any{
			"receipt_scan_enabled":        record.ReceiptScanEnabled,
			"receipt_scan_api_key":        record.ReceiptScanAPIKey,
			"receipt_scan_account_id":     record.ReceiptScanAccountID,
			"receipt_scan_auto_confirm":   record.ReceiptScanAutoConf,
			"receipt_scan_retention_days": record.ReceiptScanRetention,
			"updated_at":                  time.Now().UTC(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *SettingsRepository) UpdateReceiptScanningProvider(ctx context.Context, tx *gorm.DB, provider models.ReceiptScanningProvider, url *string) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	// The table holds exactly one row.
	return db.Model(&models.SettingsGeneral{}).
		Where("TRUE").
		Updates(map[string]any{
			"receipt_scanning_provider":     provider,
			"receipt_scanning_provider_url": url,
			"updated_at":                    time.Now().UTC(),
		}).Error
}

func (r *SettingsRepository) UpdateVehicleValuationSettings(ctx context.Context, tx *gorm.DB, userID int64, record models.SettingsUser) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.SettingsUser{}).
		Where("user_id = ?", userID).
		Updates(map[string]any{
			"vehicle_valuation_enabled":       record.VehicleValuationEnabled,
			"vehicle_valuation_api_key":       record.VehicleValuationAPIKey,
			"vehicle_valuation_deduction_pct": record.VehicleValuationDeductionPct,
			"updated_at":                      time.Now().UTC(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *SettingsRepository) UpdateVehicleValuationProvider(ctx context.Context, tx *gorm.DB, provider models.VehicleValuationProvider, url *string) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	// The table holds exactly one row.
	return db.Model(&models.SettingsGeneral{}).
		Where("TRUE").
		Updates(map[string]any{
			"vehicle_valuation_provider":     provider,
			"vehicle_valuation_provider_url": url,
			"updated_at":                     time.Now().UTC(),
		}).Error
}
