package repositories

import (
	"context"
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SavingsRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	FindGoals(ctx context.Context, tx *gorm.DB, userID int64) ([]models.SavingGoal, error)
	FindActiveGoalsWithAllocation(ctx context.Context, tx *gorm.DB, dayOfMonth int) ([]models.SavingGoal, error)
	FindGoalByID(ctx context.Context, tx *gorm.DB, id, userID int64) (models.SavingGoal, error)
	FindGoalByIDForUpdate(ctx context.Context, tx *gorm.DB, id, userID int64) (models.SavingGoal, error)
	InsertGoal(ctx context.Context, tx *gorm.DB, record *models.SavingGoal) (int64, error)
	UpdateGoal(ctx context.Context, tx *gorm.DB, record models.SavingGoal) (int64, error)
	DeleteGoal(ctx context.Context, tx *gorm.DB, id int64) error
	UpdateCurrentAmount(ctx context.Context, tx *gorm.DB, goalID int64, amount models.SavingGoal) error

	GetUncategorizedBalance(ctx context.Context, tx *gorm.DB, accountID, userID int64) (decimal.Decimal, error)
	HasContributionForMonth(ctx context.Context, tx *gorm.DB, goalID int64, month time.Time) (bool, error)
	CountContributions(ctx context.Context, tx *gorm.DB, goalID int64) (int64, error)
	FindContributionsPaginated(ctx context.Context, tx *gorm.DB, goalID int64, ks utils.Keyset) ([]models.SavingContribution, error)
	FindContributionByID(ctx context.Context, tx *gorm.DB, id, userID int64) (models.SavingContribution, error)
	InsertContribution(ctx context.Context, tx *gorm.DB, record *models.SavingContribution) (int64, error)
	DeleteContribution(ctx context.Context, tx *gorm.DB, id int64) error
	FetchContributionTotalsBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) (map[int64]decimal.Decimal, error)
	FetchGoalsCompletedBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.GoalCompletedRow, error)
}

type SavingsRepository struct {
	db *gorm.DB
}

func NewSavingsRepository(db *gorm.DB) *SavingsRepository {
	return &SavingsRepository{db: db}
}

var _ SavingsRepositoryInterface = (*SavingsRepository)(nil)

func (r *SavingsRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

func (r *SavingsRepository) FindGoals(ctx context.Context, tx *gorm.DB, userID int64) ([]models.SavingGoal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.SavingGoal
	err := db.Model(&models.SavingGoal{}).
		Where("user_id = ?", userID).
		Order("created_at DESC").
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *SavingsRepository) FindActiveGoalsWithAllocation(ctx context.Context, tx *gorm.DB, dayOfMonth int) ([]models.SavingGoal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.SavingGoal
	err := db.Model(&models.SavingGoal{}).
		Where(
			"status = ? AND monthly_allocation IS NOT NULL AND monthly_allocation > 0 AND (fund_day_of_month IS NULL OR fund_day_of_month <= ?)",
			models.SavingGoalStatusActive, dayOfMonth,
		).
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

func (r *SavingsRepository) HasContributionForMonth(ctx context.Context, tx *gorm.DB, goalID int64, month time.Time) (bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	monthStart := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	var count int64
	err := db.Model(&models.SavingContribution{}).
		Where("goal_id = ? AND month = ? AND source = ?", goalID, monthStart, models.SavingContributionSourceAuto).
		Count(&count).Error
	return count > 0, err
}

func (r *SavingsRepository) FindGoalByID(ctx context.Context, tx *gorm.DB, id, userID int64) (models.SavingGoal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.SavingGoal
	err := db.Where("id = ? AND user_id = ?", id, userID).First(&record).Error
	return record, err
}

func (r *SavingsRepository) FindGoalByIDForUpdate(ctx context.Context, tx *gorm.DB, id, userID int64) (models.SavingGoal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.SavingGoal
	err := db.
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND user_id = ?", id, userID).
		First(&record).Error
	return record, err
}

func (r *SavingsRepository) InsertGoal(ctx context.Context, tx *gorm.DB, record *models.SavingGoal) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(record).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

func (r *SavingsRepository) UpdateGoal(ctx context.Context, tx *gorm.DB, record models.SavingGoal) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Model(&models.SavingGoal{}).
		Where("id = ?", record.ID).
		Updates(map[string]interface{}{
			"name":               record.Name,
			"target_amount":      record.TargetAmount,
			"target_date":        record.TargetDate,
			"status":             record.Status,
			"priority":           record.Priority,
			"monthly_allocation": record.MonthlyAllocation,
			"fund_day_of_month":  record.FundDayOfMonth,
			"updated_at":         time.Now().UTC(),
		}).Error; err != nil {
		return 0, err
	}

	return record.ID, nil
}

func (r *SavingsRepository) DeleteGoal(ctx context.Context, tx *gorm.DB, id int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Where("id = ?", id).Delete(&models.SavingGoal{}).Error
}

func (r *SavingsRepository) UpdateCurrentAmount(ctx context.Context, tx *gorm.DB, goalID int64, record models.SavingGoal) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Model(&models.SavingGoal{}).
		Where("id = ?", goalID).
		Updates(map[string]interface{}{
			"current_amount": record.CurrentAmount,
			"updated_at":     time.Now().UTC(),
		}).Error
}

func (r *SavingsRepository) GetUncategorizedBalance(ctx context.Context, tx *gorm.DB, accountID, userID int64) (decimal.Decimal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var endBalance decimal.Decimal
	err := db.Raw(
		`SELECT COALESCE(balance, 0) FROM balances WHERE account_id = ?`,
		accountID,
	).Scan(&endBalance).Error
	if err != nil {
		return decimal.Zero, err
	}

	var allocated decimal.Decimal
	err = db.Raw(
		`SELECT COALESCE(SUM(current_amount), 0) FROM saving_goals WHERE account_id = ? AND user_id = ?`,
		accountID, userID,
	).Scan(&allocated).Error
	if err != nil {
		return decimal.Zero, err
	}

	uncategorized := endBalance.Sub(allocated)
	if uncategorized.IsNegative() {
		return decimal.Zero, nil
	}
	return uncategorized, nil
}

func (r *SavingsRepository) CountContributions(ctx context.Context, tx *gorm.DB, goalID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var count int64
	err := db.Model(&models.SavingContribution{}).Where("goal_id = ?", goalID).Count(&count).Error
	return count, err
}

func (r *SavingsRepository) FindContributionsPaginated(ctx context.Context, tx *gorm.DB, goalID int64, ks utils.Keyset) ([]models.SavingContribution, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.SavingContribution
	q := db.Model(&models.SavingContribution{}).
		Where("goal_id = ?", goalID)
	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	return records, err
}

func (r *SavingsRepository) FindContributionByID(ctx context.Context, tx *gorm.DB, id, userID int64) (models.SavingContribution, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.SavingContribution
	err := db.Where("id = ? AND user_id = ?", id, userID).First(&record).Error
	return record, err
}

func (r *SavingsRepository) InsertContribution(ctx context.Context, tx *gorm.DB, record *models.SavingContribution) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(record).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

func (r *SavingsRepository) DeleteContribution(ctx context.Context, tx *gorm.DB, id int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Where("id = ?", id).Delete(&models.SavingContribution{}).Error
}

func (r *SavingsRepository) FetchContributionTotalsBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) (map[int64]decimal.Decimal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []struct {
		GoalID    int64
		TotalText string
	}
	err := db.Raw(`
		SELECT goal_id, SUM(amount)::text AS total_text
		FROM saving_contributions
		WHERE user_id = ? AND month >= ? AND month < ?
		GROUP BY goal_id
	`, userID, from, to).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	totals := make(map[int64]decimal.Decimal, len(rows))
	for _, row := range rows {
		total, err := decimal.NewFromString(row.TotalText)
		if err != nil {
			return nil, err
		}
		totals[row.GoalID] = total
	}
	return totals, nil
}

// There is no completed_at column. A goal completes in the month its running contributions
// first reach the target. A goal marked completed without reaching it falls back to updated_at.
func (r *SavingsRepository) FetchGoalsCompletedBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.GoalCompletedRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.GoalCompletedRow
	err := db.Raw(`
		WITH running AS (
			SELECT c.goal_id, c.month,
			       SUM(c.amount) OVER (PARTITION BY c.goal_id ORDER BY c.month, c.id) AS total
			FROM saving_contributions c
			WHERE c.user_id = ?
		),
		reached AS (
			SELECT r.goal_id, MIN(r.month) AS reached_on
			FROM running r
			JOIN saving_goals g ON g.id = r.goal_id
			WHERE r.total >= g.target_amount
			GROUP BY r.goal_id
		)
		SELECT g.id AS goal_id,
		       g.name,
		       g.target_amount::text AS target_text,
		       COALESCE(rc.reached_on, g.updated_at::date) AS completed_on
		FROM saving_goals g
		LEFT JOIN reached rc ON rc.goal_id = g.id
		WHERE g.user_id = ?
		  AND g.target_amount > 0
		  AND (rc.reached_on IS NOT NULL OR g.status = 'completed')
		  AND COALESCE(rc.reached_on, g.updated_at::date) >= ?
		  AND COALESCE(rc.reached_on, g.updated_at::date) < ?
		ORDER BY completed_on, g.id
	`, userID, userID, from, to).Scan(&rows).Error
	return rows, err
}
