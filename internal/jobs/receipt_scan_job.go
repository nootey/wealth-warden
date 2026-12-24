package jobs

import (
	"context"
	"time"
	"wealth-warden/internal/jobqueue"

	"github.com/riverqueue/river"
	"go.uber.org/zap"
)

type receiptScanner interface {
	ProcessReceiptScan(ctx context.Context, userID, id int64, attempt string) (time.Duration, error)
	FailReceiptScan(ctx context.Context, userID, id int64, attempt string) error
}

type ReceiptScanWorker struct {
	river.WorkerDefaults[jobqueue.ReceiptScanArgs]
	logger *zap.Logger
	scans  receiptScanner
}

func NewReceiptScanWorker(logger *zap.Logger, scans receiptScanner) *ReceiptScanWorker {
	return &ReceiptScanWorker{logger: logger, scans: scans}
}

func (w *ReceiptScanWorker) Work(ctx context.Context, job *river.Job[jobqueue.ReceiptScanArgs]) error {
	args := job.Args

	wait, err := w.scans.ProcessReceiptScan(ctx, args.UserID, args.ScanID, args.Attempt)
	if err != nil {
		w.logger.Error("receipt scan failed", zap.Int64("scan_id", args.ScanID), zap.Error(err))
		if job.Attempt >= job.MaxAttempts {
			if failErr := w.scans.FailReceiptScan(ctx, args.UserID, args.ScanID, args.Attempt); failErr != nil {
				w.logger.Error("failed to mark receipt scan as failed", zap.Int64("scan_id", args.ScanID), zap.Error(failErr))
			}
		}
		return err
	}
	if wait > 0 {
		return river.JobSnooze(wait)
	}
	return nil
}
