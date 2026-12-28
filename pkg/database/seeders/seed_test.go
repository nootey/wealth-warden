package seeders

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// In Docker the storage folders are volumes. Removing one fails, so only its content may go.
func TestClearStorage(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.MkdirAll("storage/exports/1", 0o755))
	require.NoError(t, os.MkdirAll("storage/migrations", 0o755))
	for _, path := range []string{"storage/exports/1/a.zip", "storage/exports/.hidden", "storage/migrations/1.sql", "storage/loose.txt"} {
		require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))
	}

	require.NoError(t, clearStorage())

	entries, err := os.ReadDir("storage/exports")
	require.NoError(t, err)
	require.Empty(t, entries)
	require.NoFileExists(t, "storage/loose.txt")
	require.FileExists(t, "storage/migrations/1.sql")
}
