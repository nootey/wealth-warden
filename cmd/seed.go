package main

import (
	"context"
	"errors"
	"fmt"
	"time"
	"wealth-warden/internal/config"
	"wealth-warden/pkg/database"
	"wealth-warden/pkg/database/seeders"

	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

var seedCmd = &cobra.Command{
	Use:   "seed [type] [name]",
	Short: "Run database seeders",
	Args:  cobra.MaximumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		seedType := "help"
		seedLogger := logger.Named("seeder")

		if len(args) > 0 {
			seedType = args[0]
		}

		var seederName string
		if len(args) > 1 {
			seederName = args[1]
		}

		timeout, err := cmd.Flags().GetDuration("timeout")
		if err != nil {
			return err
		}
		users, err := cmd.Flags().GetInt("users")
		if err != nil {
			return err
		}
		if users > 0 {
			cfg.Seed.Bulk.Users = users
		}
		lean, err := cmd.Flags().GetBool("lean")
		if err != nil {
			return err
		}
		if lean {
			cfg.Seed.Bulk.Lean = true
		}

		// Pick fields one by one: the full config holds passwords, and Loki collects this log
		seedLogger.Info("Loaded the configuration",
			zap.String("seed_type", seedType),
			zap.Bool("release", cfg.Release),
			zap.String("db_host", cfg.Database.Host),
			zap.Int("db_port", cfg.Database.Port),
			zap.String("db_name", cfg.Database.DBName),
			zap.Int("bulk_users", cfg.Seed.Bulk.Users),
			zap.Int("bulk_years", cfg.Seed.Bulk.Years),
			zap.Int("bulk_txns_per_user", cfg.Seed.Bulk.TxnsPerUser),
			zap.Bool("bulk_lean", cfg.Seed.Bulk.Lean),
		)

		return runSeeders(seedType, seederName, cfg, seedLogger, timeout)
	},
}

func init() {
	seedCmd.Flags().Duration("timeout", 30*time.Minute, "Maximum time the seeding run may take")
	seedCmd.Flags().Int("users", 0, "Override SEED_BULK_USERS for a bulk run")
	seedCmd.Flags().Bool("lean", false, "Bulk run without saving goals and investments")
}

var validSeedTypes = map[string]bool{
	"full":       true,
	"basic":      true,
	"bulk":       true,
	"individual": true,
	"help":       true,
}

func isValidSeedType(seedType string) bool {
	return validSeedTypes[seedType]
}

func runSeeders(seedType string, seederName string, cfg *config.Config, logger *zap.Logger, timeout time.Duration) error {
	if !isValidSeedType(seedType) {
		return fmt.Errorf("invalid seed type: %s", seedType)
	}

	if seedType == "help" {
		return errors.New("\n Provide an additional argument to the seeder function. Valid arguments are: full, basic, bulk, individual <name>")
	}

	if seedType == "individual" && seederName == "" {
		return errors.New("seeder name required for individual type")
	}

	logger.Info("Starting database seeding")

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	dbLogger := logger.Named("database")
	gormDB, err := database.ConnectToPostgres(ctx, cfg, dbLogger)
	if err != nil {
		return fmt.Errorf("failed to connect to Postgres: %v", err)
	}

	args := []string{}
	if seederName != "" {
		args = append(args, seederName)
	}

	if err := seeders.SeedDatabase(ctx, gormDB, logger, cfg, seedType, args...); err != nil {
		return fmt.Errorf("failed to seed database: %v", err)
	}

	return nil
}
