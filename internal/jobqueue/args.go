package jobqueue

import (
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// River's default set also holds `completed`, which would block a re-run while
// the finished row is still in the table.
var InFlightStates = []rivertype.JobState{
	rivertype.JobStateAvailable,
	rivertype.JobStatePending,
	rivertype.JobStateRetryable,
	rivertype.JobStateRunning,
	rivertype.JobStateScheduled,
}

type ActivityLogArgs struct {
	Event       string
	Category    string
	Description *string
	Payload     *utils.Changes
	Causer      *int64
}

func (ActivityLogArgs) Kind() string { return TypeActivityLog }

type NotificationArgs struct {
	Payload models.Notification
}

func (NotificationArgs) Kind() string { return TypeNotification }

type RecalculateAssetPnLArgs struct {
	UserID    int64
	AssetID   *int64 // nil = all assets for the account
	AccountID *int64 // nil = single asset mode
}

func (RecalculateAssetPnLArgs) Kind() string { return TypeRecalculateAssetPnL }

type SyncAssetAfterTradeArgs struct {
	UserID         int64
	AssetID        int64
	Ticker         string
	InvestmentType models.InvestmentType
	TradeDate      time.Time
}

func (SyncAssetAfterTradeArgs) Kind() string { return TypeSyncAssetAfterTrade }

type RecalculateTemplateTimezoneArgs struct {
	UserID      int64
	OldTimezone string
	NewTimezone string
}

func (RecalculateTemplateTimezoneArgs) Kind() string { return TypeRecalculateTemplateTZ }

type GenerateCategoryReportArgs struct {
	ReportID int64
	UserID   int64
	Params   models.CategoryReportParams
}

func (GenerateCategoryReportArgs) Kind() string { return TypeGenerateCategoryReport }

type BackfillAssetCashFlowsArgs struct{}

func (BackfillAssetCashFlowsArgs) Kind() string { return TypeBackfillAssetCashFlows }

func (BackfillAssetCashFlowsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueRebuild}
}

type CorrectFeeAccountingArgs struct{}

func (CorrectFeeAccountingArgs) Kind() string { return TypeCorrectFeeAccounting }

func (CorrectFeeAccountingArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueRebuild}
}

type BackfillIncomeFXRatesArgs struct{}

func (BackfillIncomeFXRatesArgs) Kind() string { return TypeBackfillIncomeFXRates }

func (BackfillIncomeFXRatesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueRebuild}
}

// Internal* fields are worker-only and never rendered in the client.
type MergeCategoriesArgs struct {
	UserID                        int64
	InternalSourceCategoryID      int64
	InternalDestinationCategoryID int64
	SourceCategory                string
	DestinationCategory           string
}

func (MergeCategoriesArgs) Kind() string { return TypeMergeCategories }

// Internal* fields are worker-only and never rendered in the client.
type MergeAccountsArgs struct {
	UserID                       int64
	InternalSourceAccountID      int64
	InternalDestinationAccountID int64
	SourceAccount                string
	DestinationAccount           string
}

func (MergeAccountsArgs) Kind() string { return TypeMergeAccounts }

type MigrateZeroCostTradesArgs struct{}

func (MigrateZeroCostTradesArgs) Kind() string { return TypeMigrateZeroCostTrades }

// Shares the rebuild queue: the migration rewrites trades the rebuild jobs read.
func (MigrateZeroCostTradesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueRebuild}
}

type AssetPriceHistoryBackfillArgs struct{}

func (AssetPriceHistoryBackfillArgs) Kind() string { return TypeAssetHistoryBackfill }

type BalanceBackfillArgs struct{}

func (BalanceBackfillArgs) Kind() string { return TypeBalanceBackfill }

type BalanceBackfillBatchArgs struct {
	UserIDs []int64
}

func (BalanceBackfillBatchArgs) Kind() string { return TypeBalanceBackfillBatch }

func (BalanceBackfillBatchArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueScheduler}
}

type BalanceReconcileBatchArgs struct {
	AccountIDs []int64
}

func (BalanceReconcileBatchArgs) Kind() string { return TypeBalanceReconcileBatch }

func (BalanceReconcileBatchArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueScheduler}
}

type RecurringTransactionsArgs struct{}

func (RecurringTransactionsArgs) Kind() string { return TypeRecurringTransactions }

type AssetPriceSyncArgs struct{}

func (AssetPriceSyncArgs) Kind() string { return TypeAssetPriceSync }

type ImportArgs struct {
	ImportID    int64 `river:"unique"`
	UserID      int64
	SubType     string `river:"unique"`
	Source      string
	CheckAccID  int64
	UseBalances bool
	Mappings    []models.TransferMapping
}

func (ImportArgs) Kind() string { return TypeImport }

// Rebuild queue and no retry: it mutates balances and must not replay a partial apply.
func (ImportArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       QueueRebuild,
		MaxAttempts: 1,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: InFlightStates},
	}
}

type ImportDeleteArgs struct {
	ImportID int64 `river:"unique"`
	UserID   int64
}

func (ImportDeleteArgs) Kind() string { return TypeImportDelete }

// Rebuild queue and no retry: it reverses balances and must not replay a partial apply.
func (ImportDeleteArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       QueueRebuild,
		MaxAttempts: 1,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByState: InFlightStates},
	}
}

type ExportArgs struct {
	ExportID int64
	UserID   int64
}

func (ExportArgs) Kind() string { return TypeExport }

type ApplyRulesArgs struct {
	UserID int64
}

func (ApplyRulesArgs) Kind() string { return TypeApplyRules }

// One in-flight run per user: a second click while a run is queued or running is
// dropped. Re-running is safe, so retries keep the default policy.
func (ApplyRulesArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: InFlightStates},
	}
}

// Attempt is the scan's idempotency key. A job of an earlier attempt finds another key and stops.
type ReceiptScanArgs struct {
	ScanID  int64
	UserID  int64
	Attempt string
}

func (ReceiptScanArgs) Kind() string { return TypeReceiptScan }

type ReceiptCleanupArgs struct{}

func (ReceiptCleanupArgs) Kind() string { return TypeReceiptCleanup }

type VehicleValuationArgs struct {
	ValuationID int64
	UserID      int64
}

func (VehicleValuationArgs) Kind() string { return TypeVehicleValuation }

type VehicleValuationSyncArgs struct{}

func (VehicleValuationSyncArgs) Kind() string { return TypeVehicleValuationSync }
