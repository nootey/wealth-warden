package repositories

import (
	"context"
	"wealth-warden/internal/models"

	"gorm.io/gorm"
)

type FeatureFlagRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	FindAllFlags(ctx context.Context, tx *gorm.DB) ([]models.FeatureFlag, error)
	FindFlagByKey(ctx context.Context, tx *gorm.DB, key string) (*models.FeatureFlag, error)
	FindEnabledKeys(ctx context.Context, tx *gorm.DB, userID int64) ([]string, error)
	IsEnabled(ctx context.Context, tx *gorm.DB, key string, userID int64) (bool, error)
	FindActiveUsersByIDs(ctx context.Context, tx *gorm.DB, ids []int64) ([]models.UserLookup, error)
	UpdateFlagMode(ctx context.Context, tx *gorm.DB, key string, mode models.FeatureFlagMode) error
	ReplaceFlagUsers(ctx context.Context, tx *gorm.DB, key string, userIDs []int64) error
}

type FeatureFlagRepository struct {
	db *gorm.DB
}

func NewFeatureFlagRepository(db *gorm.DB) *FeatureFlagRepository {
	return &FeatureFlagRepository{db: db}
}

var _ FeatureFlagRepositoryInterface = (*FeatureFlagRepository)(nil)

func (r *FeatureFlagRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

func (r *FeatureFlagRepository) FindAllFlags(ctx context.Context, tx *gorm.DB) ([]models.FeatureFlag, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var flags []models.FeatureFlag
	if err := db.Order("key").Find(&flags).Error; err != nil {
		return nil, err
	}

	var rows []models.FeatureFlagUserRow
	if err := db.Table("feature_flag_users AS fu").
		Select("fu.flag_key, u.id, u.email").
		Joins("JOIN users u ON u.id = fu.user_id AND u.deleted_at IS NULL").
		Order("u.email").
		Scan(&rows).Error; err != nil {
		return nil, err
	}

	users := make(map[string][]models.UserLookup, len(flags))
	for _, row := range rows {
		users[row.FlagKey] = append(users[row.FlagKey], models.UserLookup{ID: row.ID, Email: row.Email})
	}
	for i := range flags {
		flags[i].Users = users[flags[i].Key]
	}

	return flags, nil
}

func (r *FeatureFlagRepository) FindFlagByKey(ctx context.Context, tx *gorm.DB, key string) (*models.FeatureFlag, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var flag models.FeatureFlag
	if err := db.Where("key = ?", key).First(&flag).Error; err != nil {
		return nil, err
	}

	if err := db.Table("feature_flag_users AS fu").
		Select("u.id, u.email").
		Joins("JOIN users u ON u.id = fu.user_id AND u.deleted_at IS NULL").
		Where("fu.flag_key = ?", key).
		Order("u.email").
		Scan(&flag.Users).Error; err != nil {
		return nil, err
	}

	return &flag, nil
}

func enabledFlags(db *gorm.DB, userID int64) *gorm.DB {
	return db.Model(&models.FeatureFlag{}).
		Where(`mode = ? OR (mode = ? AND EXISTS (
			SELECT 1 FROM feature_flag_users fu
			WHERE fu.flag_key = feature_flags.key AND fu.user_id = ?
		))`, models.FeatureFlagOn, models.FeatureFlagUsers, userID)
}

func (r *FeatureFlagRepository) FindEnabledKeys(ctx context.Context, tx *gorm.DB, userID int64) ([]string, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var keys []string
	err := enabledFlags(db, userID).Order("key").Pluck("key", &keys).Error
	return keys, err
}

func (r *FeatureFlagRepository) IsEnabled(ctx context.Context, tx *gorm.DB, key string, userID int64) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var count int64
	err := enabledFlags(db, userID).Where("key = ?", key).Count(&count).Error
	return count > 0, err
}

func (r *FeatureFlagRepository) FindActiveUsersByIDs(ctx context.Context, tx *gorm.DB, ids []int64) ([]models.UserLookup, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var users []models.UserLookup
	err := db.Model(&models.User{}).
		Select("id, email").
		Where("id IN ?", ids).
		Order("email").
		Find(&users).Error
	return users, err
}

func (r *FeatureFlagRepository) UpdateFlagMode(ctx context.Context, tx *gorm.DB, key string, mode models.FeatureFlagMode) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(&models.FeatureFlag{}).
		Where("key = ?", key).
		Update("mode", mode).Error
}

func (r *FeatureFlagRepository) ReplaceFlagUsers(ctx context.Context, tx *gorm.DB, key string, userIDs []int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Where("flag_key = ?", key).Delete(&models.FeatureFlagUser{}).Error; err != nil {
		return err
	}
	if len(userIDs) == 0 {
		return nil
	}

	rows := make([]models.FeatureFlagUser, 0, len(userIDs))
	for _, id := range userIDs {
		rows = append(rows, models.FeatureFlagUser{FlagKey: key, UserID: id})
	}
	return db.Create(&rows).Error
}
