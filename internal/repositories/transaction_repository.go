package repositories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type TransactionRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	baseTxQuery(ctx context.Context, db *gorm.DB, userID int64, includeDeleted bool) *gorm.DB
	baseTransferQuery(ctx context.Context, db *gorm.DB, userID int64, includeDeleted bool, accountID *int64) *gorm.DB
	FindTransactions(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, filters []utils.Filter, includeDeleted bool, accountID *int64) ([]models.Transaction, error)
	FindAllTransactionsForUser(ctx context.Context, tx *gorm.DB, userID int64) ([]models.Transaction, error)
	FindTransfers(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, includeDeleted bool, accountID *int64) ([]models.Transfer, error)
	FindAllTransfersForUser(ctx context.Context, tx *gorm.DB, userID int64) ([]models.Transfer, error)
	GetMonthlyTransfersFromChecking(ctx context.Context, tx *gorm.DB, userID int64, checkingAccountIDs []int64, year, month int) ([]models.Transfer, error)
	CountTransactions(ctx context.Context, tx *gorm.DB, userID int64, filters []utils.Filter, includeDeleted bool, accountID *int64) (int64, error)
	CountTransfers(ctx context.Context, tx *gorm.DB, userID int64, includeDeleted bool, accountID *int64) (int64, error)
	scopeCategories(ctx context.Context, tx *gorm.DB, userID int64, includeDeleted bool) *gorm.DB
	FindAllCategories(ctx context.Context, tx *gorm.DB, userID int64, includeDeleted bool) ([]models.Category, error)
	FindCategoryByID(ctx context.Context, tx *gorm.DB, ID int64, userID int64, includeDeleted bool) (models.Category, error)
	FindCategoryByName(ctx context.Context, tx *gorm.DB, name string, userID int64) (models.Category, error)
	EnsureRootCategory(ctx context.Context, tx *gorm.DB, classification string, userID int64) (models.Category, error)
	FindTransactionByID(ctx context.Context, tx *gorm.DB, ID, userID int64, includeDeleted bool) (models.Transaction, error)
	FindTransactionAccountIDs(ctx context.Context, tx *gorm.DB, userID int64, ids ...int64) ([]int64, error)
	FindImportAccountIDs(ctx context.Context, tx *gorm.DB, userID, importID int64) ([]int64, error)
	FindTransactionsByImportID(ctx context.Context, tx *gorm.DB, importID, userID int64) ([]models.Transaction, error)
	FindTransactionByIdempotencyKey(ctx context.Context, tx *gorm.DB, userID int64, key string) (models.Transaction, error)
	FindRecordedIdempotencyKeys(ctx context.Context, tx *gorm.DB, userID int64, keys []string) ([]string, error)
	FindTransactionByExternalID(ctx context.Context, tx *gorm.DB, accountID int64, externalID string) (models.Transaction, error)
	FindTransactionsForDedup(ctx context.Context, tx *gorm.DB, accountID int64, from, to time.Time) ([]models.Transaction, error)
	FindTransferByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.Transfer, error)
	FindTransfersByImportID(ctx context.Context, tx *gorm.DB, importID, userID int64) ([]models.Transfer, error)
	FindTransferByIdempotencyKey(ctx context.Context, tx *gorm.DB, userID int64, key string) (models.Transfer, error)
	CountActiveTransactionsForCategory(ctx context.Context, tx *gorm.DB, userID, categoryID int64) (int64, error)
	InsertTransaction(ctx context.Context, tx *gorm.DB, newRecord *models.Transaction) (int64, error)
	InsertTransactionsBatch(ctx context.Context, tx *gorm.DB, records []models.Transaction, batchSize int) error
	InsertTransfer(ctx context.Context, tx *gorm.DB, newRecord *models.Transfer) (int64, error)
	UpdateTransferRecord(ctx context.Context, tx *gorm.DB, id int64, amount decimal.Decimal, notes *string, createdAt time.Time) error
	InsertCategory(ctx context.Context, tx *gorm.DB, newRecord *models.Category) (int64, error)
	UpdateTransaction(ctx context.Context, tx *gorm.DB, record models.Transaction) (int64, error)
	UpdateCategory(ctx context.Context, tx *gorm.DB, record models.Category) (int64, error)
	DeleteTransaction(ctx context.Context, tx *gorm.DB, id, userID int64) error
	DeleteTransactions(ctx context.Context, tx *gorm.DB, ids []int64, userID int64) error
	DeleteTransfer(ctx context.Context, tx *gorm.DB, id, userID int64) error
	ArchiveCategory(ctx context.Context, tx *gorm.DB, id, userID int64) error
	DeleteCategory(ctx context.Context, tx *gorm.DB, id, userID int64) error
	RestoreTransaction(ctx context.Context, tx *gorm.DB, id, userID int64) error
	RetimeOpeningTransactions(ctx context.Context, tx *gorm.DB, accountID int64, when time.Time) error
	RestoreCategory(ctx context.Context, tx *gorm.DB, id int64, userID int64) error
	RestoreCategoryName(ctx context.Context, tx *gorm.DB, id int64, userID int64, name string) error
	FindTransactionTemplates(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, onlyActive bool, templateType string) ([]models.TransactionTemplate, error)
	CountTransactionTemplates(ctx context.Context, tx *gorm.DB, userID int64, onlyActive bool, templateType string) (int64, error)
	FindTransactionTemplateByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.TransactionTemplate, error)
	FindTransactionTemplateByIDForUpdate(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.TransactionTemplate, error)
	InsertTransactionTemplate(ctx context.Context, tx *gorm.DB, newRecord *models.TransactionTemplate) (int64, error)
	UpdateTransactionTemplate(ctx context.Context, tx *gorm.DB, record models.TransactionTemplate, onlyActive bool) (int64, error)
	RenameTransactionTemplate(ctx context.Context, tx *gorm.DB, id int64, name string) error
	DeleteTransactionTemplate(ctx context.Context, tx *gorm.DB, id int64) error
	GetTransactionsByYearAndClass(ctx context.Context, tx *gorm.DB, userID int64, year int, class string, accountID *int64) ([]models.Transaction, error)
	GetAllTimeStatsByClass(ctx context.Context, tx *gorm.DB, userID int64, class string, accountID, categoryID *int64) (total decimal.Decimal, monthsWithData int, err error)
	GetFlowTotalsByTemplate(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.TemplateFlowTotal, error)
	PurgeImportedTransactions(ctx context.Context, tx *gorm.DB, importID, userID int64) (int64, error)
	PurgeImportedTransfers(ctx context.Context, tx *gorm.DB, importID, userID int64) (int64, error)
	PurgeImportedCategories(ctx context.Context, tx *gorm.DB, importID, userID int64) (int64, error)
	FindAllCategoryGroups(ctx context.Context, tx *gorm.DB, userID int64) ([]models.CategoryGroup, error)
	FindAllCategoriesAndGroups(ctx context.Context, tx *gorm.DB, userID int64) ([]models.Category, []models.CategoryGroup, error)
	FindCategoryGroupByID(ctx context.Context, tx *gorm.DB, ID int64, userID int64) (models.CategoryGroup, error)
	InsertCategoryGroup(ctx context.Context, tx *gorm.DB, newRecord *models.CategoryGroup) (int64, error)
	InsertCategoryGroupMember(ctx context.Context, tx *gorm.DB, groupID, categoryID int64) error
	UpdateCategoryGroup(ctx context.Context, tx *gorm.DB, record models.CategoryGroup) (int64, error)
	DeleteCategoryGroupMembers(ctx context.Context, tx *gorm.DB, groupingID int64) error
	DeleteCategoryGroup(ctx context.Context, tx *gorm.DB, id, userID int64) (int64, error)
	IsCategoryInGroup(ctx context.Context, tx *gorm.DB, categoryID int64) (bool, error)
	GetYearlyAverageForCategory(ctx context.Context, tx *gorm.DB, userID int64, accountID int64, categoryID int64, year int) (float64, error)
	GetYearlyAverageForCategoryGroup(ctx context.Context, tx *gorm.DB, userID int64, accountID int64, groupID int64, year int) (float64, error)
	GetTemplatesReadyToRun(ctx context.Context, tx *gorm.DB) ([]*models.TransactionTemplate, error)
	GetYearlyTransfersFromChecking(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year int) ([]models.Transfer, error)
	GetTransfersOutsideNetWorth(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.Transfer, error)
	GetTransfersFromAccountsBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.Transfer, error)
	GetActiveTemplates(ctx context.Context, tx *gorm.DB, userID int64) ([]models.TransactionTemplate, error)
	GetTemplatesRunBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.TransactionTemplate, error)
	GetTemplateRunTotals(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.TemplateFlowTotal, error)
	GetActiveTemplatesForUser(ctx context.Context, userID int64) ([]models.TransactionTemplate, error)
	BulkUpdateTemplateTimezone(ctx context.Context, updates []models.TemplateTimezoneUpdate) error
	FindTransfersBetweenAccounts(ctx context.Context, tx *gorm.DB, accountAID, accountBID, userID int64) ([]models.Transfer, error)
	BulkUpdateTransactionAccountID(ctx context.Context, tx *gorm.DB, fromAccountID, toAccountID, userID int64) error
	BulkUpdateTemplateAccountIDs(ctx context.Context, tx *gorm.DB, fromAccountID, toAccountID, userID int64) error
	BulkUpdateTransactionCategoryID(ctx context.Context, tx *gorm.DB, fromCategoryID, toCategoryID, userID int64) (int64, error)
	BulkUpdateTemplateCategoryID(ctx context.Context, tx *gorm.DB, fromCategoryID, toCategoryID, userID int64) error
	FindUncategorizedTransactions(ctx context.Context, tx *gorm.DB, userID, uncategorizedCategoryID, afterID int64, limit int) ([]models.Transaction, error)
	BulkSetTransactionCategoryByIDs(ctx context.Context, tx *gorm.DB, ids []int64, categoryID, userID int64) (int64, error)
	BulkSetTransactionDescriptionByIDs(ctx context.Context, tx *gorm.DB, ids []int64, description *string, userID int64) (int64, error)
	BulkSetTransactionCategoryDirectionByIDs(ctx context.Context, tx *gorm.DB, ids []int64, categoryID int64, direction models.TransactionDirection, userID int64) (int64, error)
	BulkDeleteTransactionsByIDs(ctx context.Context, tx *gorm.DB, ids []int64, userID int64) (int64, error)
	FindTransactionsByIDs(ctx context.Context, tx *gorm.DB, ids []int64, userID int64) ([]models.Transaction, error)
}

type TransactionRepository struct {
	db *gorm.DB
}

func NewTransactionRepository(db *gorm.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

var _ TransactionRepositoryInterface = (*TransactionRepository)(nil)

func (r *TransactionRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

func (r *TransactionRepository) baseTxQuery(ctx context.Context, db *gorm.DB, userID int64, includeDeleted bool) *gorm.DB {
	q := db.WithContext(ctx).Model(&models.Transaction{}).
		Where("transactions.user_id = ?", userID)

	if !includeDeleted {
		q = q.Where("transactions.deleted_at IS NULL")
	}

	// exclude transactions that belong to an active transfer
	q = q.Where(`
		NOT EXISTS (
			SELECT 1 FROM transfers t
			WHERE (t.transaction_inflow_id = transactions.id OR t.transaction_outflow_id = transactions.id)
			  AND t.deleted_at IS NULL
		)
	`)

	return q
}

func (r *TransactionRepository) baseTransferQuery(ctx context.Context, db *gorm.DB, userID int64, includeDeleted bool, accountID *int64) *gorm.DB {
	q := db.WithContext(ctx).Model(&models.Transfer{}).
		Where("transfers.user_id = ?", userID)

	if !includeDeleted {
		q = q.Where("transfers.deleted_at IS NULL")

		// Also hide transfers whose legs are soft-deleted
		q = q.Where(`
			NOT EXISTS (
				SELECT 1 FROM transactions ti
				WHERE ti.id IN (transfers.transaction_inflow_id, transfers.transaction_outflow_id)
				  AND ti.deleted_at IS NOT NULL
			)
		`)
	}

	if accountID != nil {
		q = q.
			Joins("JOIN transactions AS transaction_inflow ON transfers.transaction_inflow_id = transaction_inflow.id").
			Joins("JOIN transactions AS transaction_outflow ON transfers.transaction_outflow_id = transaction_outflow.id").
			Where("transaction_inflow.account_id = ? OR transaction_outflow.account_id = ?", *accountID, *accountID)
	}
	return q
}

func (r *TransactionRepository) FindTransactions(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, filters []utils.Filter, includeDeleted bool, accountID *int64) ([]models.Transaction, error) {
	var records []models.Transaction
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	q := r.baseTxQuery(ctx, db, userID, includeDeleted).
		Preload("Category").
		Preload("Account").
		Where("transactions.transaction_type IN ?", models.ClientVisibleTxnTypes)

	if accountID != nil {
		q = q.Where("transactions.account_id = ?", *accountID)
	}

	joins := utils.GetRequiredJoins(filters, ks.Joins...)

	for _, join := range joins {
		q = q.Joins(join)
	}

	q = utils.ApplyFilters(q, filters)

	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *TransactionRepository) FindAllTransactionsForUser(ctx context.Context, tx *gorm.DB, userID int64) ([]models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transaction

	q := r.baseTxQuery(ctx, db, userID, false).
		Preload("Category").
		Where("transactions.transaction_type NOT IN ?", []models.TransactionType{models.TxnTypeTrade, models.TxnTypeInvestmentIncome})

	err := q.
		Order("txn_date asc").
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *TransactionRepository) FindTransfers(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, includeDeleted bool, accountID *int64) ([]models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transfer
	q := r.baseTransferQuery(ctx, db, userID, includeDeleted, accountID)

	if !includeDeleted {
		q = q.
			Preload("TransactionInflow", "deleted_at IS NULL").
			Preload("TransactionInflow.Account").
			Preload("TransactionOutflow", "deleted_at IS NULL").
			Preload("TransactionOutflow.Account")
	} else {
		q = q.
			Preload("TransactionInflow.Account").
			Preload("TransactionOutflow.Account")
	}

	for _, join := range ks.Joins {
		q = q.Joins(join)
	}

	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *TransactionRepository) FindAllTransfersForUser(ctx context.Context, tx *gorm.DB, userID int64) ([]models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transfer

	q := r.baseTransferQuery(ctx, db, userID, false, nil).
		Preload("TransactionInflow.Account.AccountType")

	err := q.
		Order("created_at desc").
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *TransactionRepository) GetMonthlyTransfersFromChecking(ctx context.Context, tx *gorm.DB, userID int64, checkingAccountIDs []int64, year, month int) ([]models.Transfer, error) {
	var transfers []models.Transfer

	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	q := r.baseTransferQuery(ctx, tx, userID, false, nil).
		Preload("TransactionOutflow.Account.AccountType").
		Preload("TransactionInflow.Account.AccountType")

	q = q.Joins("JOIN transactions AS tx_out ON tx_out.id = transfers.transaction_outflow_id")

	err := q.
		Where("tx_out.account_id IN ?", checkingAccountIDs).
		Where("tx_out.txn_date >= ? AND tx_out.txn_date < ?", start, end).
		Where("transfers.deleted_at IS NULL").
		Find(&transfers).Error

	return transfers, err
}

func (r *TransactionRepository) GetYearlyTransfersFromChecking(ctx context.Context, tx *gorm.DB, userID int64, checkingAccountIDs []int64, year int) ([]models.Transfer, error) {
	var transfers []models.Transfer

	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(1, 0, 0)

	q := r.baseTransferQuery(ctx, tx, userID, false, nil).
		Preload("TransactionOutflow.Account.AccountType").
		Preload("TransactionInflow.Account.AccountType")

	q = q.Joins("JOIN transactions AS tx_out ON tx_out.id = transfers.transaction_outflow_id")

	err := q.
		Where("tx_out.account_id IN ?", checkingAccountIDs).
		Where("tx_out.txn_date >= ? AND tx_out.txn_date < ?", start, end).
		Where("transfers.deleted_at IS NULL").
		Find(&transfers).Error

	return transfers, err
}

func (r *TransactionRepository) GetTransfersFromAccountsBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var transfers []models.Transfer

	q := r.baseTransferQuery(ctx, db, userID, false, nil).
		Preload("TransactionOutflow.Account.AccountType").
		Preload("TransactionInflow.Account.AccountType")

	q = q.Joins("JOIN transactions AS tx_out ON tx_out.id = transfers.transaction_outflow_id")

	err := q.
		Where("tx_out.account_id IN ?", accountIDs).
		Where("tx_out.txn_date >= ? AND tx_out.txn_date < ?", from, to).
		Where("transfers.deleted_at IS NULL").
		Find(&transfers).Error

	return transfers, err
}

func (r *TransactionRepository) GetTransfersOutsideNetWorth(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var transfers []models.Transfer

	q := r.baseTransferQuery(ctx, db, userID, false, nil).
		Preload("TransactionOutflow.Account").
		Preload("TransactionInflow.Account")

	q = q.Joins("JOIN transactions AS tx_out ON tx_out.id = transfers.transaction_outflow_id").
		Joins("JOIN transactions AS tx_in ON tx_in.id = transfers.transaction_inflow_id").
		Joins("JOIN accounts AS acc_out ON acc_out.id = tx_out.account_id").
		Joins("JOIN accounts AS acc_in ON acc_in.id = tx_in.account_id")

	err := q.
		Where("((tx_out.account_id IN ? AND acc_in.include_in_net_worth = FALSE) OR (tx_in.account_id IN ? AND acc_out.include_in_net_worth = FALSE))",
			accountIDs, accountIDs).
		Where("tx_out.txn_date >= ? AND tx_out.txn_date < ?", from, to).
		Where("transfers.deleted_at IS NULL").
		Find(&transfers).Error

	return transfers, err
}

func (r *TransactionRepository) CountTransactions(ctx context.Context, tx *gorm.DB, userID int64, filters []utils.Filter, includeDeleted bool, accountID *int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var totalRecords int64
	q := r.baseTxQuery(ctx, db, userID, includeDeleted).
		Where("transactions.transaction_type IN ?", models.ClientVisibleTxnTypes)
	if accountID != nil {
		q = q.Where("transactions.account_id = ?", *accountID)
	}

	joins := utils.GetRequiredJoins(filters)
	for _, join := range joins {
		q = q.Joins(join)
	}

	q = utils.ApplyFilters(q, filters)

	err := q.Count(&totalRecords).Error
	if err != nil {
		return 0, err
	}
	return totalRecords, nil
}

func (r *TransactionRepository) CountTransfers(ctx context.Context, tx *gorm.DB, userID int64, includeDeleted bool, accountID *int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var totalRecords int64
	q := r.baseTransferQuery(ctx, db, userID, includeDeleted, accountID)

	if err := q.Count(&totalRecords).Error; err != nil {
		return 0, err
	}
	return totalRecords, nil
}

func (r *TransactionRepository) scopeCategories(ctx context.Context, tx *gorm.DB, userID int64, includeDeleted bool) *gorm.DB {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	q := db.WithContext(ctx).Model(&models.Category{})

	if !includeDeleted {
		q = q.Where("deleted_at IS NULL")
	}

	return q.Where("user_id = ?", userID)
}

func (r *TransactionRepository) FindAllCategories(ctx context.Context, tx *gorm.DB, userID int64, includeDeleted bool) ([]models.Category, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Category
	db = r.scopeCategories(ctx, db, userID, includeDeleted).
		Order("classification, name").
		Find(&records)
	return records, db.Error
}

func (r *TransactionRepository) FindCategoryByID(ctx context.Context, tx *gorm.DB, ID int64, userID int64, includeDeleted bool) (models.Category, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Category
	txn := r.scopeCategories(ctx, db, userID, includeDeleted).
		Where("id = ?", ID).
		First(&record)
	return record, txn.Error
}

func (r *TransactionRepository) FindCategoryByName(ctx context.Context, tx *gorm.DB, name string, userID int64) (models.Category, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Category
	txn := r.scopeCategories(ctx, db, userID, false).
		Where("name = ?", name).
		Order("name").
		First(&record)
	return record, txn.Error
}

func (r *TransactionRepository) EnsureRootCategory(ctx context.Context, tx *gorm.DB, classification string, userID int64) (models.Category, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var existing models.Category
	err := db.Where("user_id = ? AND classification = ? AND parent_id IS NULL", userID, classification).First(&existing).Error
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.Category{}, err
	}

	def, ok := models.FindDefaultCategoryDef(classification)
	if !ok {
		return models.Category{}, fmt.Errorf("no default category definition for classification %q", classification)
	}

	rec := models.Category{
		UserID:         &userID,
		Name:           utils.NormalizeName(def.Name),
		DisplayName:    def.Name,
		Classification: classification,
		Necessity:      models.NecessityForClassification(classification),
		IsDefault:      true,
	}
	if err := db.Create(&rec).Error; err != nil {
		return models.Category{}, err
	}
	return rec, nil
}

func (r *TransactionRepository) FindTransactionByID(ctx context.Context, tx *gorm.DB, ID, userID int64, includeDeleted bool) (models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Transaction
	q := db.
		Preload("Category").
		Preload("Account").
		Where("id = ? AND user_id = ?", ID, userID)

	if !includeDeleted {
		q = q.Where("transactions.deleted_at IS NULL")
	}

	q = q.First(&record)

	return record, q.Error
}

func (r *TransactionRepository) FindTransactionAccountIDs(ctx context.Context, tx *gorm.DB, userID int64, ids ...int64) ([]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var accountIDs []int64
	err := db.WithContext(ctx).Raw(`
		SELECT DISTINCT account_id FROM transactions WHERE id IN ? AND user_id = ?
	`, ids, userID).Scan(&accountIDs).Error
	return accountIDs, err
}

func (r *TransactionRepository) FindImportAccountIDs(ctx context.Context, tx *gorm.DB, userID, importID int64) ([]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var accountIDs []int64
	err := db.WithContext(ctx).Raw(`
		SELECT DISTINCT account_id FROM transactions WHERE import_id = ? AND user_id = ?
	`, importID, userID).Scan(&accountIDs).Error
	return accountIDs, err
}

func (r *TransactionRepository) FindTransactionsByImportID(ctx context.Context, tx *gorm.DB, importID, userID int64) ([]models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transaction
	q := db.Model(&models.Transaction{}).
		Where("import_id = ? AND user_id = ?", importID, userID)

	q = q.Find(&records)

	return records, q.Error
}

func (r *TransactionRepository) FindTransferByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Transfer
	result := db.
		Where("id = ? AND user_id = ?", ID, userID).First(&record)
	return record, result.Error
}

func (r *TransactionRepository) FindTransactionByIdempotencyKey(ctx context.Context, tx *gorm.DB, userID int64, key string) (models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Transaction
	result := db.Where("user_id = ? AND idempotency_key = ? AND deleted_at IS NULL", userID, key).First(&record)
	return record, result.Error
}

func (r *TransactionRepository) FindRecordedIdempotencyKeys(ctx context.Context, tx *gorm.DB, userID int64, keys []string) ([]string, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var recorded []string
	err := db.Model(&models.Transaction{}).
		Where("user_id = ? AND idempotency_key IN ? AND deleted_at IS NULL", userID, keys).
		Pluck("idempotency_key", &recorded).Error
	return recorded, err
}

func (r *TransactionRepository) FindTransactionByExternalID(ctx context.Context, tx *gorm.DB, accountID int64, externalID string) (models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Transaction
	result := db.Where("account_id = ? AND external_txn_id = ? AND deleted_at IS NULL", accountID, externalID).First(&record)
	return record, result.Error
}

func (r *TransactionRepository) FindTransactionsForDedup(ctx context.Context, tx *gorm.DB, accountID int64, from, to time.Time) ([]models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transaction
	result := db.
		Select("txn_date", "amount", "direction", "currency", "description", "category_id").
		Preload("Category").
		Where("account_id = ? AND deleted_at IS NULL AND txn_date >= ? AND txn_date <= ?", accountID, from, to).
		Find(&records)
	return records, result.Error
}

func (r *TransactionRepository) FindTransferByIdempotencyKey(ctx context.Context, tx *gorm.DB, userID int64, key string) (models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Transfer
	result := db.Where("user_id = ? AND idempotency_key = ? AND deleted_at IS NULL", userID, key).First(&record)
	return record, result.Error
}

func (r *TransactionRepository) FindTransfersByImportID(ctx context.Context, tx *gorm.DB, importID, userID int64) ([]models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transfer
	q := db.Model(&models.Transfer{}).
		Where("import_id = ? AND user_id = ?", importID, userID)

	q = q.Find(&records)

	return records, q.Error
}

func (r *TransactionRepository) CountActiveTransactionsForCategory(ctx context.Context, tx *gorm.DB, userID, categoryID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var cnt int64
	err := db.Model(&models.Transaction{}).
		Where("user_id = ? AND category_id = ?", userID, categoryID).
		Count(&cnt).Error
	return cnt, err
}

func (r *TransactionRepository) InsertTransaction(ctx context.Context, tx *gorm.DB, newRecord *models.Transaction) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(&newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

func (r *TransactionRepository) InsertTransactionsBatch(ctx context.Context, tx *gorm.DB, records []models.Transaction, batchSize int) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if len(records) == 0 {
		return nil
	}
	if batchSize <= 0 {
		batchSize = 1000
	}

	// pointer, so gorm writes the generated IDs back into the caller's slice
	return db.CreateInBatches(&records, batchSize).Error
}

func (r *TransactionRepository) InsertTransfer(ctx context.Context, tx *gorm.DB, newRecord *models.Transfer) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(&newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

func (r *TransactionRepository) UpdateTransferRecord(ctx context.Context, tx *gorm.DB, id int64, amount decimal.Decimal, notes *string, createdAt time.Time) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(models.Transfer{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"amount":     amount,
			"notes":      notes,
			"created_at": createdAt,
			"updated_at": time.Now().UTC(),
		}).Error
}

func (r *TransactionRepository) InsertCategory(ctx context.Context, tx *gorm.DB, newRecord *models.Category) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(&newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

func (r *TransactionRepository) UpdateTransaction(ctx context.Context, tx *gorm.DB, record models.Transaction) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Model(models.Transaction{}).
		Where("id = ?", record.ID).
		Updates(map[string]interface{}{
			"account_id":  record.AccountID,
			"category_id": record.CategoryID,
			"direction":   record.Direction,
			"amount":      record.Amount,
			"currency":    record.Currency,
			"txn_date":    record.TxnDate,
			"description": record.Description,
			"updated_at":  time.Now().UTC(),
		}).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

func (r *TransactionRepository) UpdateCategory(ctx context.Context, tx *gorm.DB, record models.Category) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Model(models.Category{}).
		Where("id = ?", record.ID).
		Updates(map[string]interface{}{
			"display_name":   record.DisplayName,
			"classification": record.Classification,
			"necessity":      record.Necessity,
			"updated_at":     time.Now().UTC(),
		}).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

func (r *TransactionRepository) DeleteTransaction(ctx context.Context, tx *gorm.DB, id, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.Transaction{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).
		Updates(map[string]any{
			"deleted_at": time.Now().UTC(),
			"updated_at": time.Now().UTC(),
		})

	if res.Error != nil {
		return res.Error
	}
	return nil
}

func (r *TransactionRepository) DeleteTransactions(ctx context.Context, tx *gorm.DB, ids []int64, userID int64) error {
	if len(ids) == 0 {
		return nil
	}
	db := tx
	if db == nil {
		db = r.db
	}

	now := time.Now().UTC()
	return db.WithContext(ctx).Model(&models.Transaction{}).
		Where("id IN ? AND user_id = ? AND deleted_at IS NULL", ids, userID).
		Updates(map[string]any{
			"deleted_at": now,
			"updated_at": now,
		}).Error
}

func (r *TransactionRepository) DeleteTransfer(ctx context.Context, tx *gorm.DB, id, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.Transfer{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).
		Updates(map[string]any{
			"deleted_at": time.Now().UTC(),
			"updated_at": time.Now().UTC(),
		})

	if res.Error != nil {
		return res.Error
	}
	return nil
}

func (r *TransactionRepository) ArchiveCategory(ctx context.Context, tx *gorm.DB, id, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	now := time.Now().UTC()
	res := db.Model(&models.Category{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", id, userID).
		Updates(map[string]any{
			"deleted_at": now,
			"updated_at": now,
		})
	if res.Error != nil {
		return res.Error
	}
	return nil
}

func (r *TransactionRepository) DeleteCategory(ctx context.Context, tx *gorm.DB, id, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var cat models.Category
	if err := db.
		Where("id = ? AND user_id = ?", id, userID).
		First(&cat).Error; err != nil {
		return err
	}

	if cat.IsDefault {
		return errors.New("default categories cannot be hard-deleted")
	}
	if cat.DeletedAt == nil {
		return errors.New("category must be soft-deleted before hard deletion")
	}

	if err := db.Where("id = ? AND user_id = ?", id, userID).
		Delete(&models.Category{}).Error; err != nil {
		return err
	}
	return nil
}

func (r *TransactionRepository) RestoreTransaction(ctx context.Context, tx *gorm.DB, id, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.Transaction{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NOT NULL", id, userID).
		Updates(map[string]any{
			"deleted_at": gorm.Expr("NULL"),
			"updated_at": time.Now().UTC(),
		})
	return res.Error
}

func (r *TransactionRepository) RetimeOpeningTransactions(ctx context.Context, tx *gorm.DB, accountID int64, when time.Time) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(&models.Transaction{}).
		Where("account_id = ? AND transaction_type = ? AND deleted_at IS NULL", accountID, models.TxnTypeOpening).
		Updates(map[string]any{
			"txn_date":   when,
			"updated_at": time.Now().UTC(),
		}).Error
}

func (r *TransactionRepository) RestoreCategory(ctx context.Context, tx *gorm.DB, id int64, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	scope := db.Model(&models.Category{}).
		Unscoped().
		Where("id = ? AND user_id = ? AND deleted_at IS NOT NULL", id, userID)

	res := scope.Updates(map[string]any{
		"deleted_at": gorm.Expr("NULL"),
		"updated_at": time.Now().UTC(),
	})

	return res.Error
}

func (r *TransactionRepository) RestoreCategoryName(ctx context.Context, tx *gorm.DB, id int64, userID int64, name string) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	s := strings.ReplaceAll(strings.ToLower(name), "_", " ")
	if s != "" {
		r0, size := utf8.DecodeRuneInString(s)
		if r0 != utf8.RuneError {
			s = string(unicode.ToUpper(r0)) + s[size:]
		}
	}

	scope := db.Model(&models.Category{}).
		Unscoped().
		Where("id = ? AND user_id = ?", id, userID)

	res := scope.Updates(map[string]any{
		"display_name": s,
		"updated_at":   time.Now().UTC(),
	})

	return res.Error
}

func (r *TransactionRepository) FindTransactionTemplates(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, onlyActive bool, templateType string) ([]models.TransactionTemplate, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.TransactionTemplate
	q := db.Model(&models.TransactionTemplate{}).
		Where("transaction_templates.user_id = ?", userID).
		Preload("Category").
		Preload("Account").
		Preload("ToAccount")

	if onlyActive {
		q = utils.ApplyActiveTemplateFilter(q, time.Now().UTC())
	}

	if templateType != "" {
		q = q.Where("template_type = ?", templateType)
	}

	for _, join := range ks.Joins {
		q = q.Joins(join)
	}

	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *TransactionRepository) GetActiveTemplates(ctx context.Context, tx *gorm.DB, userID int64) ([]models.TransactionTemplate, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.TransactionTemplate
	err := db.Model(&models.TransactionTemplate{}).
		Where("user_id = ? AND is_active = ?", userID, true).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *TransactionRepository) GetTemplatesRunBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.TransactionTemplate, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	subQuery := db.Table("transactions").
		Select("DISTINCT template_id").
		Where("user_id = ? AND template_id IS NOT NULL AND deleted_at IS NULL", userID).
		Where("txn_date >= ? AND txn_date < ?", from, to)

	var records []models.TransactionTemplate
	err := db.Model(&models.TransactionTemplate{}).
		Where("user_id = ? AND id IN (?)", userID, subQuery).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *TransactionRepository) GetTemplateRunTotals(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.TemplateFlowTotal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.TemplateFlowTotal
	err := db.Model(&models.Transaction{}).
		Select("transaction_type, direction, template_id, COALESCE(SUM(amount), 0) AS total").
		Where("user_id = ? AND template_id IS NOT NULL AND deleted_at IS NULL", userID).
		Where("txn_date >= ? AND txn_date < ?", from, to).
		Group("transaction_type, direction, template_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *TransactionRepository) CountTransactionTemplates(ctx context.Context, tx *gorm.DB, userID int64, onlyActive bool, templateType string) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var totalRecords int64
	q := db.Model(&models.TransactionTemplate{}).
		Where("user_id = ?", userID)

	if onlyActive {
		q = utils.ApplyActiveTemplateFilter(q, time.Now().UTC())
	}

	if templateType != "" {
		q = q.Where("template_type = ?", templateType)
	}

	if err := q.Count(&totalRecords).Error; err != nil {
		return 0, err
	}
	return totalRecords, nil
}

func (r *TransactionRepository) FindTransactionTemplateByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.TransactionTemplate, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.TransactionTemplate
	q := db.
		Preload("Category").
		Preload("Account").
		Preload("ToAccount").
		Where("id = ? AND user_id = ?", ID, userID)

	q = q.First(&record)

	return record, q.Error
}

func (r *TransactionRepository) FindTransactionTemplateByIDForUpdate(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.TransactionTemplate, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.TransactionTemplate
	q := db.
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Preload("Category").
		Preload("Account").
		Preload("ToAccount").
		Where("id = ? AND user_id = ?", ID, userID)

	q = q.First(&record)

	return record, q.Error
}

func (r *TransactionRepository) InsertTransactionTemplate(ctx context.Context, tx *gorm.DB, newRecord *models.TransactionTemplate) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(&newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

func (r *TransactionRepository) UpdateTransactionTemplate(ctx context.Context, tx *gorm.DB, record models.TransactionTemplate, onlyActive bool) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if onlyActive {
		updates := map[string]interface{}{}
		updates["is_active"] = record.IsActive
		updates["updated_at"] = time.Now().UTC()
		db.Model(&models.TransactionTemplate{}).Where("id = ?", record.ID).Updates(updates)
	} else {
		if err := db.Model(models.TransactionTemplate{}).
			Where("id = ?", record.ID).
			Updates(map[string]interface{}{
				"name":         record.Name,
				"amount":       record.Amount,
				"next_run_at":  record.NextRunAt,
				"day_of_month": record.DayOfMonth,
				"end_date":     record.EndDate,
				"max_runs":     record.MaxRuns,
				"updated_at":   time.Now().UTC(),
			}).Error; err != nil {
			return 0, err
		}
	}

	return record.ID, nil
}

func (r *TransactionRepository) RenameTransactionTemplate(ctx context.Context, tx *gorm.DB, id int64, name string) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).Model(&models.TransactionTemplate{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"name":       name,
			"updated_at": time.Now().UTC(),
		}).Error
}

func (r *TransactionRepository) DeleteTransactionTemplate(ctx context.Context, tx *gorm.DB, id int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Where("id = ?", id).
		Delete(&models.TransactionTemplate{}).Error; err != nil {
		return err
	}
	return nil
}

func (r *TransactionRepository) GetTransactionsByYearAndClass(ctx context.Context, tx *gorm.DB, userID int64, year int, class string, accountID *int64) ([]models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	q := db.Where("user_id = ? AND EXTRACT(YEAR FROM txn_date) = ? AND direction = ? AND transaction_type = ? AND deleted_at IS NULL", userID, year, class, models.TxnTypeLedger)

	if accountID != nil {
		q = q.Where("account_id = ?", *accountID)
	}

	var txs []models.Transaction
	err := q.Find(&txs).Error
	return txs, err
}

func (r *TransactionRepository) GetAllTimeStatsByClass(ctx context.Context, tx *gorm.DB, userID int64, class string, accountID, categoryID *int64) (total decimal.Decimal, monthsWithData int, err error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	q := db.Model(&models.Transaction{}).
		Select("COALESCE(SUM(amount), 0) as total, COUNT(DISTINCT EXTRACT(YEAR FROM txn_date) || '-' || EXTRACT(MONTH FROM txn_date)) as months_with_data").
		Where("user_id = ? AND direction = ? AND transaction_type = ? AND deleted_at IS NULL", userID, class, models.TxnTypeLedger)

	if accountID != nil {
		q = q.Where("account_id = ?", *accountID)
	}

	if categoryID != nil {
		q = q.Where("category_id = ?", *categoryID)
	}

	var result struct {
		Total          decimal.Decimal
		MonthsWithData int
	}

	err = q.Scan(&result).Error
	if err != nil {
		return decimal.Zero, 0, err
	}

	return result.Total, result.MonthsWithData, nil
}

func (r *TransactionRepository) GetFlowTotalsByTemplate(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.TemplateFlowTotal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.TemplateFlowTotal
	if len(accountIDs) == 0 {
		return rows, nil
	}

	err := db.Model(&models.Transaction{}).
		Select("transaction_type, direction, template_id, COALESCE(SUM(amount), 0) AS total").
		Where("user_id = ? AND account_id IN ? AND transaction_type IN ? AND deleted_at IS NULL", userID, accountIDs, []models.TransactionType{models.TxnTypeLedger, models.TxnTypeTransfer}).
		Where("txn_date >= ? AND txn_date < ?", from, to).
		Group("transaction_type, direction, template_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *TransactionRepository) PurgeImportedTransactions(ctx context.Context, tx *gorm.DB, importID, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Exec(`SET LOCAL ww.hard_delete = 'on'`).Error; err != nil {
		return 0, err
	}
	res := db.Exec(`
        DELETE FROM transactions
        WHERE user_id = ? AND import_id = ?
    `, userID, importID)
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) PurgeImportedTransfers(ctx context.Context, tx *gorm.DB, importID, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Exec(`SET LOCAL ww.hard_delete = 'on'`).Error; err != nil {
		return 0, err
	}
	res := db.Exec(`
        DELETE FROM transfers
        WHERE user_id = ? AND import_id = ?
    `, userID, importID)
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) PurgeImportedCategories(ctx context.Context, tx *gorm.DB, importID, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	updateSQL := `
        UPDATE transactions
        SET category_id = (
            SELECT id FROM categories
            WHERE user_id = ?
            AND classification = 'uncategorized'
            AND parent_id IS NULL
            LIMIT 1
        )
        WHERE category_id IN (
            SELECT id FROM categories
            WHERE user_id = ? AND import_id = ?
        )
    `

	if err := db.Exec(updateSQL, userID, userID, importID).Error; err != nil {
		return 0, err
	}

	// Now delete the imported categories
	if err := db.Exec(`SET LOCAL ww.hard_delete = 'on'`).Error; err != nil {
		return 0, err
	}
	res := db.Exec(`
        DELETE FROM categories
        WHERE user_id = ? AND import_id = ?
    `, userID, importID)
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) FindAllCategoryGroups(ctx context.Context, tx *gorm.DB, userID int64) ([]models.CategoryGroup, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.CategoryGroup
	q := db.Model(&models.CategoryGroup{}).
		Preload("Categories").
		Where("user_id = ?", userID).
		Order("classification, name").
		Find(&records)
	return records, q.Error
}

func (r *TransactionRepository) FindAllCategoriesAndGroups(ctx context.Context, tx *gorm.DB, userID int64) ([]models.Category, []models.CategoryGroup, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var categories []models.Category
	if err := db.Model(&models.Category{}).
		Where("user_id = ? AND deleted_at IS NULL AND parent_id IS NOT NULL", userID).
		Order("classification, name").
		Find(&categories).Error; err != nil {
		return nil, nil, err
	}

	var groups []models.CategoryGroup
	if err := db.Model(&models.CategoryGroup{}).
		Preload("Categories").
		Where("user_id = ?", userID).
		Order("classification, name").
		Find(&groups).Error; err != nil {
		return nil, nil, err
	}

	return categories, groups, nil
}

func (r *TransactionRepository) FindCategoryGroupByID(ctx context.Context, tx *gorm.DB, ID int64, userID int64) (models.CategoryGroup, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.CategoryGroup
	q := db.Model(&models.CategoryGroup{}).
		Preload("Categories").
		Where("id = ? AND user_id = ?", ID, userID).
		Order("classification, name").
		First(&record)
	return record, q.Error
}

func (r *TransactionRepository) InsertCategoryGroup(ctx context.Context, tx *gorm.DB, newRecord *models.CategoryGroup) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(&newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

func (r *TransactionRepository) InsertCategoryGroupMember(ctx context.Context, tx *gorm.DB, groupID, categoryID int64) error {
	query := `
        INSERT INTO category_group_members (group_id, category_id)
        VALUES (?, ?)
    `
	return tx.WithContext(ctx).Exec(query, groupID, categoryID).Error
}

func (r *TransactionRepository) UpdateCategoryGroup(ctx context.Context, tx *gorm.DB, record models.CategoryGroup) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(models.CategoryGroup{}).
		Where("id = ?", record.ID).
		Updates(map[string]interface{}{
			"name":           record.Name,
			"classification": record.Classification,
			"description":    record.Description,
			"updated_at":     time.Now().UTC(),
		})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

func (r *TransactionRepository) DeleteCategoryGroupMembers(ctx context.Context, tx *gorm.DB, groupingID int64) error {
	query := `DELETE FROM category_group_members WHERE group_id = ?`
	return tx.WithContext(ctx).Exec(query, groupingID).Error
}

func (r *TransactionRepository) DeleteCategoryGroup(ctx context.Context, tx *gorm.DB, id, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Where("id = ? AND user_id = ?", id, userID).
		Delete(&models.CategoryGroup{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

func (r *TransactionRepository) IsCategoryInGroup(ctx context.Context, tx *gorm.DB, categoryID int64) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var exists bool
	query := `SELECT EXISTS(SELECT 1 FROM category_group_members WHERE category_id = ?)`
	err := db.Raw(query, categoryID).Scan(&exists).Error
	return exists, err
}

func (r *TransactionRepository) GetYearlyAverageForCategory(ctx context.Context, tx *gorm.DB, userID, accountID, categoryID int64, year int) (float64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var result struct {
		Total        float64
		Count        int64
		ActiveMonths int64
	}

	query := `
        SELECT 
            COALESCE(SUM(ABS(amount)), 0) as total,
            COUNT(*) as count,
            COUNT(DISTINCT EXTRACT(MONTH FROM txn_date)) as active_months
        FROM transactions
        WHERE user_id = ?
          AND account_id = ?
          AND category_id = ?
          AND deleted_at IS NULL
          AND transaction_type = 'ledger'
          AND EXTRACT(YEAR FROM txn_date) = ?
    `

	err := db.Raw(query, userID, accountID, categoryID, year).Scan(&result).Error
	if err != nil || result.ActiveMonths == 0 {
		return 0, err
	}

	monthlyAverage := result.Total / float64(result.ActiveMonths)
	return monthlyAverage, err
}

func (r *TransactionRepository) GetYearlyAverageForCategoryGroup(ctx context.Context, tx *gorm.DB, userID, accountID, groupID int64, year int) (float64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var result struct {
		Total        float64
		Count        int64
		ActiveMonths int64
	}

	query := `
        SELECT 
            COALESCE(SUM(ABS(t.amount)), 0) as total,
            COUNT(*) as count,
            COUNT(DISTINCT EXTRACT(MONTH FROM t.txn_date)) as active_months
        FROM transactions t
        INNER JOIN category_group_members cgm ON t.category_id = cgm.category_id
        WHERE t.user_id = ?
          AND t.account_id = ?
          AND cgm.group_id = ?
          AND t.deleted_at IS NULL
          AND t.transaction_type = 'ledger'
          AND EXTRACT(YEAR FROM t.txn_date) = ?
    `

	err := db.Raw(query, userID, accountID, groupID, year).Scan(&result).Error

	if err != nil || result.ActiveMonths == 0 {
		return 0, err
	}

	monthlyAverage := result.Total / float64(result.ActiveMonths)
	return monthlyAverage, err
}

func (r *TransactionRepository) GetTemplatesReadyToRun(ctx context.Context, tx *gorm.DB) ([]*models.TransactionTemplate, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var templates []*models.TransactionTemplate

	now := time.Now().UTC()

	query := db.WithContext(ctx).
		Preload("Account").
		Preload("ToAccount").
		Preload("Category").
		Where("is_active = ?", true).
		Where("next_run_at <= ?", now)

	// Exclude templates that have reached max runs
	query = query.Where("max_runs IS NULL OR run_count < max_runs")

	// Exclude templates past their end date
	query = query.Where("end_date IS NULL OR end_date >= ?", now)

	if err := query.Find(&templates).Error; err != nil {
		return nil, err
	}

	return templates, nil
}

func (r *TransactionRepository) GetActiveTemplatesForUser(ctx context.Context, userID int64) ([]models.TransactionTemplate, error) {
	var records []models.TransactionTemplate
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND is_active = ?", userID, true).
		Find(&records).Error
	return records, err
}

func (r *TransactionRepository) BulkUpdateTemplateTimezone(ctx context.Context, updates []models.TemplateTimezoneUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, u := range updates {
			if err := tx.Model(&models.TransactionTemplate{}).
				Where("id = ?", u.ID).
				Updates(map[string]interface{}{
					"next_run_at":  u.NextRunAt,
					"day_of_month": u.DayOfMonth,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *TransactionRepository) FindTransfersBetweenAccounts(ctx context.Context, tx *gorm.DB, accountAID, accountBID, userID int64) ([]models.Transfer, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transfer
	err := db.
		Joins("JOIN transactions AS ti ON transfers.transaction_inflow_id = ti.id").
		Joins("JOIN transactions AS to2 ON transfers.transaction_outflow_id = to2.id").
		Where("transfers.user_id = ? AND transfers.deleted_at IS NULL", userID).
		Where(
			"(ti.account_id = ? AND to2.account_id = ?) OR (ti.account_id = ? AND to2.account_id = ?)",
			accountAID, accountBID, accountBID, accountAID,
		).
		Preload("TransactionInflow").
		Preload("TransactionOutflow").
		Find(&records).Error
	return records, err
}

func (r *TransactionRepository) BulkUpdateTransactionAccountID(ctx context.Context, tx *gorm.DB, fromAccountID, toAccountID, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(&models.Transaction{}).
		Where("account_id = ? AND user_id = ? AND deleted_at IS NULL", fromAccountID, userID).
		Updates(map[string]any{
			"account_id": toAccountID,
			"updated_at": time.Now().UTC(),
		}).Error
}

func (r *TransactionRepository) BulkUpdateTransactionCategoryID(ctx context.Context, tx *gorm.DB, fromCategoryID, toCategoryID, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.Transaction{}).
		Where("category_id = ? AND user_id = ? AND deleted_at IS NULL", fromCategoryID, userID).
		Updates(map[string]any{
			"category_id": toCategoryID,
			"updated_at":  time.Now().UTC(),
		})
	return res.RowsAffected, res.Error
}

// FindUncategorizedTransactions pages a user's uncategorized transactions by id
// cursor. Uncategorized means the seeded uncategorized category or a null
// category. It selects only the columns rule matching needs.
func (r *TransactionRepository) FindUncategorizedTransactions(ctx context.Context, tx *gorm.DB, userID, uncategorizedCategoryID, afterID int64, limit int) ([]models.Transaction, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transaction
	err := db.Model(&models.Transaction{}).
		Select("id", "category_id", "description", "amount", "direction").
		Where("user_id = ? AND deleted_at IS NULL AND id > ? AND (category_id = ? OR category_id IS NULL)", userID, afterID, uncategorizedCategoryID).
		Order("id").
		Limit(limit).
		Find(&records).Error
	return records, err
}

func (r *TransactionRepository) BulkSetTransactionCategoryByIDs(ctx context.Context, tx *gorm.DB, ids []int64, categoryID, userID int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.Transaction{}).
		Where("id IN ? AND user_id = ? AND deleted_at IS NULL", ids, userID).
		Updates(map[string]any{
			"category_id": categoryID,
			"updated_at":  time.Now().UTC(),
		})
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) BulkSetTransactionDescriptionByIDs(ctx context.Context, tx *gorm.DB, ids []int64, description *string, userID int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.Transaction{}).
		Where("id IN ? AND user_id = ? AND deleted_at IS NULL", ids, userID).
		Updates(map[string]any{
			"description": description,
			"updated_at":  time.Now().UTC(),
		})
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) BulkSetTransactionCategoryDirectionByIDs(ctx context.Context, tx *gorm.DB, ids []int64, categoryID int64, direction models.TransactionDirection, userID int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	res := db.Model(&models.Transaction{}).
		Where("id IN ? AND user_id = ? AND deleted_at IS NULL", ids, userID).
		Updates(map[string]any{
			"category_id": categoryID,
			"direction":   direction,
			"updated_at":  time.Now().UTC(),
		})
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) BulkDeleteTransactionsByIDs(ctx context.Context, tx *gorm.DB, ids []int64, userID int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	now := time.Now().UTC()
	res := db.Model(&models.Transaction{}).
		Where("id IN ? AND user_id = ? AND deleted_at IS NULL", ids, userID).
		Updates(map[string]any{
			"deleted_at": now,
			"updated_at": now,
		})
	return res.RowsAffected, res.Error
}

func (r *TransactionRepository) FindTransactionsByIDs(ctx context.Context, tx *gorm.DB, ids []int64, userID int64) ([]models.Transaction, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Transaction
	err := db.
		Preload("Category").
		Preload("Account").
		Where("id IN ? AND user_id = ? AND transactions.deleted_at IS NULL", ids, userID).
		Find(&records).Error
	return records, err
}

func (r *TransactionRepository) BulkUpdateTemplateCategoryID(ctx context.Context, tx *gorm.DB, fromCategoryID, toCategoryID, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(&models.TransactionTemplate{}).
		Where("category_id = ? AND user_id = ?", fromCategoryID, userID).
		Update("category_id", toCategoryID).Error
}

func (r *TransactionRepository) BulkUpdateTemplateAccountIDs(ctx context.Context, tx *gorm.DB, fromAccountID, toAccountID, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Model(&models.TransactionTemplate{}).
		Where("account_id = ? AND user_id = ?", fromAccountID, userID).
		Update("account_id", toAccountID).Error; err != nil {
		return err
	}

	return db.Model(&models.TransactionTemplate{}).
		Where("to_account_id = ? AND user_id = ?", fromAccountID, userID).
		Update("to_account_id", toAccountID).Error
}
