package jobs

import (
	"context"
	"wealth-warden/internal/jobqueue"

	"github.com/riverqueue/river"
	"go.uber.org/zap"
)

type vehicleSyncer interface {
	StartVehicleValuations(ctx context.Context) (int, error)
}

type VehicleValuationSyncWorker struct {
	river.WorkerDefaults[jobqueue.VehicleValuationSyncArgs]
	logger   *zap.Logger
	vehicles vehicleSyncer
}

func NewVehicleValuationSyncWorker(logger *zap.Logger, vehicles vehicleSyncer) *VehicleValuationSyncWorker {
	return &VehicleValuationSyncWorker{logger: logger, vehicles: vehicles}
}

func (w *VehicleValuationSyncWorker) Work(ctx context.Context, _ *river.Job[jobqueue.VehicleValuationSyncArgs]) error {
	started, err := w.vehicles.StartVehicleValuations(ctx)
	if err != nil {
		w.logger.Error("vehicle valuation sync failed", zap.Int("started", started), zap.Error(err))
		return err
	}
	w.logger.Info("Vehicle valuations started", zap.Int("started", started))
	return nil
}
