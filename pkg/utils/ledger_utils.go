package utils

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/models"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type AccountCheckOption int

const (
	AllowClosed AccountCheckOption = iota
	AllowInactive
)

// ValidateAccount rejects a closed or inactive account unless the matching option is given.
func ValidateAccount(acc *models.Account, role string, opts ...AccountCheckOption) error {
	allow := make(map[AccountCheckOption]bool, len(opts))
	for _, opt := range opts {
		allow[opt] = true
	}

	label := role
	if label != "" {
		label += " "
	}

	if acc.ClosedAt != nil && !allow[AllowClosed] {
		return apperr.New(apperr.Conflict, fmt.Sprintf("%saccount (ID=%d) is closed and cannot be used", label, acc.ID))
	}
	if !acc.IsActive && !allow[AllowInactive] {
		return apperr.New(apperr.Conflict, fmt.Sprintf("%saccount (ID=%d) is inactive and cannot be used", label, acc.ID))
	}
	return nil
}

func LocalMidnightUTC(t time.Time, loc *time.Location) time.Time {
	local := t.In(loc)
	y, m, d := local.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func CalculateNextRun(current time.Time, frequency string, dayOfMonth int, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	local := current.In(loc)

	switch frequency {
	case "monthly":
		next := time.Date(local.Year(), local.Month()+1, 1, 0, 0, 0, 0, loc)
		lastDay := time.Date(next.Year(), next.Month()+1, 0, 0, 0, 0, 0, loc).Day()
		day := dayOfMonth
		if day > lastDay {
			day = lastDay
		}
		return time.Date(next.Year(), next.Month(), day, 0, 0, 0, 0, loc).UTC()
	case "weekly":
		return local.AddDate(0, 0, 7).UTC()
	case "biweekly":
		return local.AddDate(0, 0, 14).UTC()
	case "quarterly":
		next := time.Date(local.Year(), local.Month()+3, 1, 0, 0, 0, 0, loc)
		lastDay := time.Date(next.Year(), next.Month()+1, 0, 0, 0, 0, 0, loc).Day()
		day := dayOfMonth
		if day > lastDay {
			day = lastDay
		}
		return time.Date(next.Year(), next.Month(), day, 0, 0, 0, 0, loc).UTC()
	case "annually":
		next := time.Date(local.Year()+1, local.Month(), 1, 0, 0, 0, 0, loc)
		lastDay := time.Date(next.Year(), next.Month()+1, 0, 0, 0, 0, 0, loc).Day()
		day := dayOfMonth
		if day > lastDay {
			day = lastDay
		}
		return time.Date(next.Year(), next.Month(), day, 0, 0, 0, 0, loc).UTC()
	default:
		return local.AddDate(0, 1, 0).UTC()
	}
}

func TemplateStateAt(tp *models.TransactionTemplate, at time.Time) models.TemplateState {
	switch {
	case tp.MaxRuns != nil && tp.RunCount >= *tp.MaxRuns:
		return tp.ScheduleType.FinishedState()
	case tp.EndDate != nil && at.After(*tp.EndDate):
		return models.TemplateStateExpired
	case tp.IsActive:
		return models.TemplateStateActive
	default:
		return models.TemplateStatePaused
	}
}

// Mirrors TemplateStateAt == active. Expired and completed templates can keep is_active set.
func ApplyActiveTemplateFilter(query *gorm.DB, at time.Time) *gorm.DB {
	return query.Where("transaction_templates.is_active = ?", true).
		Where("transaction_templates.max_runs IS NULL OR transaction_templates.run_count < transaction_templates.max_runs").
		Where("transaction_templates.end_date IS NULL OR transaction_templates.end_date >= ?", at)
}

func ValidateTemplateSchedule(scheduleType models.TemplateScheduleType, maxRuns *int, endDate *time.Time) error {
	if scheduleType != models.TemplateScheduleOnce {
		return nil
	}
	if maxRuns == nil || *maxRuns != 1 || endDate != nil {
		return apperr.New(apperr.Validation, "a once template runs one time and has no end date")
	}
	return nil
}

func CategorizeTransferDestination(accountType *models.AccountType) (isSavings, isInvestment, isDebt bool) {
	if accountType == nil {
		return false, false, false
	}

	subtype := accountType.Subtype
	accType := accountType.Type
	classification := accountType.Classification

	// Savings category
	if subtype == "savings" || subtype == "health_savings" || subtype == "money_market" {
		return true, false, false
	}

	// Investment category
	if accType == "investment" || accType == "crypto" {
		return false, true, false
	}

	// Debt category
	if classification == "liability" {
		return false, false, true
	}

	return false, false, false
}

func IsPersonalLoan(accountType *models.AccountType) bool {
	return accountType.Type == "loan" && accountType.Subtype == "personal"
}

// TransfersWithinNetWorth drops transfers into accounts outside net worth, because that money is cash flow, not an allocation.
func TransfersWithinNetWorth(transfers []models.Transfer) []models.Transfer {
	return slices.DeleteFunc(transfers, func(tr models.Transfer) bool {
		return !tr.TransactionInflow.Account.IncludeInNetWorth
	})
}

// Moves out of savings, investment or debt accounts were already allocated once, and card
// repayments settle purchases that already count as the card's outflows.
func TransfersFromSpendingAccounts(transfers []models.Transfer) []models.Transfer {
	return slices.DeleteFunc(transfers, func(tr models.Transfer) bool {
		isSavings, isInvestment, isDebt := CategorizeTransferDestination(&tr.TransactionOutflow.Account.AccountType)
		return isSavings || isInvestment || isDebt || tr.TransactionInflow.Account.AccountType.Type == "credit_card"
	})
}

// SplitExcludedFlows sums transfers between the scoped accounts and accounts outside net worth,
// such as money lent out. Money sent there is a negative outflow, and money sent back is an inflow.
func SplitExcludedFlows(transfers []models.Transfer, accountIDs []int64) (inflow, outflow decimal.Decimal) {
	for _, tr := range transfers {
		in, out := tr.TransactionInflow, tr.TransactionOutflow
		switch {
		case !in.Account.IncludeInNetWorth && slices.Contains(accountIDs, out.AccountID):
			outflow = outflow.Sub(tr.Amount)
		case !out.Account.IncludeInNetWorth && slices.Contains(accountIDs, in.AccountID):
			inflow = inflow.Add(tr.Amount)
		}
	}
	return inflow, outflow
}

func AdjustToWeekday(date time.Time) time.Time {
	weekday := date.Weekday()

	switch weekday {
	case time.Saturday:
		return date.AddDate(0, 0, 2)
	case time.Sunday:
		return date.AddDate(0, 0, 1)
	default:
		return date
	}
}

func CheckGoalAllocation(amountBeingRemoved, uncategorizedBalance decimal.Decimal, classification string) error {
	if strings.EqualFold(classification, "liability") {
		return nil
	}
	if amountBeingRemoved.GreaterThan(uncategorizedBalance) {
		return apperr.New(apperr.Validation, fmt.Sprintf(
			"insufficient free balance: %s available - archive goals or remove contributions to proceed",
			uncategorizedBalance.StringFixed(2)))
	}
	return nil
}

func AccountBelowLimit(balance decimal.Decimal, acc *models.Account) bool {
	if acc.AccountType.Classification == "liability" {
		return false
	}
	floor := decimal.Zero
	if acc.CreditLimit != nil {
		floor = acc.CreditLimit.Neg()
	}
	return balance.LessThan(floor)
}

func AccountLimitError(balance decimal.Decimal, acc *models.Account) error {
	if acc.CreditLimit != nil {
		over := balance.Neg().Sub(*acc.CreditLimit)
		return apperr.New(apperr.Validation, fmt.Sprintf("insufficient funds: %s over credit limit", over.StringFixed(2)))
	}
	return apperr.New(apperr.Validation, fmt.Sprintf("insufficient funds: resulting balance (%s) would be negative", balance.StringFixed(2)))
}

func DirectionEffect(direction models.TransactionDirection, amount decimal.Decimal) decimal.Decimal {
	if direction == models.TxnDirectionExpense {
		return amount.Neg()
	}
	return amount
}

func PartitionBulkTransactions(records []models.Transaction, allow func(models.TransactionType) bool) (eligible []models.Transaction, skipped int) {
	for i := range records {
		if allow(records[i].TransactionType) {
			eligible = append(eligible, records[i])
		} else {
			skipped++
		}
	}
	return eligible, skipped
}

func TransactionCreateChanges(tr *models.Transaction, accountName, categoryName string) *Changes {
	changes := InitChanges()
	CompareChanges("", strconv.FormatInt(tr.ID, 10), changes, "id")
	CompareChanges("", accountName, changes, "account")
	CompareChanges("", string(tr.Direction), changes, "type")
	CompareChanges("", tr.TxnDate.UTC().Format(time.RFC3339), changes, "date")
	CompareChanges("", tr.Amount.StringFixed(2), changes, "amount")
	CompareChanges("", tr.Currency, changes, "currency")
	CompareChanges("", categoryName, changes, "category")
	CompareChanges("", SafeString(tr.Description), changes, "description")
	return changes
}

func BulkRowError(row int, err error) error {
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return apperr.Wrap(appErr.Kind, fmt.Sprintf("row %d: %s", row, appErr.Message), err)
	}
	return err
}

func TransactionIDs(records []models.Transaction) []int64 {
	ids := make([]int64, len(records))
	for i := range records {
		ids[i] = records[i].ID
	}
	return ids
}

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func SnapshotRecomputeFrom(from time.Time) *time.Time {
	if from.IsZero() {
		return nil
	}
	return &from
}
