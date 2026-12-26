package database

import (
	"testing"
	"wealth-warden/internal/config"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildDSN(t *testing.T) {
	tests := []struct {
		name     string
		password string
	}{
		{"plain", "postgres"},
		{"space", "two words"},
		{"single quote", "it's"},
		{"double quote", `say "hi"`},
		{"backslash", `back\slash`},
		{"backslash and quote", `both\'`},
		{"trailing backslash", `end\`},
		{"looks like another setting", "x' host='elsewhere"},
		{"symbols", "p@ss:w/rd?#%&=$"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{Database: config.DatabaseConfig{Host: "db", Port: 5433, User: "app user", Password: tt.password}}

			got, err := pgx.ParseConfig(buildDSN(cfg, "wealth_warden"))
			require.NoError(t, err)

			assert.Equal(t, tt.password, got.Password)
			assert.Equal(t, "db", got.Host)
			assert.Equal(t, uint16(5433), got.Port)
			assert.Equal(t, "app user", got.User)
			assert.Equal(t, "wealth_warden", got.Database)
			assert.Equal(t, "UTC", got.RuntimeParams["TimeZone"])
		})
	}
}
