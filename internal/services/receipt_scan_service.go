package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/config"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/internal/ws"
	"wealth-warden/pkg/invoicr"
	"wealth-warden/pkg/utils"
	"wealth-warden/pkg/webhook"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// One read can take 12 minutes in lite mode, and other jobs can wait before it.
	receiptScanTimeLimit  = 30 * time.Minute
	receiptScanRetryDelay = 30 * time.Second
	// invoicr sends a webhook at most once, so a scan also looks for its result after this time.
	receiptScanFallback = 15 * time.Minute
	maxReceiptItems     = 200
	maxKnownItems       = 1000
)

var (
	ErrReceiptScanNotFound   = apperr.New(apperr.NotFound, "Receipt scan not found")
	ErrReceiptScanChanged    = apperr.New(apperr.Conflict, "The scan is not in a state that allows this action")
	ErrReceiptScanDisabled   = apperr.New(apperr.Conflict, "Receipt scanning is turned off in the settings")
	ErrReceiptScanNotSetUp   = apperr.New(apperr.Conflict, "Receipt scanning needs a URL and an API key in the settings")
	ErrReceiptScanNoSecret   = apperr.New(apperr.Conflict, "Receipt scanning is not set up on this server")
	ErrReceiptScanBadPhoto   = apperr.New(apperr.Validation, "The photo must be a JPG, PNG or WebP image")
	ErrReceiptScanPhotoSize  = apperr.New(apperr.Validation, "The photo is larger than 15 MB")
	ErrReceiptScanBadCipher  = apperr.New(apperr.Conflict, "The saved API key cannot be read, enter it again in the settings")
	ErrReceiptScanSimilarTxn = apperr.New(apperr.Conflict, "An expense with the same amount and date exists")

	receiptPhotoTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

	receiptScanActive    = []models.ReceiptScanStatus{models.ReceiptScanQueued, models.ReceiptScanProcessing}
	receiptScanRetryable = []models.ReceiptScanStatus{models.ReceiptScanWaiting, models.ReceiptScanRejected, models.ReceiptScanFailed}
	// A scan whose job was cancelled in the backoffice stays active, so the user must be able to reject it.
	receiptScanRejectable = []models.ReceiptScanStatus{models.ReceiptScanQueued, models.ReceiptScanProcessing, models.ReceiptScanWaiting, models.ReceiptScanFailed}
)

type ReceiptScanServiceInterface interface {
	FetchReceiptScansPaginated(ctx context.Context, userID int64, p utils.PaginationParams) ([]models.ReceiptScan, *utils.Paginator, error)
	FetchReceiptScanByID(ctx context.Context, userID, id int64) (*models.ReceiptScan, error)
	FetchReceiptScanPhoto(ctx context.Context, userID, id int64) ([]byte, string, error)
	StartReceiptScan(ctx context.Context, userID int64, photo []byte) (int64, error)
	RetryReceiptScan(ctx context.Context, userID, id int64) error
	RejectReceiptScan(ctx context.Context, userID, id int64) error
	DeleteReceiptScan(ctx context.Context, userID, id int64, deleteTransactions bool) error
	ConfirmReceiptScan(ctx context.Context, userID, id int64, req *models.ReceiptScanConfirmReq) ([]int64, error)
	HandleReceiptScanWebhook(ctx context.Context, header http.Header, body []byte) error
}

// The insert and the delete hold the balance lock, the limit and goal checks and the balance rebuild.
// A copy of those here would drift, so this is the one service that depends on another for it.
type transactionWriter interface {
	InsertTransaction(ctx context.Context, userID int64, req *models.TransactionReq, existingTx ...*gorm.DB) (models.InsertResult, error)
	BulkOperateTransactions(ctx context.Context, userID int64, req *models.BulkTransactionReq) (*models.BulkTransactionResult, error)
}

type ReceiptScanService struct {
	cfg           *config.Config
	logger        *zap.Logger
	repo          repositories.ReceiptScanRepositoryInterface
	settingsRepo  repositories.SettingsRepositoryInterface
	accRepo       repositories.AccountRepositoryInterface
	balanceRepo   repositories.BalanceRepositoryInterface
	txnRepo       repositories.TransactionRepositoryInterface
	rulesRepo     repositories.RulesRepositoryInterface
	transactions  transactionWriter
	jobDispatcher jobqueue.Dispatcher
	broadcaster   ws.Broadcaster
}

func NewReceiptScanService(
	cfg *config.Config,
	logger *zap.Logger,
	repo *repositories.ReceiptScanRepository,
	settingsRepo *repositories.SettingsRepository,
	accRepo *repositories.AccountRepository,
	balanceRepo *repositories.BalanceRepository,
	txnRepo *repositories.TransactionRepository,
	rulesRepo *repositories.RulesRepository,
	transactions transactionWriter,
	jobDispatcher jobqueue.Dispatcher,
	broadcaster ws.Broadcaster,
) *ReceiptScanService {
	return &ReceiptScanService{
		cfg:           cfg,
		logger:        logger,
		repo:          repo,
		settingsRepo:  settingsRepo,
		accRepo:       accRepo,
		balanceRepo:   balanceRepo,
		txnRepo:       txnRepo,
		rulesRepo:     rulesRepo,
		transactions:  transactions,
		jobDispatcher: jobDispatcher,
		broadcaster:   broadcaster,
	}
}

var _ ReceiptScanServiceInterface = (*ReceiptScanService)(nil)

func (s *ReceiptScanService) FetchReceiptScansPaginated(ctx context.Context, userID int64, p utils.PaginationParams) ([]models.ReceiptScan, *utils.Paginator, error) {
	ks, err := utils.NewKeyset(models.ReceiptScanSort, p)
	if err != nil {
		return nil, nil, err
	}

	totalRecords, err := s.repo.CountReceiptScans(ctx, nil, userID)
	if err != nil {
		return nil, nil, err
	}

	records, err := s.repo.FindReceiptScans(ctx, nil, userID, ks)
	if err != nil {
		return nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.ReceiptScanSort, totalRecords)
	return records, paginator, nil
}

func (s *ReceiptScanService) FetchReceiptScanByID(ctx context.Context, userID, id int64) (*models.ReceiptScan, error) {
	scan, err := s.repo.FindReceiptScanByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrReceiptScanNotFound
		}
		return nil, err
	}
	return &scan, nil
}

func (s *ReceiptScanService) FetchReceiptScanPhoto(ctx context.Context, userID, id int64) ([]byte, string, error) {
	scan, err := s.FetchReceiptScanByID(ctx, userID, id)
	if err != nil {
		return nil, "", err
	}
	photo, err := utils.ReadFileInRoot(utils.ReceiptScanDir(userID), scan.PhotoName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "", apperr.Wrap(apperr.NotFound, "The photo of this scan no longer exists", err)
		}
		return nil, "", err
	}
	return photo, scan.PhotoType, nil
}

func (s *ReceiptScanService) StartReceiptScan(ctx context.Context, userID int64, photo []byte) (int64, error) {
	if len(photo) > invoicr.MaxPhotoBytes {
		return 0, ErrReceiptScanPhotoSize
	}
	photoType := http.DetectContentType(photo)
	extension, ok := receiptPhotoTypes[photoType]
	if !ok {
		return 0, ErrReceiptScanBadPhoto
	}
	if err := s.requireEnabled(ctx, userID); err != nil {
		return 0, err
	}
	categories, err := s.scanCategories(ctx, userID)
	if err != nil {
		return 0, err
	}

	dir := utils.ReceiptScanDir(userID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return 0, err
	}
	scan := models.ReceiptScan{
		UserID:         userID,
		Status:         models.ReceiptScanQueued,
		PhotoName:      uuid.NewString() + extension,
		PhotoType:      photoType,
		IdempotencyKey: uuid.NewString(),
		Categories:     categories,
		StartedAt:      time.Now().UTC(),
	}
	if err := os.WriteFile(filepath.Join(dir, scan.PhotoName), photo, 0o600); err != nil {
		return 0, err
	}

	id, err := s.repo.InsertReceiptScan(ctx, nil, &scan)
	if err != nil {
		_ = utils.RemoveFileInRoot(dir, scan.PhotoName)
		return 0, err
	}
	return id, s.dispatchScan(ctx, scan)
}

func (s *ReceiptScanService) RetryReceiptScan(ctx context.Context, userID, id int64) error {
	scan, err := s.FetchReceiptScanByID(ctx, userID, id)
	if err != nil {
		return err
	}
	if err := s.requireEnabled(ctx, userID); err != nil {
		return err
	}
	categories, err := s.scanCategories(ctx, userID)
	if err != nil {
		return err
	}

	key := uuid.NewString()
	updated, err := s.updateWithItems(ctx, *scan, nil, receiptScanRetryable, map[string]any{
		"status":          models.ReceiptScanQueued,
		"idempotency_key": key,
		"categories":      categories,
		"started_at":      time.Now().UTC(),
		"provider_job_id": nil,
		"result_status":   nil,
		"result":          nil,
		"error":           nil,
		"shop":            nil,
		"shop_key":        nil,
		"receipt_date":    nil,
		"amount":          nil,
		"currency":        nil,
		"category_id":     nil,
	})
	if err != nil {
		return err
	}
	if !updated {
		return ErrReceiptScanChanged
	}

	// A failed cleanup must not stop the retry; invoicr drops the job after 30 days.
	if err := s.deleteRemote(ctx, *scan); err != nil {
		s.logger.Warn("receipt scan stays at the provider", zap.Int64("scan_id", id), zap.Error(err))
	}

	scan.IdempotencyKey = key
	scan.ProviderJobID = nil
	return s.dispatchScan(ctx, *scan)
}

func (s *ReceiptScanService) RejectReceiptScan(ctx context.Context, userID, id int64) error {
	scan, err := s.FetchReceiptScanByID(ctx, userID, id)
	if err != nil {
		return err
	}
	updated, err := s.repo.UpdateReceiptScan(ctx, nil, *scan, receiptScanRejectable, map[string]any{
		"status": models.ReceiptScanRejected,
	})
	if err != nil {
		return err
	}
	if !updated {
		return ErrReceiptScanChanged
	}
	// Removes the job from invoicr now. Otherwise it blocks the next photo until the fallback runs.
	if scan.Status == models.ReceiptScanProcessing {
		if err := s.dispatchStep(ctx, *scan); err != nil {
			s.logger.Warn("rejected receipt scan stays at the provider until the next check", zap.Int64("scan_id", id), zap.Error(err))
		}
	}
	s.notify(userID, id)
	return nil
}

func (s *ReceiptScanService) DeleteReceiptScan(ctx context.Context, userID, id int64, deleteTransactions bool) error {
	scan, err := s.FetchReceiptScanByID(ctx, userID, id)
	if err != nil {
		return err
	}
	// Reject keeps the row, so its job can try again to remove the photo from invoicr.
	if slices.Contains(receiptScanActive, scan.Status) {
		return ErrReceiptScanChanged
	}

	// The transactions go first: if they cannot be deleted, the scan stays and the user can try again.
	if ids := scan.TransactionIDs(); deleteTransactions && len(ids) > 0 {
		_, err := s.transactions.BulkOperateTransactions(ctx, userID, &models.BulkTransactionReq{
			IDs: ids, Action: models.BulkActionDelete,
		})
		// Not found means that the user deleted all of them before.
		if err != nil && !errors.Is(err, ErrTransactionNotFound) {
			return err
		}
	}

	removed, err := s.cleanUp(ctx, *scan, false)
	if err != nil {
		return err
	}
	if !removed {
		return ErrReceiptScanChanged
	}

	// The job of a confirmed scan is already gone from invoicr, so an old scan does not wait for it.
	if scan.Status != models.ReceiptScanConfirmed {
		if err := s.deleteRemote(ctx, *scan); err != nil {
			s.logger.Warn("deleted receipt scan stays at the provider", zap.Int64("scan_id", id), zap.Error(err))
		}
	}
	s.notify(userID, id)
	return nil
}

func (s *ReceiptScanService) HandleReceiptScanWebhook(ctx context.Context, header http.Header, body []byte) error {
	if s.cfg.ReceiptScanningWebhookSecret == "" {
		return ErrReceiptScanNoSecret
	}
	jobID, err := webhook.ReadJobID(s.cfg.ReceiptScanningWebhookSecret, header, body)
	if err != nil {
		if errors.Is(err, webhook.ErrBadSignature) {
			return apperr.Wrap(apperr.Unauthorized, "The signature is not valid", err)
		}
		return apperr.Wrap(apperr.Invalid, "The webhook is not valid", err)
	}

	scan, err := s.repo.FindReceiptScanByJobID(ctx, nil, jobID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// The webhook can arrive before the submit has saved the job id, and invoicr sends again
			// only after HTTP 503.
			return apperr.New(apperr.Unavailable, "No scan has this job yet")
		}
		return apperr.Wrap(apperr.Unavailable, "The scan could not be read", err)
	}
	if !slices.Contains(receiptScanActive, scan.Status) {
		return nil
	}
	if err := s.dispatchStep(ctx, scan); err != nil {
		return apperr.Wrap(apperr.Unavailable, "The scan could not continue", err)
	}
	return nil
}

func (s *ReceiptScanService) ConfirmReceiptScan(ctx context.Context, userID, id int64, req *models.ReceiptScanConfirmReq) ([]int64, error) {
	return s.confirm(ctx, userID, id, req, false)
}

func (s *ReceiptScanService) confirm(ctx context.Context, userID, id int64, req *models.ReceiptScanConfirmReq, auto bool) ([]int64, error) {
	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return nil, err
	}
	// Same fallback as the transaction insert, or the day could shift between the two.
	loc, _ := time.LoadLocation(settings.Timezone)
	if loc == nil {
		loc = time.UTC
	}
	day, err := time.ParseInLocation(time.DateOnly, req.ReceiptDate, loc)
	if err != nil {
		return nil, apperr.Wrap(apperr.Validation, "The date is not valid", err)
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

	results, err := s.confirmTx(ctx, tx, userID, id, req, day, auto)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	ids := make([]int64, 0, len(results))
	for _, result := range results {
		ids = append(ids, result.ID)
		t := result.Transaction
		if t == nil {
			continue
		}
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "create",
			Category:    "transaction",
			Description: nil,
			Payload:     utils.TransactionCreateChanges(t, t.Account.Name, t.Category.Name),
			Causer:      &userID,
		}); err != nil {
			s.logger.Warn("receipt scan transaction activity log failed", zap.Int64("scan_id", id), zap.Error(err))
		}
	}
	s.notify(userID, id)
	return ids, nil
}

func (s *ReceiptScanService) confirmTx(ctx context.Context, tx *gorm.DB, userID, id int64, req *models.ReceiptScanConfirmReq, day time.Time, auto bool) ([]models.InsertResult, error) {
	// The lock makes a second confirm wait here and then find the scan confirmed.
	scan, err := s.repo.LockReceiptScan(ctx, tx, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrReceiptScanNotFound
		}
		return nil, err
	}
	if scan.Status != models.ReceiptScanWaiting {
		return nil, ErrReceiptScanChanged
	}

	account, err := s.accRepo.FindAccountByID(ctx, tx, req.AccountID, userID, false)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidAccountID
		}
		return nil, err
	}
	if !strings.EqualFold(req.Currency, account.Currency) {
		return nil, apperr.New(apperr.Validation, fmt.Sprintf(
			"The receipt is in %s, but the account is in %s. Enter the amount and the currency of the account",
			strings.ToUpper(req.Currency), account.Currency,
		))
	}

	shop := strings.TrimSpace(req.Shop)
	parts := []models.ReceiptScanTxnReq{{Amount: req.Amount, CategoryID: req.CategoryID}}
	if len(req.Transactions) > 0 {
		parts = req.Transactions
		sum := decimal.Zero
		for _, part := range parts {
			sum = sum.Add(part.Amount)
		}
		if !sum.Equal(req.Amount) {
			return nil, apperr.New(apperr.Validation, fmt.Sprintf(
				"The items add up to %s, but the total is %s", sum.StringFixed(2), req.Amount.StringFixed(2),
			))
		}
	}

	if auto {
		// Every auto confirm of a user books to the same account, so this lock also stops two copies
		// of one receipt from passing the duplicate check together.
		if _, err := s.balanceRepo.LockBalances(ctx, tx, userID, account.ID); err != nil {
			return nil, err
		}
		exists, err := s.repo.ExpenseExists(ctx, tx, userID, day, req.Amount)
		if err != nil {
			return nil, err
		}
		if !exists {
			if exists, err = s.repo.ReceiptConfirmedBefore(ctx, tx, userID, req.ReceiptDate, req.Amount); err != nil {
				return nil, err
			}
		}
		if exists {
			return nil, ErrReceiptScanSimilarTxn
		}
	}

	results := make([]models.InsertResult, 0, len(parts))
	for i, part := range parts {
		idempotencyKey := fmt.Sprintf("receipt-scan-%d-%d", id, i+1)
		txnReq := &models.TransactionReq{
			AccountID:      account.ID,
			CategoryID:     part.CategoryID,
			Direction:      models.TxnDirectionExpense,
			Amount:         part.Amount,
			TxnDate:        day,
			IdempotencyKey: &idempotencyKey,
		}
		if description := utils.ReceiptDescription(shop, part.Name); description != "" {
			txnReq.Description = &description
		}
		result, err := s.transactions.InsertTransaction(ctx, userID, txnReq, tx)
		if err != nil {
			return nil, err
		}
		if result.Transaction != nil {
			parts[i].CategoryID = result.Transaction.CategoryID
		}
		if len(part.ItemIDs) == 0 && len(req.Transactions) > 0 {
			name := strings.TrimSpace(part.Name)
			if err := s.repo.InsertReceiptScanItem(ctx, tx, &models.ReceiptScanItem{
				ScanID: scan.ID, Position: maxReceiptItems + i, Name: name, NameKey: utils.NormalizeDescription(name),
				Amount: part.Amount, CategoryID: parts[i].CategoryID, TransactionID: &result.ID,
			}); err != nil {
				return nil, err
			}
		}
		if len(part.ItemIDs) > 0 {
			linked, err := s.repo.LinkReceiptScanItems(ctx, tx, scan.ID, part.ItemIDs, result.ID, parts[i].CategoryID)
			if err != nil {
				return nil, err
			}
			if linked != int64(len(part.ItemIDs)) {
				return nil, apperr.New(apperr.Validation, "An item is not on this receipt or is in two transactions")
			}
		}
		results = append(results, result)
	}

	updates := map[string]any{
		"status":         models.ReceiptScanConfirmed,
		"auto_confirmed": auto,
		"confirmed_at":   time.Now().UTC(),
		"shop":           shop,
		"shop_key":       utils.NormalizeDescription(shop),
		"receipt_date":   req.ReceiptDate,
		"amount":         req.Amount,
		"currency":       account.Currency,
		"category_id":    nil,
	}
	// The category of the shop comes from this link, and a receipt with many categories has none.
	if len(results) == 1 {
		updates["transaction_id"] = results[0].ID
		updates["category_id"] = parts[0].CategoryID
	}
	updated, err := s.repo.UpdateReceiptScan(ctx, tx, scan, []models.ReceiptScanStatus{models.ReceiptScanWaiting}, updates)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, ErrReceiptScanChanged
	}
	return results, nil
}

func (s *ReceiptScanService) updateWithItems(ctx context.Context, scan models.ReceiptScan, items []models.ReceiptScanItem, from []models.ReceiptScanStatus, updates map[string]any) (bool, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return false, err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	updated, err := s.repo.UpdateReceiptScan(ctx, tx, scan, from, updates)
	if err != nil || !updated {
		tx.Rollback()
		return false, err
	}
	if err := s.repo.ReplaceReceiptScanItems(ctx, tx, scan.ID, items); err != nil {
		tx.Rollback()
		return false, err
	}
	return true, tx.Commit().Error
}

// ProcessReceiptScan does one step of a scan and returns how long to wait for the next one, or 0 if
// there is none.
func (s *ReceiptScanService) ProcessReceiptScan(ctx context.Context, userID, id int64, attempt string) (time.Duration, error) {
	scan, err := s.repo.FindReceiptScanByID(ctx, nil, id, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, nil
		}
		return 0, err
	}
	if scan.IdempotencyKey != attempt {
		return 0, nil
	}
	if scan.Status != models.ReceiptScanQueued && scan.Status != models.ReceiptScanProcessing {
		return 0, s.deleteRemote(ctx, scan)
	}
	expired := time.Since(scan.StartedAt) > receiptScanTimeLimit
	timeoutMessage := fmt.Sprintf("The provider did not finish within %.0f minutes", receiptScanTimeLimit.Minutes())
	if expired && scan.ProviderJobID == nil {
		return 0, s.fail(ctx, scan, timeoutMessage)
	}

	client, err := s.client(ctx, userID)
	if err != nil {
		var appErr *apperr.Error
		if errors.As(err, &appErr) {
			return 0, s.fail(ctx, scan, appErr.Message)
		}
		return 0, err
	}
	if scan.ProviderJobID == nil {
		return s.submit(ctx, client, scan)
	}

	// A result that waits in invoicr still counts after the time limit: its webhook was lost.
	result, raw, err := client.Result(ctx, *scan.ProviderJobID)
	switch {
	case err == nil:
		return 0, s.finish(ctx, scan, result, raw)
	case expired && ctx.Err() == nil:
		return 0, s.fail(ctx, scan, timeoutMessage)
	case errors.Is(err, invoicr.ErrNotFinished):
		return receiptScanFallback, nil
	}
	return s.waitOrFail(ctx, scan, err)
}

// FailReceiptScan ends a scan whose job has no attempts left, so it does not stay active forever.
func (s *ReceiptScanService) FailReceiptScan(ctx context.Context, userID, id int64, attempt string) error {
	scan, err := s.repo.FindReceiptScanByID(ctx, nil, id, userID)
	if err != nil {
		return err
	}
	if scan.IdempotencyKey != attempt {
		return nil
	}
	return s.fail(ctx, scan, apperr.GenericMessage)
}

func (s *ReceiptScanService) submit(ctx context.Context, client *invoicr.Client, scan models.ReceiptScan) (time.Duration, error) {
	photo, err := utils.ReadFileInRoot(utils.ReceiptScanDir(scan.UserID), scan.PhotoName)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, s.fail(ctx, scan, "The photo of this scan no longer exists")
		}
		return 0, err
	}
	var categories []invoicr.Category
	if err := json.Unmarshal(scan.Categories, &categories); err != nil {
		return 0, err
	}

	jobID, err := client.Submit(ctx, scan.IdempotencyKey, invoicr.Photo{
		Name: scan.PhotoName, ContentType: scan.PhotoType, Data: photo,
	}, categories)
	if err != nil {
		return s.waitOrFail(ctx, scan, err)
	}

	updated, err := s.repo.UpdateReceiptScan(ctx, nil, scan, receiptScanActive, map[string]any{
		"status":          models.ReceiptScanProcessing,
		"provider_job_id": jobID,
	})
	if err != nil {
		// The next run sends the same key and gets the same job.
		return 0, err
	}
	if !updated {
		// The user rejected the scan while the photo was on its way.
		return 0, client.Delete(ctx, jobID)
	}
	s.notify(scan.UserID, scan.ID)
	return receiptScanFallback, nil
}

// waitOrFail tries again later if that can help. The time limit of the scan ends the tries.
func (s *ReceiptScanService) waitOrFail(ctx context.Context, scan models.ReceiptScan, cause error) (time.Duration, error) {
	if ctx.Err() != nil {
		return 0, cause
	}
	fields := []zap.Field{zap.Int64("scan_id", scan.ID), zap.Error(cause)}

	delay := receiptScanRetryDelay
	var apiErr *invoicr.Error
	if errors.As(cause, &apiErr) {
		remaining := receiptScanTimeLimit - time.Since(scan.StartedAt)
		switch {
		case apiErr.Status == http.StatusTooManyRequests && apiErr.RetryAfter < remaining:
			delay = apiErr.RetryAfter
		case apiErr.Status >= http.StatusInternalServerError && apiErr.Status != http.StatusNotImplemented:
		default:
			s.logger.Warn("provider refused a receipt scan", fields...)
			return 0, s.fail(ctx, scan, invoicr.ErrorMessage(cause))
		}
	}
	s.logger.Warn("provider is not available, the receipt scan waits", fields...)
	return delay, nil
}

func (s *ReceiptScanService) finish(ctx context.Context, scan models.ReceiptScan, result *invoicr.Result, raw json.RawMessage) error {
	if result.Status == invoicr.StatusFailed {
		message := "The provider could not read the photo"
		if result.Error != nil && result.Error.Message != "" {
			message += ": " + result.Error.Message
		}
		return s.fail(ctx, scan, message)
	}

	scan.ResultStatus = &result.Status
	if inv := result.Invoice; inv != nil {
		if inv.Seller.Name != nil {
			shop := []rune(strings.TrimSpace(*inv.Seller.Name))
			if name := string(shop[:min(len(shop), utils.MaxReceiptTextLength)]); name != "" {
				key := utils.NormalizeDescription(name)
				scan.Shop, scan.ShopKey = &name, &key
			}
		}
		if inv.IssueDate != nil {
			if day, err := time.Parse(time.DateOnly, *inv.IssueDate); err == nil {
				scan.ReceiptDate = &day
			}
		}
		if inv.Currency != nil && len(*inv.Currency) == 3 {
			currency := strings.ToUpper(*inv.Currency)
			scan.Currency = &currency
		}
		// The column holds 15 digits before the point.
		if total := inv.Totals.WithVAT; total != nil && total.Abs().LessThan(decimal.New(1, 15)) {
			scan.Amount = total
		}
	}

	remembered, err := s.shopCategory(ctx, scan)
	if err != nil {
		return err
	}
	guesses, err := s.guessedCategories(ctx, scan.UserID, result)
	if err != nil {
		return err
	}
	rules, err := s.rulesRepo.FindRules(ctx, nil, scan.UserID, true)
	if err != nil {
		return err
	}
	scan.CategoryID = remembered
	if remembered == nil && scan.Amount != nil {
		if scan.CategoryID, err = s.ruleCategory(ctx, scan.UserID, rules, utils.SafeString(scan.Shop), *scan.Amount); err != nil {
			return err
		}
	}
	if scan.CategoryID == nil {
		scan.CategoryID = guesses[invoicr.ReceiptID]
	}

	items, allKnown, err := s.scanItems(ctx, scan, result, guesses, rules)
	if err != nil {
		return err
	}
	scan.Items = items

	updated, err := s.updateWithItems(ctx, scan, items, receiptScanActive, map[string]any{
		"status":        models.ReceiptScanWaiting,
		"result_status": scan.ResultStatus,
		"result":        raw,
		"shop":          scan.Shop,
		"shop_key":      scan.ShopKey,
		"receipt_date":  scan.ReceiptDate,
		"amount":        scan.Amount,
		"currency":      scan.Currency,
		"category_id":   scan.CategoryID,
	})
	if err != nil {
		return err
	}
	if updated {
		if (len(items) > 0 && allKnown) || (len(items) == 0 && remembered != nil) {
			s.autoConfirm(ctx, scan)
		}
		s.notify(scan.UserID, scan.ID)
	}
	return s.deleteRemote(ctx, scan)
}

// autoConfirm leaves the scan waiting for the user if a condition does not hold.
func (s *ReceiptScanService) autoConfirm(ctx context.Context, scan models.ReceiptScan) {
	if *scan.ResultStatus != invoicr.StatusOK || scan.Shop == nil || scan.ReceiptDate == nil ||
		scan.Amount == nil || !scan.Amount.IsPositive() || scan.Currency == nil {
		return
	}
	fields := []zap.Field{zap.Int64("scan_id", scan.ID), zap.Int64("user_id", scan.UserID)}

	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, scan.UserID)
	if err != nil {
		s.logger.Warn("receipt scan auto confirm could not read the settings", append(fields, zap.Error(err))...)
		return
	}
	if !settings.ReceiptScanEnabled || !settings.ReceiptScanAutoConf || settings.ReceiptScanAccountID == nil {
		return
	}

	transactions := make([]models.ReceiptScanTxnReq, 0, len(scan.Items))
	for _, item := range scan.Items {
		transactions = append(transactions, models.ReceiptScanTxnReq{
			ItemIDs: []int64{item.ID}, Name: item.Name, Amount: item.Amount, CategoryID: item.CategoryID,
		})
	}
	_, err = s.confirm(ctx, scan.UserID, scan.ID, &models.ReceiptScanConfirmReq{
		AccountID:    *settings.ReceiptScanAccountID,
		Shop:         *scan.Shop,
		ReceiptDate:  scan.ReceiptDate.Format(time.DateOnly),
		Amount:       *scan.Amount,
		Currency:     *scan.Currency,
		CategoryID:   scan.CategoryID,
		Transactions: transactions,
	}, true)
	if err != nil {
		s.logger.Info("receipt scan waits for the user", append(fields, zap.Error(err))...)
	}
}

func (s *ReceiptScanService) shopCategory(ctx context.Context, scan models.ReceiptScan) (*int64, error) {
	if scan.ShopKey == nil {
		return nil, nil
	}
	return s.repo.FindShopCategoryID(ctx, nil, scan.UserID, *scan.ShopKey)
}

// guessedCategories maps a line id, or invoicr.ReceiptID, to a category that still exists.
func (s *ReceiptScanService) guessedCategories(ctx context.Context, userID int64, result *invoicr.Result) (map[string]*int64, error) {
	guesses := make(map[string]*int64, len(result.Classification))
	existing := map[string]*int64{}
	for _, c := range result.Classification {
		if c.Category == nil {
			continue
		}
		categoryID, checked := existing[c.Category.ID]
		if !checked {
			if id, err := strconv.ParseInt(c.Category.ID, 10, 64); err == nil {
				category, err := s.txnRepo.FindCategoryByID(ctx, nil, id, userID, false)
				if err == nil {
					categoryID = &category.ID
				} else if !errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, err
				}
			}
			existing[c.Category.ID] = categoryID
		}
		guesses[c.ID] = categoryID
	}
	return guesses, nil
}

func (s *ReceiptScanService) ruleCategory(ctx context.Context, userID int64, rules []models.Rule, description string, amount decimal.Decimal) (*int64, error) {
	for _, id := range utils.MatchingRuleCategories(rules, description, amount, models.TxnDirectionExpense) {
		category, err := s.txnRepo.FindCategoryByID(ctx, nil, id, userID, false)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return nil, err
		}
		if category.Classification == "expense" {
			return &category.ID, nil
		}
	}
	return nil, nil
}

// scanItems returns no items if the lines do not add up to the total: the receipt is then one amount.
// allKnown is true if the user has confirmed every item in this shop before.
func (s *ReceiptScanService) scanItems(ctx context.Context, scan models.ReceiptScan, result *invoicr.Result, guesses map[string]*int64, rules []models.Rule) (items []models.ReceiptScanItem, allKnown bool, err error) {
	if result.Invoice == nil || scan.Amount == nil {
		return nil, false, nil
	}
	if c := result.Checks; c != nil && c.LineAmountsMatch != nil && !*c.LineAmountsMatch {
		return nil, false, nil
	}

	sum := decimal.Zero
	for i, line := range result.Invoice.Lines {
		name := []rune(strings.TrimSpace(line.Name))
		if line.AmountWithVAT == nil || len(name) == 0 {
			return nil, false, nil
		}
		if line.AmountWithVAT.IsZero() {
			continue
		}
		sum = sum.Add(*line.AmountWithVAT)
		item := models.ReceiptScanItem{
			ScanID: scan.ID, Position: i, Name: string(name[:min(len(name), utils.MaxReceiptTextLength)]),
			Amount: *line.AmountWithVAT, CategoryID: guesses[line.ID],
		}
		item.NameKey = utils.NormalizeDescription(item.Name)
		if item.CategoryID == nil {
			item.CategoryID = scan.CategoryID
		}
		items = append(items, item)
	}
	if len(items) == 0 || len(items) > maxReceiptItems || !sum.Equal(*scan.Amount) {
		return nil, false, nil
	}

	shop := utils.SafeString(scan.Shop)
	for i, item := range items {
		// A rule that matches the shop alone says nothing about one item in it.
		var itemRules []models.Rule
		for _, rule := range rules {
			if !rule.Matches(shop, item.Amount, models.TxnDirectionExpense) {
				itemRules = append(itemRules, rule)
			}
		}
		id, err := s.ruleCategory(ctx, scan.UserID, itemRules, utils.ReceiptDescription(shop, item.Name), item.Amount)
		if err != nil {
			return nil, false, err
		}
		if id != nil {
			items[i].CategoryID = id
		}
	}
	if scan.ShopKey == nil {
		return items, false, nil
	}

	known, err := s.repo.FindKnownReceiptItems(ctx, nil, scan.UserID, *scan.ShopKey, maxKnownItems)
	if err != nil {
		return nil, false, err
	}
	allKnown = true
	for i := range items {
		if id := utils.KnownItemCategory(known, items[i].NameKey); id != nil {
			items[i].CategoryID = id
		} else {
			allKnown = false
		}
	}
	return items, allKnown, nil
}

func (s *ReceiptScanService) fail(ctx context.Context, scan models.ReceiptScan, message string) error {
	updated, err := s.repo.UpdateReceiptScan(ctx, nil, scan, receiptScanActive, map[string]any{
		"status": models.ReceiptScanFailed,
		"error":  message,
	})
	if err != nil {
		return err
	}
	if updated {
		s.notify(scan.UserID, scan.ID)
	}
	return s.deleteRemote(ctx, scan)
}

// deleteRemote removes the photo and the result from invoicr, which keeps them for 30 days otherwise.
func (s *ReceiptScanService) deleteRemote(ctx context.Context, scan models.ReceiptScan) error {
	if scan.ProviderJobID == nil {
		return nil
	}
	client, err := s.client(ctx, scan.UserID)
	if err != nil {
		s.logger.Warn("receipt scan stays at the provider", zap.Int64("scan_id", scan.ID), zap.Error(err))
		return nil
	}
	return client.Delete(ctx, *scan.ProviderJobID)
}

// CleanUpReceiptScans keeps the confirmed rows: the remembered categories and the duplicate check read them.
func (s *ReceiptScanService) CleanUpReceiptScans(ctx context.Context) (int, error) {
	scans, err := s.repo.FindExpiredReceiptScans(ctx, nil)
	if err != nil {
		return 0, err
	}

	cleaned := 0
	var failures []error
	for _, scan := range scans {
		if err := ctx.Err(); err != nil {
			return cleaned, errors.Join(append(failures, err)...)
		}
		removed, err := s.cleanUp(ctx, scan, scan.Status == models.ReceiptScanConfirmed)
		if err != nil {
			failures = append(failures, fmt.Errorf("receipt scan %d: %w", scan.ID, err))
			continue
		}
		if removed {
			cleaned++
		}
	}
	return cleaned, errors.Join(failures...)
}

// The file goes before the commit: if either fails, the row stays and the next try finds it again.
func (s *ReceiptScanService) cleanUp(ctx context.Context, scan models.ReceiptScan, keepRow bool) (bool, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var updated bool
	if keepRow {
		updated, err = s.repo.UpdateReceiptScan(ctx, tx, scan, []models.ReceiptScanStatus{models.ReceiptScanConfirmed}, map[string]any{
			"photo_removed_at": time.Now().UTC(),
		})
	} else {
		updated, err = s.repo.DeleteReceiptScan(ctx, tx, scan)
	}
	if err != nil || !updated {
		return false, err
	}

	err = utils.RemoveFileInRoot(utils.ReceiptScanDir(scan.UserID), scan.PhotoName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, tx.Commit().Error
}

func (s *ReceiptScanService) requireEnabled(ctx context.Context, userID int64) error {
	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return err
	}
	if !settings.ReceiptScanEnabled {
		return ErrReceiptScanDisabled
	}
	if s.cfg.ReceiptScanningWebhookSecret == "" {
		return ErrReceiptScanNoSecret
	}
	_, err = s.client(ctx, userID)
	return err
}

func (s *ReceiptScanService) client(ctx context.Context, userID int64) (*invoicr.Client, error) {
	general, err := s.settingsRepo.FetchGeneralSettings(ctx, nil)
	if err != nil {
		return nil, err
	}
	settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
	if err != nil {
		return nil, err
	}
	if general.ReceiptScanningProviderURL == nil || settings.ReceiptScanAPIKey == nil || s.cfg.EncryptionKey == "" {
		return nil, ErrReceiptScanNotSetUp
	}
	key, err := utils.DecryptString(s.cfg.EncryptionKey, *settings.ReceiptScanAPIKey, utils.ReceiptScanKeyPurpose(userID))
	if err != nil {
		return nil, ErrReceiptScanBadCipher
	}
	return invoicr.NewClient(*general.ReceiptScanningProviderURL, key), nil
}

func (s *ReceiptScanService) scanCategories(ctx context.Context, userID int64) (json.RawMessage, error) {
	records, err := s.repo.FindMostUsedExpenseCategories(ctx, nil, userID, invoicr.MaxCategories)
	if err != nil {
		return nil, err
	}
	categories := make([]invoicr.Category, 0, len(records))
	seen := make(map[string]bool, len(records))
	for _, c := range records {
		path := strings.TrimSpace(c.DisplayName)
		// invoicr answers with the path, so two equal ones cannot be told apart.
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		categories = append(categories, invoicr.Category{ID: strconv.FormatInt(c.ID, 10), Path: path})
	}
	return json.Marshal(categories)
}

func (s *ReceiptScanService) dispatchScan(ctx context.Context, scan models.ReceiptScan) error {
	if err := s.dispatchStep(ctx, scan); err != nil {
		if failErr := s.fail(ctx, scan, "The scan could not be started"); failErr != nil {
			s.logger.Error("failed to mark receipt scan as failed", zap.Int64("scan_id", scan.ID), zap.Error(failErr))
		}
		return err
	}
	s.notify(scan.UserID, scan.ID)
	return nil
}

func (s *ReceiptScanService) dispatchStep(ctx context.Context, scan models.ReceiptScan) error {
	return s.jobDispatcher.Dispatch(ctx, jobqueue.ReceiptScanArgs{
		ScanID: scan.ID, UserID: scan.UserID, Attempt: scan.IdempotencyKey,
	})
}

func (s *ReceiptScanService) notify(userID, id int64) {
	s.broadcaster.Send(userID, ws.Event{Type: ws.TypeReceiptScanUpdated, Payload: ws.ReceiptScanPayload{ScanID: id}})
}
