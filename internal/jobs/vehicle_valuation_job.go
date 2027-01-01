package jobs

import (
	"context"
	"time"
	"wealth-warden/internal/jobqueue"

	"github.com/riverqueue/river"
	"go.uber.org/zap"
)

type vehicleValuer interface {
	ProcessVehicleValuation(ctx context.Context, userID, id int64) (time.Duration, error)
	FailVehicleValuation(ctx context.Context, userID, id int64) error
}

type VehicleValuationWorker struct {
	river.WorkerDefaults[jobqueue.VehicleValuationArgs]
	logger     *zap.Logger
	valuations vehicleValuer
}

func NewVehicleValuationWorker(logger *zap.Logger, valuations vehicleValuer) *VehicleValuationWorker {
	return &VehicleValuationWorker{logger: logger, valuations: valuations}
}

func (w *VehicleValuationWorker) Work(ctx context.Context, job *river.Job[jobqueue.VehicleValuationArgs]) error {
	args := job.Args

	wait, err := w.valuations.ProcessVehicleValuation(ctx, args.UserID, args.ValuationID)
	if err != nil {
		w.logger.Error("vehicle valuation failed", zap.Int64("valuation_id", args.ValuationID), zap.Error(err))
		if job.Attempt >= job.MaxAttempts {
			if failErr := w.valuations.FailVehicleValuation(ctx, args.UserID, args.ValuationID); failErr != nil {
				w.logger.Error("failed to mark vehicle valuation as failed", zap.Int64("valuation_id", args.ValuationID), zap.Error(failErr))
			}
		}
		return err
	}
	if wait > 0 {
		return river.JobSnooze(wait)
	}
	return nil
}
