package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
	"wealth-warden/internal/config"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/plugin/opentelemetry/tracing"
)

var postgresDB *gorm.DB

func ConnectToPostgres(ctx context.Context, cfg *config.Config, zapLogger *zap.Logger) (*gorm.DB, error) {
	return ConnectToDatabase(ctx, cfg, cfg.Database.DBName, zapLogger)
}

var dsnEscaper = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

// buildDSN quotes each value, so a space, quote or backslash in a password stays part of it.
func buildDSN(cfg *config.Config, targetDB string) string {
	return fmt.Sprintf("host='%s' user='%s' password='%s' dbname='%s' port=%d sslmode=disable TimeZone=UTC",
		dsnEscaper.Replace(cfg.Database.Host),
		dsnEscaper.Replace(cfg.Database.User),
		dsnEscaper.Replace(cfg.Database.Password),
		dsnEscaper.Replace(targetDB),
		cfg.Database.Port)
}

func ConnectToDatabase(ctx context.Context, cfg *config.Config, targetDB string, zapLogger *zap.Logger) (*gorm.DB, error) {
	host := cfg.Database.Host

	dsn := buildDSN(cfg, targetDB)

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.New(
			log.New(os.Stdout, "\r\n", log.LstdFlags),
			logger.Config{
				SlowThreshold:             200 * time.Millisecond,
				LogLevel:                  logger.Silent,
				IgnoreRecordNotFoundError: true,
				Colorful:                  true,
			},
		),
	})
	if err != nil {
		zapLogger.Error("Failed to connect to database",
			zap.String("host", host),
			zap.String("database", targetDB),
			zap.Error(err))
		return nil, err
	}

	// WithoutQueryVariables keeps raw bound values (amounts, balances — PII) out of trace spans;
	// metrics are left on to expose go.sql.connections_* pool stats.
	if err := db.Use(tracing.NewPlugin(tracing.WithoutQueryVariables())); err != nil {
		zapLogger.Error("Failed to register GORM OTEL plugin", zap.Error(err))
		return nil, err
	}
	zapLogger.Info("Registered GORM OTEL plugin", zap.String("database", targetDB))

	sqlDB, err := db.DB()
	if err != nil {
		zapLogger.Error("Failed to get raw DB instance", zap.Error(err))
		return nil, err
	}

	// Set connection pooling and check connectivity.
	// Idle cap matches the open cap: a lower one closes and reopens connections after every burst,
	// and each new Postgres connection forks a backend process
	sqlDB.SetConnMaxLifetime(time.Minute * 5)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxConns)
	sqlDB.SetMaxOpenConns(cfg.Database.MaxConns)

	if err := sqlDB.PingContext(ctx); err != nil {
		zapLogger.Error("Could not ping database",
			zap.String("host", host),
			zap.Error(err))
		return nil, err
	}

	zapLogger.Info("Connected to database",
		zap.String("host", host),
		zap.String("database", targetDB))
	return db, nil
}

// A separate pool keeps River's LISTEN/NOTIFY and fetches from starving requests.
func ConnectRiverPool(ctx context.Context, cfg *config.Config, zapLogger *zap.Logger) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(buildDSN(cfg, cfg.Database.DBName))
	if err != nil {
		return nil, fmt.Errorf("failed to parse River pool config: %w", err)
	}
	poolCfg.MaxConns = 10

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create River pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping River pool: %w", err)
	}

	zapLogger.Info("Connected River pool",
		zap.String("host", cfg.Database.Host),
		zap.String("database", cfg.Database.DBName),
		zap.Int32("max_conns", poolCfg.MaxConns))
	return pool, nil
}

func DisconnectPostgres() error {
	if postgresDB == nil {
		return nil
	}
	sqlDB, err := postgresDB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func PingPostgresDatabase(ctx context.Context) error {
	if postgresDB == nil {
		return errors.New("database connection is nil")
	}

	sqlDB, err := postgresDB.DB()
	if err != nil {
		return fmt.Errorf("failed to get database instance: %v", err)
	}

	return sqlDB.PingContext(ctx)
}

func EnsureDatabaseExists(ctx context.Context, cfg *config.Config, zapLogger *zap.Logger) error {
	db, err := ConnectToPostgres(ctx, cfg, zapLogger)
	if err != nil {
		return fmt.Errorf("failed to connect to PostgresDB server: %w", err)
	}
	// Ensure the connection is closed after use.
	sqlDB, _ := db.DB()
	defer func(sqlDB *sql.DB) {
		err = sqlDB.Close()
		if err != nil {
			zapLogger.Error("Failed to close DB connection", zap.Error(err))
		}
	}(sqlDB)

	// Check if the target database exists by querying pg_database.
	var exists int
	checkQuery := fmt.Sprintf("SELECT COUNT(*) FROM pg_database WHERE datname = '%s'", cfg.Database.DBName)
	err = db.Raw(checkQuery).Scan(&exists).Error
	if err != nil {
		return fmt.Errorf("error checking if database exists: %w", err)
	}

	// If the database doesn't exist, create it.
	if exists == 0 {
		zapLogger.Info("Database does not exist, creating it", zap.String("database", cfg.Database.DBName))
		createQuery := fmt.Sprintf("CREATE DATABASE %s WITH ENCODING 'UTF8'", cfg.Database.DBName)
		if err := db.Exec(createQuery).Error; err != nil {
			return fmt.Errorf("failed to create database: %w", err)
		}
		zapLogger.Info("Database created successfully", zap.String("database", cfg.Database.DBName))
	} else {
		zapLogger.Info("Database already exists", zap.String("database", cfg.Database.DBName))
	}

	return nil
}

func DropAndRecreateDatabase(ctx context.Context, db *sql.DB, cfg *config.Config) error {
	dbName := cfg.Database.DBName

	// Terminate all active connections to the target database.
	terminateQuery := "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid();"
	if _, err := db.ExecContext(ctx, terminateQuery, dbName); err != nil {
		return fmt.Errorf("failed to terminate connections to database %s: %w", dbName, err)
	}

	// Drop the database if it exists.
	dropQuery := fmt.Sprintf("DROP DATABASE IF EXISTS \"%s\";", dbName)
	if _, err := db.ExecContext(ctx, dropQuery); err != nil {
		return fmt.Errorf("failed to drop database %s: %w", dbName, err)
	}

	// Create the database.
	createQuery := fmt.Sprintf("CREATE DATABASE \"%s\";", dbName)
	if _, err := db.ExecContext(ctx, createQuery); err != nil {
		return fmt.Errorf("failed to create database %s: %w", dbName, err)
	}

	return nil
}
