package reports_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/internal/reports"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func row(year, month int, name, class string, total int64) models.CategoryReportDataRow {
	return models.CategoryReportDataRow{
		Year: year, Month: month,
		CategoryName: name, Classification: class,
		Total: decimal.NewFromInt(total), TxnCount: 1,
	}
}

func input(rows ...models.CategoryReportDataRow) reports.CategoryReportInput {
	return reports.CategoryReportInput{
		Name: "My report", Scope: "All accounts",
		GeneratedAt:   time.Date(2025, 3, 4, 5, 6, 0, 0, time.UTC),
		Params:        models.CategoryReportParams{InflowCategoryIDs: []int64{1}, AllTime: true},
		CategoryNames: map[int64]string{1: "Salary"},
		Rows:          rows,
	}
}

func open(t *testing.T, data []byte) *excelize.File {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the workbook does not open: %v", err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func build(t *testing.T, in reports.CategoryReportInput) *excelize.File {
	t.Helper()
	data, err := reports.BuildCategoryXLSX(in)
	if err != nil {
		t.Fatalf("BuildCategoryXLSX: %v", err)
	}
	return open(t, data)
}

// rowsOf returns the unformatted rows of a sheet that start with the label.
func rowsOf(t *testing.T, f *excelize.File, sheet, label string) [][]string {
	t.Helper()
	rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatalf("GetRows(%s): %v", sheet, err)
	}
	var found [][]string
	for _, r := range rows {
		if len(r) > 0 && r[0] == label {
			found = append(found, r)
		}
	}
	return found
}

func wantRow(t *testing.T, f *excelize.File, sheet, label string, want ...string) {
	t.Helper()
	found := rowsOf(t, f, sheet, label)
	if len(found) != 1 {
		t.Fatalf("%s has %d rows named %q, want 1", sheet, len(found), label)
	}
	if got := found[0][1:]; !slices.Equal(got, want) {
		t.Errorf("%s %q = %q, want %q", sheet, label, got, want)
	}
}

func TestBuildCategoryXLSX_SheetsPerYear(t *testing.T) {
	rows := []models.CategoryReportDataRow{
		row(2022, 1, "Salary", "inflow", 4000),
		row(2023, 1, "Salary", "inflow", 4500),
		row(2024, 1, "Salary", "inflow", 5000),
	}

	t.Run("multiple years add a comparison sheet", func(t *testing.T) {
		f := build(t, input(rows...))
		want := []string{"Summary", "All Time", "2022", "2023", "2024"}
		if got := f.GetSheetList(); !slices.Equal(got, want) {
			t.Errorf("sheets = %v, want %v", got, want)
		}
	})

	t.Run("single year has no comparison sheet", func(t *testing.T) {
		f := build(t, input(rows[2:]...))
		want := []string{"Summary", "2024"}
		if got := f.GetSheetList(); !slices.Equal(got, want) {
			t.Errorf("sheets = %v, want %v", got, want)
		}
	})
}

// Effective is primary minus secondary. Getting the sign or the grouping wrong
// is the failure that silently produces a plausible but wrong report.
func TestBuildCategoryXLSX_SummaryEffective(t *testing.T) {
	f := build(t, input(
		row(2024, 1, "Salary", "inflow", 5000),
		row(2024, 2, "Salary", "inflow", 5200),
		row(2024, 1, "Rent", "outflow", 1200),
	))

	wantRow(t, f, "Summary", "Accounts", "All accounts")
	// primary, secondary, effective, avg/active month, avg/calendar month, active months
	wantRow(t, f, "Summary", "2024", "10200", "1200", "9000", "4500", "750", "2")
}

func TestBuildCategoryXLSX_SummarySettings(t *testing.T) {
	in := input(row(2024, 1, "Salary", "inflow", 5000))
	in.Params = models.CategoryReportParams{
		Note: "For the bank", Description: "acme",
		InflowCategoryIDs: []int64{1, 2}, Years: []int{2024, 2023},
	}
	f := build(t, in)

	if got, _ := f.GetCellValue("Summary", "A1"); got != "My report" {
		t.Errorf("title = %q, want %q", got, "My report")
	}
	for label, want := range map[string]string{
		"Description":          "For the bank",
		"Primary categories":   "Deleted category, Salary",
		"Secondary categories": "None",
		"Years":                "2023, 2024",
		"Description filter":   "acme",
		"Created":              "2025-03-04 05:06 UTC",
	} {
		wantRow(t, f, "Summary", label, want)
	}
}

func TestBuildCategoryXLSX_AllTimeAverages(t *testing.T) {
	f := build(t, input(
		row(2022, 1, "Salary", "inflow", 2400),
		row(2023, 1, "Salary", "inflow", 4800),
	))

	// classification, 2022, 2023, total, share, avg/active year, avg/calendar month
	wantRow(t, f, "All Time", "Salary", "", "2400", "4800", "7200", "1", "3600", "300")
	wantRow(t, f, "All Time", "Total", "", "2400", "4800", "7200", "", "3600", "300")
}

// Months without transactions were left out, so a change compared months that are not neighbours.
func TestBuildCategoryXLSX_EmptyMonthsAreShown(t *testing.T) {
	f := build(t, input(
		row(2024, 2, "Salary", "inflow", 100),
		row(2024, 5, "Salary", "inflow", 300),
	))

	wantRow(t, f, "2024", "Total", "",
		"0", "100", "0", "0", "300", "0", "0", "0", "0", "0", "0", "0", "400", "", "200", "33.33")
	wantRow(t, f, "2024", "MoM Change", "",
		"-", "100", "-100", "0", "300", "-300", "0", "0", "0", "0", "0", "0")
	wantRow(t, f, "2024", "MoM % Change", "",
		"-", "-", "-1", "-", "-", "-1", "-", "-", "-", "-", "-", "-")
	wantRow(t, f, "2024", "Worst Month", "100", "Feb")
	wantRow(t, f, "2024", "Active Months", "2")
}

func TestBuildCategoryXLSX_NoChangeAcrossSkippedYears(t *testing.T) {
	f := build(t, input(
		row(2021, 1, "Salary", "inflow", 100),
		row(2022, 1, "Salary", "inflow", 150),
		row(2024, 1, "Salary", "inflow", 300),
	))

	wantRow(t, f, "All Time", "YoY Change", "", "-", "50", "-")
	wantRow(t, f, "All Time", "YoY % Change", "", "-", "0.5", "-")
}

func TestBuildCategoryXLSX_ShareIsPerGroup(t *testing.T) {
	f := build(t, input(
		row(2024, 1, "Salary", "inflow", 300),
		row(2024, 1, "Bonus", "inflow", 100),
		row(2024, 1, "Rent", "outflow", 50),
	))

	const share = 15 // after the label, classification, 12 months and the total
	for label, want := range map[string]string{"Salary": "0.75", "Bonus": "0.25", "Rent": "1"} {
		if got := rowsOf(t, f, "2024", label)[0][share]; got != want {
			t.Errorf("share of %s = %q, want %q", label, got, want)
		}
	}
}

// For a report on expenses only, spending more is the bad outcome.
func TestBuildCategoryXLSX_ExpenseOnlyFlipsBestAndColor(t *testing.T) {
	expense := func(month int, total int64) models.CategoryReportDataRow {
		r := row(2024, month, "Food", "inflow", total)
		r.CategoryClassification = "expense"
		return r
	}
	colorOfRise := func(rows ...models.CategoryReportDataRow) (*excelize.File, string) {
		f := build(t, input(rows...))
		all, _ := f.GetRows("2024")
		for i, r := range all {
			if len(r) > 0 && r[0] == "MoM Change" {
				ref, _ := excelize.CoordinatesToCellName(4, i+1)
				id, _ := f.GetCellStyle("2024", ref)
				style, err := f.GetStyle(id)
				if err != nil {
					t.Fatal(err)
				}
				return f, style.Font.Color
			}
		}
		t.Fatal("no MoM Change row")
		return nil, ""
	}

	f, expenseRise := colorOfRise(expense(1, 100), expense(2, 300))
	wantRow(t, f, "2024", "Best Month", "100", "Jan")
	wantRow(t, f, "2024", "Worst Month", "300", "Feb")

	_, incomeRise := colorOfRise(row(2024, 1, "Salary", "inflow", 100), row(2024, 2, "Salary", "inflow", 300))
	if expenseRise == incomeRise {
		t.Errorf("a rise has the same color %q for expenses and income", incomeRise)
	}
}

func txn(currency string, amount int64) models.CategoryReportTxn {
	return models.CategoryReportTxn{
		TxnDate: time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), AccountName: "Main", CategoryName: "Salary",
		Classification: "inflow", Direction: "income", Description: "=1+1", Amount: decimal.NewFromInt(amount), Currency: currency,
	}
}

func TestBuildCategoryXLSX_Transactions(t *testing.T) {
	in := input(row(2024, 1, "Salary", "inflow", 300))
	in.Transactions = []models.CategoryReportTxn{txn("EUR", 1300)}

	f := build(t, in)
	rows, err := f.GetRows("Transactions")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"2024-01-15", "Main", "Salary", "Primary", "income", "=1+1", "1,300.00", "EUR"}
	if len(rows) != 2 || !slices.Equal(rows[1], want) {
		t.Errorf("rows = %q, want a header and %q", rows, want)
	}
	if formula, _ := f.GetCellFormula("Transactions", "F2"); formula != "" {
		t.Errorf("a description became the formula %q", formula)
	}
}

func TestBuildCategoryXLSX_CurrencyOnlyWhenShared(t *testing.T) {
	for name, tc := range map[string]struct {
		txns []models.CategoryReportTxn
		want string
	}{
		"one currency":     {[]models.CategoryReportTxn{txn("EUR", 1), txn("EUR", 2)}, "300.00 EUR"},
		"mixed currencies": {[]models.CategoryReportTxn{txn("EUR", 1), txn("USD", 2)}, "300.00"},
	} {
		t.Run(name, func(t *testing.T) {
			in := input(row(2024, 1, "Salary", "inflow", 300))
			in.Transactions = tc.txns
			rows, _ := build(t, in).GetRows("Summary")
			for _, r := range rows {
				if len(r) > 1 && r[0] == "2024" && r[1] != tc.want {
					t.Errorf("total = %q, want %q", r[1], tc.want)
				}
			}
		})
	}
}

func TestStampCategoryXLSX(t *testing.T) {
	data, err := reports.BuildCategoryXLSX(input(row(2024, 1, "Salary", "inflow", 300)))
	if err != nil {
		t.Fatal(err)
	}

	stamped, err := reports.StampCategoryXLSX(data, "Renamed", strings.Repeat("a", 500))
	if err != nil {
		t.Fatal(err)
	}
	f := open(t, stamped)
	if got, _ := f.GetCellValue("Summary", "A1"); got != "Renamed" {
		t.Errorf("title = %q, want %q", got, "Renamed")
	}
	wantRow(t, f, "Summary", "Description", strings.Repeat("a", 500))
	wantRow(t, f, "2024", "Active Months", "1")
}

func TestStampCategoryXLSX_LeavesOlderFilesAlone(t *testing.T) {
	old := excelize.NewFile()
	defer func() { _ = old.Close() }()
	buf, err := old.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}

	got, err := reports.StampCategoryXLSX(buf.Bytes(), "Renamed", "")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, buf.Bytes()) {
		t.Error("a file without the report names was changed")
	}
}
