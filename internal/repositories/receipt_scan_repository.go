package repositories

import (
	"context"
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ReceiptScanRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	FindReceiptScans(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset) ([]models.ReceiptScan, error)
	CountReceiptScans(ctx context.Context, tx *gorm.DB, userID int64) (int64, error)
	FindReceiptScanByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.ReceiptScan, error)
	FindReceiptScanByJobID(ctx context.Context, tx *gorm.DB, jobID string) (models.ReceiptScan, error)
	LockReceiptScan(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.ReceiptScan, error)
	InsertReceiptScan(ctx context.Context, tx *gorm.DB, newRecord *models.ReceiptScan) (int64, error)
	UpdateReceiptScan(ctx context.Context, tx *gorm.DB, record models.ReceiptScan, from []models.ReceiptScanStatus, updates map[string]any) (bool, error)
	FindMostUsedExpenseCategories(ctx context.Context, tx *gorm.DB, userID int64, limit int) ([]models.Category, error)
	FindShopCategoryID(ctx context.Context, tx *gorm.DB, userID int64, shopKey string) (*int64, error)
	ReplaceReceiptScanItems(ctx context.Context, tx *gorm.DB, scanID int64, items []models.ReceiptScanItem) error
	InsertReceiptScanItem(ctx context.Context, tx *gorm.DB, newRecord *models.ReceiptScanItem) error
	LinkReceiptScanItems(ctx context.Context, tx *gorm.DB, scanID int64, IDs []int64, transactionID int64, categoryID *int64) (int64, error)
	FindItemCategoryIDs(ctx context.Context, tx *gorm.DB, userID int64, shopKey string, nameKeys []string) (map[string]int64, error)
	ReceiptConfirmedBefore(ctx context.Context, tx *gorm.DB, userID int64, day string, amount decimal.Decimal) (bool, error)
	ExpenseExists(ctx context.Context, tx *gorm.DB, userID int64, day time.Time, amount decimal.Decimal) (bool, error)
	FindExpiredReceiptScans(ctx context.Context, tx *gorm.DB) ([]models.ReceiptScan, error)
	DeleteReceiptScan(ctx context.Context, tx *gorm.DB, record models.ReceiptScan) (bool, error)
}

type ReceiptScanRepository struct {
	db *gorm.DB
}

func NewReceiptScanRepository(db *gorm.DB) *ReceiptScanRepository {
	return &ReceiptScanRepository{db: db}
}

var _ ReceiptScanRepositoryInterface = (*ReceiptScanRepository)(nil)

func (r *ReceiptScanRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

func (r *ReceiptScanRepository) FindReceiptScans(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset) ([]models.ReceiptScan, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.ReceiptScan
	q := db.Model(&models.ReceiptScan{}).
		Omit("result", "categories").
		Where("user_id = ?", userID)
	err := utils.ApplyKeyset(q, ks).Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

func (r *ReceiptScanRepository) CountReceiptScans(ctx context.Context, tx *gorm.DB, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var totalRecords int64
	err := db.Model(&models.ReceiptScan{}).Where("user_id = ?", userID).Count(&totalRecords).Error
	return totalRecords, err
}

func (r *ReceiptScanRepository) FindReceiptScanByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.ReceiptScan, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.ReceiptScan
	err := db.
		Preload("Items", func(q *gorm.DB) *gorm.DB { return q.Order("position, id") }).
		Where("id = ? AND user_id = ?", ID, userID).First(&record).Error
	return record, err
}

func (r *ReceiptScanRepository) FindReceiptScanByJobID(ctx context.Context, tx *gorm.DB, jobID string) (models.ReceiptScan, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.ReceiptScan
	err := db.Omit("result", "categories").Where("provider_job_id = ?", jobID).First(&record).Error
	return record, err
}

func (r *ReceiptScanRepository) ReplaceReceiptScanItems(ctx context.Context, tx *gorm.DB, scanID int64, items []models.ReceiptScanItem) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Where("scan_id = ?", scanID).Delete(&models.ReceiptScanItem{}).Error; err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	return db.Create(&items).Error
}

func (r *ReceiptScanRepository) InsertReceiptScanItem(ctx context.Context, tx *gorm.DB, newRecord *models.ReceiptScanItem) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).Create(newRecord).Error
}

// LinkReceiptScanItems skips items that are already in a transaction and returns how many it linked.
func (r *ReceiptScanRepository) LinkReceiptScanItems(ctx context.Context, tx *gorm.DB, scanID int64, IDs []int64, transactionID int64, categoryID *int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.ReceiptScanItem{}).
		Where("scan_id = ? AND id IN ? AND transaction_id IS NULL", scanID, IDs).
		Updates(map[string]any{"transaction_id": transactionID, "category_id": categoryID})
	return res.RowsAffected, res.Error
}

// FindItemCategoryIDs maps each known item name to the category of its last transaction from the shop.
func (r *ReceiptScanRepository) FindItemCategoryIDs(ctx context.Context, tx *gorm.DB, userID int64, shopKey string, nameKeys []string) (map[string]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []struct {
		NameKey    string
		CategoryID int64
	}
	err := db.Raw(`
        SELECT DISTINCT ON (i.name_key) i.name_key, c.id AS category_id
        FROM receipt_scan_items i
        INNER JOIN receipt_scans rs ON rs.id = i.scan_id
        INNER JOIN transactions t ON t.id = i.transaction_id AND t.deleted_at IS NULL
        INNER JOIN categories c ON c.id = t.category_id AND c.deleted_at IS NULL AND c.classification = 'expense'
        WHERE rs.user_id = ? AND rs.shop_key = ? AND rs.status = 'confirmed' AND i.name_key IN ?
        ORDER BY i.name_key, rs.confirmed_at DESC, i.id DESC
    `, userID, shopKey, nameKeys).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	categories := make(map[string]int64, len(rows))
	for _, row := range rows {
		categories[row.NameKey] = row.CategoryID
	}
	return categories, nil
}

// ReceiptConfirmedBefore finds a receipt that was split into items, where no single transaction has
// the total. Scans whose transactions were all deleted do not count.
func (r *ReceiptScanRepository) ReceiptConfirmedBefore(ctx context.Context, tx *gorm.DB, userID int64, day string, amount decimal.Decimal) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var exists bool
	err := db.Raw(`
        SELECT EXISTS(
            SELECT 1 FROM receipt_scans rs
            INNER JOIN receipt_scan_items i ON i.scan_id = rs.id
            INNER JOIN transactions t ON t.id = i.transaction_id AND t.deleted_at IS NULL
            WHERE rs.user_id = ? AND rs.status = 'confirmed' AND rs.receipt_date = ? AND rs.amount = ?
        )
    `, userID, day, amount).Scan(&exists).Error
	return exists, err
}

func (r *ReceiptScanRepository) LockReceiptScan(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.ReceiptScan, error) {
	var record models.ReceiptScan
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ?", ID, userID).
		First(&record).Error
	return record, err
}

func (r *ReceiptScanRepository) InsertReceiptScan(ctx context.Context, tx *gorm.DB, newRecord *models.ReceiptScan) (int64, error) {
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

// UpdateReceiptScan reports false if the scan has left the given states or has started a new attempt
// since the record was read.
func (r *ReceiptScanRepository) UpdateReceiptScan(ctx context.Context, tx *gorm.DB, record models.ReceiptScan, from []models.ReceiptScanStatus, updates map[string]any) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.ReceiptScan{}).
		Where("id = ? AND user_id = ? AND idempotency_key = ? AND status IN ?", record.ID, record.UserID, record.IdempotencyKey, from).
		Updates(updates)
	return res.RowsAffected > 0, res.Error
}

func (r *ReceiptScanRepository) FindMostUsedExpenseCategories(ctx context.Context, tx *gorm.DB, userID int64, limit int) ([]models.Category, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Category
	err := db.Raw(`
        SELECT c.*
        FROM categories c
        LEFT JOIN (
            SELECT category_id, COUNT(*) AS used
            FROM transactions
            WHERE user_id = ? AND deleted_at IS NULL
            GROUP BY category_id
        ) t ON t.category_id = c.id
        WHERE c.user_id = ? AND c.deleted_at IS NULL
          AND c.classification = 'expense' AND c.parent_id IS NOT NULL
        ORDER BY COALESCE(t.used, 0) DESC, c.id
        LIMIT ?
    `, userID, userID, limit).Scan(&records).Error
	return records, err
}

// FindShopCategoryID reads the category from the transaction, so a merge or a later edit counts.
func (r *ReceiptScanRepository) FindShopCategoryID(ctx context.Context, tx *gorm.DB, userID int64, shopKey string) (*int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var ids []int64
	err := db.Raw(`
        SELECT c.id
        FROM receipt_scans rs
        INNER JOIN transactions t ON t.id = rs.transaction_id AND t.deleted_at IS NULL
        INNER JOIN categories c ON c.id = t.category_id AND c.deleted_at IS NULL AND c.classification = 'expense'
        WHERE rs.user_id = ? AND rs.shop_key = ? AND rs.status = 'confirmed'
        ORDER BY rs.confirmed_at DESC, rs.id DESC
        LIMIT 1
    `, userID, shopKey).Scan(&ids).Error
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return &ids[0], nil
}

func (r *ReceiptScanRepository) ExpenseExists(ctx context.Context, tx *gorm.DB, userID int64, day time.Time, amount decimal.Decimal) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var exists bool
	err := db.Raw(`
        SELECT EXISTS(
            SELECT 1 FROM transactions
            WHERE user_id = ? AND direction = 'expense' AND amount = ? AND txn_date = ? AND deleted_at IS NULL
        )
    `, userID, amount, day.Format("2006-01-02")).Scan(&exists).Error
	return exists, err
}

// FindExpiredReceiptScans skips scans that still need the photo and users who keep their photos.
func (r *ReceiptScanRepository) FindExpiredReceiptScans(ctx context.Context, tx *gorm.DB) ([]models.ReceiptScan, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.ReceiptScan
	err := db.Raw(`
        SELECT rs.id, rs.user_id, rs.status, rs.photo_name, rs.idempotency_key
        FROM receipt_scans rs
        INNER JOIN settings_user su ON su.user_id = rs.user_id
        WHERE su.receipt_scan_retention_days > 0
          AND rs.photo_removed_at IS NULL
          AND rs.status IN ('confirmed', 'rejected', 'failed')
          AND COALESCE(rs.confirmed_at, rs.updated_at) < NOW() - make_interval(days => su.receipt_scan_retention_days)
        ORDER BY rs.id
    `).Scan(&records).Error
	return records, err
}

// DeleteReceiptScan reports false if the scan has changed since the record was read.
func (r *ReceiptScanRepository) DeleteReceiptScan(ctx context.Context, tx *gorm.DB, record models.ReceiptScan) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.
		Where("id = ? AND user_id = ? AND idempotency_key = ? AND status = ?", record.ID, record.UserID, record.IdempotencyKey, record.Status).
		Delete(&models.ReceiptScan{})
	return res.RowsAffected > 0, res.Error
}
