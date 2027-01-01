package utils

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"

	"github.com/shopspring/decimal"
)

func JoinInt64s(values []int64, sep string) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = strconv.FormatInt(v, 10)
	}
	return strings.Join(parts, sep)
}

func SafeString(s *string) string {
	if s == nil {
		return ""
	}
	return CleanString(*s).(string)
}

func TrimmedOrNil(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

// CleanString trims leading/trailing spaces for both `string` and `*string` types.
// - If a string is passed, it returns a cleaned string.
// - If a *string is passed, it returns a cleaned *string (or nil if the input was nil).
func CleanString(input interface{}) interface{} {
	switch v := input.(type) {
	case string:
		return strings.TrimSpace(v)
	case *string:
		if v == nil {
			return nil
		}
		cleaned := strings.TrimSpace(*v)
		return &cleaned
	default:
		return input
	}
}

func NormalizeName(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), " ", "_")
	s = strings.ReplaceAll(strings.ToLower(s), ":", "_")
	return s
}

func ImportDir(userID int64) string {
	return filepath.Join("storage", "imports", strconv.FormatInt(userID, 10))
}

func ReceiptScanDir(userID int64) string {
	return filepath.Join("storage", "scans", strconv.FormatInt(userID, 10))
}

func ValidateImportIdentifier(id string) error {
	if strings.ContainsAny(id, `/\`) {
		return apperr.New(apperr.Validation, `The identifier cannot contain "/" or "\"`)
	}
	return nil
}

func ReadFileInRoot(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(name)
}

func RemoveFileInRoot(dir, name string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	return root.Remove(name)
}

func ParseStates(raw []string) []string {
	var out []string
	for _, v := range raw {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func ValidJobState(state string) bool {
	for _, s := range models.RiverJobStates {
		if s == state {
			return true
		}
	}
	return false
}

func NormalizeDescription(description string) string {
	return strings.ToLower(strings.Join(strings.Fields(description), " "))
}

func ContentFingerprint(day time.Time, direction string, amount decimal.Decimal, currency, description string) string {
	return strings.Join([]string{
		day.UTC().Format("2006-01-02"),
		direction,
		amount.StringFixed(4),
		currency,
		NormalizeDescription(description),
	}, "|")
}

func ConsumeDuplicate(counts map[string]int, fp string) bool {
	if counts[fp] > 0 {
		counts[fp]--
		return true
	}
	return false
}

func PartialMatchKey(direction, currency string, amount decimal.Decimal) string {
	return strings.Join([]string{direction, amount.StringFixed(4), currency}, "|")
}

func DayDiff(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	da := time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)
	db := time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC)
	d := int(da.Sub(db).Hours() / 24)
	if d < 0 {
		d = -d
	}
	return d
}

// MaxReceiptTextLength is the column size of a shop, an item name and a transaction description.
const MaxReceiptTextLength = 255

// ReceiptDescription is the description of the transaction, so rules match the same text in a scan
// and in the ledger.
func ReceiptDescription(shop, item string) string {
	parts := make([]string, 0, 2)
	for _, part := range []string{shop, item} {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	runes := []rune(strings.Join(parts, " - "))
	return string(runes[:min(len(runes), MaxReceiptTextLength)])
}

// Characters that a receipt reader mixes up, such as 500ml and 5OOm1.
var receiptLookalikes = map[rune]rune{'o': '0', 'l': '1', 'i': '1', 's': '5', 'g': '9', 'č': 'c', 'ć': 'c', 'š': '5', 'ž': 'z', 'đ': 'd'}

// One wrong character is allowed for this many, so short names must be equal.
const receiptCharsPerError = 10

func receiptLetters(name string) []rune {
	letters := make([]rune, 0, len(name))
	for _, r := range strings.ToLower(name) {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			continue
		}
		if same, ok := receiptLookalikes[r]; ok {
			r = same
		}
		letters = append(letters, r)
	}
	return letters
}

func editDistance(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		diagonal := row[0]
		row[0] = i + 1
		for j := range b {
			cost := diagonal
			if a[i] != b[j] {
				cost++
			}
			diagonal = row[j+1]
			row[j+1] = min(cost, row[j]+1, diagonal+1)
		}
	}
	return row[len(b)]
}

func KnownItemCategory(known []models.KnownReceiptItem, name string) *int64 {
	letters := receiptLetters(name)
	if len(letters) == 0 {
		return nil
	}

	var closest *int64
	best := len(letters)/receiptCharsPerError + 1
	for i := range known {
		candidate := receiptLetters(known[i].NameKey)
		if len(candidate) == 0 || max(len(letters)-len(candidate), len(candidate)-len(letters)) >= best {
			continue
		}
		if distance := editDistance(letters, candidate); distance < best {
			best, closest = distance, &known[i].CategoryID
		}
	}
	return closest
}
