package config_test

import (
	"strings"
	"testing"
	"wealth-warden/internal/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_NoEnvFallsBackToDefaults(t *testing.T) {
	cfg, err := config.LoadConfig()

	require.NoError(t, err)
	assert.Equal(t, 5, cfg.Queue.MaxAttempts)
	assert.Equal(t, "wealth-warden", cfg.Otel.ServiceName)
	assert.Equal(t, 25, cfg.Database.MaxConns)
	assert.Equal(t, "wealth_warden", cfg.Database.DBName)
	assert.Equal(t, "2000", cfg.Server.Port)
}

func TestLoadConfig_EnvOverridesDefaults(t *testing.T) {
	t.Setenv("SERVER_HOST", "127.0.0.1")
	t.Setenv("DATABASE_HOST", "envhost")
	t.Setenv("DATABASE_PORT", "6543")
	t.Setenv("DATABASE_NAME", "envdb")
	t.Setenv("SESSION_TTL_HOURS", "48")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://a.example,https://b.example")
	t.Setenv("SCHEDULER_IMMEDIATE_JOBS", "asset_price_sync,balance_backfill")
	t.Setenv("SEED_BULK_USERS", "10")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "collector:4317")

	cfg, err := config.LoadConfig()

	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", cfg.Server.Host)
	assert.Equal(t, "envhost", cfg.Database.Host)
	assert.Equal(t, 6543, cfg.Database.Port)
	assert.Equal(t, "envdb", cfg.Database.DBName)
	assert.Equal(t, 48, cfg.Session.TTLHours)
	assert.Equal(t, []string{"https://a.example", "https://b.example"}, cfg.CORS.AllowedOrigins)
	assert.Equal(t, []string{"asset_price_sync", "balance_backfill"}, cfg.Scheduler.ImmediateJobs)
	assert.Equal(t, 10, cfg.Seed.Bulk.Users)
	assert.Equal(t, "collector:4317", cfg.Otel.OTLPEndpoint)
	assert.Equal(t, "postgres", cfg.Database.User)
}

func TestLoadConfig_RejectsInvalidSessionTTL(t *testing.T) {
	t.Setenv("SESSION_TTL_HOURS", "0")

	_, err := config.LoadConfig()

	assert.Error(t, err)
}

func TestLoadConfig_RejectsInvalidDatabaseMaxConns(t *testing.T) {
	t.Setenv("DATABASE_MAX_CONNS", "0")

	_, err := config.LoadConfig()

	assert.Error(t, err)
}

func TestLoadConfig_ReleaseRejectsEmptyRedisPassword(t *testing.T) {
	t.Setenv("RELEASE", "true")

	_, err := config.LoadConfig()

	assert.ErrorContains(t, err, "redis password")
}

func TestLoadConfig_ReleaseAcceptsRedisPassword(t *testing.T) {
	t.Setenv("RELEASE", "true")
	t.Setenv("REDIS_PASSWORD", "custom-redis-password")

	_, err := config.LoadConfig()

	assert.NoError(t, err)
}

func TestLoadConfig_ChecksWebhookSecrets(t *testing.T) {
	for _, name := range []string{"RECEIPT_SCANNING_WEBHOOK_SECRET", "VEHICLE_VALUATIONS_WEBHOOK_SECRET"} {
		t.Setenv(name, "whsec_c2hvcnQ=")
		_, err := config.LoadConfig()
		require.ErrorContains(t, err, strings.ToLower(name))
		t.Setenv(name, "whsec_a2tra2tra2tra2tra2tra2tra2tra2tr")
	}

	cfg, err := config.LoadConfig()
	require.NoError(t, err)
	assert.NotEmpty(t, cfg.ReceiptScanningWebhookSecret)
	assert.NotEmpty(t, cfg.VehicleValuationsWebhookSecret)
}

func TestLoadConfig_RejectsShortEncryptionKey(t *testing.T) {
	t.Setenv("ENCRYPTION_KEY", "c2hvcnQ=")

	_, err := config.LoadConfig()

	assert.Error(t, err)
}
