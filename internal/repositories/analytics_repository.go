package repositories

import (
	"context"
	"fmt"
	"slices"
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type AnalyticsRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	FetchNetWorthSeries(ctx context.Context, tx *gorm.DB, userID int64, currency string, from, to time.Time, gran string, accountID *int64) ([]models.ChartPoint, error)
	FetchAssetChartSeries(ctx context.Context, tx *gorm.DB, userID, assetID int64, from, to time.Time, gran string) (currency string, marketValue []models.ChartPoint, costBasis []models.ChartPoint, err error)
	FetchLatestNetWorth(ctx context.Context, tx *gorm.DB, userID int64, currency string, accountID *int64) (time.Time, string, error)
	FetchDailyTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, date time.Time) (*models.MonthlyTotalsRow, error)
	FetchDailyTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, date time.Time) (*models.MonthlyTotalsRow, error)
	FetchYearlyTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year int) (models.YearlyTotalsRow, error)
	FetchYearlyTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year int) (models.YearlyTotalsRow, error)
	FetchYearlyCategoryTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year, throughMonth int) ([]models.YearlyCategoryRow, error)
	FetchYearlyCategoryTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year, throughMonth int) ([]models.YearlyCategoryRow, error)
	FetchMonthlyCategoryTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year int, month int) ([]models.YearlyCategoryRow, error)
	FetchMonthlyTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year int) ([]models.MonthlyTotalsRow, error)
	FetchMonthlyTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year int) ([]models.MonthlyTotalsRow, error)
	FetchMonthlyCategoryTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year, month int) ([]models.YearlyCategoryRow, error)
	FetchLedgerActivityBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) (models.YearInReviewActivityRow, error)
	FetchMonthlyTotalsBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.MonthlyTotalsRow, error)
	FetchCategoryTotalsBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.YearlyCategoryRow, error)
	FetchWeekdaySpendBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.YearInReviewWeekdayRow, error)
	FetchLargestExpenseBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) (*models.YearInReviewPurchaseRow, error)
	FetchAccountBalancesAt(ctx context.Context, tx *gorm.DB, userID int64, currency string, asOf time.Time) ([]models.AccountBalanceAtRow, error)
	FetchInvestmentNetAddedBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) (decimal.Decimal, error)
	GetAvailableStatsYears(ctx context.Context, tx *gorm.DB, accID *int64, userID int64, includeMonths bool) ([]models.AvailableStatsYear, error)
	CountReports(ctx context.Context, tx *gorm.DB, userID int64) (int64, error)
	FindReports(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset) ([]models.Report, error)
	FindReportByID(ctx context.Context, tx *gorm.DB, id, userID int64) (*models.Report, error)
	InsertReport(ctx context.Context, tx *gorm.DB, record *models.Report) error
	UpdateReport(ctx context.Context, tx *gorm.DB, id int64, fields map[string]interface{}) error
	DeleteReport(ctx context.Context, tx *gorm.DB, id, userID int64) error
	FetchCategoryReportData(ctx context.Context, tx *gorm.DB, userID int64, params models.CategoryReportParams) ([]models.CategoryReportDataRow, error)
	FetchCategoryReportTransactions(ctx context.Context, tx *gorm.DB, userID int64, params models.CategoryReportParams) ([]models.CategoryReportTxn, error)
	FindReportCategoryNames(ctx context.Context, tx *gorm.DB, userID int64, ids []int64) (map[int64]string, error)
	FindReportAccountScope(ctx context.Context, tx *gorm.DB, userID, accountID int64) (*models.ReportAccountScope, error)
}
type AnalyticsRepository struct {
	db *gorm.DB
}

func NewAnalyticsRepository(db *gorm.DB) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

var _ AnalyticsRepositoryInterface = (*AnalyticsRepository)(nil)

func (r *AnalyticsRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

func (r *AnalyticsRepository) sourceView(accountID *int64) string {
	if accountID != nil {
		return "v_user_account_balance_snapshots"
	}
	return "v_user_networth_snapshots"
}

func (r *AnalyticsRepository) FetchNetWorthSeries(ctx context.Context, tx *gorm.DB, userID int64, currency string, from, to time.Time, gran string, accountID *int64) ([]models.ChartPoint, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	type row struct {
		Date  time.Time
		Value string
	}
	rows := []row{}

	src := r.sourceView(accountID)

	switch gran {
	case "day":
		sql := `
		  SELECT as_of AS date, end_balance::text AS value
		  FROM ` + src + `
		  WHERE user_id = ? AND currency = ? AND as_of BETWEEN ? AND ?
		`
		args := []any{userID, currency, from, to}
		if accountID != nil {
			sql += " AND account_id = ?"
			args = append(args, *accountID)
		}
		sql += " ORDER BY as_of"
		if err := db.Raw(sql, args...).Scan(&rows).Error; err != nil {
			return nil, err
		}

	case "week":
		sql := `
		  WITH s AS (
		    SELECT as_of, end_balance
		    FROM ` + src + `
		    WHERE user_id = ? AND currency = ? AND as_of BETWEEN ? AND ?
		`
		args := []any{userID, currency, from, to}
		if accountID != nil {
			sql += " AND account_id = ?"
			args = append(args, *accountID)
		}
		sql += `
		  ),
		  b AS (
		    SELECT date_trunc('week', as_of)::date AS bucket, as_of, end_balance
		    FROM s
		  )
		  SELECT DISTINCT ON (bucket) 
			as_of::date      AS date, 
			end_balance::text AS value
		  FROM b
		  ORDER BY bucket, as_of DESC
		`
		if err := db.Raw(sql, args...).Scan(&rows).Error; err != nil {
			return nil, err
		}

	case "month":
		sql := `
		  WITH s AS (
		    SELECT as_of, end_balance
		    FROM ` + src + `
		    WHERE user_id = ? AND currency = ? AND as_of BETWEEN ? AND ?
		`
		args := []any{userID, currency, from, to}
		if accountID != nil {
			sql += " AND account_id = ?"
			args = append(args, *accountID)
		}
		sql += `
		  ),
		  b AS (
		    SELECT date_trunc('month', as_of)::date AS bucket, as_of, end_balance
		    FROM s
		  )
		  SELECT DISTINCT ON (bucket)
			  as_of::date       AS date,
			  end_balance::text AS value
		  FROM b
		  ORDER BY bucket, as_of DESC
		`
		if err := db.Raw(sql, args...).Scan(&rows).Error; err != nil {
			return nil, err
		}

	default:
		return nil, fmt.Errorf("unknown granularity %q", gran)
	}

	out := make([]models.ChartPoint, 0, len(rows))
	for _, r := range rows {
		v, _ := decimal.NewFromString(r.Value)
		out = append(out, models.ChartPoint{Date: r.Date, Value: v})
	}

	return out, nil
}

func (r *AnalyticsRepository) FetchLatestNetWorth(ctx context.Context, tx *gorm.DB, userID int64, currency string, accountID *int64) (time.Time, string, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)
	src := r.sourceView(accountID)

	sql := `
	  SELECT as_of, end_balance::text
	  FROM ` + src + `
	  WHERE user_id = ? AND currency = ?
	`
	args := []any{userID, currency}
	if accountID != nil {
		sql += " AND account_id = ?"
		args = append(args, *accountID)
	}
	sql += ` ORDER BY as_of DESC LIMIT 1`

	var date time.Time
	var value string
	if err := db.Raw(sql, args...).Row().Scan(&date, &value); err != nil {
		return time.Time{}, "", err
	}
	return date, value, nil
}

func (r *AnalyticsRepository) FetchYearlyTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year int) (models.YearlyTotalsRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var row models.YearlyTotalsRow
	if accountID != nil {
		sql := `
		  SELECT
		    $3::int AS year,
		    COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
		    COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
		    		    COALESCE(SUM(
						  CASE
							WHEN direction='income'  THEN amount
							WHEN direction='expense' THEN -amount
							ELSE 0
						  END
						),0)::text AS net_text,
		    COALESCE(COUNT(DISTINCT date_trunc('month', txn_date)),0)                            AS active_months
		  FROM transactions
		  WHERE user_id = $1
		    AND account_id = $2
		    AND transaction_type = 'ledger'
		    AND txn_date >= make_date($3,1,1) AND txn_date < make_date($3+1,1,1)
		    AND deleted_at IS NULL
		`
		if err := db.Raw(sql, userID, *accountID, year).Scan(&row).Error; err != nil {
			return row, err
		}
	} else {
		sql := `
		  SELECT
		    $2::int AS year,
		    COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
		    COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
		    		    COALESCE(SUM(
						  CASE
							WHEN direction='income'  THEN amount
							WHEN direction='expense' THEN -amount
							ELSE 0
						  END
						),0)::text AS net_text,
		    COALESCE(COUNT(DISTINCT date_trunc('month', txn_date)),0)                            AS active_months
		  FROM transactions
		  WHERE user_id = $1
		    AND transaction_type = 'ledger'
		    AND txn_date >= make_date($2,1,1) AND txn_date < make_date($2+1,1,1)
		    AND deleted_at IS NULL
		`
		if err := db.Raw(sql, userID, year).Scan(&row).Error; err != nil {
			return row, err
		}
	}
	return row, nil
}

func (r *AnalyticsRepository) FetchYearlyTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year int) (models.YearlyTotalsRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	row := models.YearlyTotalsRow{Year: year}

	if len(accountIDs) == 0 {
		return row, nil
	}

	query := `
	  SELECT
	    ?::int AS year,
	    COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
	    COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
	    COALESCE(SUM(
	      CASE
	        WHEN direction='income'  THEN amount
	        WHEN direction='expense' THEN -amount
	        ELSE 0
	      END
	    ),0)::text AS net_text,
	    COALESCE(COUNT(DISTINCT date_trunc('month', txn_date)),0) AS active_months
	  FROM transactions
	  WHERE user_id = ?
	    AND account_id IN ?
	    AND transaction_type = 'ledger'
	    AND txn_date >= make_date(?,1,1) AND txn_date < make_date(?+1,1,1)
	    AND deleted_at IS NULL
	`

	err := db.Raw(query, year, userID, accountIDs, year, year).Scan(&row).Error
	return row, err
}

func (r *AnalyticsRepository) FetchYearlyCategoryTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year, throughMonth int) ([]models.YearlyCategoryRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.YearlyCategoryRow

	if len(accountIDs) == 0 {
		return rows, nil
	}

	query := `
	  SELECT
	    ?::int AS year,
	    t.category_id,
	    c.display_name,
	    c.necessity,
	    COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount ELSE 0 END),0)::text  AS inflow_text,
	    COALESCE(SUM(CASE WHEN t.direction='expense' THEN -t.amount ELSE 0 END),0)::text AS outflow_text,
	    COALESCE(SUM(
	      CASE
	        WHEN t.direction='income'  THEN t.amount
	        WHEN t.direction='expense' THEN -t.amount
	        ELSE 0
	      END
	    ),0)::text AS net_text
	  FROM transactions t
	  LEFT JOIN categories c ON c.id = t.category_id
	  WHERE t.user_id = ?
	    AND t.account_id IN ?
	    AND t.transaction_type = 'ledger'
	    AND t.txn_date >= make_date(?,1,1) AND t.txn_date < make_date(?,?,1) + INTERVAL '1 month'
	    AND t.deleted_at IS NULL
	  GROUP BY t.category_id, c.display_name, c.necessity
	  ORDER BY t.category_id NULLS LAST
	`

	if err := db.Raw(query, year, userID, accountIDs, year, year, throughMonth).Scan(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *AnalyticsRepository) FetchYearlyCategoryTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year, throughMonth int) ([]models.YearlyCategoryRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.YearlyCategoryRow
	if accountID != nil {
		sql := `
		  SELECT
		    $3::int AS year,
		    t.category_id,
		    c.display_name,
		    c.necessity,
		    COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount ELSE 0 END),0)::text  AS inflow_text,
		    COALESCE(SUM(CASE WHEN t.direction='expense' THEN -t.amount ELSE 0 END),0)::text AS outflow_text,
			COALESCE(SUM(
			  CASE
				WHEN t.direction='income'  THEN t.amount
				WHEN t.direction='expense' THEN -t.amount
				ELSE 0
			  END
			),0)::text AS net_text
		  FROM transactions t
		  LEFT JOIN categories c ON c.id = t.category_id
		  WHERE t.user_id = $1
		    AND t.account_id = $2
		    AND t.transaction_type = 'ledger'
		    AND t.txn_date >= make_date($3,1,1) AND t.txn_date < make_date($3,$4,1) + INTERVAL '1 month'
		    AND t.deleted_at IS NULL
		  GROUP BY t.category_id, c.display_name, c.necessity
		  ORDER BY t.category_id NULLS LAST
		`
		if err := db.Raw(sql, userID, *accountID, year, throughMonth).Scan(&rows).Error; err != nil {
			return nil, err
		}
	} else {
		sql := `
		  SELECT
		    $2::int AS year,
		    t.category_id,
		    c.display_name,
		    c.necessity,
		    COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount ELSE 0 END),0)::text  AS inflow_text,
            COALESCE(SUM(CASE WHEN t.direction='expense' THEN -t.amount ELSE 0 END),0)::text AS outflow_text,
			COALESCE(SUM(
			  CASE
				WHEN t.direction='income'  THEN t.amount
				WHEN t.direction='expense' THEN -t.amount
				ELSE 0
			  END
			),0)::text AS net_text
		  FROM transactions t
		  LEFT JOIN categories c ON c.id = t.category_id
		  WHERE t.user_id = $1
		    AND t.transaction_type = 'ledger'
		    AND t.txn_date >= make_date($2,1,1) AND t.txn_date < make_date($2,$3,1) + INTERVAL '1 month'
		    AND t.deleted_at IS NULL
		  GROUP BY t.category_id, c.display_name, c.necessity
		  ORDER BY t.category_id NULLS LAST
		`
		if err := db.Raw(sql, userID, year, throughMonth).Scan(&rows).Error; err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (r *AnalyticsRepository) FetchMonthlyCategoryTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year, month int) ([]models.YearlyCategoryRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.YearlyCategoryRow

	if accountID != nil {
		sql := `
         SELECT
           $3::int AS year,
           t.category_id,
           c.display_name,
           c.necessity,
           COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount ELSE 0 END),0)::text  AS inflow_text,
           COALESCE(SUM(CASE WHEN t.direction='expense' THEN -t.amount ELSE 0 END),0)::text AS outflow_text,
          COALESCE(SUM(
            CASE
             WHEN t.direction='income'  THEN t.amount
             WHEN t.direction='expense' THEN -t.amount
             ELSE 0
            END
          ),0)::text AS net_text
         FROM transactions t
         LEFT JOIN categories c ON c.id = t.category_id
         WHERE t.user_id = $1
           AND t.account_id = $2
           AND t.transaction_type = 'ledger'
           AND t.txn_date >= make_date($3, $4, 1) 
           AND t.txn_date < make_date($3, $4, 1) + interval '1 month'
           AND t.deleted_at IS NULL
         GROUP BY t.category_id, c.display_name, c.necessity
         ORDER BY t.category_id NULLS LAST
       `
		if err := db.Raw(sql, userID, *accountID, year, month).Scan(&rows).Error; err != nil {
			return nil, err
		}
	} else {
		sql := `
         SELECT
           $2::int AS year,
           t.category_id,
           c.display_name,
           c.necessity,
           COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount ELSE 0 END),0)::text  AS inflow_text,
           COALESCE(SUM(CASE WHEN t.direction='expense' THEN -t.amount ELSE 0 END),0)::text AS outflow_text,
          COALESCE(SUM(
            CASE
             WHEN t.direction='income'  THEN t.amount
             WHEN t.direction='expense' THEN -t.amount
             ELSE 0
            END
          ),0)::text AS net_text
         FROM transactions t
         LEFT JOIN categories c ON c.id = t.category_id
         WHERE t.user_id = $1
           AND t.transaction_type = 'ledger'
           AND t.txn_date >= make_date($2, $3, 1) 
           AND t.txn_date < make_date($2, $3, 1) + interval '1 month'
           AND t.deleted_at IS NULL
         GROUP BY t.category_id, c.display_name, c.necessity
         ORDER BY t.category_id NULLS LAST
       `
		if err := db.Raw(sql, userID, year, month).Scan(&rows).Error; err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (r *AnalyticsRepository) FetchMonthlyCategoryTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year, month int) ([]models.YearlyCategoryRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.YearlyCategoryRow

	if len(accountIDs) == 0 {
		return rows, nil
	}

	sql := `
      SELECT
        ?::int AS year,
        t.category_id,
        c.display_name,
        c.necessity,
        COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount ELSE 0 END),0)::text  AS inflow_text,
        COALESCE(SUM(CASE WHEN t.direction='expense' THEN -t.amount ELSE 0 END),0)::text AS outflow_text,
        COALESCE(SUM(
          CASE
           WHEN t.direction='income'  THEN t.amount
           WHEN t.direction='expense' THEN -t.amount
           ELSE 0
          END
        ),0)::text AS net_text
      FROM transactions t
      LEFT JOIN categories c ON c.id = t.category_id
      WHERE t.user_id = ?
        AND t.account_id IN ?
        AND t.transaction_type = 'ledger'
        AND t.txn_date >= make_date(?, ?, 1) 
        AND t.txn_date < make_date(?, ?, 1) + interval '1 month'
        AND t.deleted_at IS NULL
      GROUP BY t.category_id, c.display_name, c.necessity
      ORDER BY t.category_id NULLS LAST
    `

	if err := db.Raw(sql, year, userID, accountIDs, year, month, year, month).Scan(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *AnalyticsRepository) FetchMonthlyTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, year int) ([]models.MonthlyTotalsRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.MonthlyTotalsRow

	base := `
	  SELECT
	    EXTRACT(MONTH FROM txn_date)::int AS month,
	    COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
	    COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
	    COALESCE(SUM(
	      CASE
	        WHEN direction='income'  THEN amount
	        WHEN direction='expense' THEN -amount
	        ELSE 0
	      END
	    ),0)::text AS net_text
	  FROM transactions
	  WHERE user_id = ? %s
	    AND transaction_type = 'ledger'
	    AND txn_date >= make_date(?,1,1) AND txn_date < make_date(?+1,1,1)
	    AND deleted_at IS NULL
	  GROUP BY month
	  ORDER BY month;
	`

	if accountID != nil {
		sql := fmt.Sprintf(base, "AND account_id = ?")
		if err := db.Raw(sql, userID, *accountID, year, year).Scan(&rows).Error; err != nil {
			return nil, err
		}
	} else {
		sql := fmt.Sprintf(base, "")
		if err := db.Raw(sql, userID, year, year).Scan(&rows).Error; err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (r *AnalyticsRepository) FetchMonthlyTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, year int) ([]models.MonthlyTotalsRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.MonthlyTotalsRow

	if len(accountIDs) == 0 {
		return rows, nil
	}

	query := `
	  SELECT
	    EXTRACT(MONTH FROM txn_date)::int AS month,
	    COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
	    COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
	    COALESCE(SUM(
	      CASE
	        WHEN direction='income'  THEN amount
	        WHEN direction='expense' THEN -amount
	        ELSE 0
	      END
	    ),0)::text AS net_text
	  FROM transactions
	  WHERE user_id = ?
	    AND transaction_type = 'ledger'
	    AND txn_date >= make_date(?,1,1)
	    AND txn_date < make_date(?+1,1,1)
	    AND account_id IN ?
	  	AND deleted_at IS NULL
	  GROUP BY month
	  ORDER BY month;
	`

	err := db.Raw(query, userID, year, year, accountIDs).Scan(&rows).Error
	return rows, err
}

func (r *AnalyticsRepository) FetchLedgerActivityBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) (models.YearInReviewActivityRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var row models.YearInReviewActivityRow

	if len(accountIDs) == 0 {
		return row, nil
	}

	query := `
	  SELECT
	    COUNT(*)                                     AS txn_count,
	    COUNT(DISTINCT account_id)                   AS account_count,
	    COUNT(DISTINCT date_trunc('month', txn_date)) AS active_months,
	    (
	      SELECT MIN(txn_date)
	      FROM transactions
	      WHERE user_id = ?
	        AND account_id IN ?
	        AND transaction_type = 'ledger'
	        AND deleted_at IS NULL
	    )                                            AS first_txn_date
	  FROM transactions
	  WHERE user_id = ?
	    AND account_id IN ?
	    AND transaction_type = 'ledger'
	    AND txn_date >= ? AND txn_date < ?
	    AND deleted_at IS NULL
	`

	err := db.Raw(query, userID, accountIDs, userID, accountIDs, from, to).Scan(&row).Error
	return row, err
}

func (r *AnalyticsRepository) FetchMonthlyTotalsBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.MonthlyTotalsRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.MonthlyTotalsRow

	if len(accountIDs) == 0 {
		return rows, nil
	}

	query := `
	  SELECT
	    EXTRACT(MONTH FROM txn_date)::int AS month,
	    COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
	    COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
	    COALESCE(SUM(
	      CASE
	        WHEN direction='income'  THEN amount
	        WHEN direction='expense' THEN -amount
	        ELSE 0
	      END
	    ),0)::text AS net_text
	  FROM transactions
	  WHERE user_id = ?
	    AND account_id IN ?
	    AND transaction_type = 'ledger'
	    AND txn_date >= ? AND txn_date < ?
	    AND deleted_at IS NULL
	  GROUP BY month
	  ORDER BY month;
	`

	err := db.Raw(query, userID, accountIDs, from, to).Scan(&rows).Error
	return rows, err
}

func (r *AnalyticsRepository) FetchCategoryTotalsBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.YearlyCategoryRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.YearlyCategoryRow

	if len(accountIDs) == 0 {
		return rows, nil
	}

	query := `
	  SELECT
	    t.category_id,
	    c.display_name,
	    c.necessity,
	    COALESCE(SUM(CASE WHEN t.direction='income'  THEN t.amount ELSE 0 END),0)::text  AS inflow_text,
	    COALESCE(SUM(CASE WHEN t.direction='expense' THEN -t.amount ELSE 0 END),0)::text AS outflow_text,
	    COALESCE(SUM(
	      CASE
	        WHEN t.direction='income'  THEN t.amount
	        WHEN t.direction='expense' THEN -t.amount
	        ELSE 0
	      END
	    ),0)::text AS net_text
	  FROM transactions t
	  LEFT JOIN categories c ON c.id = t.category_id
	  WHERE t.user_id = ?
	    AND t.account_id IN ?
	    AND t.transaction_type = 'ledger'
	    AND t.txn_date >= ? AND t.txn_date < ?
	    AND t.deleted_at IS NULL
	  GROUP BY t.category_id, c.display_name, c.necessity
	  ORDER BY t.category_id NULLS LAST
	`

	if err := db.Raw(query, userID, accountIDs, from, to).Scan(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *AnalyticsRepository) FetchWeekdaySpendBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) ([]models.YearInReviewWeekdayRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.YearInReviewWeekdayRow

	if len(accountIDs) == 0 {
		return rows, nil
	}

	query := `
	  SELECT
	    EXTRACT(DOW FROM txn_date)::int AS weekday,
	    COUNT(*)                        AS txn_count,
	    COALESCE(SUM(amount),0)::text   AS outflow_text,
	    COUNT(DISTINCT txn_date)::int   AS spend_days
	  FROM transactions
	  WHERE user_id = ?
	    AND account_id IN ?
	    AND transaction_type = 'ledger'
	    AND direction = 'expense'
	    AND txn_date >= ? AND txn_date < ?
	    AND deleted_at IS NULL
	  GROUP BY weekday
	  ORDER BY weekday
	`

	err := db.Raw(query, userID, accountIDs, from, to).Scan(&rows).Error
	return rows, err
}

func (r *AnalyticsRepository) FetchLargestExpenseBetween(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, from, to time.Time) (*models.YearInReviewPurchaseRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if len(accountIDs) == 0 {
		return nil, nil
	}

	query := `
	  SELECT
	    t.amount::text   AS amount_text,
	    t.txn_date,
	    t.description,
	    c.display_name   AS category_name
	  FROM transactions t
	  LEFT JOIN categories c ON c.id = t.category_id
	  WHERE t.user_id = ?
	    AND t.account_id IN ?
	    AND t.transaction_type = 'ledger'
	    AND t.direction = 'expense'
	    AND t.txn_date >= ? AND t.txn_date < ?
	    AND t.deleted_at IS NULL
	  ORDER BY t.amount DESC, t.txn_date, t.id
	  LIMIT 1
	`

	var rows []models.YearInReviewPurchaseRow
	if err := db.Raw(query, userID, accountIDs, from, to).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// The account view drops snapshots after an account closes, so a closed account is
// filtered out here instead of keeping its last balance.
func (r *AnalyticsRepository) FetchAccountBalancesAt(ctx context.Context, tx *gorm.DB, userID int64, currency string, asOf time.Time) ([]models.AccountBalanceAtRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.AccountBalanceAtRow

	query := `
	  SELECT DISTINCT ON (s.account_id)
	    s.account_id,
	    at.type,
	    at.sub_type     AS subtype,
	    at.classification,
	    s.end_balance::text AS balance_text
	  FROM v_user_account_balance_snapshots s
	  JOIN accounts a       ON a.id = s.account_id
	  JOIN account_types at ON at.id = a.account_type_id
	  WHERE s.user_id = ?
	    AND s.currency = ?
	    AND s.as_of <= ?
	    AND a.include_in_net_worth = TRUE
	    AND (a.closed_at IS NULL OR a.closed_at::date >= ?::date)
	  ORDER BY s.account_id, s.as_of DESC
	`

	err := db.Raw(query, userID, currency, asOf, asOf).Scan(&rows).Error
	return rows, err
}

// Openings count as money added, so a brokerage opened mid-year does not read as growth.
// Transfers between two investment accounts cancel out in the sum.
func (r *AnalyticsRepository) FetchInvestmentNetAddedBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) (decimal.Decimal, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	query := `
	  SELECT COALESCE(SUM(
	    CASE WHEN t.direction = 'income' THEN t.amount ELSE -t.amount END
	  ),0)::text
	  FROM transactions t
	  JOIN accounts a       ON a.id = t.account_id
	  JOIN account_types at ON at.id = a.account_type_id
	  WHERE t.user_id = ?
	    AND at.type IN ('investment', 'crypto')
	    AND a.include_in_net_worth = TRUE
	    AND t.transaction_type IN ('transfer', 'opening')
	    AND t.txn_date >= ? AND t.txn_date < ?
	    AND t.deleted_at IS NULL
	`

	var text string
	if err := db.Raw(query, userID, from, to).Row().Scan(&text); err != nil {
		return decimal.Zero, err
	}
	return decimal.NewFromString(text)
}

func (r *AnalyticsRepository) GetAvailableStatsYears(ctx context.Context, tx *gorm.DB, accID *int64, userID int64, includeMonths bool) ([]models.AvailableStatsYear, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var (
		yearQuery string
		yearArgs  []any
	)

	if accID == nil {
		yearQuery = `
			SELECT DISTINCT EXTRACT(YEAR FROM txn_date)::int AS year
			FROM transactions
			WHERE user_id = ?
			  AND deleted_at IS NULL
			ORDER BY year;
		`
		yearArgs = []any{userID}
	} else {
		yearQuery = `
			SELECT DISTINCT EXTRACT(YEAR FROM txn_date)::int AS year
			FROM transactions
			WHERE user_id = ?
			  AND account_id = ?
			  AND deleted_at IS NULL
			ORDER BY year;
		`
		yearArgs = []any{userID, *accID}
	}

	var rawYears []int64
	if err := db.Raw(yearQuery, yearArgs...).Scan(&rawYears).Error; err != nil {
		return nil, fmt.Errorf("querying available stats years: %w", err)
	}

	result := make([]models.AvailableStatsYear, len(rawYears))
	for i, y := range rawYears {
		result[i] = models.AvailableStatsYear{Year: int(y)}
	}

	if !includeMonths {
		return result, nil
	}

	var monthQuery string
	var monthBaseArgs []any
	if accID == nil {
		monthQuery = `
			SELECT DISTINCT EXTRACT(MONTH FROM txn_date)::int AS month
			FROM transactions
			WHERE user_id = ?
			  AND EXTRACT(YEAR FROM txn_date)::int = ?
			  AND deleted_at IS NULL
			ORDER BY month;
		`
		monthBaseArgs = []any{userID}
	} else {
		monthQuery = `
			SELECT DISTINCT EXTRACT(MONTH FROM txn_date)::int AS month
			FROM transactions
			WHERE user_id = ?
			  AND account_id = ?
			  AND EXTRACT(YEAR FROM txn_date)::int = ?
			  AND deleted_at IS NULL
			ORDER BY month;
		`
		monthBaseArgs = []any{userID, *accID}
	}

	for i, entry := range result {
		var months []int
		args := append(slices.Clone(monthBaseArgs), entry.Year)
		if err := db.Raw(monthQuery, args...).Scan(&months).Error; err != nil {
			return nil, fmt.Errorf("querying available months for year %d: %w", entry.Year, err)
		}
		result[i].Months = months
	}

	return result, nil
}

func (r *AnalyticsRepository) FetchDailyTotals(ctx context.Context, tx *gorm.DB, userID int64, accountID *int64, date time.Time) (*models.MonthlyTotalsRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var row models.MonthlyTotalsRow

	base := `
        SELECT
            COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
            COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
            COALESCE(SUM(
                CASE
                    WHEN direction='income'  THEN amount
                    WHEN direction='expense' THEN -amount
                    ELSE 0
                END
            ),0)::text AS net_text
        FROM transactions
        WHERE user_id = ? %s
            AND transaction_type = 'ledger'
            AND txn_date = ?
        	AND deleted_at IS NULL
    `

	if accountID != nil {
		sql := fmt.Sprintf(base, "AND account_id = ?")
		if err := db.Raw(sql, userID, *accountID, date).Scan(&row).Error; err != nil {
			return nil, err
		}
	} else {
		sql := fmt.Sprintf(base, "")
		if err := db.Raw(sql, userID, date).Scan(&row).Error; err != nil {
			return nil, err
		}
	}
	return &row, nil
}

func (r *AnalyticsRepository) FetchDailyTotalsCheckingOnly(ctx context.Context, tx *gorm.DB, userID int64, accountIDs []int64, date time.Time) (*models.MonthlyTotalsRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var row models.MonthlyTotalsRow

	if len(accountIDs) == 0 {
		return &row, nil
	}

	query := `
        SELECT
            COALESCE(SUM(CASE WHEN direction='income'  THEN amount ELSE 0 END),0)::text  AS inflow_text,
            COALESCE(SUM(CASE WHEN direction='expense' THEN -amount ELSE 0 END),0)::text AS outflow_text,
            COALESCE(SUM(
                CASE
                    WHEN direction='income'  THEN amount
                    WHEN direction='expense' THEN -amount
                    ELSE 0
                END
            ),0)::text AS net_text
        FROM transactions
        WHERE user_id = ?
            AND transaction_type = 'ledger'
            AND txn_date = ?
            AND account_id IN ?
        	AND deleted_at IS NULL
    `

	err := db.Raw(query, userID, date, accountIDs).Scan(&row).Error
	return &row, err
}

func (r *AnalyticsRepository) CountReports(ctx context.Context, tx *gorm.DB, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var total int64
	if err := db.Model(&models.Report{}).Where("user_id = ?", userID).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func (r *AnalyticsRepository) FindReports(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset) ([]models.Report, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.Report
	q := db.Model(&models.Report{}).
		Where("user_id = ?", userID)
	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	if err != nil {
		return nil, err
	}
	return records, nil
}

func (r *AnalyticsRepository) InsertReport(ctx context.Context, tx *gorm.DB, record *models.Report) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)
	return db.Create(record).Error
}

func (r *AnalyticsRepository) UpdateReport(ctx context.Context, tx *gorm.DB, id int64, fields map[string]interface{}) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)
	return db.Model(&models.Report{}).Where("id = ?", id).Updates(fields).Error
}

func (r *AnalyticsRepository) FindReportByID(ctx context.Context, tx *gorm.DB, id, userID int64) (*models.Report, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.Report
	err := db.Model(&models.Report{}).
		Where("id = ? AND user_id = ?", id, userID).
		First(&record).Error
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (r *AnalyticsRepository) DeleteReport(ctx context.Context, tx *gorm.DB, id, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).Where("id = ? AND user_id = ?", id, userID).Delete(&models.Report{}).Error
}

// categoryReportFilter keeps the totals and the listed transactions on the same rows.
func categoryReportFilter(userID int64, categoryIDs []int64, params models.CategoryReportParams) (string, []interface{}) {
	yearClause := ""
	descClause := ""
	accountClause := ""
	args := []interface{}{userID, categoryIDs}
	if !params.AllTime && len(params.Years) > 0 {
		yearClause = "AND EXTRACT(YEAR FROM t.txn_date)::int IN ?"
		args = append(args, params.Years)
	}
	if params.Description != "" {
		descClause = "AND t.description ILIKE '%' || ? || '%'"
		args = append(args, params.Description)
	}
	// The account subqueries re-check user_id so a foreign account can never widen the scope.
	if params.AccountID != nil {
		if params.AccountTypeOnly {
			accountClause = "AND a.account_type_id = (SELECT account_type_id FROM accounts WHERE id = ? AND user_id = ?)"
			args = append(args, *params.AccountID, userID)
		} else {
			accountClause = "AND a.id = ? AND a.user_id = ?"
			args = append(args, *params.AccountID, userID)
		}
	}

	return fmt.Sprintf(`t.user_id = ?
			AND t.category_id IN ?
			AND t.transaction_type = 'ledger'
			AND t.deleted_at IS NULL
			%s
			%s
			%s`, yearClause, descClause, accountClause), args
}

func (r *AnalyticsRepository) FetchCategoryReportData(ctx context.Context, tx *gorm.DB, userID int64, params models.CategoryReportParams) ([]models.CategoryReportDataRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	inflowCatIDs := params.InflowCategoryIDs
	allCatIDs := append(append([]int64{}, inflowCatIDs...), params.OutflowCategoryIDs...)
	if len(allCatIDs) == 0 {
		return nil, nil
	}

	type scanRow struct {
		Year                   int    `gorm:"column:year"`
		Month                  int    `gorm:"column:month"`
		CategoryID             int64  `gorm:"column:category_id"`
		CategoryName           string `gorm:"column:category_name"`
		CategoryClassification string `gorm:"column:category_classification"`
		TotalText              string `gorm:"column:total_text"`
		TxnCount               int    `gorm:"column:txn_count"`
	}

	where, args := categoryReportFilter(userID, allCatIDs, params)

	query := fmt.Sprintf(`
		SELECT
			EXTRACT(YEAR FROM t.txn_date)::int AS year,
			EXTRACT(MONTH FROM t.txn_date)::int AS month,
			t.category_id,
			COALESCE(NULLIF(c.display_name, ''), c.name, 'Uncategorized') AS category_name,
			COALESCE(c.classification, 'uncategorized') AS category_classification,
			SUM(t.amount)::text AS total_text,
			COUNT(*) AS txn_count
		FROM transactions t
		LEFT JOIN categories c ON c.id = t.category_id
		JOIN accounts a ON a.id = t.account_id
		WHERE %s
		GROUP BY 1, 2, 3, 4, 5
		ORDER BY 1, 2, 4
	`, where)

	var scanned []scanRow
	if err := db.Raw(query, args...).Scan(&scanned).Error; err != nil {
		return nil, err
	}

	inflowSet := make(map[int64]struct{}, len(inflowCatIDs))
	for _, id := range inflowCatIDs {
		inflowSet[id] = struct{}{}
	}

	rows := make([]models.CategoryReportDataRow, 0, len(scanned))
	for _, s := range scanned {
		total, _ := decimal.NewFromString(s.TotalText)
		classification := "outflow"
		if _, ok := inflowSet[s.CategoryID]; ok {
			classification = "inflow"
		}
		rows = append(rows, models.CategoryReportDataRow{
			Year:                   s.Year,
			Month:                  s.Month,
			CategoryName:           s.CategoryName,
			Classification:         classification,
			CategoryClassification: s.CategoryClassification,
			Total:                  total,
			TxnCount:               s.TxnCount,
		})
	}
	return rows, nil
}

func (r *AnalyticsRepository) FetchCategoryReportTransactions(ctx context.Context, tx *gorm.DB, userID int64, params models.CategoryReportParams) ([]models.CategoryReportTxn, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	categoryIDs := slices.Concat(params.InflowCategoryIDs, params.OutflowCategoryIDs)
	if len(categoryIDs) == 0 {
		return nil, nil
	}

	where, args := categoryReportFilter(userID, categoryIDs, params)
	query := fmt.Sprintf(`
		SELECT
			t.txn_date,
			a.name AS account_name,
			t.category_id,
			COALESCE(NULLIF(c.display_name, ''), c.name, 'Uncategorized') AS category_name,
			t.direction,
			COALESCE(t.description, '') AS description,
			t.amount,
			t.currency
		FROM transactions t
		LEFT JOIN categories c ON c.id = t.category_id
		JOIN accounts a ON a.id = t.account_id
		WHERE %s
		ORDER BY t.txn_date, t.id
	`, where)

	var records []models.CategoryReportTxn
	if err := db.WithContext(ctx).Raw(query, args...).Scan(&records).Error; err != nil {
		return nil, err
	}
	for i := range records {
		records[i].Classification = "outflow"
		if slices.Contains(params.InflowCategoryIDs, records[i].CategoryID) {
			records[i].Classification = "inflow"
		}
	}
	return records, nil
}

func (r *AnalyticsRepository) FindReportCategoryNames(ctx context.Context, tx *gorm.DB, userID int64, ids []int64) (map[int64]string, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var records []models.Category
	err := db.WithContext(ctx).
		Where("id IN ? AND user_id = ?", ids, userID).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	names := make(map[int64]string, len(records))
	for _, c := range records {
		names[c.ID] = c.DisplayName
		if c.DisplayName == "" {
			names[c.ID] = c.Name
		}
	}
	return names, nil
}

func (r *AnalyticsRepository) FindReportAccountScope(ctx context.Context, tx *gorm.DB, userID, accountID int64) (*models.ReportAccountScope, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var scope models.ReportAccountScope
	err := db.WithContext(ctx).Raw(`
		SELECT a.name, at.type, at.sub_type
		FROM accounts a
		JOIN account_types at ON at.id = a.account_type_id
		WHERE a.id = ? AND a.user_id = ?
	`, accountID, userID).Scan(&scope).Error
	if err != nil {
		return nil, err
	}
	if scope.Name == "" {
		return nil, gorm.ErrRecordNotFound
	}
	return &scope, nil
}

func (r *AnalyticsRepository) FetchAssetChartSeries(ctx context.Context, tx *gorm.DB, userID, assetID int64, from, to time.Time, gran string) (string, []models.ChartPoint, []models.ChartPoint, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var meta struct {
		Ticker         string
		Currency       string
		InvestmentType models.InvestmentType
	}
	if err := db.Raw(`SELECT ticker, currency, investment_type FROM investment_assets WHERE id = ? AND user_id = ?`, assetID, userID).Scan(&meta).Error; err != nil {
		return "", nil, nil, err
	}
	if meta.Currency == "" {
		return "", nil, nil, gorm.ErrRecordNotFound
	}
	currency := meta.Currency

	type row struct {
		Date  time.Time
		Value string
	}

	// Market value: price × cumulative quantity held as of each price history date
	mvRows := []row{}
	switch gran {
	case "week":
		mvSQL := `
		  WITH s AS (
		    SELECT ph.as_of,
		           (ph.price * (
		             COALESCE((
		               SELECT SUM(CASE WHEN it.trade_type = 'buy'  THEN it.quantity
		                              WHEN it.trade_type = 'sell' THEN -it.quantity END)
		               FROM investment_trades it
		               WHERE it.asset_id = ? AND it.txn_date <= ph.as_of
		             ), 0)
		             +
		             COALESCE((
		               SELECT SUM(ii.quantity)
		               FROM investment_income ii
		               WHERE ii.asset_id = ? AND ii.txn_date <= ph.as_of
		                 AND ii.income_type = 'staking_reward' AND ii.quantity IS NOT NULL
		             ), 0)
		           )) AS value
		    FROM ticker_price_history ph
		    WHERE ph.ticker = ? AND ph.as_of BETWEEN ? AND ?
		  ),
		  b AS (SELECT date_trunc('week', as_of)::date AS bucket, as_of, value FROM s)
		  SELECT DISTINCT ON (bucket) as_of::date AS date, value::text AS value
		  FROM b ORDER BY bucket, as_of DESC`
		if err := db.Raw(mvSQL, assetID, assetID, meta.Ticker, from, to).Scan(&mvRows).Error; err != nil {
			return "", nil, nil, err
		}
	case "month":
		mvSQL := `
		  WITH s AS (
		    SELECT ph.as_of,
		           (ph.price * (
		             COALESCE((
		               SELECT SUM(CASE WHEN it.trade_type = 'buy'  THEN it.quantity
		                              WHEN it.trade_type = 'sell' THEN -it.quantity END)
		               FROM investment_trades it
		               WHERE it.asset_id = ? AND it.txn_date <= ph.as_of
		             ), 0)
		             +
		             COALESCE((
		               SELECT SUM(ii.quantity)
		               FROM investment_income ii
		               WHERE ii.asset_id = ? AND ii.txn_date <= ph.as_of
		                 AND ii.income_type = 'staking_reward' AND ii.quantity IS NOT NULL
		             ), 0)
		           )) AS value
		    FROM ticker_price_history ph
		    WHERE ph.ticker = ? AND ph.as_of BETWEEN ? AND ?
		  ),
		  b AS (SELECT date_trunc('month', as_of)::date AS bucket, as_of, value FROM s)
		  SELECT DISTINCT ON (bucket) as_of::date AS date, value::text AS value
		  FROM b ORDER BY bucket, as_of DESC`
		if err := db.Raw(mvSQL, assetID, assetID, meta.Ticker, from, to).Scan(&mvRows).Error; err != nil {
			return "", nil, nil, err
		}
	default:
		mvSQL := `
		  SELECT ph.as_of::date AS date,
		         (ph.price * (
		           COALESCE((
		             SELECT SUM(CASE WHEN it.trade_type = 'buy'  THEN it.quantity
		                            WHEN it.trade_type = 'sell' THEN -it.quantity END)
		             FROM investment_trades it
		             WHERE it.asset_id = ? AND it.txn_date <= ph.as_of
		           ), 0)
		           +
		           COALESCE((
		             SELECT SUM(ii.quantity)
		             FROM investment_income ii
		             WHERE ii.asset_id = ? AND ii.txn_date <= ph.as_of
		               AND ii.income_type = 'staking_reward' AND ii.quantity IS NOT NULL
		           ), 0)
		         ))::text AS value
		  FROM ticker_price_history ph
		  WHERE ph.ticker = ? AND ph.as_of BETWEEN ? AND ?
		  ORDER BY ph.as_of`
		if err := db.Raw(mvSQL, assetID, assetID, meta.Ticker, from, to).Scan(&mvRows).Error; err != nil {
			return "", nil, nil, err
		}
	}

	// Cost basis is replayed from the trades with utils.WalkTradeTotals - the same walk that produces
	// investment_assets.profit_loss - so the chart and the asset index can never disagree.
	var trades []models.InvestmentTrade
	if err := db.Where("asset_id = ?", assetID).
		Order("txn_date ASC, id ASC").
		Find(&trades).Error; err != nil {
		return "", nil, nil, err
	}

	var stakingIncome []models.InvestmentIncome
	if err := db.Where("asset_id = ? AND income_type = ?", assetID, models.IncomeTypeStaking).
		Order("txn_date ASC, id ASC").
		Find(&stakingIncome).Error; err != nil {
		return "", nil, nil, err
	}
	trades = utils.MergeStakingIntoTrades(trades, stakingIncome)

	// One basis point per market value point, keeping the two series index-aligned.
	cbPoints := make([]models.ChartPoint, 0, len(mvRows))
	for _, r := range mvRows {
		asOf := r.Date
		_, valueAtBuy, fees := utils.WalkTradeTotals(trades, &asOf)
		cbPoints = append(cbPoints, models.ChartPoint{
			Date:  r.Date,
			Value: utils.CostBasis(valueAtBuy, fees, meta.InvestmentType),
		})
	}

	mvPoints := make([]models.ChartPoint, 0, len(mvRows))
	for _, r := range mvRows {
		v, _ := decimal.NewFromString(r.Value)
		mvPoints = append(mvPoints, models.ChartPoint{Date: r.Date, Value: v})
	}

	return currency, mvPoints, cbPoints, nil
}
