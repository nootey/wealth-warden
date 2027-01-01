package repositories

import (
	"context"
	"errors"
	"time"
	"wealth-warden/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var activeVehicleValuations = []models.VehicleValuationStatus{models.VehicleValuationQueued, models.VehicleValuationProcessing}

type VehicleRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	FindVehicle(ctx context.Context, tx *gorm.DB, accountID, userID int64) (*models.Vehicle, error)
	SaveVehicle(ctx context.Context, tx *gorm.DB, record *models.Vehicle) error
	FindVehiclesToSync(ctx context.Context, tx *gorm.DB, accountID *int64) ([]models.VehicleToSync, error)
	FindLatestValuation(ctx context.Context, tx *gorm.DB, accountID, userID int64) (*models.VehicleValuation, error)
	FindValuationByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.VehicleValuation, error)
	FindValuationByJobID(ctx context.Context, tx *gorm.DB, jobID string) (models.VehicleValuation, error)
	InsertValuation(ctx context.Context, tx *gorm.DB, newRecord *models.VehicleValuation) (int64, error)
	UpdateActiveValuation(ctx context.Context, tx *gorm.DB, ID int64, updates map[string]any) (bool, error)
	FailStaleValuations(ctx context.Context, tx *gorm.DB, startedBefore time.Time, message string) error
}

type VehicleRepository struct {
	db *gorm.DB
}

func NewVehicleRepository(db *gorm.DB) *VehicleRepository {
	return &VehicleRepository{db: db}
}

var _ VehicleRepositoryInterface = (*VehicleRepository)(nil)

func (r *VehicleRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

// FindVehicle returns nil if the account has no details yet.
func (r *VehicleRepository) FindVehicle(ctx context.Context, tx *gorm.DB, accountID, userID int64) (*models.Vehicle, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Vehicle
	err := db.
		Where("account_id = (SELECT id FROM accounts WHERE id = ? AND user_id = ?)", accountID, userID).
		First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (r *VehicleRepository) SaveVehicle(ctx context.Context, tx *gorm.DB, record *models.Vehicle) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "account_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"make", "model", "year", "km", "fuel", "gearbox", "hp", "notes", "price_sync_disabled",
		}),
	}).Create(record).Error
}

// FindVehiclesToSync leaves out the vehicles that still wait for a price. Without an account, it returns all.
func (r *VehicleRepository) FindVehiclesToSync(ctx context.Context, tx *gorm.DB, accountID *int64) ([]models.VehicleToSync, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.VehicleToSync
	query := db.Model(&models.Vehicle{}).
		Select("vehicles.*, a.user_id").
		Joins("JOIN accounts a ON a.id = vehicles.account_id AND a.is_active AND a.closed_at IS NULL").
		Joins("JOIN account_types t ON t.id = a.account_type_id AND t.type = ? AND t.sub_type = ?", models.VehicleAccountType, models.VehicleAccountSubtype).
		Joins("JOIN users u ON u.id = a.user_id AND u.deleted_at IS NULL").
		Joins("JOIN settings_user s ON s.user_id = a.user_id AND s.vehicle_valuation_enabled").
		Where("NOT vehicles.price_sync_disabled").
		Where("NOT EXISTS (SELECT 1 FROM vehicle_valuations v WHERE v.account_id = vehicles.account_id AND v.status IN ?)", activeVehicleValuations).
		Order("vehicles.account_id")
	if accountID != nil {
		query = query.Where("vehicles.account_id = ?", *accountID)
	}
	err := query.Scan(&records).Error
	return records, err
}

// FindLatestValuation returns nil if the vehicle has no valuation yet.
func (r *VehicleRepository) FindLatestValuation(ctx context.Context, tx *gorm.DB, accountID, userID int64) (*models.VehicleValuation, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.VehicleValuation
	err := db.Where("account_id = ? AND user_id = ?", accountID, userID).Last(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (r *VehicleRepository) FindValuationByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.VehicleValuation, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.VehicleValuation
	err := db.Where("id = ? AND user_id = ?", ID, userID).First(&record).Error
	return record, err
}

func (r *VehicleRepository) FindValuationByJobID(ctx context.Context, tx *gorm.DB, jobID string) (models.VehicleValuation, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.VehicleValuation
	err := db.Where("provider_job_id = ?", jobID).First(&record).Error
	return record, err
}

func (r *VehicleRepository) InsertValuation(ctx context.Context, tx *gorm.DB, newRecord *models.VehicleValuation) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

// UpdateActiveValuation returns false if the valuation has already ended.
func (r *VehicleRepository) UpdateActiveValuation(ctx context.Context, tx *gorm.DB, ID int64, updates map[string]any) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.VehicleValuation{}).
		Where("id = ? AND status IN ?", ID, activeVehicleValuations).
		Updates(updates)
	return res.RowsAffected > 0, res.Error
}

func (r *VehicleRepository) FailStaleValuations(ctx context.Context, tx *gorm.DB, startedBefore time.Time, message string) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(&models.VehicleValuation{}).
		Where("status IN ? AND started_at < ?", activeVehicleValuations, startedBefore).
		Updates(map[string]any{"status": models.VehicleValuationFailed, "error": message}).Error
}
