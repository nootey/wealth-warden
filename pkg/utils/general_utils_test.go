package utils_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContentFingerprint(t *testing.T) {
	day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	base := utils.ContentFingerprint(day, "expense", decimal.RequireFromString("3.20"), "EUR", "Coffee Shop")

	t.Run("ignores whitespace, case, amount scale and clock time", func(t *testing.T) {
		assert.Equal(t, base, utils.ContentFingerprint(day, "expense", decimal.RequireFromString("3.20"), "EUR", "  coffee   SHOP "))
		assert.Equal(t, base, utils.ContentFingerprint(day, "expense", decimal.RequireFromString("3.2000"), "EUR", "Coffee Shop"))
		assert.Equal(t, base, utils.ContentFingerprint(time.Date(2026, 9, 1, 13, 45, 0, 0, time.UTC), "expense", decimal.RequireFromString("3.20"), "EUR", "Coffee Shop"))
	})

	t.Run("distinguishes direction, amount, currency, description and date", func(t *testing.T) {
		assert.NotEqual(t, base, utils.ContentFingerprint(day, "income", decimal.RequireFromString("3.20"), "EUR", "Coffee Shop"))
		assert.NotEqual(t, base, utils.ContentFingerprint(day, "expense", decimal.RequireFromString("3.21"), "EUR", "Coffee Shop"))
		assert.NotEqual(t, base, utils.ContentFingerprint(day, "expense", decimal.RequireFromString("3.20"), "USD", "Coffee Shop"))
		assert.NotEqual(t, base, utils.ContentFingerprint(day, "expense", decimal.RequireFromString("3.20"), "EUR", "Tea Shop"))
		assert.NotEqual(t, base, utils.ContentFingerprint(day.AddDate(0, 0, 1), "expense", decimal.RequireFromString("3.20"), "EUR", "Coffee Shop"))
	})
}

func TestConsumeDuplicate(t *testing.T) {
	t.Run("partial overlap keeps the surplus", func(t *testing.T) {
		counts := map[string]int{"fp": 1}
		assert.True(t, utils.ConsumeDuplicate(counts, "fp"))
		assert.False(t, utils.ConsumeDuplicate(counts, "fp"))
	})

	t.Run("full overlap skips every stored copy", func(t *testing.T) {
		counts := map[string]int{"fp": 2}
		assert.True(t, utils.ConsumeDuplicate(counts, "fp"))
		assert.True(t, utils.ConsumeDuplicate(counts, "fp"))
		assert.False(t, utils.ConsumeDuplicate(counts, "fp"))
	})

	t.Run("no stored match inserts", func(t *testing.T) {
		assert.False(t, utils.ConsumeDuplicate(map[string]int{}, "fp"))
	})
}

func TestSafeString(t *testing.T) {
	t.Run("returns empty string for nil pointer", func(t *testing.T) {
		var s *string = nil

		result := utils.SafeString(s)

		assert.Empty(t, result)
	})

	t.Run("returns trimmed string for non-nil pointer", func(t *testing.T) {
		s := "  hello world  "

		result := utils.SafeString(&s)

		assert.Equal(t, "hello world", result)
	})

	t.Run("returns empty string for pointer to empty string", func(t *testing.T) {
		s := ""

		result := utils.SafeString(&s)

		assert.Empty(t, result)
	})

	t.Run("returns trimmed string for pointer to whitespace-only string", func(t *testing.T) {
		s := "   "

		result := utils.SafeString(&s)

		assert.Empty(t, result)
	})

	t.Run("handles string with no whitespace", func(t *testing.T) {
		s := "hello"

		result := utils.SafeString(&s)

		assert.Equal(t, "hello", result)
	})
}

func TestCleanString(t *testing.T) {
	t.Run("trims string type", func(t *testing.T) {
		input := "  hello world  "

		result := utils.CleanString(input)

		assert.Equal(t, "hello world", result)
	})

	t.Run("trims pointer to string", func(t *testing.T) {
		s := "  hello world  "
		input := &s

		result := utils.CleanString(input)

		assert.IsType(t, (*string)(nil), result)
		resultPtr := result.(*string)
		assert.Equal(t, "hello world", *resultPtr)
	})

	t.Run("returns nil for nil string pointer", func(t *testing.T) {
		var input *string = nil

		result := utils.CleanString(input)

		assert.Nil(t, result)
	})

	t.Run("returns empty string for empty input", func(t *testing.T) {
		input := ""

		result := utils.CleanString(input)

		assert.Empty(t, result)
	})

	t.Run("trims whitespace-only string", func(t *testing.T) {
		input := "   \t\n   "

		result := utils.CleanString(input)

		assert.Empty(t, result)
	})

	t.Run("trims pointer to whitespace-only string", func(t *testing.T) {
		s := "   \t\n   "
		input := &s

		result := utils.CleanString(input)

		resultPtr := result.(*string)
		assert.Empty(t, *resultPtr)
	})

	t.Run("preserves internal spaces", func(t *testing.T) {
		input := "  hello   world  "

		result := utils.CleanString(input)

		assert.Equal(t, "hello   world", result)
	})

	t.Run("returns unchanged for non-string types", func(t *testing.T) {
		testCases := []interface{}{
			123,
			true,
			[]string{"test"},
			map[string]string{"key": "value"},
		}

		for _, input := range testCases {
			result := utils.CleanString(input)
			assert.Equal(t, input, result)
		}
	})

	t.Run("handles string with leading whitespace only", func(t *testing.T) {
		input := "  hello"

		result := utils.CleanString(input)

		assert.Equal(t, "hello", result)
	})

	t.Run("handles string with trailing whitespace only", func(t *testing.T) {
		input := "hello  "

		result := utils.CleanString(input)

		assert.Equal(t, "hello", result)
	})

	t.Run("handles pointer to string with no whitespace", func(t *testing.T) {
		s := "hello"
		input := &s

		result := utils.CleanString(input)

		resultPtr := result.(*string)
		assert.Equal(t, "hello", *resultPtr)
	})
}

func TestImportDir(t *testing.T) {
	assert.Equal(t, filepath.Join("storage", "imports", "42"), utils.ImportDir(42))
}

func TestValidateImportIdentifier(t *testing.T) {
	t.Run("accepts a single path segment", func(t *testing.T) {
		for _, id := range []string{"nlb_2024-01_2024-03", "My Bank 2024", "v1.2", ".."} {
			assert.NoError(t, utils.ValidateImportIdentifier(id), id)
		}
	})

	t.Run("rejects path separators as a Validation apperr", func(t *testing.T) {
		for _, id := range []string{"a/b", `a\b`, "/../../escape"} {
			err := utils.ValidateImportIdentifier(id)

			status, _ := apperr.Resolve(err)
			assert.Equal(t, http.StatusUnprocessableEntity, status, id)
		}
	})
}

func rootFixture(t *testing.T) (parent, dir string) {
	t.Helper()
	parent = t.TempDir()
	dir = filepath.Join(parent, "user")
	require.NoError(t, os.Mkdir(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "inside.json"), []byte("in"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(parent, "outside.json"), []byte("out"), 0o600))
	return parent, dir
}

func TestReadFileInRoot(t *testing.T) {
	t.Run("reads a file inside the dir", func(t *testing.T) {
		_, dir := rootFixture(t)

		data, err := utils.ReadFileInRoot(dir, "inside.json")

		require.NoError(t, err)
		assert.Equal(t, "in", string(data))
	})

	t.Run("refuses a name that escapes the dir", func(t *testing.T) {
		_, dir := rootFixture(t)

		_, err := utils.ReadFileInRoot(dir, "../outside.json")

		require.Error(t, err)
	})

	t.Run("refuses a symlink that points outside the dir", func(t *testing.T) {
		parent, dir := rootFixture(t)
		require.NoError(t, os.Symlink(filepath.Join(parent, "outside.json"), filepath.Join(dir, "link.json")))

		_, err := utils.ReadFileInRoot(dir, "link.json")

		require.Error(t, err)
	})

	t.Run("reports a missing dir as not exist", func(t *testing.T) {
		_, err := utils.ReadFileInRoot(filepath.Join(t.TempDir(), "missing"), "inside.json")

		require.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestRemoveFileInRoot(t *testing.T) {
	t.Run("removes a file inside the dir", func(t *testing.T) {
		_, dir := rootFixture(t)

		require.NoError(t, utils.RemoveFileInRoot(dir, "inside.json"))

		assert.NoFileExists(t, filepath.Join(dir, "inside.json"))
	})

	t.Run("refuses a name that escapes the dir", func(t *testing.T) {
		parent, dir := rootFixture(t)

		err := utils.RemoveFileInRoot(dir, "../outside.json")

		require.Error(t, err)
		assert.FileExists(t, filepath.Join(parent, "outside.json"))
	})

	t.Run("reports a missing file as not exist", func(t *testing.T) {
		_, dir := rootFixture(t)

		require.ErrorIs(t, utils.RemoveFileInRoot(dir, "gone.json"), os.ErrNotExist)
	})
}

func TestNormalizeName(t *testing.T) {
	t.Run("converts to lowercase", func(t *testing.T) {
		input := "Hello World"

		result := utils.NormalizeName(input)

		assert.Equal(t, "hello_world", result)
	})

	t.Run("replaces spaces with underscores", func(t *testing.T) {
		input := "my test name"

		result := utils.NormalizeName(input)

		assert.Equal(t, "my_test_name", result)
	})

	t.Run("replaces colons with underscores", func(t *testing.T) {
		input := "test:name:here"

		result := utils.NormalizeName(input)

		assert.Equal(t, "test_name_here", result)
	})

	t.Run("handles mixed spaces and colons", func(t *testing.T) {
		input := "Test Name:Value"

		result := utils.NormalizeName(input)

		assert.Equal(t, "test_name_value", result)
	})

	t.Run("handles already normalized string", func(t *testing.T) {
		input := "test_name"

		result := utils.NormalizeName(input)

		assert.Equal(t, "test_name", result)
	})

	t.Run("handles empty string", func(t *testing.T) {
		input := ""

		result := utils.NormalizeName(input)

		assert.Empty(t, result)
	})

	t.Run("handles string with multiple consecutive spaces", func(t *testing.T) {
		input := "hello    world"

		result := utils.NormalizeName(input)

		assert.Equal(t, "hello____world", result)
	})

	t.Run("handles string with multiple consecutive colons", func(t *testing.T) {
		input := "test:::name"

		result := utils.NormalizeName(input)

		assert.Equal(t, "test___name", result)
	})

	t.Run("handles uppercase with special chars", func(t *testing.T) {
		input := "USER NAME:123"

		result := utils.NormalizeName(input)

		assert.Equal(t, "user_name_123", result)
	})

	t.Run("preserves other special characters", func(t *testing.T) {
		input := "test-name.value"

		result := utils.NormalizeName(input)

		assert.Equal(t, "test-name.value", result)
	})

	t.Run("handles single character", func(t *testing.T) {
		input := "A"

		result := utils.NormalizeName(input)

		assert.Equal(t, "a", result)
	})
}

func TestEncryptString(t *testing.T) {
	key := "MDEyMzQ1Njc4OTAxMjM0NTY3ODkwMTIzNDU2Nzg5MDE="
	first, err := utils.EncryptString(key, "secret", utils.ReceiptScanKeyPurpose(1))
	require.NoError(t, err)
	second, err := utils.EncryptString(key, "secret", utils.ReceiptScanKeyPurpose(1))
	require.NoError(t, err)
	assert.NotContains(t, first, "secret")
	assert.NotEqual(t, first, second, "every encryption has its own nonce")

	plain, err := utils.DecryptString(key, first, utils.ReceiptScanKeyPurpose(1))
	require.NoError(t, err)
	assert.Equal(t, "secret", plain)

	_, err = utils.DecryptString(key, first, utils.ReceiptScanKeyPurpose(2))
	require.Error(t, err, "the key of one user must not work for another")
	_, err = utils.EncryptString("c2hvcnQ=", "secret", "")
	require.Error(t, err)
}

func TestReceiptDescription(t *testing.T) {
	assert.Equal(t, "dm - Milk", utils.ReceiptDescription(" dm ", "Milk"))
	assert.Equal(t, "dm", utils.ReceiptDescription("dm", " "))
	assert.Equal(t, "Milk", utils.ReceiptDescription("", "Milk"))
	assert.Empty(t, utils.ReceiptDescription("", ""))
	assert.Equal(t, strings.Repeat("č", utils.MaxReceiptTextLength), utils.ReceiptDescription(strings.Repeat("č", 300), ""))
}

func TestKnownItemCategory(t *testing.T) {
	known := []models.KnownReceiptItem{
		{NameKey: "sportness plo.bel.kris cok 45g", CategoryID: 1},
		{NameKey: "lotte aloe vera brez sla.eooml", CategoryID: 2},
		{NameKey: "bread", CategoryID: 3},
		{NameKey: "br.ead", CategoryID: 4},
		{NameKey: "--", CategoryID: 5},
	}

	tests := []struct {
		name string
		item string
		want int64
	}{
		{"punctuation and lookalikes", "sportness plo.bel.kris.cok 459", 1},
		{"a wrong character", "lotte aloe vera brez s1a.500m1", 2},
		{"a letter with a caron", "Sportness plo.bel.kris.čok 45g", 1},
		{"too many wrong characters", "sportness ban.cok.kris 45g", 0},
		{"another product", "barebells prot.pl.b.co.ma.55g", 0},
		{"a short name must be equal", "broad", 0},
		{"the first of two equal names", "bread", 3},
		{"no letters", "**", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := utils.KnownItemCategory(known, tt.item)
			if tt.want == 0 {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tt.want, *got)
		})
	}
}
