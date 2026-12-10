package utils_test

import (
	"net/http"
	"testing"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateAccount(t *testing.T) {
	t.Run("valid account", func(t *testing.T) {
		acc := &models.Account{ID: 1, IsActive: true, ClosedAt: nil}

		err := utils.ValidateAccount(acc, "source")

		assert.NoError(t, err)
	})

	t.Run("closed account", func(t *testing.T) {
		now := time.Now()
		acc := &models.Account{ID: 1, IsActive: true, ClosedAt: &now}

		err := utils.ValidateAccount(acc, "source")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "closed")
	})

	t.Run("inactive account", func(t *testing.T) {
		acc := &models.Account{ID: 1, IsActive: false, ClosedAt: nil}

		err := utils.ValidateAccount(acc, "destination")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "inactive")
	})

	t.Run("closed account allowed with AllowClosed", func(t *testing.T) {
		now := time.Now()
		acc := &models.Account{ID: 1, IsActive: true, ClosedAt: &now}

		err := utils.ValidateAccount(acc, "source", utils.AllowClosed)

		assert.NoError(t, err)
	})

	t.Run("inactive account allowed with AllowInactive", func(t *testing.T) {
		acc := &models.Account{ID: 1, IsActive: false, ClosedAt: nil}

		err := utils.ValidateAccount(acc, "destination", utils.AllowInactive)

		assert.NoError(t, err)
	})

	t.Run("closed and inactive account still rejected when only AllowInactive is set", func(t *testing.T) {
		now := time.Now()
		acc := &models.Account{ID: 1, IsActive: false, ClosedAt: &now}

		err := utils.ValidateAccount(acc, "source", utils.AllowInactive)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "closed")
	})

	t.Run("error is a Conflict apperr", func(t *testing.T) {
		acc := &models.Account{ID: 1, IsActive: false, ClosedAt: nil}

		err := utils.ValidateAccount(acc, "")

		status, _ := apperr.Resolve(err)
		assert.Equal(t, http.StatusConflict, status)
	})
}

func TestLocalMidnightUTC(t *testing.T) {
	t.Run("converts to midnight in timezone then to UTC", func(t *testing.T) {
		loc, _ := time.LoadLocation("America/New_York")
		input := time.Date(2024, 6, 15, 14, 30, 0, 0, time.UTC)

		result := utils.LocalMidnightUTC(input, loc)

		// Midnight in NY (June 15, 2024 00:00 EDT) = 04:00 UTC
		assert.Equal(t, time.UTC, result.Location())
		assert.Equal(t, 2024, result.Year())
		assert.Equal(t, time.June, result.Month())
		assert.Equal(t, 15, result.Day())
	})

	t.Run("handles UTC location", func(t *testing.T) {
		input := time.Date(2024, 6, 15, 14, 30, 0, 0, time.UTC)

		result := utils.LocalMidnightUTC(input, time.UTC)

		assert.Equal(t, 2024, result.Year())
		assert.Equal(t, time.June, result.Month())
		assert.Equal(t, 15, result.Day())
		assert.Equal(t, 0, result.Hour())
	})
}

func TestCalculateNextRun(t *testing.T) {
	loc := time.UTC

	tests := []struct {
		name       string
		frequency  string
		current    time.Time
		dayOfMonth int
		want       time.Time
	}{
		{
			name:       "weekly adds 7 days",
			frequency:  "weekly",
			current:    time.Date(2025, time.January, 15, 10, 30, 0, 0, loc),
			dayOfMonth: 15,
			want:       time.Date(2025, time.January, 22, 10, 30, 0, 0, loc),
		},
		{
			name:       "biweekly adds 14 days",
			frequency:  "biweekly",
			current:    time.Date(2025, time.January, 15, 10, 30, 0, 0, loc),
			dayOfMonth: 15,
			want:       time.Date(2025, time.January, 29, 10, 30, 0, 0, loc),
		},
		{
			name:       "monthly adds 1 month",
			frequency:  "monthly",
			current:    time.Date(2025, time.January, 15, 10, 30, 0, 0, loc),
			dayOfMonth: 15,
			want:       time.Date(2025, time.February, 15, 0, 0, 0, 0, loc),
		},
		{
			name:       "quarterly adds 3 months",
			frequency:  "quarterly",
			current:    time.Date(2025, time.January, 15, 10, 30, 0, 0, loc),
			dayOfMonth: 15,
			want:       time.Date(2025, time.April, 15, 0, 0, 0, 0, loc),
		},
		{
			name:       "annually adds 1 year",
			frequency:  "annually",
			current:    time.Date(2025, time.January, 15, 10, 30, 0, 0, loc),
			dayOfMonth: 15,
			want:       time.Date(2026, time.January, 15, 0, 0, 0, 0, loc),
		},
		{
			name:       "monthly snaps jan 31 to feb 28",
			frequency:  "monthly",
			current:    time.Date(2025, time.January, 31, 0, 0, 0, 0, loc),
			dayOfMonth: 31,
			want:       time.Date(2025, time.February, 28, 0, 0, 0, 0, loc),
		},
		{
			name:       "monthly recovers back to 31 in march",
			frequency:  "monthly",
			current:    time.Date(2025, time.February, 28, 0, 0, 0, 0, loc),
			dayOfMonth: 31,
			want:       time.Date(2025, time.March, 31, 0, 0, 0, 0, loc),
		},
		{
			name:       "quarterly snaps oct 31 to jan 31",
			frequency:  "quarterly",
			current:    time.Date(2025, time.October, 31, 0, 0, 0, 0, loc),
			dayOfMonth: 31,
			want:       time.Date(2026, time.January, 31, 0, 0, 0, 0, loc),
		},
		{
			name:       "annually snaps feb 29 leap year to feb 28",
			frequency:  "annually",
			current:    time.Date(2024, time.February, 29, 0, 0, 0, 0, loc),
			dayOfMonth: 29,
			want:       time.Date(2025, time.February, 28, 0, 0, 0, 0, loc),
		},
		{
			name:       "unknown defaults to monthly",
			frequency:  "something-else",
			current:    time.Date(2025, time.January, 15, 10, 30, 0, 0, loc),
			dayOfMonth: 15,
			want:       time.Date(2025, time.January, 15, 10, 30, 0, 0, loc).AddDate(0, 1, 0),
		},
		{
			name:       "empty defaults to monthly",
			frequency:  "",
			current:    time.Date(2025, time.January, 15, 10, 30, 0, 0, loc),
			dayOfMonth: 15,
			want:       time.Date(2025, time.January, 15, 10, 30, 0, 0, loc).AddDate(0, 1, 0),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := utils.CalculateNextRun(tc.current, tc.frequency, tc.dayOfMonth, loc)
			if !got.Equal(tc.want) {
				t.Fatalf("CalculateNextRun(%v, %q) = %v; want %v", tc.current, tc.frequency, got, tc.want)
			}
		})
	}
}

func TestTemplateStateAt(t *testing.T) {
	now := time.Date(2026, time.March, 10, 0, 0, 0, 0, time.UTC)
	yesterday := now.AddDate(0, 0, -1)
	tomorrow := now.AddDate(0, 0, 1)
	one, two, three := 1, 2, 3

	tests := []struct {
		name string
		tp   models.TransactionTemplate
		want models.TemplateState
	}{
		{"active", models.TransactionTemplate{IsActive: true}, models.TemplateStateActive},
		{"paused", models.TransactionTemplate{IsActive: false}, models.TemplateStatePaused},
		{"runs left", models.TransactionTemplate{IsActive: true, MaxRuns: &three, RunCount: 2}, models.TemplateStateActive},
		{"max runs reached", models.TransactionTemplate{IsActive: false, MaxRuns: &two, RunCount: 2}, models.TemplateStateCompleted},
		{"end date ahead", models.TransactionTemplate{IsActive: true, EndDate: &tomorrow}, models.TemplateStateActive},
		{"end date today", models.TransactionTemplate{IsActive: true, EndDate: &now}, models.TemplateStateActive},
		{"end date passed while active", models.TransactionTemplate{IsActive: true, EndDate: &yesterday}, models.TemplateStateExpired},
		{"max runs wins over end date", models.TransactionTemplate{MaxRuns: &two, RunCount: 2, EndDate: &yesterday}, models.TemplateStateCompleted},
		{"once not yet run", models.TransactionTemplate{IsActive: true, ScheduleType: models.TemplateScheduleOnce, MaxRuns: &one}, models.TemplateStateActive},
		{"once ran", models.TransactionTemplate{ScheduleType: models.TemplateScheduleOnce, MaxRuns: &one, RunCount: 1}, models.TemplateStateExecuted},
		{"recurring with one run reached", models.TransactionTemplate{ScheduleType: models.TemplateScheduleRecurring, MaxRuns: &one, RunCount: 1}, models.TemplateStateCompleted},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, utils.TemplateStateAt(&tc.tp, now))
		})
	}
}

func TestTransfersWithinNetWorth_DropsExcludedDestinations(t *testing.T) {
	transfer := func(id int64, includeInNetWorth bool) models.Transfer {
		return models.Transfer{
			ID:                id,
			TransactionInflow: models.Transaction{Account: models.Account{IncludeInNetWorth: includeInNetWorth}},
		}
	}

	kept := utils.TransfersWithinNetWorth([]models.Transfer{transfer(1, true), transfer(2, false), transfer(3, true)})
	require.Len(t, kept, 2)
	assert.Equal(t, int64(1), kept[0].ID)
	assert.Equal(t, int64(3), kept[1].ID)
}

func TestTransfersFromSpendingAccounts(t *testing.T) {
	checking := models.AccountType{Type: "cash", Subtype: "checking", Classification: "asset"}
	savings := models.AccountType{Type: "cash", Subtype: "savings", Classification: "asset"}
	brokerage := models.AccountType{Type: "investment", Subtype: "brokerage", Classification: "asset"}
	card := models.AccountType{Type: "credit_card", Subtype: "credit", Classification: "liability"}
	mortgage := models.AccountType{Type: "loan", Subtype: "mortgage", Classification: "liability"}
	vehicle := models.AccountType{Type: "vehicle", Subtype: "car", Classification: "asset"}

	transfer := func(id int64, from, to models.AccountType) models.Transfer {
		return models.Transfer{
			ID:                 id,
			TransactionOutflow: models.Transaction{Account: models.Account{AccountType: from}},
			TransactionInflow:  models.Transaction{Account: models.Account{AccountType: to}},
		}
	}

	kept := utils.TransfersFromSpendingAccounts([]models.Transfer{
		transfer(1, checking, savings),
		transfer(2, savings, brokerage),
		transfer(3, checking, card),
		transfer(4, checking, mortgage),
		transfer(5, brokerage, checking),
		transfer(6, vehicle, brokerage),
		transfer(7, card, savings),
	})

	ids := make([]int64, len(kept))
	for i, tr := range kept {
		ids[i] = tr.ID
	}
	assert.Equal(t, []int64{1, 4, 6}, ids)
}

func TestSplitExcludedFlows(t *testing.T) {
	const checkingID, otherCheckingID, loanID, savingsID = int64(1), int64(2), int64(3), int64(4)
	leg := func(accountID int64, includeInNetWorth bool) models.Transaction {
		return models.Transaction{
			AccountID: accountID,
			Account:   models.Account{ID: accountID, IncludeInNetWorth: includeInNetWorth},
		}
	}
	transfer := func(from, to models.Transaction, amount int64) models.Transfer {
		return models.Transfer{TransactionOutflow: from, TransactionInflow: to, Amount: decimal.NewFromInt(amount)}
	}

	checking := leg(checkingID, true)
	loan := leg(loanID, false)
	transfers := []models.Transfer{
		transfer(checking, loan, 5000),
		transfer(loan, checking, 2000),
		transfer(checking, leg(savingsID, true), 300),
		transfer(leg(otherCheckingID, true), loan, 700),
	}

	inflow, outflow := utils.SplitExcludedFlows(transfers, []int64{checkingID})
	assert.True(t, decimal.NewFromInt(2000).Equal(inflow), "inflow = %s", inflow)
	assert.True(t, decimal.NewFromInt(-5000).Equal(outflow), "outflow = %s", outflow)

	// From the excluded account's own view, nothing is cash flow.
	inflow, outflow = utils.SplitExcludedFlows(transfers, []int64{loanID})
	assert.True(t, inflow.IsZero())
	assert.True(t, outflow.IsZero())
}
