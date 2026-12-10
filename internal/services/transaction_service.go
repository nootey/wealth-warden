package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	ErrTransactionNotFound         = apperr.New(apperr.NotFound, "Transaction not found")
	ErrTransferNotFound            = apperr.New(apperr.NotFound, "Transfer not found")
	ErrCategoryNotFound            = apperr.New(apperr.NotFound, "Category not found")
	ErrCategoryGroupNotFound       = apperr.New(apperr.NotFound, "Category group not found")
	ErrTemplateNotFound            = apperr.New(apperr.NotFound, "Transaction template not found")
	ErrInvalidCategoryID           = apperr.New(apperr.Validation, "The selected category does not exist")
	ErrTemplateAlreadyRanToday     = apperr.New(apperr.Conflict, "template already executed today")
	ErrInvalidSourceAccountID      = apperr.New(apperr.Validation, "The selected source account does not exist")
	ErrInvalidDestinationAccountID = apperr.New(apperr.Validation, "The selected destination account does not exist")
	ErrInflowTransactionNotFound   = apperr.New(apperr.NotFound, "Inflow transaction not found")
	ErrOutflowTransactionNotFound  = apperr.New(apperr.NotFound, "Outflow transaction not found")
	ErrExistingAccountNotFound     = apperr.New(apperr.Internal, "The transaction's existing account no longer exists")
	ErrExistingCategoryNotFound    = apperr.New(apperr.Internal, "The transaction's existing category no longer exists")
	ErrTransactionChanged          = apperr.New(apperr.Conflict, "The transaction was changed by another request, try again")
)

type TransactionServiceInterface interface {
	FetchTransactionsPaginated(ctx context.Context, userID int64, p utils.PaginationParams, includeDeleted bool, accountID *int64) ([]models.Transaction, *models.TransactionBatchTotals, *utils.Paginator, error)
	FetchTransfersPaginated(ctx context.Context, userID int64, p utils.PaginationParams, includeDeleted bool, accountID *int64) ([]models.Transfer, *utils.Paginator, error)
	FetchTransactionByID(ctx context.Context, userID int64, id int64, includeDeleted bool) (*models.Transaction, error)
	FetchAllCategories(ctx context.Context, userID int64, includeDeleted bool) ([]models.Category, error)
	FetchCategoryByID(ctx context.Context, userID int64, id int64, includeDeleted bool) (*models.Category, error)
	InsertTransaction(ctx context.Context, userID int64, req *models.TransactionReq, existingTx ...*gorm.DB) (models.InsertResult, error)
	InsertTransfer(ctx context.Context, userID int64, req *models.TransferReq) (models.InsertResult, error)
	InsertCategory(ctx context.Context, userID int64, req *models.CategoryReq) (int64, error)
	SeedDefaultCategories(ctx context.Context, userID int64) (int, error)
	UpdateTransaction(ctx context.Context, userID int64, id int64, req *models.TransactionReq) (int64, error)
	UpdateCategory(ctx context.Context, userID int64, id int64, req *models.CategoryReq) (int64, error)
	DeleteTransaction(ctx context.Context, userID int64, id int64) error
	BulkOperateTransactions(ctx context.Context, userID int64, req *models.BulkTransactionReq) (*models.BulkTransactionResult, error)
	BulkInsertTransactions(ctx context.Context, userID int64, req *models.BulkInsertTransactionReq) (*models.BulkTransactionResult, error)
	UpdateTransfer(ctx context.Context, userID int64, id int64, req *models.UpdateTransferReq) error
	DeleteTransfer(ctx context.Context, userID int64, id int64) error
	DeleteCategory(ctx context.Context, userID int64, id int64) error
	QueueCategoryMerge(ctx context.Context, userID, sourceID, destinationID int64) error
	MergeCategories(ctx context.Context, userID, sourceID, destinationID int64) (int64, error)
	RestoreTransaction(ctx context.Context, userID int64, id int64) error
	RestoreCategory(ctx context.Context, userID int64, id int64) error
	RestoreCategoryName(ctx context.Context, userID int64, id int64) error
	FetchTransactionTemplatesPaginated(ctx context.Context, userID int64, p utils.PaginationParams, templateType string, includeInactive bool) ([]models.TransactionTemplate, *utils.Paginator, error)
	FetchTransactionTemplateByID(ctx context.Context, userID int64, id int64) (*models.TransactionTemplate, error)
	InsertTransactionTemplate(ctx context.Context, userID int64, req *models.TransactionTemplateReq) (int64, error)
	UpdateTransactionTemplate(ctx context.Context, userID, id int64, req *models.TransactionTemplateReq) (int64, error)
	RenameTransactionTemplate(ctx context.Context, userID, id int64, name string) error
	ToggleTransactionTemplateActiveState(ctx context.Context, userID int64, id int64) error
	ExecuteTemplateEarly(ctx context.Context, userID int64, id int64) error
	DeleteTransactionTemplate(ctx context.Context, userID int64, id int64) error
	GetTransactionTemplateCount(ctx context.Context, userID int64, templateType string) (int64, error)
	GetTemplateSummary(ctx context.Context, userID int64, year, month int, now time.Time) (*models.TemplateSummary, error)
	GetTemplatesReadyToRun(ctx context.Context) ([]*models.TransactionTemplate, error)
	ProcessTemplate(ctx context.Context, template *models.TransactionTemplate) error
	RecalculateTemplateTimezones(ctx context.Context, userID int64, loc *time.Location) (int, error)
	FetchAllCategoryGroups(ctx context.Context, userID int64) ([]models.CategoryGroup, error)
	FetchAllCategoriesWithGroups(ctx context.Context, userID int64) ([]models.CategoryOrGroup, error)
	FetchCategoryGroupByID(ctx context.Context, userID int64, id int64) (*models.CategoryGroup, error)
	InsertCategoryGroup(ctx context.Context, userID int64, req *models.CategoryGroupReq) (int64, error)
	UpdateCategoryGroup(ctx context.Context, userID int64, id int64, req *models.CategoryGroupReq) (int64, error)
	DeleteCategoryGroup(ctx context.Context, userID int64, id int64) error
}

type TransactionService struct {
	repo          repositories.TransactionRepositoryInterface
	accRepo       repositories.AccountRepositoryInterface
	balanceRepo   repositories.BalanceRepositoryInterface
	settingsRepo  repositories.SettingsRepositoryInterface
	savingsRepo   repositories.SavingsRepositoryInterface
	rulesRepo     repositories.RulesRepositoryInterface
	jobDispatcher jobqueue.Dispatcher
	logger        *zap.Logger
}

func NewTransactionService(
	logger *zap.Logger,
	repo *repositories.TransactionRepository,
	accRepo *repositories.AccountRepository,
	balanceRepo *repositories.BalanceRepository,
	settingsRepo *repositories.SettingsRepository,
	savingsRepo *repositories.SavingsRepository,
	rulesRepo *repositories.RulesRepository,
	jobDispatcher jobqueue.Dispatcher,
) *TransactionService {
	return &TransactionService{
		repo:          repo,
		accRepo:       accRepo,
		balanceRepo:   balanceRepo,
		settingsRepo:  settingsRepo,
		savingsRepo:   savingsRepo,
		rulesRepo:     rulesRepo,
		jobDispatcher: jobDispatcher,
		logger:        logger,
	}
}

var _ TransactionServiceInterface = (*TransactionService)(nil)

func (s *TransactionService) FetchTransactionsPaginated(ctx context.Context, userID int64, p utils.PaginationParams, includeDeleted bool, accountID *int64) ([]models.Transaction, *models.TransactionBatchTotals, *utils.Paginator, error) {
	ks, err := utils.NewKeyset(models.TransactionSort, p)
	if err != nil {
		return nil, nil, nil, err
	}

	totalRecords, err := s.repo.CountTransactions(ctx, nil, userID, p.Filters, includeDeleted, accountID)
	if err != nil {
		return nil, nil, nil, err
	}

	records, err := s.repo.FindTransactions(ctx, nil, userID, ks, p.Filters, includeDeleted, accountID)
	if err != nil {
		return nil, nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.TransactionSort, totalRecords)

	totals := &models.TransactionBatchTotals{}
	for _, r := range records {
		totals.Count++
		if r.Direction == "income" {
			totals.Income = totals.Income.Add(r.Amount)
		} else {
			totals.Expenses = totals.Expenses.Add(r.Amount)
		}
	}

	return records, totals, paginator, nil
}

func (s *TransactionService) FetchTransfersPaginated(ctx context.Context, userID int64, p utils.PaginationParams, includeDeleted bool, accountID *int64) ([]models.Transfer, *utils.Paginator, error) {
	ks, err := utils.NewKeyset(models.TransferSort, p)
	if err != nil {
		return nil, nil, err
	}

	totalRecords, err := s.repo.CountTransfers(ctx, nil, userID, includeDeleted, accountID)
	if err != nil {
		return nil, nil, err
	}

	records, err := s.repo.FindTransfers(ctx, nil, userID, ks, includeDeleted, accountID)
	if err != nil {
		return nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.TransferSort, totalRecords)

	return records, paginator, nil
}

func (s *TransactionService) FetchTransactionByID(ctx context.Context, userID int64, id int64, includeDeleted bool) (*models.Transaction, error) {
	record, err := s.repo.FindTransactionByID(ctx, nil, id, userID, includeDeleted)
	if err != nil {
		return nil, err
	}

	return &record, nil
}

func (s *TransactionService) FetchAllCategories(ctx context.Context, userID int64, includeDeleted bool) ([]models.Category, error) {
	categories, err := s.repo.FindAllCategories(ctx, nil, userID, includeDeleted)
	if err != nil {
		return nil, err
	}

	return categories, nil
}

func (s *TransactionService) FetchCategoryByID(ctx context.Context, userID int64, id int64, includeDeleted bool) (*models.Category, error) {
	record, err := s.repo.FindCategoryByID(ctx, nil, id, userID, includeDeleted)
	if err != nil {
		return nil, err
	}

	return &record, nil
}

func (s *TransactionService) autoAssignCategory(ctx context.Context, tx *gorm.DB, userID int64, req *models.TransactionReq, fallback models.Category) (models.Category, error) {
	rules, err := s.rulesRepo.FindRules(ctx, tx, userID, true)
	if err != nil {
		return models.Category{}, err
	}

	direction := models.TransactionDirection(strings.ToLower(string(req.Direction)))
	cats := utils.MatchingRuleCategories(rules, utils.SafeString(req.Description), req.Amount, direction)
	for _, id := range cats {
		category, err := s.repo.FindCategoryByID(ctx, tx, id, userID, false)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				// Rule points at a deleted category; skip it, same as import.
				continue
			}
			return models.Category{}, err
		}
		return category, nil
	}
	return fallback, nil
}

func (s *TransactionService) InsertTransaction(ctx context.Context, userID int64, req *models.TransactionReq, existingTx ...*gorm.DB) (models.InsertResult, error) {
	direction := models.TransactionDirection(strings.ToLower(string(req.Direction)))
	if !direction.IsValid() {
		return models.InsertResult{}, apperr.New(apperr.Validation, fmt.Sprintf("direction must be income or expense, got %q", req.Direction))
	}
	if !req.Amount.IsPositive() {
		return models.InsertResult{}, apperr.New(apperr.Validation, "amount must be greater than zero")
	}

	if req.IdempotencyKey != nil && *req.IdempotencyKey != "" {
		if existing, err := s.repo.FindTransactionByIdempotencyKey(ctx, nil, userID, *req.IdempotencyKey); err == nil {
			return models.InsertResult{ID: existing.ID, IsDuplicate: true}, nil
		}
	}

	var tx *gorm.DB
	var err error

	if len(existingTx) > 0 && existingTx[0] != nil {
		tx = existingTx[0]
	} else {
		tx, err = s.repo.BeginTx(ctx)
		if err != nil {
			return models.InsertResult{}, err
		}
		defer func() {
			if p := recover(); p != nil {
				tx.Rollback()
				panic(p)
			}
		}()
	}
	ownsTx := len(existingTx) == 0 || existingTx[0] == nil

	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, req.AccountID)
	if err != nil {
		if ownsTx {
			tx.Rollback()
		}
		return models.InsertResult{}, err
	}

	account, err := s.accRepo.FindAccountByID(ctx, tx, req.AccountID, userID, false)
	if err != nil {
		if ownsTx {
			tx.Rollback()
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.InsertResult{}, ErrInvalidAccountID
		}
		return models.InsertResult{}, err
	}
	if err := utils.ValidateAccount(account, ""); err != nil {
		if ownsTx {
			tx.Rollback()
		}
		return models.InsertResult{}, err
	}

	if direction == models.TxnDirectionExpense {
		resultingBalance := balances[account.ID].Sub(req.Amount)
		if utils.AccountBelowLimit(resultingBalance, account) {
			if ownsTx {
				tx.Rollback()
			}
			return models.InsertResult{}, utils.AccountLimitError(resultingBalance, account)
		}

		if account.CreditLimit == nil {
			uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, account.ID, userID)
			if err != nil {
				if ownsTx {
					tx.Rollback()
				}
				return models.InsertResult{}, err
			}
			if err := utils.CheckGoalAllocation(req.Amount, uncategorized, account.AccountType.Classification); err != nil {
				if ownsTx {
					tx.Rollback()
				}
				return models.InsertResult{}, err
			}
		}
	}

	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		if ownsTx {
			tx.Rollback()
		}
		return models.InsertResult{}, fmt.Errorf("can't fetch user settings %w", err)
	}

	// pick the user's timezone from settings; fall back to UTC
	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	// block transactions before opening date
	openAsOf, err := s.accRepo.GetAccountOpeningAsOf(ctx, tx, account.ID)
	if err != nil {
		if ownsTx {
			tx.Rollback()
		}
		if errors.Is(err, sql.ErrNoRows) {
			return models.InsertResult{}, apperr.New(apperr.Conflict, "account has no opening balance; set an opening balance first")
		}
		return models.InsertResult{}, err
	}

	txDay := utils.LocalMidnightUTC(req.TxnDate, loc)
	openDay := utils.LocalMidnightUTC(openAsOf, loc)
	todayDay := utils.LocalMidnightUTC(time.Now(), loc)

	if txDay.Before(openDay) {
		if ownsTx {
			tx.Rollback()
		}
		return models.InsertResult{}, apperr.New(apperr.Validation, fmt.Sprintf(
			"transaction date (%s) cannot be before account opening date (%s)",
			txDay.Format("2006-01-02"), openDay.Format("2006-01-02"),
		))
	}
	if txDay.After(todayDay) {
		if ownsTx {
			tx.Rollback()
		}
		return models.InsertResult{}, apperr.New(apperr.Validation, fmt.Sprintf(
			"transaction date (%s) cannot be in the future (>%s)",
			txDay.Format("2006-01-02"), todayDay.Format("2006-01-02"),
		))
	}

	var category models.Category
	if req.CategoryID != nil {
		category, err = s.repo.FindCategoryByID(ctx, tx, *req.CategoryID, userID, false)
		if err != nil {
			if ownsTx {
				tx.Rollback()
			}
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return models.InsertResult{}, ErrInvalidCategoryID
			}
			return models.InsertResult{}, fmt.Errorf("can't find category with given id %w", err)
		}
	} else {
		category, err = s.repo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
		if err != nil {
			if ownsTx {
				tx.Rollback()
			}
			return models.InsertResult{}, fmt.Errorf("can't find default category %w", err)
		}
	}

	if category.Classification == "uncategorized" {
		category, err = s.autoAssignCategory(ctx, tx, userID, req, category)
		if err != nil {
			if ownsTx {
				tx.Rollback()
			}
			return models.InsertResult{}, err
		}
	}

	tr := models.Transaction{
		UserID:         userID,
		AccountID:      account.ID,
		CategoryID:     &category.ID,
		Direction:      direction,
		Amount:         req.Amount,
		Currency:       account.Currency,
		TxnDate:        txDay,
		Description:    req.Description,
		IdempotencyKey: req.IdempotencyKey,
		TemplateID:     req.TemplateID,
	}

	txnID, err := s.repo.InsertTransaction(ctx, tx, &tr)
	if err != nil {
		if ownsTx {
			tx.Rollback()
		}
		if req.IdempotencyKey != nil && *req.IdempotencyKey != "" && utils.IsUniqueViolation(err) {
			if existing, lookupErr := s.repo.FindTransactionByIdempotencyKey(ctx, nil, userID, *req.IdempotencyKey); lookupErr == nil {
				return models.InsertResult{ID: existing.ID, IsDuplicate: true}, nil
			}
		}
		return models.InsertResult{}, err
	}

	from := tr.TxnDate.UTC().Truncate(24 * time.Hour)
	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, account.ID, account.Currency, from); err != nil {
		if ownsTx {
			tx.Rollback()
		}
		return models.InsertResult{}, err
	}

	// A caller that passes its own transaction logs after its commit, so a rollback leaves no log behind.
	if !ownsTx {
		tr.Account = *account
		tr.Category = category
		return models.InsertResult{ID: txnID, Transaction: &tr}, nil
	}

	if err := tx.Commit().Error; err != nil {
		return models.InsertResult{}, err
	}

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "transaction",
		Description: nil,
		Payload:     utils.TransactionCreateChanges(&tr, account.Name, category.Name),
		Causer:      &userID,
	})
	if err != nil {
		return models.InsertResult{}, err
	}

	return models.InsertResult{ID: txnID}, nil
}

func (s *TransactionService) InsertTransfer(ctx context.Context, userID int64, req *models.TransferReq) (models.InsertResult, error) {
	if !req.Amount.IsPositive() {
		return models.InsertResult{}, apperr.New(apperr.Validation, "amount must be greater than zero")
	}

	if req.IdempotencyKey != nil && *req.IdempotencyKey != "" {
		if existing, err := s.repo.FindTransferByIdempotencyKey(ctx, nil, userID, *req.IdempotencyKey); err == nil {
			return models.InsertResult{ID: existing.ID, IsDuplicate: true}, nil
		}
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return models.InsertResult{}, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, req.SourceID, req.DestinationID)
	if err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	fromAcc, err := s.accRepo.FindAccountByID(ctx, tx, req.SourceID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.InsertResult{}, ErrInvalidSourceAccountID
		}
		return models.InsertResult{}, fmt.Errorf("can't find source account %w", err)
	}
	if err := utils.ValidateAccount(fromAcc, "source"); err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	toAcc, err := s.accRepo.FindAccountByID(ctx, tx, req.DestinationID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.InsertResult{}, ErrInvalidDestinationAccountID
		}
		return models.InsertResult{}, fmt.Errorf("can't find destination account %w", err)
	}
	if err := utils.ValidateAccount(toAcc, "destination"); err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	if fromAcc.AccountType.Classification == "asset" {
		resultingBalance := balances[fromAcc.ID].Sub(req.Amount)
		if utils.AccountBelowLimit(resultingBalance, fromAcc) {
			tx.Rollback()
			return models.InsertResult{}, utils.AccountLimitError(resultingBalance, fromAcc)
		}

		if fromAcc.CreditLimit == nil {
			uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, fromAcc.ID, userID)
			if err != nil {
				tx.Rollback()
				return models.InsertResult{}, err
			}
			if err := utils.CheckGoalAllocation(req.Amount, uncategorized, fromAcc.AccountType.Classification); err != nil {
				tx.Rollback()
				return models.InsertResult{}, err
			}
		}
	}

	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return models.InsertResult{}, fmt.Errorf("can't fetch user settings %w", err)
	}

	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	t := req.CreatedAt
	if t.IsZero() {
		t = time.Now().UTC()
	}

	txDate := utils.LocalMidnightUTC(t, loc)

	transferCategory, err := s.repo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
	if err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	outflow := models.Transaction{
		UserID:          userID,
		AccountID:       fromAcc.ID,
		Direction:       "expense",
		Amount:          req.Amount,
		Currency:        fromAcc.Currency,
		TxnDate:         txDate,
		Description:     req.Notes,
		TransactionType: models.TxnTypeTransfer,
		CategoryID:      &transferCategory.ID,
	}

	if _, err := s.repo.InsertTransaction(ctx, tx, &outflow); err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	inflow := models.Transaction{
		UserID:          userID,
		AccountID:       toAcc.ID,
		Direction:       "income",
		Amount:          req.Amount,
		Currency:        toAcc.Currency,
		TxnDate:         txDate,
		Description:     req.Notes,
		TransactionType: models.TxnTypeTransfer,
		CategoryID:      &transferCategory.ID,
	}

	if _, err := s.repo.InsertTransaction(ctx, tx, &inflow); err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	transfer := models.Transfer{
		UserID:               userID,
		TransactionInflowID:  inflow.ID,
		TransactionOutflowID: outflow.ID,
		Amount:               req.Amount,
		Currency:             fromAcc.Currency,
		Status:               models.TransferStatusSuccess,
		Notes:                req.Notes,
		CreatedAt:            t,
		IdempotencyKey:       req.IdempotencyKey,
	}

	trID, err := s.repo.InsertTransfer(ctx, tx, &transfer)
	if err != nil {
		tx.Rollback()
		if req.IdempotencyKey != nil && *req.IdempotencyKey != "" && utils.IsUniqueViolation(err) {
			if existing, lookupErr := s.repo.FindTransferByIdempotencyKey(ctx, nil, userID, *req.IdempotencyKey); lookupErr == nil {
				return models.InsertResult{ID: existing.ID, IsDuplicate: true}, nil
			}
		}
		return models.InsertResult{}, err
	}

	from := txDate.UTC().Truncate(24 * time.Hour)

	// Both legs are in the ledger, so a rebuild per account is the whole update.
	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, fromAcc.ID, fromAcc.Currency, from); err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, toAcc.ID, toAcc.Currency, from); err != nil {
		tx.Rollback()
		return models.InsertResult{}, err
	}

	if err := tx.Commit().Error; err != nil {
		return models.InsertResult{}, err
	}

	// Log transfer (one event)
	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(trID, 10), changes, "id")
	utils.CompareChanges("", fromAcc.Name, changes, "from")
	utils.CompareChanges("", toAcc.Name, changes, "to")
	utils.CompareChanges("", req.Amount.StringFixed(2), changes, "amount")
	utils.CompareChanges("", transfer.Currency, changes, "currency")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "transfer",
		Description: req.Notes,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return models.InsertResult{}, err
	}

	return models.InsertResult{ID: trID}, nil
}

func (s *TransactionService) InsertCategory(ctx context.Context, userID int64, req *models.CategoryReq) (int64, error) {
	if _, ok := models.FindDefaultCategoryDef(req.Classification); !ok {
		return 0, apperr.New(apperr.Validation, "invalid classification")
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	cat, err := s.repo.EnsureRootCategory(ctx, tx, req.Classification, userID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	rec := models.Category{
		UserID:         &userID,
		Classification: req.Classification,
		Necessity:      models.NecessityForClassification(req.Classification, req.Necessity),
		DisplayName:    req.DisplayName,
		Name:           utils.NormalizeName(req.DisplayName),
		ParentID:       &cat.ID,
		IsDefault:      false,
	}

	catID, err := s.repo.InsertCategory(ctx, tx, &rec)
	if err != nil {
		tx.Rollback()
		if utils.IsUniqueViolation(err) {
			return 0, apperr.New(apperr.Conflict, "a category with this name already exists")
		}
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	// Log transfer (one event)
	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(catID, 10), changes, "id")
	utils.CompareChanges("", rec.DisplayName, changes, "name")
	utils.CompareChanges("", rec.Classification, changes, "classification")
	utils.CompareChanges("", rec.Necessity.String(), changes, "necessity")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "category",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return 0, err
	}

	return catID, nil
}

func (s *TransactionService) SeedDefaultCategories(ctx context.Context, userID int64) (int, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	created, err := s.seedDefaultCategoriesTx(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	if created > 0 {
		changes := utils.InitChanges()
		utils.CompareChanges("", strconv.Itoa(created), changes, "count")
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "seed",
			Category:    "category",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		}); err != nil {
			return created, err
		}
	}

	return created, nil
}

func (s *TransactionService) SeedDefaultCategoriesWithTx(ctx context.Context, tx *gorm.DB, userID int64) (int, error) {
	return s.seedDefaultCategoriesTx(ctx, tx, userID)
}

func (s *TransactionService) seedDefaultCategoriesTx(ctx context.Context, tx *gorm.DB, userID int64) (int, error) {
	existing, err := s.repo.FindAllCategories(ctx, tx, userID, true)
	if err != nil {
		return 0, err
	}

	type catKey struct {
		name           string
		classification string
	}
	byKey := make(map[catKey]int64, len(existing))
	for _, c := range existing {
		byKey[catKey{c.Name, c.Classification}] = c.ID
	}

	insert := func(name, classification string, necessity *models.CategoryNecessity, parentID *int64) (int64, error) {
		rec := models.Category{
			UserID:         &userID,
			Name:           utils.NormalizeName(name),
			DisplayName:    name,
			Classification: classification,
			Necessity:      models.NecessityForClassification(classification, necessity),
			ParentID:       parentID,
			IsDefault:      true,
		}
		id, err := s.repo.InsertCategory(ctx, tx, &rec)
		if err != nil {
			if utils.IsUniqueViolation(err) {
				return 0, apperr.New(apperr.Conflict, "categories are already being seeded, please try again")
			}
			return 0, err
		}
		return id, nil
	}

	created := 0
	for _, root := range models.DefaultCategories {
		rootKey := catKey{utils.NormalizeName(root.Name), root.Classification}
		rootID, ok := byKey[rootKey]
		if !ok {
			rootID, err = insert(root.Name, root.Classification, nil, nil)
			if err != nil {
				return 0, err
			}
			byKey[rootKey] = rootID
			created++
		}

		for _, childName := range root.Children {
			childKey := catKey{utils.NormalizeName(childName), root.Classification}
			if _, ok := byKey[childKey]; ok {
				continue
			}
			parentID := rootID
			childID, err := insert(childName, root.Classification, root.ChildNecessity(childName), &parentID)
			if err != nil {
				return 0, err
			}
			byKey[childKey] = childID
			created++
		}
	}

	return created, nil
}

func (s *TransactionService) UpdateTransaction(ctx context.Context, userID int64, id int64, req *models.TransactionReq) (int64, error) {
	direction := models.TransactionDirection(strings.ToLower(string(req.Direction)))
	if !direction.IsValid() {
		return 0, apperr.New(apperr.Validation, fmt.Sprintf("direction must be income or expense, got %q", req.Direction))
	}
	if !req.Amount.IsPositive() {
		return 0, apperr.New(apperr.Validation, "amount must be greater than zero")
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	accountIDs, err := s.repo.FindTransactionAccountIDs(ctx, tx, userID, id)
	if err != nil {
		tx.Rollback()
		return 0, err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, append(accountIDs, req.AccountID)...)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	// Load existing transaction
	exTr, err := s.repo.FindTransactionByID(ctx, tx, id, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrTransactionNotFound
		}
		return 0, fmt.Errorf("can't find transaction with given id %w", err)
	}
	if _, locked := balances[exTr.AccountID]; !locked {
		tx.Rollback()
		return 0, ErrTransactionChanged
	}
	if !exTr.TransactionType.IsUserEditable() {
		tx.Rollback()
		return 0, apperr.New(apperr.Conflict, fmt.Sprintf("can't edit a %s transaction", exTr.TransactionType))
	}

	if exTr.TransactionType.IsPartiallyEditable() {
		sameCategory := (req.CategoryID == nil && exTr.CategoryID == nil) ||
			(req.CategoryID != nil && exTr.CategoryID != nil && *req.CategoryID == *exTr.CategoryID)

		if req.AccountID != exTr.AccountID || !sameCategory || direction != exTr.Direction {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, fmt.Sprintf(
				"only %s can be changed on a %s transaction", exTr.TransactionType.PartiallyEditableFields(), exTr.TransactionType,
			))
		}
	}

	// Load old account & category (for logs)
	oldAccount, err := s.accRepo.FindAccountByID(ctx, tx, exTr.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrExistingAccountNotFound
		}
		return 0, fmt.Errorf("can't find existing account: %w", err)
	}
	if err := utils.ValidateAccount(oldAccount, "existing"); err != nil {
		tx.Rollback()
		return 0, err
	}
	var oldCategory models.Category
	if exTr.CategoryID != nil {
		oldCategory, err = s.repo.FindCategoryByID(ctx, tx, *exTr.CategoryID, userID, true)
		if err != nil {
			tx.Rollback()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, ErrExistingCategoryNotFound
			}
			return 0, fmt.Errorf("can't find existing category with given id %w", err)
		}
	}

	// Resolve new account & category
	newAccount, err := s.accRepo.FindAccountByID(ctx, tx, req.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrInvalidAccountID
		}
		return 0, fmt.Errorf("can't find account with given id %w", err)
	}
	if err := utils.ValidateAccount(newAccount, "new"); err != nil {
		tx.Rollback()
		return 0, err
	}
	var newCategory models.Category
	if req.CategoryID != nil {
		newCategory, err = s.repo.FindCategoryByID(ctx, tx, *req.CategoryID, userID, false)
		if err != nil {
			tx.Rollback()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, ErrInvalidCategoryID
			}
			return 0, fmt.Errorf("can't find new category with given id %w", err)
		}
	} else {
		newCategory, err = s.repo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
		if err != nil {
			tx.Rollback()
			return 0, apperr.Wrap(apperr.Internal, "failed to find uncategorized category", err)
		}
	}

	var oldEffect, newEffect decimal.Decimal

	if exTr.Direction == "expense" {
		oldEffect = exTr.Amount.Neg()
	} else {
		oldEffect = exTr.Amount
	}

	if direction == models.TxnDirectionExpense {
		newEffect = req.Amount.Neg()
	} else {
		newEffect = req.Amount
	}

	type balanceChange struct {
		account *models.Account
		delta   decimal.Decimal
	}
	changesToCheck := []balanceChange{{newAccount, newEffect.Sub(oldEffect)}}
	if oldAccount.ID != newAccount.ID {
		changesToCheck = []balanceChange{{oldAccount, oldEffect.Neg()}, {newAccount, newEffect}}
	}

	for _, bc := range changesToCheck {
		if !bc.delta.IsNegative() {
			continue
		}

		resultingBalance := balances[bc.account.ID].Add(bc.delta)
		if utils.AccountBelowLimit(resultingBalance, bc.account) {
			tx.Rollback()
			return 0, utils.AccountLimitError(resultingBalance, bc.account)
		}

		if bc.account.CreditLimit == nil {
			uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, bc.account.ID, userID)
			if err != nil {
				tx.Rollback()
				return 0, err
			}
			if err := utils.CheckGoalAllocation(bc.delta.Neg(), uncategorized, bc.account.AccountType.Classification); err != nil {
				tx.Rollback()
				return 0, err
			}
		}
	}

	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("can't fetch user settings %w", err)
	}

	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	// Block before opening
	openAsOf, err := s.accRepo.GetAccountOpeningAsOf(ctx, tx, newAccount.ID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, sql.ErrNoRows) {
			return 0, apperr.New(apperr.Conflict, "account has no opening balance; set an opening balance first")
		}
		return 0, err
	}

	newDay := utils.LocalMidnightUTC(req.TxnDate, loc)
	oldDay := utils.LocalMidnightUTC(exTr.TxnDate, loc)
	openDay := utils.LocalMidnightUTC(openAsOf, loc)
	todayDay := utils.LocalMidnightUTC(time.Now(), loc)

	if exTr.TransactionType == models.TxnTypeOpening && !newDay.Equal(oldDay) {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation,
			"an opening transaction's date can't be changed here; change the account's opening date instead")
	}

	if newDay.Before(openDay) {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, fmt.Sprintf(
			"transaction date (%s) cannot be before account opening date (%s)",
			newDay.Format("2006-01-02"), openDay.Format("2006-01-02"),
		))
	}

	if newDay.After(todayDay) {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, fmt.Sprintf(
			"transaction date (%s) cannot be in the future (>%s)",
			newDay.Format("2006-01-02"), todayDay.Format("2006-01-02"),
		))
	}

	// Update the transaction
	tr := models.Transaction{
		ID:          exTr.ID,
		UserID:      userID,
		AccountID:   newAccount.ID,
		CategoryID:  &newCategory.ID,
		Direction:   direction,
		Amount:      req.Amount,
		Currency:    exTr.Currency,
		TxnDate:     newDay,
		Description: req.Description,
	}
	txnID, err := s.repo.UpdateTransaction(ctx, tx, tr)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	// Determine the earliest affected date
	earliestDate := oldDay
	if newDay.Before(earliestDate) {
		earliestDate = newDay
	}

	// If account changed, we need to update both accounts
	if oldAccount.ID != newAccount.ID {
		// Update old account from old date forward
		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, oldAccount.ID, oldAccount.Currency, oldDay); err != nil {
			tx.Rollback()
			return 0, err
		}

		// Update new account from new date forward
		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, newAccount.ID, newAccount.Currency, newDay); err != nil {
			tx.Rollback()
			return 0, err
		}
	} else {
		// Same account - update from earliest affected date forward
		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, newAccount.ID, newAccount.Currency, earliestDate); err != nil {
			tx.Rollback()
			return 0, err
		}
	}

	// Commit transaction
	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	// Dispatch transaction activity log
	changes := utils.InitChanges()
	utils.CompareChanges(oldAccount.Name, newAccount.Name, changes, "account")
	utils.CompareChanges(string(exTr.Direction), string(tr.Direction), changes, "type")
	utils.CompareDateChange(&exTr.TxnDate, &tr.TxnDate, changes, "date")
	utils.CompareDecimalChange(&exTr.Amount, &tr.Amount, changes, "amount", 2)
	utils.CompareChanges(exTr.Currency, tr.Currency, changes, "currency")
	utils.CompareChanges(oldCategory.Name, newCategory.Name, changes, "category")
	utils.CompareChanges(utils.SafeString(exTr.Description), utils.SafeString(tr.Description), changes, "description")

	if changes.HasChanges() {
		changes.Stamp("id", strconv.FormatInt(txnID, 10))
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "update",
			Category:    "transaction",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		}); err != nil {
			return 0, err
		}
	}

	return txnID, nil
}

func (s *TransactionService) UpdateCategory(ctx context.Context, userID int64, id int64, req *models.CategoryReq) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	exCat, err := s.repo.FindCategoryByID(ctx, tx, id, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrCategoryNotFound
		}
		return 0, fmt.Errorf("can't find category with given id %w", err)
	}

	cat := models.Category{
		ID:             exCat.ID,
		UserID:         &userID,
		Classification: req.Classification,
		Necessity:      models.NecessityForClassification(req.Classification, req.Necessity, exCat.Necessity),
		DisplayName:    req.DisplayName,
	}

	catID, err := s.repo.UpdateCategory(ctx, tx, cat)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	changes := utils.InitChanges()

	utils.CompareChanges(exCat.DisplayName, cat.DisplayName, changes, "name")
	utils.CompareChanges(exCat.Classification, cat.Classification, changes, "classification")
	utils.CompareChanges(exCat.Necessity.String(), cat.Necessity.String(), changes, "necessity")

	if changes.HasChanges() {
		changes.Stamp("id", strconv.FormatInt(catID, 10))
		err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "update",
			Category:    "category",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		})
		if err != nil {
			return 0, err
		}
	}

	return catID, nil
}

func (s *TransactionService) DeleteTransaction(ctx context.Context, userID int64, id int64) error {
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

	accountIDs, err := s.repo.FindTransactionAccountIDs(ctx, tx, userID, id)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Load the transaction + relations
	tr, err := s.repo.FindTransactionByID(ctx, tx, id, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTransactionNotFound
		}
		return fmt.Errorf("can't find transaction with given id %w", err)
	}
	if _, locked := balances[tr.AccountID]; !locked {
		tx.Rollback()
		return ErrTransactionChanged
	}
	if !tr.TransactionType.IsUserDeletable() {
		tx.Rollback()
		return apperr.New(apperr.Conflict, fmt.Sprintf("can't delete a %s transaction", tr.TransactionType))
	}

	account, err := s.accRepo.FindAccountByID(ctx, tx, tr.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("can't find account with given id %w", err)
	}
	if err := utils.ValidateAccount(account, ""); err != nil {
		tx.Rollback()
		return err
	}

	// If deleting an income, balance will go down
	if tr.Direction == "income" {
		resultingBalance := balances[account.ID].Sub(tr.Amount)
		if utils.AccountBelowLimit(resultingBalance, account) {
			tx.Rollback()
			return utils.AccountLimitError(resultingBalance, account)
		}

		if account.CreditLimit == nil {
			uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, account.ID, userID)
			if err != nil {
				tx.Rollback()
				return err
			}
			if err := utils.CheckGoalAllocation(tr.Amount, uncategorized, account.AccountType.Classification); err != nil {
				tx.Rollback()
				return err
			}
		}
	}

	// Delete transaction
	if err := s.repo.DeleteTransaction(ctx, tx, tr.ID, userID); err != nil {
		tx.Rollback()
		return err
	}

	var category models.Category
	if tr.CategoryID != nil {
		cat, err := s.repo.FindCategoryByID(ctx, tx, *tr.CategoryID, userID, true)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("can't find category with given id %w", err)
		}
		category = cat
	}

	// The row is gone from the ledger, so the rebuild alone reverses it.
	from := tr.TxnDate.UTC().Truncate(24 * time.Hour)
	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, account.ID, account.Currency, from); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Dispatch transaction activity log
	changes := utils.InitChanges()

	utils.CompareChanges("", strconv.FormatInt(tr.ID, 10), changes, "id")
	utils.CompareChanges(account.Name, "", changes, "account")
	utils.CompareChanges(string(tr.Direction), "", changes, "type")
	utils.CompareDateChange(&tr.TxnDate, nil, changes, "date")
	utils.CompareDecimalChange(&tr.Amount, nil, changes, "amount", 2)
	utils.CompareChanges(tr.Currency, "", changes, "currency")
	utils.CompareChanges(utils.SafeString(&category.Name), "", changes, "category")
	utils.CompareChanges(utils.SafeString(tr.Description), "", changes, "description")

	if !changes.IsEmpty() {
		err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "delete",
			Category:    "transaction",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *TransactionService) BulkOperateTransactions(ctx context.Context, userID int64, req *models.BulkTransactionReq) (*models.BulkTransactionResult, error) {
	if len(req.IDs) == 0 {
		return nil, apperr.New(apperr.Validation, "no transactions selected")
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	accountIDs, err := s.repo.FindTransactionAccountIDs(ctx, tx, userID, req.IDs...)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	records, err := s.repo.FindTransactionsByIDs(ctx, tx, req.IDs, userID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if len(records) == 0 {
		tx.Rollback()
		return nil, ErrTransactionNotFound
	}
	for _, r := range records {
		if _, locked := balances[r.AccountID]; !locked {
			tx.Rollback()
			return nil, ErrTransactionChanged
		}
	}

	switch req.Action {
	case models.BulkActionSetCategory:
		return s.bulkSetCategory(ctx, tx, userID, records, req.CategoryID, balances)
	case models.BulkActionSetDescription:
		return s.bulkSetDescription(ctx, tx, userID, records, req.Description)
	case models.BulkActionDelete:
		return s.bulkDelete(ctx, tx, userID, records, balances)
	default:
		tx.Rollback()
		return nil, apperr.New(apperr.Validation, fmt.Sprintf("unknown bulk action: %s", req.Action))
	}
}

func (s *TransactionService) bulkSetCategory(ctx context.Context, tx *gorm.DB, userID int64, records []models.Transaction, categoryID *int64, balances map[int64]decimal.Decimal) (*models.BulkTransactionResult, error) {
	if categoryID == nil {
		tx.Rollback()
		return nil, apperr.New(apperr.Validation, "a category is required")
	}

	cat, err := s.repo.FindCategoryByID(ctx, tx, *categoryID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCategoryID
		}
		return nil, err
	}

	eligible, skipped := utils.PartitionBulkTransactions(records, models.TransactionType.IsBulkFieldEditable)
	if len(eligible) == 0 {
		tx.Rollback()
		return nil, apperr.New(apperr.Validation, "none of the selected transactions can be re-categorized")
	}
	ids := utils.TransactionIDs(eligible)

	targetDir, hasDir := models.DirectionForClassification(cat.Classification)

	// No direction to enforce: a plain category update, no balance effect.
	if !hasDir {
		updated, err := s.repo.BulkSetTransactionCategoryByIDs(ctx, tx, ids, cat.ID, userID)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := tx.Commit().Error; err != nil {
			return nil, err
		}

		changes := utils.InitChanges()
		utils.CompareChanges("", strconv.FormatInt(cat.ID, 10), changes, "category_id")
		utils.CompareChanges("", strconv.FormatInt(updated, 10), changes, "count")
		s.logBulkTransactionEvent(ctx, userID, "bulk_categorize", changes)

		return &models.BulkTransactionResult{Processed: updated, Skipped: int64(skipped)}, nil
	}

	// Direction overwrite: aggregate the balance net-change per account for the
	// rows that actually flip, then guard each before applying anything.
	type accountFlip struct {
		account   *models.Account
		netChange decimal.Decimal
		earliest  time.Time
	}
	byAccount := make(map[int64]*accountFlip)
	for i := range eligible {
		tr := eligible[i]
		if tr.Direction == targetDir {
			continue
		}
		agg, ok := byAccount[tr.AccountID]
		if !ok {
			agg = &accountFlip{netChange: decimal.Zero, earliest: tr.TxnDate}
			byAccount[tr.AccountID] = agg
		}
		if tr.TxnDate.Before(agg.earliest) {
			agg.earliest = tr.TxnDate
		}
		delta := utils.DirectionEffect(targetDir, tr.Amount).Sub(utils.DirectionEffect(tr.Direction, tr.Amount))
		agg.netChange = agg.netChange.Add(delta)
	}

	for accountID, agg := range byAccount {
		account, err := s.accRepo.FindAccountByID(ctx, tx, accountID, userID, false)
		if err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("can't find account with given id %w", err)
		}
		if err := utils.ValidateAccount(account, ""); err != nil {
			tx.Rollback()
			return nil, err
		}
		agg.account = account

		if agg.netChange.IsNegative() {
			resultingBalance := balances[account.ID].Add(agg.netChange)
			if utils.AccountBelowLimit(resultingBalance, account) {
				tx.Rollback()
				return nil, utils.AccountLimitError(resultingBalance, account)
			}
			if account.CreditLimit == nil {
				uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, account.ID, userID)
				if err != nil {
					tx.Rollback()
					return nil, err
				}
				if err := utils.CheckGoalAllocation(agg.netChange.Neg(), uncategorized, account.AccountType.Classification); err != nil {
					tx.Rollback()
					return nil, err
				}
			}
		}
	}

	updated, err := s.repo.BulkSetTransactionCategoryDirectionByIDs(ctx, tx, ids, cat.ID, targetDir, userID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	for _, agg := range byAccount {
		from := agg.earliest.UTC().Truncate(24 * time.Hour)
		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, agg.account.ID, agg.account.Currency, from); err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(cat.ID, 10), changes, "category_id")
	utils.CompareChanges("", string(targetDir), changes, "direction")
	utils.CompareChanges("", strconv.FormatInt(updated, 10), changes, "count")
	s.logBulkTransactionEvent(ctx, userID, "bulk_categorize", changes)

	return &models.BulkTransactionResult{Processed: updated, Skipped: int64(skipped)}, nil
}

func (s *TransactionService) bulkSetDescription(ctx context.Context, tx *gorm.DB, userID int64, records []models.Transaction, description *string) (*models.BulkTransactionResult, error) {
	if description == nil || strings.TrimSpace(*description) == "" {
		tx.Rollback()
		return nil, apperr.New(apperr.Validation, "a description is required")
	}

	eligible, skipped := utils.PartitionBulkTransactions(records, models.TransactionType.IsBulkFieldEditable)
	if len(eligible) == 0 {
		tx.Rollback()
		return nil, apperr.New(apperr.Validation, "none of the selected transactions can be edited")
	}

	updated, err := s.repo.BulkSetTransactionDescriptionByIDs(ctx, tx, utils.TransactionIDs(eligible), description, userID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", utils.SafeString(description), changes, "description")
	utils.CompareChanges("", strconv.FormatInt(updated, 10), changes, "count")
	s.logBulkTransactionEvent(ctx, userID, "bulk_describe", changes)

	return &models.BulkTransactionResult{Processed: updated, Skipped: int64(skipped)}, nil
}

func (s *TransactionService) bulkDelete(ctx context.Context, tx *gorm.DB, userID int64, records []models.Transaction, balances map[int64]decimal.Decimal) (*models.BulkTransactionResult, error) {
	eligible, skipped := utils.PartitionBulkTransactions(records, models.TransactionType.IsBulkDeletable)
	if len(eligible) == 0 {
		tx.Rollback()
		return nil, apperr.New(apperr.Validation, "none of the selected transactions can be deleted")
	}
	ids := utils.TransactionIDs(eligible)

	// Income deletions lower a balance, so guards and the rebuild run once per
	// account over the aggregate change.
	type accountDeletion struct {
		incomeSum decimal.Decimal
		earliest  time.Time
	}
	byAccount := make(map[int64]*accountDeletion)
	for i := range eligible {
		tr := eligible[i]

		agg, ok := byAccount[tr.AccountID]
		if !ok {
			agg = &accountDeletion{incomeSum: decimal.Zero, earliest: tr.TxnDate}
			byAccount[tr.AccountID] = agg
		}
		if tr.TxnDate.Before(agg.earliest) {
			agg.earliest = tr.TxnDate
		}
		if tr.Direction == models.TxnDirectionIncome {
			agg.incomeSum = agg.incomeSum.Add(tr.Amount)
		}
	}

	for accountID, agg := range byAccount {
		account, err := s.accRepo.FindAccountByID(ctx, tx, accountID, userID, false)
		if err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("can't find account with given id %w", err)
		}
		if err := utils.ValidateAccount(account, ""); err != nil {
			tx.Rollback()
			return nil, err
		}

		if agg.incomeSum.IsPositive() {
			resultingBalance := balances[account.ID].Sub(agg.incomeSum)
			if utils.AccountBelowLimit(resultingBalance, account) {
				tx.Rollback()
				return nil, utils.AccountLimitError(resultingBalance, account)
			}

			if account.CreditLimit == nil {
				uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, account.ID, userID)
				if err != nil {
					tx.Rollback()
					return nil, err
				}
				if err := utils.CheckGoalAllocation(agg.incomeSum, uncategorized, account.AccountType.Classification); err != nil {
					tx.Rollback()
					return nil, err
				}
			}
		}
	}

	deleted, err := s.repo.BulkDeleteTransactionsByIDs(ctx, tx, ids, userID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	for accountID, agg := range byAccount {
		account, err := s.accRepo.FindAccountByID(ctx, tx, accountID, userID, false)
		if err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("can't find account with given id %w", err)
		}
		from := agg.earliest.UTC().Truncate(24 * time.Hour)
		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, account.ID, account.Currency, from); err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(deleted, 10), changes, "count")
	utils.CompareChanges("", utils.JoinInt64s(ids, ","), changes, "ids")
	s.logBulkTransactionEvent(ctx, userID, "bulk_delete", changes)

	return &models.BulkTransactionResult{Processed: deleted, Skipped: int64(skipped)}, nil
}

func (s *TransactionService) BulkInsertTransactions(ctx context.Context, userID int64, req *models.BulkInsertTransactionReq) (*models.BulkTransactionResult, error) {
	if len(req.Rows) == 0 {
		return nil, apperr.New(apperr.Validation, "no transactions to insert")
	}

	directions := make([]models.TransactionDirection, len(req.Rows))
	keys := make([]string, 0, len(req.Rows))
	hasExpense := false
	for i, row := range req.Rows {
		direction := models.TransactionDirection(strings.ToLower(string(row.Direction)))
		if !direction.IsValid() {
			return nil, apperr.New(apperr.Validation, fmt.Sprintf("row %d: direction must be income or expense, got %q", i+1, row.Direction))
		}
		if !row.Amount.IsPositive() {
			return nil, apperr.New(apperr.Validation, fmt.Sprintf("row %d: amount must be greater than zero", i+1))
		}
		directions[i] = direction
		hasExpense = hasExpense || direction == models.TxnDirectionExpense
		if row.IdempotencyKey != nil && *row.IdempotencyKey != "" {
			if slices.Contains(keys, *row.IdempotencyKey) {
				return nil, apperr.New(apperr.Validation, fmt.Sprintf("row %d: duplicate idempotency key", i+1))
			}
			keys = append(keys, *row.IdempotencyKey)
		}
	}

	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return nil, fmt.Errorf("can't fetch user settings %w", err)
	}
	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	txDay := utils.LocalMidnightUTC(req.TxnDate, loc)
	todayDay := utils.LocalMidnightUTC(time.Now(), loc)
	if txDay.After(todayDay) {
		return nil, apperr.New(apperr.Validation, fmt.Sprintf(
			"transaction date (%s) cannot be in the future (>%s)",
			txDay.Format("2006-01-02"), todayDay.Format("2006-01-02"),
		))
	}

	categories, err := s.repo.FindAllCategories(ctx, nil, userID, false)
	if err != nil {
		return nil, err
	}
	categoryByID := make(map[int64]models.Category, len(categories))
	for _, c := range categories {
		categoryByID[c.ID] = c
	}

	rules, err := s.rulesRepo.FindRules(ctx, nil, userID, true)
	if err != nil {
		return nil, err
	}

	rowCategories := make([]models.Category, len(req.Rows))
	needsFallback := false
	for i, row := range req.Rows {
		if row.CategoryID != nil {
			category, ok := categoryByID[*row.CategoryID]
			if !ok {
				return nil, utils.BulkRowError(i+1, ErrInvalidCategoryID)
			}
			rowCategories[i] = category
		}
		if rowCategories[i].ID == 0 || rowCategories[i].Classification == "uncategorized" {
			for _, id := range utils.MatchingRuleCategories(rules, utils.SafeString(row.Description), row.Amount, directions[i]) {
				if category, ok := categoryByID[id]; ok {
					rowCategories[i] = category
					break
				}
			}
		}
		needsFallback = needsFallback || rowCategories[i].ID == 0
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, req.AccountID)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	account, err := s.accRepo.FindAccountByID(ctx, tx, req.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidAccountID
		}
		return nil, err
	}
	if err := utils.ValidateAccount(account, ""); err != nil {
		tx.Rollback()
		return nil, err
	}

	openAsOf, err := s.accRepo.GetAccountOpeningAsOf(ctx, tx, account.ID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, sql.ErrNoRows) {
			return nil, apperr.New(apperr.Conflict, "account has no opening balance; set an opening balance first")
		}
		return nil, err
	}
	openDay := utils.LocalMidnightUTC(openAsOf, loc)
	if txDay.Before(openDay) {
		tx.Rollback()
		return nil, apperr.New(apperr.Validation, fmt.Sprintf(
			"transaction date (%s) cannot be before account opening date (%s)",
			txDay.Format("2006-01-02"), openDay.Format("2006-01-02"),
		))
	}

	// Read under the balance lock, so a concurrent retry of this batch sees the rows the first one committed.
	recorded, err := s.repo.FindRecordedIdempotencyKeys(ctx, tx, userID, keys)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	alreadyRecorded := make(map[string]bool, len(recorded))
	for _, key := range recorded {
		alreadyRecorded[key] = true
	}

	checkGoals := hasExpense && account.CreditLimit == nil
	var uncategorized decimal.Decimal
	if checkGoals {
		uncategorized, err = s.savingsRepo.GetUncategorizedBalance(ctx, tx, account.ID, userID)
		if err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	var fallback models.Category
	if needsFallback {
		fallback, err = s.repo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
		if err != nil {
			tx.Rollback()
			return nil, fmt.Errorf("can't find default category %w", err)
		}
	}

	running := balances[account.ID]
	records := make([]models.Transaction, 0, len(req.Rows))
	var skipped int64
	for i, row := range req.Rows {
		if row.IdempotencyKey != nil && alreadyRecorded[*row.IdempotencyKey] {
			skipped++
			continue
		}

		effect := utils.DirectionEffect(directions[i], row.Amount)
		if directions[i] == models.TxnDirectionExpense {
			resultingBalance := running.Add(effect)
			if utils.AccountBelowLimit(resultingBalance, account) {
				tx.Rollback()
				return nil, utils.BulkRowError(i+1, utils.AccountLimitError(resultingBalance, account))
			}
			if checkGoals {
				if err := utils.CheckGoalAllocation(row.Amount, uncategorized, account.AccountType.Classification); err != nil {
					tx.Rollback()
					return nil, utils.BulkRowError(i+1, err)
				}
			}
		}
		running = running.Add(effect)
		uncategorized = uncategorized.Add(effect)

		category := rowCategories[i]
		if category.ID == 0 {
			category = fallback
		}
		records = append(records, models.Transaction{
			UserID:         userID,
			AccountID:      account.ID,
			CategoryID:     &category.ID,
			Direction:      directions[i],
			Amount:         row.Amount,
			Currency:       account.Currency,
			TxnDate:        txDay,
			Description:    row.Description,
			IdempotencyKey: row.IdempotencyKey,
		})
	}

	if len(records) == 0 {
		tx.Rollback()
		return &models.BulkTransactionResult{Skipped: skipped}, nil
	}

	if err := s.repo.InsertTransactionsBatch(ctx, tx, records, len(records)); err != nil {
		tx.Rollback()
		if utils.IsUniqueViolation(err) {
			return nil, apperr.Wrap(apperr.Conflict, "some of these transactions were already recorded, reload and try again", err)
		}
		return nil, err
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, account.ID, account.Currency, txDay.UTC().Truncate(24*time.Hour)); err != nil {
		tx.Rollback()
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	ids := utils.TransactionIDs(records)
	changes := utils.InitChanges()
	utils.CompareChanges("", account.Name, changes, "account")
	utils.CompareChanges("", strconv.Itoa(len(ids)), changes, "count")
	utils.CompareChanges("", utils.JoinInt64s(ids, ","), changes, "ids")
	s.logBulkTransactionEvent(ctx, userID, "bulk_create", changes)

	return &models.BulkTransactionResult{Processed: int64(len(records)), Skipped: skipped}, nil
}

func (s *TransactionService) logBulkTransactionEvent(ctx context.Context, userID int64, event string, changes *utils.Changes) {
	if changes.IsEmpty() {
		return
	}
	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       event,
		Category:    "transaction",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		s.logger.Error("bulk transaction activity log failed",
			zap.Error(err), zap.Int64("user_id", userID), zap.String("event", event))
	}
}

func (s *TransactionService) UpdateTransfer(ctx context.Context, userID int64, id int64, req *models.UpdateTransferReq) error {
	if !req.Amount.IsPositive() {
		return apperr.New(apperr.Validation, "amount must be greater than zero")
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

	transfer, err := s.repo.FindTransferByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTransferNotFound
		}
		return fmt.Errorf("can't find transfer: %w", err)
	}

	accountIDs, err := s.repo.FindTransactionAccountIDs(ctx, tx, userID, transfer.TransactionInflowID, transfer.TransactionOutflowID)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	inflow, err := s.repo.FindTransactionByID(ctx, tx, transfer.TransactionInflowID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInflowTransactionNotFound
		}
		return fmt.Errorf("can't find inflow transaction: %w", err)
	}

	outflow, err := s.repo.FindTransactionByID(ctx, tx, transfer.TransactionOutflowID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOutflowTransactionNotFound
		}
		return fmt.Errorf("can't find outflow transaction: %w", err)
	}

	_, inflowLocked := balances[inflow.AccountID]
	_, outflowLocked := balances[outflow.AccountID]
	if !inflowLocked || !outflowLocked {
		tx.Rollback()
		return ErrTransactionChanged
	}

	fromAcc, err := s.accRepo.FindAccountByID(ctx, tx, outflow.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidSourceAccountID
		}
		return fmt.Errorf("can't find source account: %w", err)
	}

	toAcc, err := s.accRepo.FindAccountByID(ctx, tx, inflow.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidDestinationAccountID
		}
		return fmt.Errorf("can't find destination account: %w", err)
	}

	if err := utils.ValidateAccount(fromAcc, "source"); err != nil {
		tx.Rollback()
		return err
	}
	if err := utils.ValidateAccount(toAcc, "destination"); err != nil {
		tx.Rollback()
		return err
	}

	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("can't fetch user settings: %w", err)
	}
	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	oldDate := outflow.TxnDate
	oldAmount := outflow.Amount
	newDate := utils.LocalMidnightUTC(req.CreatedAt, loc)

	// Sufficient funds check: only when the outflow increases
	netChange := req.Amount.Sub(oldAmount)
	if netChange.GreaterThan(decimal.Zero) && fromAcc.AccountType.Classification == "asset" {
		resultingBalance := balances[fromAcc.ID].Sub(netChange)
		if utils.AccountBelowLimit(resultingBalance, fromAcc) {
			tx.Rollback()
			return utils.AccountLimitError(resultingBalance, fromAcc)
		}

		if fromAcc.CreditLimit == nil {
			uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, fromAcc.ID, userID)
			if err != nil {
				tx.Rollback()
				return err
			}
			if err := utils.CheckGoalAllocation(netChange, uncategorized, fromAcc.AccountType.Classification); err != nil {
				tx.Rollback()
				return err
			}
		}
	}

	// Update transfer record
	if err := s.repo.UpdateTransferRecord(ctx, tx, transfer.ID, req.Amount, req.Notes, req.CreatedAt); err != nil {
		tx.Rollback()
		return err
	}

	// Update both transactions
	outflow.Amount = req.Amount
	outflow.TxnDate = newDate
	outflow.Description = req.Notes
	if _, err := s.repo.UpdateTransaction(ctx, tx, outflow); err != nil {
		tx.Rollback()
		return err
	}

	inflow.Amount = req.Amount
	inflow.TxnDate = newDate
	inflow.Description = req.Notes
	if _, err := s.repo.UpdateTransaction(ctx, tx, inflow); err != nil {
		tx.Rollback()
		return err
	}

	// Recalculate snapshots from the earliest affected date
	recalcFrom := oldDate
	if newDate.Before(oldDate) {
		recalcFrom = newDate
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, fromAcc.ID, fromAcc.Currency, recalcFrom); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, toAcc.ID, toAcc.Currency, recalcFrom); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Capture old values for audit log
	oldNotesStr := ""
	if transfer.Notes != nil {
		oldNotesStr = *transfer.Notes
	}
	newNotesStr := ""
	if req.Notes != nil {
		newNotesStr = *req.Notes
	}

	changes := utils.InitChanges()
	utils.CompareChanges(oldAmount.StringFixed(2), req.Amount.StringFixed(2), changes, "amount")
	utils.CompareChanges(oldDate.UTC().Format(time.RFC3339), newDate.UTC().Format(time.RFC3339), changes, "date")
	utils.CompareChanges(oldNotesStr, newNotesStr, changes, "notes")
	changes.Stamp("id", strconv.FormatInt(transfer.ID, 10))

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:    "update",
		Category: "transfer",
		Payload:  changes,
		Causer:   &userID,
	}); err != nil {
		return err
	}

	return nil
}

func (s *TransactionService) DeleteTransfer(ctx context.Context, userID int64, id int64) error {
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

	// Load the transfer
	transfer, err := s.repo.FindTransferByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTransferNotFound
		}
		return fmt.Errorf("can't find transfer with given id %w", err)
	}

	accountIDs, err := s.repo.FindTransactionAccountIDs(ctx, tx, userID, transfer.TransactionInflowID, transfer.TransactionOutflowID)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Load associated transactions
	inflow, err := s.repo.FindTransactionByID(ctx, tx, transfer.TransactionInflowID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInflowTransactionNotFound
		}
		return fmt.Errorf("can't find inflow transaction with given id %w", err)
	}

	outflow, err := s.repo.FindTransactionByID(ctx, tx, transfer.TransactionOutflowID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrOutflowTransactionNotFound
		}
		return fmt.Errorf("can't find outflow transaction with given id %w", err)
	}

	_, inflowLocked := balances[inflow.AccountID]
	_, outflowLocked := balances[outflow.AccountID]
	if !inflowLocked || !outflowLocked {
		tx.Rollback()
		return ErrTransactionChanged
	}

	// Load accounts
	fromAcc, err := s.accRepo.FindAccountByID(ctx, tx, outflow.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidSourceAccountID
		}
		return fmt.Errorf("can't find source account %w", err)
	}
	toAcc, err := s.accRepo.FindAccountByID(ctx, tx, inflow.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidDestinationAccountID
		}
		return fmt.Errorf("can't find destination account %w", err)
	}

	if err := utils.ValidateAccount(fromAcc, "source"); err != nil {
		tx.Rollback()
		return err
	}
	if err := utils.ValidateAccount(toAcc, "destination"); err != nil {
		tx.Rollback()
		return err
	}

	// Check if removing from destination would violate investment constraint
	resultingBalance := balances[toAcc.ID].Sub(inflow.Amount)
	if utils.AccountBelowLimit(resultingBalance, toAcc) {
		tx.Rollback()
		return utils.AccountLimitError(resultingBalance, toAcc)
	}

	// Delete transfer
	if err := s.repo.DeleteTransfer(ctx, tx, transfer.ID, userID); err != nil {
		tx.Rollback()
		return err
	}

	// Delete transactions
	if err := s.repo.DeleteTransaction(ctx, tx, inflow.ID, userID); err != nil {
		tx.Rollback()
		return err
	}
	if err := s.repo.DeleteTransaction(ctx, tx, outflow.ID, userID); err != nil {
		tx.Rollback()
		return err
	}

	// Both legs are gone from the ledger, so the rebuild alone reverses them.
	from := outflow.TxnDate.UTC().Truncate(24 * time.Hour)

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, fromAcc.ID, fromAcc.Currency, from); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, toAcc.ID, toAcc.Currency, from); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Log synthetic transfer deletion
	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(transfer.ID, 10), changes, "id")
	utils.CompareChanges(fromAcc.Name, "", changes, "from")
	utils.CompareChanges(toAcc.Name, "", changes, "to")
	utils.CompareChanges(transfer.Amount.StringFixed(2), "", changes, "amount")
	utils.CompareChanges(transfer.Currency, "", changes, "currency")
	utils.CompareChanges(utils.SafeString(transfer.Notes), "", changes, "description")

	if !changes.IsEmpty() {
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "delete",
			Category:    "transfer",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *TransactionService) DeleteCategory(ctx context.Context, userID int64, id int64) error {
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

	cat, err := s.repo.FindCategoryByID(ctx, tx, id, userID, true)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCategoryNotFound
		}
		return fmt.Errorf("can't find category with given id: %w", err)
	}

	// Check if category is part of any group
	inGroup, err := s.repo.IsCategoryInGroup(ctx, tx, id)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("failed to check category group membership: %w", err)
	}
	if inGroup {
		tx.Rollback()
		return apperr.New(apperr.Conflict, "cannot delete category: it is part of one or more category groups")
	}

	alreadySoftDeleted := cat.DeletedAt != nil
	var deleteType string

	switch {
	case !alreadySoftDeleted:
		// Archive first
		if err := s.repo.ArchiveCategory(ctx, tx, cat.ID, userID); err != nil {
			tx.Rollback()
			return err
		}
		deleteType = "soft"

	case !cat.IsDefault && alreadySoftDeleted:
		// Non-default category, already archived -> try permanent delete
		cnt, err := s.repo.CountActiveTransactionsForCategory(ctx, tx, userID, cat.ID)
		if err != nil {
			tx.Rollback()
			return err
		}
		if cnt > 0 {
			tx.Rollback()
			return apperr.New(apperr.Conflict, fmt.Sprintf("cannot permanently delete category: %d active transactions still reference it", cnt))
		}
		if err := s.repo.DeleteCategory(ctx, tx, cat.ID, userID); err != nil {
			tx.Rollback()
			return err
		}
		deleteType = "hard"
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(cat.ID, 10), changes, "id")
	utils.CompareChanges(deleteType, "", changes, "delete_type")
	utils.CompareChanges(cat.DisplayName, "", changes, "name")
	utils.CompareChanges(cat.Classification, "", changes, "classification")

	if !changes.IsEmpty() {
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "delete",
			Category:    "category",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *TransactionService) RestoreTransaction(ctx context.Context, userID int64, id int64) error {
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

	accountIDs, err := s.repo.FindTransactionAccountIDs(ctx, tx, userID, id)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Load the transaction
	tr, err := s.repo.FindTransactionByID(ctx, tx, id, userID, true)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTransactionNotFound
		}
		return fmt.Errorf("can't find inflow transaction with given id %w", err)
	}
	if _, locked := balances[tr.AccountID]; !locked {
		tx.Rollback()
		return ErrTransactionChanged
	}
	if tr.DeletedAt == nil {
		tx.Rollback()
		return apperr.New(apperr.Conflict, "transaction is not deleted")
	}
	if !tr.TransactionType.IsUserDeletable() {
		tx.Rollback()
		return apperr.New(apperr.Conflict, fmt.Sprintf("can't restore a %s transaction", tr.TransactionType))
	}

	// Load account
	acc, err := s.accRepo.FindAccountByID(ctx, tx, tr.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvalidAccountID
		}
		return fmt.Errorf("can't find account for transaction %w", err)
	}
	if err := utils.ValidateAccount(acc, ""); err != nil {
		tx.Rollback()
		return err
	}

	// If restoring an expense, balance will go down
	if tr.Direction == "expense" {
		resultingBalance := balances[acc.ID].Sub(tr.Amount)
		if utils.AccountBelowLimit(resultingBalance, acc) {
			tx.Rollback()
			return utils.AccountLimitError(resultingBalance, acc)
		}
	}

	// Unmark as soft deleted
	if err := s.repo.RestoreTransaction(ctx, tx, tr.ID, userID); err != nil {
		tx.Rollback()
		return err
	}

	// The row counts again, so the rebuild re-applies its cash effect. It has to
	// run after the restore, or the recompute still reads the row as deleted.
	from := tr.TxnDate.UTC().Truncate(24 * time.Hour)
	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, acc.ID, acc.Currency, from); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Log
	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(tr.ID, 10), changes, "id")
	utils.CompareChanges("", acc.Name, changes, "account")
	utils.CompareChanges("", tr.Amount.StringFixed(2), changes, "amount")
	utils.CompareChanges("", tr.Currency, changes, "currency")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "restore",
		Category:    "transaction",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return err
	}

	return nil
}

func (s *TransactionService) QueueCategoryMerge(ctx context.Context, userID, sourceID, destinationID int64) error {
	src, dst, err := s.resolveCategoryMerge(ctx, nil, userID, sourceID, destinationID)
	if err != nil {
		return err
	}

	return s.jobDispatcher.Dispatch(ctx, jobqueue.MergeCategoriesArgs{
		UserID:                        userID,
		InternalSourceCategoryID:      src.ID,
		InternalDestinationCategoryID: dst.ID,
		SourceCategory:                src.DisplayName,
		DestinationCategory:           dst.DisplayName,
	})
}

func (s *TransactionService) MergeCategories(ctx context.Context, userID, sourceID, destinationID int64) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	src, _, err := s.resolveCategoryMerge(ctx, tx, userID, sourceID, destinationID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	moved, err := s.repo.BulkUpdateTransactionCategoryID(ctx, tx, sourceID, destinationID, userID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := s.repo.BulkUpdateTemplateCategoryID(ctx, tx, sourceID, destinationID, userID); err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := s.repo.ArchiveCategory(ctx, tx, sourceID, userID); err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(strconv.FormatInt(sourceID, 10), strconv.FormatInt(destinationID, 10), changes, "category_id")
	utils.CompareChanges(src.DisplayName, "", changes, "name")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "merge",
		Category:    "category",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		s.logger.Error("category merge activity log failed",
			zap.Error(err), zap.Int64("user_id", userID), zap.Int64("source_id", sourceID), zap.Int64("destination_id", destinationID))
	}

	return moved, nil
}

func (s *TransactionService) resolveCategoryMerge(ctx context.Context, tx *gorm.DB, userID, sourceID, destinationID int64) (models.Category, models.Category, error) {
	if sourceID == destinationID {
		return models.Category{}, models.Category{}, apperr.New(apperr.Validation, "source and destination categories must be different")
	}

	src, err := s.repo.FindCategoryByID(ctx, tx, sourceID, userID, false)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.Category{}, models.Category{}, apperr.New(apperr.Validation, "source category not found")
		}
		return models.Category{}, models.Category{}, fmt.Errorf("source category not found: %w", err)
	}

	dst, err := s.repo.FindCategoryByID(ctx, tx, destinationID, userID, false)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.Category{}, models.Category{}, apperr.New(apperr.Validation, "destination category not found")
		}
		return models.Category{}, models.Category{}, fmt.Errorf("destination category not found: %w", err)
	}

	if src.Classification != dst.Classification {
		return models.Category{}, models.Category{}, apperr.New(apperr.Validation, fmt.Sprintf("categories must share a classification: %s cannot merge into %s", src.Classification, dst.Classification))
	}

	inGroup, err := s.repo.IsCategoryInGroup(ctx, tx, sourceID)
	if err != nil {
		return models.Category{}, models.Category{}, err
	}
	if inGroup {
		return models.Category{}, models.Category{}, apperr.New(apperr.Validation, "cannot merge category: it is part of one or more category groups")
	}

	return src, dst, nil
}

func (s *TransactionService) RestoreCategory(ctx context.Context, userID int64, id int64) error {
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

	// Load the record
	cat, err := s.repo.FindCategoryByID(ctx, tx, id, userID, true)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCategoryNotFound
		}
		return fmt.Errorf("can't find existing category with given id %w", err)
	}
	if cat.DeletedAt == nil {
		tx.Rollback()
		return apperr.New(apperr.Conflict, "category is not deleted")
	}

	// Unmark as soft deleted
	if err := s.repo.RestoreCategory(ctx, tx, cat.ID, userID); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Log
	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(cat.ID, 10), changes, "id")
	utils.CompareChanges("", cat.DisplayName, changes, "name")
	utils.CompareChanges("", cat.Classification, changes, "classification")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "restore",
		Category:    "category",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return err
	}

	return nil
}

func (s *TransactionService) RestoreCategoryName(ctx context.Context, userID int64, id int64) error {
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

	// Load the record
	cat, err := s.repo.FindCategoryByID(ctx, tx, id, userID, true)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCategoryNotFound
		}
		return fmt.Errorf("can't find existing category with given id %w", err)
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(cat.ID, 10), changes, "id")
	utils.CompareChanges(utils.NormalizeName(cat.DisplayName), cat.Name, changes, "name")

	if err := s.repo.RestoreCategoryName(ctx, tx, cat.ID, userID, cat.Name); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "restore",
		Category:    "category",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return err
	}

	return nil
}

func (s *TransactionService) FetchTransactionTemplatesPaginated(ctx context.Context, userID int64, p utils.PaginationParams, templateType string, includeInactive bool) ([]models.TransactionTemplate, *utils.Paginator, error) {
	ks, err := utils.NewKeyset(models.TransactionTemplateSort, p)
	if err != nil {
		return nil, nil, err
	}

	totalRecords, err := s.repo.CountTransactionTemplates(ctx, nil, userID, !includeInactive, templateType)
	if err != nil {
		return nil, nil, err
	}

	records, err := s.repo.FindTransactionTemplates(ctx, nil, userID, ks, !includeInactive, templateType)
	if err != nil {
		return nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.TransactionTemplateSort, totalRecords)
	now := time.Now().UTC()
	for i := range records {
		records[i].State = utils.TemplateStateAt(&records[i], now)
	}
	return records, paginator, nil
}

func (s *TransactionService) FetchTransactionTemplateByID(ctx context.Context, userID int64, id int64) (*models.TransactionTemplate, error) {
	record, err := s.repo.FindTransactionTemplateByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTemplateNotFound
		}
		return nil, err
	}
	record.State = utils.TemplateStateAt(&record, time.Now().UTC())

	return &record, nil
}

func (s *TransactionService) InsertTransactionTemplate(ctx context.Context, userID int64, req *models.TransactionTemplateReq) (int64, error) {
	if !req.Amount.IsPositive() {
		return 0, apperr.New(apperr.Validation, "amount must be greater than zero")
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	account, err := s.accRepo.FindAccountByID(ctx, tx, req.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrInvalidAccountID
		}
		return 0, fmt.Errorf("can't find account with given id %w", err)
	}
	if err := utils.ValidateAccount(account, ""); err != nil {
		tx.Rollback()
		return 0, err
	}

	templateType := strings.ToLower(req.TemplateType)
	if templateType != "transaction" && templateType != "transfer" {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, "invalid template type: "+templateType)
	}

	var categoryID *int64
	if templateType == "transaction" {
		if req.CategoryID != nil {
			cat, err := s.repo.FindCategoryByID(ctx, tx, *req.CategoryID, userID, false)
			if err != nil {
				tx.Rollback()
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return 0, ErrInvalidCategoryID
				}
				return 0, fmt.Errorf("can't find category with given id %w", err)
			}
			categoryID = &cat.ID
		}
		if req.Direction == nil {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, "direction is required for transaction templates")
		}
	}

	var toAccountID *int64
	if templateType == "transfer" {
		if account.AccountType.Subtype != "checking" {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, "transfer templates can only originate from a checking account")
		}
		if req.ToAccountID == nil {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, "to_account_id is required for transfer templates")
		}
		toAcc, err := s.accRepo.FindAccountByID(ctx, tx, *req.ToAccountID, userID, false)
		if err != nil {
			tx.Rollback()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, ErrInvalidDestinationAccountID
			}
			return 0, fmt.Errorf("can't find destination account with given id %w", err)
		}
		if err := utils.ValidateAccount(toAcc, "destination"); err != nil {
			tx.Rollback()
			return 0, err
		}
		toAccountID = &toAcc.ID
	}

	// pick the user's timezone from settings; fall back to UTC
	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("can't fetch user settings %w", err)
	}

	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	firstRun := utils.LocalMidnightUTC(req.NextRunAt, loc)
	firstValidDay := time.Now().UTC().Truncate(24 * time.Hour)

	if firstRun.Before(firstValidDay) {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, fmt.Sprintf(
			"first iteration of template cannot be executed in the same day (%s)",
			firstValidDay.Format("2006-01-02"),
		))
	}

	if req.MaxRuns != nil {
		if *req.MaxRuns < 0 || *req.MaxRuns > 99999 {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, "max runs out of bounds")
		}
	}

	if err := utils.ValidateTemplateSchedule(req.ScheduleType, req.MaxRuns, req.EndDate); err != nil {
		tx.Rollback()
		return 0, err
	}

	var endDate *time.Time
	if req.EndDate != nil {
		e := utils.LocalMidnightUTC(*req.EndDate, loc)
		endDate = &e
	}

	var txnType *models.TransactionDirection
	if req.Direction != nil {
		v := models.TransactionDirection(strings.ToLower(string(*req.Direction)))
		txnType = &v
	}

	day := firstRun.In(loc).Day()

	tp := models.TransactionTemplate{
		Name:         req.Name,
		TemplateType: templateType,
		ScheduleType: req.ScheduleType,
		UserID:       userID,
		AccountID:    account.ID,
		ToAccountID:  toAccountID,
		CategoryID:   categoryID,
		Direction:    txnType,
		Amount:       req.Amount,
		Frequency:    strings.ToLower(req.Frequency),
		DayOfMonth:   day,
		NextRunAt:    firstRun,
		EndDate:      endDate,
		MaxRuns:      req.MaxRuns,
		RunCount:     0,
		IsActive:     true,
	}

	tpID, err := s.repo.InsertTransactionTemplate(ctx, tx, &tp)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	// Dispatch transaction activity log
	changes := utils.InitChanges()
	amountString := tp.Amount.StringFixed(2)
	firstRunStr := tp.NextRunAt.UTC().Format(time.RFC3339)

	var categoryName string
	if categoryID != nil && tp.Category != nil {
		categoryName = tp.Category.Name
	}
	var txnTypeStr string
	if tp.Direction != nil {
		txnTypeStr = string(*tp.Direction)
	}

	utils.CompareChanges("", strconv.FormatInt(tpID, 10), changes, "id")
	utils.CompareChanges("", tp.Name, changes, "name")
	utils.CompareChanges("", account.Name, changes, "account")
	utils.CompareChanges("", categoryName, changes, "category")
	utils.CompareChanges("", tp.TemplateType, changes, "template_type")
	utils.CompareChanges("", string(tp.ScheduleType), changes, "schedule_type")
	utils.CompareChanges("", txnTypeStr, changes, "type")
	utils.CompareChanges("", amountString, changes, "amount")
	utils.CompareChanges("", firstRunStr, changes, "first_run")

	if tp.EndDate != nil {
		endDateStr := tp.EndDate.UTC().Format(time.RFC3339)
		utils.CompareChanges("", endDateStr, changes, "end_date")
	}

	if tp.MaxRuns != nil {
		maxRunsStr := strconv.FormatInt(int64(*tp.MaxRuns), 10)
		utils.CompareChanges("", maxRunsStr, changes, "max_runs")
	}

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "txn_template",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return 0, err
	}

	return tpID, nil
}

func (s *TransactionService) UpdateTransactionTemplate(ctx context.Context, userID, id int64, req *models.TransactionTemplateReq) (int64, error) {
	if !req.Amount.IsPositive() {
		return 0, apperr.New(apperr.Validation, "amount must be greater than zero")
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	changes := utils.InitChanges()

	// Load existing transaction template
	exTp, err := s.repo.FindTransactionTemplateByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrTemplateNotFound
		}
		return 0, fmt.Errorf("can't find transaction template with given id %w", err)
	}

	switch utils.TemplateStateAt(&exTp, time.Now().UTC()) {
	case models.TemplateStateCompleted:
		tx.Rollback()
		return 0, apperr.New(apperr.Conflict, "cannot update completed template (max runs reached)")
	case models.TemplateStateExpired:
		tx.Rollback()
		return 0, apperr.New(apperr.Conflict, "cannot update expired template (end date passed)")
	case models.TemplateStateExecuted:
		tx.Rollback()
		return 0, apperr.New(apperr.Conflict, "cannot update executed template (already ran)")
	}

	// pick the user's timezone from settings; fall back to UTC
	settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("can't fetch user settings %w", err)
	}

	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}

	nextRun := utils.LocalMidnightUTC(req.NextRunAt, loc)

	firstValidDay := time.Now().UTC().Truncate(24 * time.Hour)
	if exTp.IsActive && nextRun.Before(firstValidDay) {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, fmt.Sprintf("next run cannot be today or earlier (%s)", firstValidDay.Format("2006-01-02")))
	}

	if req.MaxRuns != nil {
		if *req.MaxRuns < 0 || *req.MaxRuns > 99999 {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, "max runs out of bounds")
		}
	}

	if err := utils.ValidateTemplateSchedule(exTp.ScheduleType, req.MaxRuns, req.EndDate); err != nil {
		tx.Rollback()
		return 0, err
	}

	var endDate *time.Time
	if req.EndDate != nil {
		e := utils.LocalMidnightUTC(*req.EndDate, loc)
		endDate = &e
	}

	day := nextRun.In(loc).Day()

	tp := models.TransactionTemplate{
		ID:           exTp.ID,
		Name:         req.Name,
		UserID:       userID,
		AccountID:    exTp.AccountID,
		ToAccountID:  exTp.ToAccountID,
		CategoryID:   exTp.CategoryID,
		TemplateType: exTp.TemplateType,
		Direction:    exTp.Direction,
		Amount:       req.Amount,
		Frequency:    exTp.Frequency,
		DayOfMonth:   day,
		NextRunAt:    nextRun,
		EndDate:      endDate,
		MaxRuns:      req.MaxRuns,
		RunCount:     exTp.RunCount,
		IsActive:     exTp.IsActive,
	}

	tpID, err := s.repo.UpdateTransactionTemplate(ctx, tx, tp, false)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	exAmountString := exTp.Amount.StringFixed(2)
	amountString := tp.Amount.StringFixed(2)
	exNextRunStr := exTp.NextRunAt.UTC().Format(time.RFC3339)
	nextRunStr := tp.NextRunAt.UTC().Format(time.RFC3339)
	exIsActiveStr := strconv.FormatBool(exTp.IsActive)
	isActiveStr := strconv.FormatBool(tp.IsActive)

	utils.CompareChanges("", strconv.FormatInt(tpID, 10), changes, "id")
	utils.CompareChanges(exTp.Name, tp.Name, changes, "name")
	utils.CompareChanges(exAmountString, amountString, changes, "amount")
	utils.CompareChanges(exNextRunStr, nextRunStr, changes, "next_run")
	utils.CompareChanges(exIsActiveStr, isActiveStr, changes, "is_active")

	if tp.EndDate != nil {
		var exEndDateStr string
		if exTp.EndDate != nil {
			exEndDateStr = tp.EndDate.UTC().Format(time.RFC3339)
		} else {
			exEndDateStr = ""
		}
		endDateStr := tp.EndDate.UTC().Format(time.RFC3339)
		utils.CompareChanges(exEndDateStr, endDateStr, changes, "end_date")
	}

	if tp.MaxRuns != nil {
		var exMaxRunsStr string
		if exTp.MaxRuns != nil {
			exMaxRunsStr = strconv.FormatInt(int64(*exTp.MaxRuns), 10)
		}
		maxRunsStr := strconv.FormatInt(int64(*tp.MaxRuns), 10)
		utils.CompareChanges(exMaxRunsStr, maxRunsStr, changes, "max_runs")
	}

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "update",
		Category:    "txn_template",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return 0, err
	}

	return tpID, nil
}

func (s *TransactionService) ToggleTransactionTemplateActiveState(ctx context.Context, userID int64, id int64) error {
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

	// Load record to confirm it exists
	exTp, err := s.repo.FindTransactionTemplateByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTemplateNotFound
		}
		return fmt.Errorf("can't find transaction template with given id %w", err)
	}

	if !exTp.IsActive {
		switch utils.TemplateStateAt(&exTp, time.Now().UTC()) {
		case models.TemplateStateCompleted:
			tx.Rollback()
			return apperr.New(apperr.Conflict, "cannot enable completed template (max runs reached)")
		case models.TemplateStateExpired:
			tx.Rollback()
			return apperr.New(apperr.Conflict, "cannot enable expired template (end date passed)")
		case models.TemplateStateExecuted:
			tx.Rollback()
			return apperr.New(apperr.Conflict, "cannot enable executed template (already ran)")
		}
	}

	tp := models.TransactionTemplate{
		ID:       exTp.ID,
		UserID:   userID,
		IsActive: !exTp.IsActive,
	}

	changes := utils.InitChanges()
	utils.CompareChanges(strconv.FormatBool(exTp.IsActive), strconv.FormatBool(tp.IsActive), changes, "is_active")

	_, err = s.repo.UpdateTransactionTemplate(ctx, tx, tp, true)
	if err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if changes.HasChanges() {
		changes.Stamp("id", strconv.FormatInt(tp.ID, 10))
		err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "update",
			Category:    "txn_template",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *TransactionService) RenameTransactionTemplate(ctx context.Context, userID, id int64, name string) error {
	if strings.TrimSpace(name) == "" {
		return apperr.New(apperr.Validation, "name cannot be empty")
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

	exTp, err := s.repo.FindTransactionTemplateByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTemplateNotFound
		}
		return fmt.Errorf("can't find transaction template with given id %w", err)
	}

	if err := s.repo.RenameTransactionTemplate(ctx, tx, id, name); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(exTp.Name, name, changes, "name")

	if changes.HasChanges() {
		changes.Stamp("id", strconv.FormatInt(id, 10))
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "update",
			Category:    "txn_template",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		}); err != nil {
			return err
		}
	}

	return nil
}

func (s *TransactionService) DeleteTransactionTemplate(ctx context.Context, userID int64, id int64) error {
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

	// Confirm existence
	tp, err := s.repo.FindTransactionTemplateByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTemplateNotFound
		}
		return fmt.Errorf("can't find transaction template with given id %w", err)
	}

	err = s.repo.DeleteTransactionTemplate(ctx, tx, tp.ID)
	if err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	// Dispatch transaction activity log
	changes := utils.InitChanges()
	amountString := tp.Amount.StringFixed(2)
	firstRunStr := tp.NextRunAt.UTC().Format(time.RFC3339)

	var deleteCategoryName string
	if tp.Category != nil {
		deleteCategoryName = tp.Category.Name
	}
	var deleteTypeStr string
	if tp.Direction != nil {
		deleteTypeStr = string(*tp.Direction)
	}

	utils.CompareChanges("", strconv.FormatInt(tp.ID, 10), changes, "id")
	utils.CompareChanges(tp.Name, "", changes, "name")
	utils.CompareChanges(tp.Account.Name, "", changes, "account")
	utils.CompareChanges(deleteCategoryName, "", changes, "category")
	utils.CompareChanges(deleteTypeStr, "", changes, "type")
	utils.CompareChanges(amountString, "", changes, "amount")
	utils.CompareChanges(firstRunStr, "", changes, "first_run")

	if tp.EndDate != nil {
		endDateStr := tp.EndDate.UTC().Format(time.RFC3339)
		utils.CompareChanges(endDateStr, "", changes, "end_date")
	}

	if tp.MaxRuns != nil {
		maxRunsStr := strconv.FormatInt(int64(*tp.MaxRuns), 10)
		utils.CompareChanges(maxRunsStr, "", changes, "max_runs")
	}

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "delete",
		Category:    "txn_template",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *TransactionService) GetTransactionTemplateCount(ctx context.Context, userID int64, templateType string) (int64, error) {
	return s.repo.CountTransactionTemplates(ctx, nil, userID, true, templateType)
}

func (s *TransactionService) GetTemplateSummary(ctx context.Context, userID int64, year, month int, now time.Time) (*models.TemplateSummary, error) {
	monthStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0)

	// A closed month has nothing left to run, so it counts what its templates actually ran,
	// even templates turned off or edited since.
	isPastMonth := !monthEnd.After(now.UTC())
	ranAmounts := make(map[int64]decimal.Decimal)
	var templates []models.TransactionTemplate
	var err error
	if isPastMonth {
		templates, err = s.repo.GetTemplatesRunBetween(ctx, nil, userID, monthStart, monthEnd)
		if err != nil {
			return nil, err
		}
		runs, err := s.repo.GetTemplateRunTotals(ctx, nil, userID, monthStart, monthEnd)
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			// A transfer run posts an outflow and an inflow leg of the same amount.
			if r.TransactionType == models.TxnTypeTransfer && r.Direction == models.TxnDirectionIncome {
				continue
			}
			ranAmounts[*r.TemplateID] = ranAmounts[*r.TemplateID].Add(r.Total)
		}
	} else {
		templates, err = s.repo.GetActiveTemplates(ctx, nil, userID)
		if err != nil {
			return nil, err
		}
	}

	baseMultipliers := map[string]decimal.Decimal{
		"weekly":   decimal.NewFromFloat(4.33),
		"biweekly": decimal.NewFromFloat(2.17),
		"monthly":  decimal.NewFromInt(1),
	}

	periodicFrequencies := map[string]bool{
		"quarterly": true,
		"annually":  true,
	}

	checkingAccounts, err := s.accRepo.FindAccountsBySubtype(ctx, nil, userID, "checking", true)
	if err != nil {
		return nil, err
	}
	checking := make(map[int64]bool, len(checkingAccounts))
	checkingIDs := make([]int64, 0, len(checkingAccounts))
	for _, a := range checkingAccounts {
		checking[a.ID] = true
		checkingIDs = append(checkingIDs, a.ID)
	}

	actuals, err := s.repo.GetFlowTotalsByTemplate(ctx, nil, userID, checkingIDs, monthStart, monthEnd)
	if err != nil {
		return nil, err
	}
	// A transfer between two checking accounts posts both legs here, so its outflow leg alone stands for the run.
	outflows := make(map[int64]bool)
	for _, a := range actuals {
		if a.TemplateID != nil && a.Direction == models.TxnDirectionExpense {
			outflows[*a.TemplateID] = true
		}
	}
	posted := make(map[int64]decimal.Decimal)
	for _, a := range actuals {
		if a.TemplateID == nil || (a.Direction == models.TxnDirectionIncome && outflows[*a.TemplateID]) {
			continue
		}
		posted[*a.TemplateID] = posted[*a.TemplateID].Add(a.Total)
	}

	summary := &models.TemplateSummary{}
	projectedIDs := make(map[int64]bool)
	for _, t := range templates {
		isTransfer := t.TemplateType == "transfer"
		isExpense := t.Direction != nil && *t.Direction == "expense"

		fromChecking := checking[t.AccountID]
		toChecking := isTransfer && t.ToAccountID != nil && checking[*t.ToAccountID]
		if !fromChecking && !toChecking {
			continue
		}

		isOneOff := t.MaxRuns != nil && *t.MaxRuns == 1

		isWindingDown := false
		if !isOneOff && t.Frequency == "monthly" {
			remaining := -1
			if t.MaxRuns != nil {
				r := *t.MaxRuns - t.RunCount
				if remaining == -1 || r < remaining {
					remaining = r
				}
			}
			if t.EndDate != nil {
				months := (t.EndDate.Year()-year)*12 + int(t.EndDate.Month()) - month
				if months < 0 {
					months = 0
				}
				if remaining == -1 || months < remaining {
					remaining = months
				}
			}
			if remaining != -1 && remaining < 6 {
				isWindingDown = true
			}
		}

		multiplier, hasMultiplier := baseMultipliers[t.Frequency]
		recurring := hasMultiplier && !isOneOff && !isWindingDown
		dueThisMonth := !t.NextRunAt.Before(monthStart) && t.NextRunAt.Before(monthEnd)

		var amount decimal.Decimal
		switch {
		case isPastMonth:
			amount = ranAmounts[t.ID]
		case recurring:
			amount = t.Amount.Mul(multiplier)
		case (isOneOff || isWindingDown || periodicFrequencies[t.Frequency]) && dueThisMonth:
			amount = t.Amount
		default:
			continue
		}

		monthly, thisMonth := &summary.MonthlyIncome, &summary.ThisMonthIncome
		switch {
		case isTransfer:
			monthly, thisMonth = &summary.MonthlyTransfer, &summary.ThisMonthTransfer
		case isExpense:
			monthly, thisMonth = &summary.MonthlyExpense, &summary.ThisMonthExpense
		}
		if recurring {
			*monthly = monthly.Add(amount)
		} else {
			*thisMonth = thisMonth.Add(amount)
		}

		// A closed month's net comes from its rows alone.
		if isPastMonth {
			continue
		}
		projectedIDs[t.ID] = true

		// A monthly template that already ran counts what it posted, and the gap from its usual amount is this month's alone.
		if ran, ok := posted[t.ID]; ok && recurring && t.Frequency == "monthly" {
			*thisMonth = thisMonth.Add(ran.Sub(amount))
			amount = ran
		}

		// Transfers between two checking accounts cancel out, so only the ones crossing in or out move the net.
		switch {
		case isExpense && fromChecking, isTransfer && fromChecking && !toChecking:
			summary.ProjectedNet = summary.ProjectedNet.Sub(amount)
		case !isExpense && !isTransfer && fromChecking, isTransfer && toChecking && !fromChecking:
			summary.ProjectedNet = summary.ProjectedNet.Add(amount)
		}
	}

	currentTotals := map[models.TransactionDirection]*decimal.Decimal{
		models.TxnDirectionIncome:  &summary.CurrentIncome,
		models.TxnDirectionExpense: &summary.CurrentExpense,
	}
	for _, a := range actuals {
		if total, ok := currentTotals[a.Direction]; ok && a.TransactionType == models.TxnTypeLedger {
			*total = total.Add(a.Total)
		}

		// In an open month, one-off and periodic runs have moved past it and are not projected.
		if a.TemplateID != nil && projectedIDs[*a.TemplateID] {
			continue
		}
		if a.Direction == models.TxnDirectionExpense {
			summary.ProjectedNet = summary.ProjectedNet.Sub(a.Total)
		} else {
			summary.ProjectedNet = summary.ProjectedNet.Add(a.Total)
		}

		// Those runs still happened this month, so they show beside the templates still to run.
		if a.TemplateID == nil || isPastMonth || (a.Direction == models.TxnDirectionIncome && outflows[*a.TemplateID]) {
			continue
		}
		switch {
		case a.TransactionType == models.TxnTypeTransfer:
			summary.ThisMonthTransfer = summary.ThisMonthTransfer.Add(a.Total)
		case a.Direction == models.TxnDirectionExpense:
			summary.ThisMonthExpense = summary.ThisMonthExpense.Add(a.Total)
		default:
			summary.ThisMonthIncome = summary.ThisMonthIncome.Add(a.Total)
		}
	}

	return summary, nil
}

func (s *TransactionService) GetTemplatesReadyToRun(ctx context.Context) ([]*models.TransactionTemplate, error) {
	return s.repo.GetTemplatesReadyToRun(ctx, nil)
}

func (s *TransactionService) RecalculateTemplateTimezones(ctx context.Context, userID int64, loc *time.Location) (int, error) {
	templates, err := s.repo.GetActiveTemplatesForUser(ctx, userID)
	if err != nil {
		return 0, err
	}
	if len(templates) == 0 {
		return 0, nil
	}

	updates := reanchorTemplates(templates, loc)
	if err := s.repo.BulkUpdateTemplateTimezone(ctx, updates); err != nil {
		return 0, err
	}
	return len(updates), nil
}

func reanchorTemplates(templates []models.TransactionTemplate, loc *time.Location) []models.TemplateTimezoneUpdate {
	updates := make([]models.TemplateTimezoneUpdate, 0, len(templates))
	for _, t := range templates {
		y, m, d := t.NextRunAt.In(loc).Date()
		updates = append(updates, models.TemplateTimezoneUpdate{
			ID:         t.ID,
			NextRunAt:  time.Date(y, m, d, 0, 0, 0, 0, loc).UTC(),
			DayOfMonth: t.DayOfMonth,
		})
	}
	return updates
}

func (s *TransactionService) ProcessTemplate(ctx context.Context, template *models.TransactionTemplate) error {
	_, _, err := s.runTemplate(ctx, template, false)
	return err
}

func (s *TransactionService) ExecuteTemplateEarly(ctx context.Context, userID int64, id int64) error {
	template, err := s.repo.FindTransactionTemplateByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTemplateNotFound
		}
		return fmt.Errorf("can't find transaction template with given id %w", err)
	}

	if !template.IsActive {
		return apperr.New(apperr.Conflict, "template is not active")
	}

	oldRunCount := template.RunCount
	oldNextRunAt := template.NextRunAt

	newRunCount, newNextRunAt, err := s.runTemplate(ctx, &template, true)
	if err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(strconv.Itoa(oldRunCount), strconv.Itoa(newRunCount), changes, "run_count")
	utils.CompareChanges(oldNextRunAt.Format(time.RFC3339), newNextRunAt.Format(time.RFC3339), changes, "next_run_at")
	changes.Stamp("id", strconv.FormatInt(template.ID, 10))

	return s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "execute",
		Category:    "txn_template",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
}

func (s *TransactionService) runTemplate(ctx context.Context, template *models.TransactionTemplate, executeNow bool) (int, time.Time, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, time.Time{}, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	accountIDs := []int64{template.AccountID}
	if template.ToAccountID != nil {
		accountIDs = append(accountIDs, *template.ToAccountID)
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, template.UserID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return 0, time.Time{}, err
	}

	currentTemplate, err := s.repo.FindTransactionTemplateByIDForUpdate(ctx, tx, template.ID, template.UserID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, time.Time{}, ErrTemplateNotFound
		}
		return 0, time.Time{}, fmt.Errorf("template not found: %w", err)
	}

	_, sourceLocked := balances[currentTemplate.AccountID]
	destinationLocked := true
	if currentTemplate.ToAccountID != nil {
		_, destinationLocked = balances[*currentTemplate.ToAccountID]
	}
	if !sourceLocked || !destinationLocked {
		tx.Rollback()
		return 0, time.Time{}, apperr.New(apperr.Conflict, "template accounts changed while it ran, try again")
	}

	if !currentTemplate.IsActive {
		tx.Rollback()
		return 0, time.Time{}, apperr.New(apperr.Conflict, "template is not active")
	}

	if !currentTemplate.Amount.IsPositive() {
		tx.Rollback()
		return 0, time.Time{}, apperr.New(apperr.Validation, "amount must be greater than zero")
	}

	// Verify account still exists and is active
	acc, err := s.accRepo.FindAccountByID(ctx, tx, currentTemplate.AccountID, currentTemplate.UserID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, time.Time{}, ErrInvalidAccountID
		}
		return 0, time.Time{}, fmt.Errorf("account not found: %w", err)
	}
	if err := utils.ValidateAccount(acc, ""); err != nil {
		tx.Rollback()
		return 0, time.Time{}, err
	}

	loc := time.UTC
	if settings, err := s.settingsRepo.FetchUserSettings(ctx, tx, currentTemplate.UserID); err == nil {
		if l, err := time.LoadLocation(settings.Timezone); err == nil && l != nil {
			loc = l
		}
	}

	if currentTemplate.LastRunAt != nil {
		lastRun := currentTemplate.LastRunAt.In(loc)
		now := time.Now().In(loc)
		if lastRun.Year() == now.Year() && lastRun.YearDay() == now.YearDay() {
			tx.Rollback()
			return 0, time.Time{}, ErrTemplateAlreadyRanToday
		}
	}

	txDate := currentTemplate.NextRunAt
	descPrefix := "Auto"
	if executeNow {
		txDate = utils.LocalMidnightUTC(time.Now(), loc)
		descPrefix = "Early"
	}
	desc := fmt.Sprintf("%s: %s", descPrefix, currentTemplate.Name)

	var transferLog *models.Transfer
	var transferSrcName, transferDstName string
	var insertedTxn *models.Transaction

	if currentTemplate.TemplateType == "transfer" {
		srcAcc, err := s.accRepo.FindAccountByID(ctx, tx, currentTemplate.AccountID, currentTemplate.UserID, false)
		if err != nil {
			tx.Rollback()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, time.Time{}, ErrInvalidSourceAccountID
			}
			return 0, time.Time{}, fmt.Errorf("failed to find source account: %w", err)
		}
		if err := utils.ValidateAccount(srcAcc, "source"); err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}

		toAcc, err := s.accRepo.FindAccountByID(ctx, tx, *currentTemplate.ToAccountID, currentTemplate.UserID, false)
		if err != nil {
			tx.Rollback()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, time.Time{}, ErrInvalidDestinationAccountID
			}
			return 0, time.Time{}, fmt.Errorf("failed to find destination account: %w", err)
		}
		if err := utils.ValidateAccount(toAcc, "destination"); err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}

		if srcAcc.AccountType.Classification == "asset" {
			resultingBalance := balances[srcAcc.ID].Sub(currentTemplate.Amount)
			if utils.AccountBelowLimit(resultingBalance, srcAcc) {
				tx.Rollback()
				return 0, time.Time{}, utils.AccountLimitError(resultingBalance, srcAcc)
			}

			if srcAcc.CreditLimit == nil {
				uncategorized, err := s.savingsRepo.GetUncategorizedBalance(ctx, tx, srcAcc.ID, currentTemplate.UserID)
				if err != nil {
					tx.Rollback()
					return 0, time.Time{}, err
				}
				if err := utils.CheckGoalAllocation(currentTemplate.Amount, uncategorized, srcAcc.AccountType.Classification); err != nil {
					tx.Rollback()
					return 0, time.Time{}, err
				}
			}
		}

		transferCategory, err := s.repo.EnsureRootCategory(ctx, tx, "uncategorized", currentTemplate.UserID)
		if err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}

		outflow := models.Transaction{
			UserID:          currentTemplate.UserID,
			AccountID:       srcAcc.ID,
			Direction:       "expense",
			Amount:          currentTemplate.Amount,
			Currency:        srcAcc.Currency,
			TxnDate:         txDate,
			Description:     &desc,
			TransactionType: models.TxnTypeTransfer,
			CategoryID:      &transferCategory.ID,
			TemplateID:      &currentTemplate.ID,
		}
		if _, err := s.repo.InsertTransaction(ctx, tx, &outflow); err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}

		inflow := models.Transaction{
			UserID:          currentTemplate.UserID,
			AccountID:       toAcc.ID,
			Direction:       "income",
			Amount:          currentTemplate.Amount,
			Currency:        toAcc.Currency,
			TxnDate:         txDate,
			Description:     &desc,
			TransactionType: models.TxnTypeTransfer,
			CategoryID:      &transferCategory.ID,
			TemplateID:      &currentTemplate.ID,
		}
		if _, err := s.repo.InsertTransaction(ctx, tx, &inflow); err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}

		transfer := models.Transfer{
			UserID:               currentTemplate.UserID,
			TransactionInflowID:  inflow.ID,
			TransactionOutflowID: outflow.ID,
			Amount:               currentTemplate.Amount,
			Currency:             srcAcc.Currency,
			Status:               models.TransferStatusSuccess,
			Notes:                &desc,
			CreatedAt:            txDate,
		}
		if _, err := s.repo.InsertTransfer(ctx, tx, &transfer); err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}
		transferLog = &transfer
		transferSrcName = srcAcc.Name
		transferDstName = toAcc.Name

		from := txDate.UTC().Truncate(24 * time.Hour)
		if err := s.balanceRepo.RebuildBalances(ctx, tx, currentTemplate.UserID, srcAcc.ID, srcAcc.Currency, from); err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}
		if err := s.balanceRepo.RebuildBalances(ctx, tx, currentTemplate.UserID, toAcc.ID, toAcc.Currency, from); err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}
	} else {
		// Verify category still exists
		var categoryID *int64
		if currentTemplate.CategoryID != nil {
			_, err = s.repo.FindCategoryByID(ctx, tx, *currentTemplate.CategoryID, currentTemplate.UserID, false)
			if err != nil {
				cat, err := s.repo.EnsureRootCategory(ctx, tx, "uncategorized", currentTemplate.UserID)
				if err != nil {
					tx.Rollback()
					return 0, time.Time{}, fmt.Errorf("can't find default category %w", err)
				}
				categoryID = &cat.ID
			} else {
				categoryID = currentTemplate.CategoryID
			}
		}

		var txnType models.TransactionDirection
		if currentTemplate.Direction != nil {
			txnType = *currentTemplate.Direction
		}

		txnReq := &models.TransactionReq{
			AccountID:   acc.ID,
			CategoryID:  categoryID,
			Direction:   txnType,
			Amount:      currentTemplate.Amount,
			TxnDate:     txDate,
			Description: &desc,
			TemplateID:  &currentTemplate.ID,
		}
		res, err := s.InsertTransaction(ctx, currentTemplate.UserID, txnReq, tx)
		if err != nil {
			tx.Rollback()
			return 0, time.Time{}, err
		}
		insertedTxn = res.Transaction
	}

	nextRun := utils.CalculateNextRun(currentTemplate.NextRunAt, currentTemplate.Frequency, currentTemplate.DayOfMonth, loc)
	now := time.Now().UTC()

	// Update template
	updates := map[string]interface{}{
		"last_run_at": now,
		"run_count":   currentTemplate.RunCount + 1,
		"next_run_at": nextRun,
	}

	afterRun := currentTemplate
	afterRun.RunCount++
	if utils.TemplateStateAt(&afterRun, nextRun).IsFinished() {
		updates["is_active"] = false
	}

	if err := tx.Model(&models.TransactionTemplate{}).Where("id = ?", currentTemplate.ID).Updates(updates).Error; err != nil {
		tx.Rollback()
		return 0, time.Time{}, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, time.Time{}, err
	}

	if transferLog != nil {
		changes := utils.InitChanges()
		utils.CompareChanges("", strconv.FormatInt(transferLog.ID, 10), changes, "id")
		utils.CompareChanges("", transferSrcName, changes, "from")
		utils.CompareChanges("", transferDstName, changes, "to")
		utils.CompareChanges("", transferLog.Amount.StringFixed(2), changes, "amount")
		utils.CompareChanges("", transferLog.Currency, changes, "currency")

		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "create",
			Category:    "transfer",
			Description: &desc,
			Payload:     changes,
			Causer:      &currentTemplate.UserID,
		}); err != nil {
			s.logger.Error("template transfer activity log failed",
				zap.Error(err), zap.Int64("user_id", currentTemplate.UserID),
				zap.Int64("template_id", currentTemplate.ID), zap.Int64("transfer_id", transferLog.ID))
		}
	}

	if insertedTxn != nil {
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "create",
			Category:    "transaction",
			Description: nil,
			Payload:     utils.TransactionCreateChanges(insertedTxn, insertedTxn.Account.Name, insertedTxn.Category.Name),
			Causer:      &currentTemplate.UserID,
		}); err != nil {
			s.logger.Error("template transaction activity log failed",
				zap.Error(err), zap.Int64("user_id", currentTemplate.UserID),
				zap.Int64("template_id", currentTemplate.ID), zap.Int64("transaction_id", insertedTxn.ID))
		}
	}

	return currentTemplate.RunCount + 1, nextRun, nil
}

func (s *TransactionService) FetchAllCategoryGroups(ctx context.Context, userID int64) ([]models.CategoryGroup, error) {
	categories, err := s.repo.FindAllCategoryGroups(ctx, nil, userID)
	if err != nil {
		return nil, err
	}

	return categories, nil
}

func (s *TransactionService) FetchAllCategoriesWithGroups(ctx context.Context, userID int64) ([]models.CategoryOrGroup, error) {
	categories, groups, err := s.repo.FindAllCategoriesAndGroups(ctx, nil, userID)
	if err != nil {
		return nil, err
	}

	var results []models.CategoryOrGroup

	// Add individual categories
	for _, cat := range categories {
		results = append(results, models.CategoryOrGroup{
			ID:             cat.ID,
			Name:           cat.DisplayName,
			IsGroup:        false,
			Classification: cat.Classification,
			CategoryIDs:    []int64{cat.ID},
		})
	}

	// Add category groups
	for _, group := range groups {
		categoryIDs := make([]int64, len(group.Categories))
		for i, cat := range group.Categories {
			categoryIDs[i] = cat.ID
		}

		results = append(results, models.CategoryOrGroup{
			ID:             group.ID,
			Name:           group.Name,
			IsGroup:        true,
			Classification: group.Classification,
			CategoryIDs:    categoryIDs,
		})
	}

	return results, nil
}

func (s *TransactionService) FetchCategoryGroupByID(ctx context.Context, userID int64, id int64) (*models.CategoryGroup, error) {
	record, err := s.repo.FindCategoryGroupByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCategoryGroupNotFound
		}
		return nil, err
	}

	return &record, nil
}

func (s *TransactionService) InsertCategoryGroup(ctx context.Context, userID int64, req *models.CategoryGroupReq) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	rec := models.CategoryGroup{
		UserID:         &userID,
		Classification: req.Classification,
		Name:           req.Name,
		Description:    req.Description,
	}

	groupingID, err := s.repo.InsertCategoryGroup(ctx, tx, &rec)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	categoryIDs, ok := req.SelectedCategories.([]interface{})
	if !ok || len(categoryIDs) == 0 {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, "invalid or empty selected_categories")
	}

	for _, idVal := range categoryIDs {
		categoryID, _ := strconv.ParseInt(fmt.Sprint(idVal), 10, 64)

		// Validate category exists
		_, err := s.repo.FindCategoryByID(ctx, tx, categoryID, userID, false)
		if err != nil {
			tx.Rollback()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, ErrInvalidCategoryID
			}
			return 0, fmt.Errorf("failed to validate category %d: %w", categoryID, err)
		}

		// Create the m:m relation
		if err := s.repo.InsertCategoryGroupMember(ctx, tx, groupingID, categoryID); err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("failed to link category %d: %w", categoryID, err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	// Log transfer (one event)
	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(groupingID, 10), changes, "id")
	utils.CompareChanges("", rec.Name, changes, "name")
	utils.CompareChanges("", rec.Classification, changes, "classification")
	utils.CompareChanges("", fmt.Sprintf("%d categories", len(categoryIDs)), changes, "categories_count")

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "category_group",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	}); err != nil {
		return 0, err
	}

	return groupingID, nil
}

func (s *TransactionService) UpdateCategoryGroup(ctx context.Context, userID int64, id int64, req *models.CategoryGroupReq) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	// Get existing record
	exGroup, err := s.repo.FindCategoryGroupByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrCategoryGroupNotFound
		}
		return 0, fmt.Errorf("can't find category group with given id: %w", err)
	}

	rec := models.CategoryGroup{
		ID:             id,
		UserID:         &userID,
		Classification: req.Classification,
		Name:           req.Name,
		Description:    req.Description,
	}

	if _, err := s.repo.UpdateCategoryGroup(ctx, tx, rec); err != nil {
		tx.Rollback()
		return 0, err
	}

	// Delete existing category relations
	if err := s.repo.DeleteCategoryGroupMembers(ctx, tx, id); err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("failed to clear existing categories: %w", err)
	}

	// Add new category relations
	categoryIDs, ok := req.SelectedCategories.([]interface{})
	if !ok || len(categoryIDs) == 0 {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, "invalid or empty selected_categories")
	}

	for _, idVal := range categoryIDs {
		categoryID, _ := strconv.ParseInt(fmt.Sprint(idVal), 10, 64)

		// Validate category exists
		_, err := s.repo.FindCategoryByID(ctx, tx, categoryID, userID, false)
		if err != nil {
			tx.Rollback()
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return 0, ErrInvalidCategoryID
			}
			return 0, fmt.Errorf("failed to validate category %d: %w", categoryID, err)
		}

		// Create the m:m relation
		if err := s.repo.InsertCategoryGroupMember(ctx, tx, id, categoryID); err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("failed to link category %d: %w", categoryID, err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(exGroup.Name, rec.Name, changes, "name")
	utils.CompareChanges(exGroup.Classification, rec.Classification, changes, "classification")

	if changes.HasChanges() {
		changes.Stamp("id", strconv.FormatInt(id, 10))
		err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "update",
			Category:    "category_group",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		})
		if err != nil {
			return 0, err
		}
	}

	return id, nil
}

func (s *TransactionService) DeleteCategoryGroup(ctx context.Context, userID int64, id int64) error {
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

	group, err := s.repo.FindCategoryGroupByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCategoryGroupNotFound
		}
		return fmt.Errorf("can't find category group with given id: %w", err)
	}

	// Delete all category relations first
	if err := s.repo.DeleteCategoryGroupMembers(ctx, tx, id); err != nil {
		tx.Rollback()
		return fmt.Errorf("failed to delete category relations: %w", err)
	}

	// Delete the group itself
	rowsAffected, err := s.repo.DeleteCategoryGroup(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		return err
	}
	if rowsAffected == 0 {
		tx.Rollback()
		return ErrCategoryGroupNotFound
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(group.Name, "", changes, "name")
	utils.CompareChanges(group.Classification, "", changes, "classification")

	if !changes.IsEmpty() {
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "delete",
			Category:    "category_group",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		}); err != nil {
			return err
		}
	}

	return nil
}
