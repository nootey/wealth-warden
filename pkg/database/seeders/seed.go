package seeders

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"time"
	"wealth-warden/internal/config"
	"wealth-warden/pkg/database/seeders/workers"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

type SeederFunc func(ctx context.Context, db *gorm.DB, cfg *config.Config) error

type SeederWorkers struct {
	Name  string
	Func  SeederFunc
	Basic bool
	Full  bool
	Bulk  bool
	NoTx  bool // seeder drives services that begin their own transactions; must run on a raw DB handle
}

func clearStorage() error {
	storagePath := "./storage"

	// Whitelist of folders to preserve
	whitelist := []string{
		"mailer-templates",
		"migrations",
	}

	entries, err := os.ReadDir(storagePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read storage directory: %w", err)
	}

	for _, entry := range entries {

		// Skip whitelisted folders
		if slices.Contains(whitelist, entry.Name()) {
			continue
		}

		// In Docker these folders are volumes, which can be emptied but not removed
		paths := []string{filepath.Join(storagePath, entry.Name())}
		if entry.IsDir() {
			paths, err = filepath.Glob(filepath.Join(paths[0], "*"))
			if err != nil {
				return fmt.Errorf("failed to list %s: %w", entry.Name(), err)
			}
		}

		for _, path := range paths {
			if err := os.RemoveAll(path); err != nil {
				return fmt.Errorf("failed to remove %s: %w", path, err)
			}
		}
	}

	return nil
}

func SeedDatabase(ctx context.Context, db *gorm.DB, logger *zap.Logger, cfg *config.Config, seederType string, seederName ...string) error {
	var seeders []SeederWorkers

	// Order matters — dependencies must run before dependants
	allSeeders := []SeederWorkers{
		{Name: "SeedDefaultSettings", Func: workers.SeedDefaultSettings, Basic: true, Full: true, Bulk: true},
		{Name: "SeedRolesAndPermissions", Func: workers.SeedRolesAndPermissions, Basic: true, Full: true, Bulk: true},
		{Name: "SeedRootUser", Func: workers.SeedRootUser, Basic: true, Full: true, Bulk: true},
		{Name: "SeedMemberUser", Func: workers.SeedMemberUser, Basic: false, Full: true},
		{Name: "SeedAccountTypes", Func: workers.SeedAccountTypes, Basic: true, Full: true, Bulk: true},
		{Name: "SeedCategories", Func: workers.SeedCategories, Basic: true, Full: true, Bulk: true},
		{Name: "SeedAccounts", Func: workers.SeedAccounts, Basic: false, Full: true},
		{Name: "SeedTransactions", Func: workers.SeedTransactions, Basic: false, Full: true},
		{Name: "SeedSavingGoals", Func: workers.SeedSavingGoals, Basic: false, Full: true},
		{Name: "SeedInvestments", Func: workers.SeedInvestments, Basic: false, Full: true, NoTx: true},
		{Name: "SeedBulkUsers", Func: workers.SeedBulkUsers, Basic: false, Full: false, Bulk: true, NoTx: true},
	}

	switch seederType {
	case "full":
		if err := clearStorage(); err != nil {
			return err
		}
		for _, worker := range allSeeders {
			if worker.Full {
				seeders = append(seeders, worker)
			}
		}
	case "basic":
		if err := clearStorage(); err != nil {
			return err
		}
		for _, worker := range allSeeders {
			if worker.Basic {
				seeders = append(seeders, worker)
			}
		}
	case "bulk":
		// Deliberately no clearStorage: bulk runs on top of whatever is there,
		// so it can be layered onto an existing full seed
		for _, worker := range allSeeders {
			if worker.Bulk {
				seeders = append(seeders, worker)
			}
		}
	case "individual":
		if len(seederName) == 0 {
			return errors.New("seeder name required for individual seeder type")
		}
		var found *SeederWorkers
		for i := range allSeeders {
			if allSeeders[i].Name == seederName[0] {
				found = &allSeeders[i]
				break
			}
		}
		if found == nil {
			return fmt.Errorf("unknown seeder: %s", seederName[0])
		}
		seeders = []SeederWorkers{*found}
	default:
		return fmt.Errorf("unknown seeder type: %s", seederType)
	}

	runSeeder := func(tx *gorm.DB, worker SeederWorkers) error {
		// Get the function name using reflection
		seederName := getFunctionName(worker.Func)

		// Run the seeder
		if err := worker.Func(ctx, tx, cfg); err != nil {
			return fmt.Errorf("seeder %s failed: %w", seederName, err)
		}

		// Print status
		logger.Info("Seeder completed",
			zap.String("timestamp", time.Now().Format("2006/01/02 15:04:05")),
			zap.String("status", "OK"),
			zap.String("seeder", seederName),
		)

		return nil
	}

	// Execute seeders within a transaction
	err := db.Transaction(func(tx *gorm.DB) error {
		for _, worker := range seeders {
			if worker.NoTx {
				continue
			}
			if err := runSeeder(tx, worker); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to run seeders: %w", err)
	}

	// NoTx seeders begin their own transactions internally, which fails inside
	// an already-open transaction — run them after the main batch commits
	for _, worker := range seeders {
		if !worker.NoTx {
			continue
		}
		if err := runSeeder(db, worker); err != nil {
			return fmt.Errorf("failed to run seeders: %w", err)
		}
	}

	logger.Info("Database seeding completed successfully.")
	return nil
}

func getFunctionName(i interface{}) string {
	return runtime.FuncForPC(reflect.ValueOf(i).Pointer()).Name()
}
