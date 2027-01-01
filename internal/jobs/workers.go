package jobs

import (
	"wealth-warden/internal/bootstrap"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/repositories"
	"wealth-warden/pkg/finance"

	"github.com/riverqueue/river"
	"go.uber.org/zap"
)

const defaultWorkers = 4

func RegisterWorkers(workers *river.Workers, c *bootstrap.ServiceContainer, logger *zap.Logger) error {
	loggingRepo := repositories.NewLoggingRepository(c.DB)
	notificationRepo := repositories.NewNotificationRepository(c.DB)
	concurrentWorkers := c.Config.Scheduler.ConcurrentWorkers

	priceLogger := logger.Named(jobqueue.TypeAssetPriceSync)
	priceClient, err := finance.NewPriceFetchClient(c.Config.FinanceAPIBaseURL, priceLogger)
	if err != nil {
		priceLogger.Warn("Failed to create price fetch client", zap.Error(err))
	}

	historyLogger := logger.Named(jobqueue.TypeAssetHistoryBackfill)
	balanceLogger := logger.Named(jobqueue.TypeBalanceBackfill)
	recurringLogger := logger.Named(jobqueue.TypeRecurringTransactions)

	add := []func() error{
		func() error {
			return river.AddWorkerSafely(workers, NewActivityLogWorker(loggingRepo))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewNotificationWorker(notificationRepo, c.Hub))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewRecalculateAssetPnLWorker(logger.Named("pnl_sync"), c.InvestmentService, c.Hub))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewSyncAssetAfterTradeWorker(logger.Named("asset_sync"), c.InvestmentService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewRecalculateTemplateTimezoneWorker(logger.Named("template_tz"), c.TransactionService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewGenerateCategoryReportWorker(logger.Named("category_report"), c.AnalyticsService, c.Hub))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewExportWorker(logger.Named("export"), c.ExportService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewImportWorker(logger.Named("import"), c.ImportService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewImportDeleteWorker(logger.Named("import_delete"), c.ImportService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewMergeCategoriesWorker(logger.Named("category_merge"), c.TransactionService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewApplyRulesWorker(logger.Named("apply_rules"), c.RulesService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewReceiptScanWorker(logger.Named("receipt_scan"), c.ReceiptScanService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewReceiptCleanupWorker(logger.Named("receipt_cleanup"), c.ReceiptScanService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewVehicleValuationWorker(logger.Named("vehicle_valuation"), c.VehicleValuationService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewVehicleValuationSyncWorker(logger.Named("vehicle_valuation_sync"), c.VehicleValuationService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewMergeAccountsWorker(logger.Named("account_merge"), c.AccountService))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewBackfillAssetCashFlowsWorker(logger.Named("cashflow_backfill"), c.InvestmentService, concurrentWorkers))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewCorrectFeeAccountingWorker(logger.Named("fee_correction"), c.InvestmentService, concurrentWorkers))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewBackfillIncomeFXRatesWorker(logger.Named("income_fx_backfill"), c.InvestmentService, concurrentWorkers))
		},
		func() error {
			return river.AddWorkerSafely(workers, NewMigrateZeroCostTradesWorker(logger.Named("zero_cost_migration"), c.BackofficeService))
		},
		func() error {
			job := NewAssetPriceHistoryBackfillJob(historyLogger, c.InvestmentService, concurrentWorkers)
			return river.AddWorkerSafely(workers, NewAssetPriceHistoryBackfillWorker(historyLogger, job))
		},
		func() error {
			job := NewBalanceBackfillJob(
				balanceLogger,
				c.UserService,
				c.BalanceService,
				c.JobDispatcher,
				c.Config.Scheduler.BalanceBatchSize,
				c.Config.Scheduler.ReconcileBatchSize,
			)
			return river.AddWorkerSafely(workers, NewBalanceBackfillWorker(balanceLogger, job))
		},
		func() error {
			logger := logger.Named(jobqueue.TypeBalanceBackfillBatch)
			return river.AddWorkerSafely(workers, NewBalanceBackfillBatchWorker(logger, c.AccountService))
		},
		func() error {
			logger := logger.Named(jobqueue.TypeBalanceReconcileBatch)
			return river.AddWorkerSafely(workers, NewBalanceReconcileBatchWorker(logger, c.BalanceService))
		},
		func() error {
			templates := NewAutomateTemplateJob(recurringLogger.Named("templates"), c.TransactionService, c.NotifDispatcher, concurrentWorkers)
			goals := NewAutoFundGoalsJob(recurringLogger.Named("savings_goals"), c.SavingsService, c.NotifDispatcher, concurrentWorkers)
			return river.AddWorkerSafely(workers, NewRecurringTransactionsWorker(recurringLogger, templates.Run, goals.Run))
		},
		func() error {
			job := NewAssetPriceSyncJob(priceLogger, c.InvestmentService, priceClient, c.NotifDispatcher, concurrentWorkers)
			return river.AddWorkerSafely(workers, NewAssetPriceSyncWorker(priceLogger, job))
		},
	}

	for _, register := range add {
		if err := register(); err != nil {
			return err
		}
	}
	return nil
}
