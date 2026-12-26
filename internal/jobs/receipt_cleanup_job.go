package jobs

import (
	"context"
	"time"
	"wealth-warden/internal/jobqueue"

	"github.com/riverqueue/river"
	"go.uber.org/zap"
)

type receiptCleaner interface {
	CleanUpReceiptScans(ctx context.Context) (int, error)
}

type ReceiptCleanupWorker struct {
	river.WorkerDefaults[jobqueue.ReceiptCleanupArgs]
	logger *zap.Logger
	scans  receiptCleaner
}

func NewReceiptCleanupWorker(logger *zap.Logger, scans receiptCleaner) *ReceiptCleanupWorker {
	return &ReceiptCleanupWorker{logger: logger, scans: scans}
}

func (w *ReceiptCleanupWorker) Timeout(*river.Job[jobqueue.ReceiptCleanupArgs]) time.Duration {
	return 10 * time.Minute
}

func (w *ReceiptCleanupWorker) Work(ctx context.Context, _ *river.Job[jobqueue.ReceiptCleanupArgs]) error {
	cleaned, err := w.scans.CleanUpReceiptScans(ctx)
	if err != nil {
		w.logger.Error("receipt cleanup failed", zap.Int("cleaned", cleaned), zap.Error(err))
		return err
	}
	w.logger.Info("Receipt cleanup completed", zap.Int("cleaned", cleaned))
	return nil
}
