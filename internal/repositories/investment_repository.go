package repositories

import (
	"context"
	"database/sql"
	"time"
	"wealth-warden/internal/models"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InvestmentRepositoryInterface interface {
	BeginTx(ctx context.Context) (*gorm.DB, error)
	CountInvestmentAssets(ctx context.Context, tx *gorm.DB, userID int64, filters []utils.Filter, includeClosed bool, accountID *int64) (int64, error)
	CountInvestmentTrades(ctx context.Context, tx *gorm.DB, userID int64, filters []utils.Filter, accountID *int64) (int64, error)
	FindInvestmentAssets(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, filters []utils.Filter, includeClosed bool, accountID *int64) ([]models.InvestmentAsset, error)
	FindAllInvestmentAssets(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentAsset, error)
	FindInvestmentAssetByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.InvestmentAsset, error)
	FindAssetAccountIDs(ctx context.Context, tx *gorm.DB, userID int64, assetIDs ...int64) ([]int64, error)
	FindAssetsByAccountID(ctx context.Context, tx *gorm.DB, accID, userID int64) ([]models.InvestmentAsset, error)
	FindInvestmentTrades(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, filters []utils.Filter, accountID *int64) ([]models.InvestmentTrade, error)
	FindInvestmentTradeByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.InvestmentTrade, error)
	FindInvestmentTradesByAssetID(ctx context.Context, tx *gorm.DB, assetID int64) ([]models.InvestmentTrade, error)
	FindAllTradesByUserID(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentTrade, error)
	FindTradeIDsWithoutCashTransaction(ctx context.Context, tx *gorm.DB, userID int64) ([]int64, error)
	GetUserIDsWithInvestments(ctx context.Context, tx *gorm.DB) ([]int64, error)
	FindTickersForPriceBackfill(ctx context.Context, tx *gorm.DB) ([]models.AssetBackfillRow, error)
	FindTickersForPriceSync(ctx context.Context, tx *gorm.DB) ([]models.AssetPriceSyncRow, error)
	FindActiveCurrencyPairs(ctx context.Context, tx *gorm.DB) ([]models.CurrencyPair, error)
	FindUserIDsWithActiveInvestments(ctx context.Context, tx *gorm.DB) ([]int64, error)
	FindActiveAssetsByTicker(ctx context.Context, tx *gorm.DB, ticker string) ([]models.InvestmentAsset, error)
	FindInvestmentAssetsByImportID(ctx context.Context, tx *gorm.DB, ID, userID int64) ([]models.InvestmentAsset, error)
	InsertAsset(ctx context.Context, tx *gorm.DB, newRecord *models.InvestmentAsset) (int64, error)
	InsertInvestmentTrade(ctx context.Context, tx *gorm.DB, newRecord *models.InvestmentTrade) (int64, error)
	UpdateAssetAfterTrade(ctx context.Context, tx *gorm.DB, assetID int64, quantity decimal.Decimal, TradeType models.TradeType, TradeValueAtBuy decimal.Decimal, tradeFee decimal.Decimal) error
	UpdateInvestmentAsset(ctx context.Context, tx *gorm.DB, record models.InvestmentAsset) (int64, error)
	UpdateInvestmentTrade(ctx context.Context, tx *gorm.DB, record models.InvestmentTrade) (int64, error)
	CorrectTradeValueAtBuy(ctx context.Context, tx *gorm.DB, tradeID int64, valueAtBuy decimal.Decimal) error
	SetTradeTransaction(ctx context.Context, tx *gorm.DB, tradeID, transactionID int64) error
	RecalculateAssetFromTrades(ctx context.Context, tx *gorm.DB, assetID, userID int64) error
	DeleteInvestmentTrade(ctx context.Context, tx *gorm.DB, id int64) error
	GetEarliestActivityDate(ctx context.Context, tx *gorm.DB, assetID, userID int64) (*time.Time, error)
	FindCashTransactionIDsByAssets(ctx context.Context, tx *gorm.DB, userID int64, assetIDs ...int64) ([]int64, error)
	FindAllTradesByAssetID(ctx context.Context, tx *gorm.DB, assetID, userID int64) ([]models.InvestmentTrade, error)
	DeleteAllTradesForAsset(ctx context.Context, tx *gorm.DB, assetID, userID int64) error
	DeleteInvestmentAsset(ctx context.Context, tx *gorm.DB, id int64) error
	GetInvestmentTotalsUpToDate(ctx context.Context, tx *gorm.DB, assetID int64, asOf time.Time) (decimal.Decimal, decimal.Decimal, error)
	FindAssetByTicker(ctx context.Context, tx *gorm.DB, ticker string, accID, userID int64) (models.InvestmentAsset, error)
	FindInvestmentTradesByImportID(ctx context.Context, tx *gorm.DB, ID, userID int64) ([]models.InvestmentTrade, error)
	GetInvestmentTradesDateRange(ctx context.Context, tx *gorm.DB, accountID int64) (time.Time, time.Time, error)
	UpsertTickerPrice(ctx context.Context, tx *gorm.DB, entries []models.TickerPriceHistory) error
	GetTickerPriceHistory(ctx context.Context, tx *gorm.DB, ticker string) ([]models.TickerPriceHistory, error)
	GetLatestTickerPrice(ctx context.Context, tx *gorm.DB, ticker string) (decimal.Decimal, string, bool, error)
	GetAssetIDsForAccount(ctx context.Context, tx *gorm.DB, accountID, userID int64) ([]int64, error)
	UpsertExchangeRate(ctx context.Context, tx *gorm.DB, entry models.ExchangeRateHistory) error
	GetCachedExchangeRate(ctx context.Context, tx *gorm.DB, from, to string, asOf time.Time) (decimal.Decimal, bool, error)
	BulkUpdateAssetAccountID(ctx context.Context, tx *gorm.DB, fromAccountID, toAccountID, userID int64) error
	CreateInvestmentIncome(ctx context.Context, tx *gorm.DB, record *models.InvestmentIncome) (int64, error)
	FindInvestmentIncomeByID(ctx context.Context, tx *gorm.DB, id, userID int64) (models.InvestmentIncome, error)
	CountInvestmentIncome(ctx context.Context, tx *gorm.DB, assetID, userID int64) (int64, error)
	GetInvestmentIncomeByAsset(ctx context.Context, tx *gorm.DB, assetID, userID int64, ks utils.Keyset) ([]models.InvestmentIncome, error)
	DeleteInvestmentIncome(ctx context.Context, tx *gorm.DB, id, userID int64) error
	GetForeignCurrencyIncome(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentIncome, error)
	UpdateInvestmentIncomeExchangeRate(ctx context.Context, tx *gorm.DB, id, userID int64, rate decimal.Decimal) error
	FindTaxBracketsByUser(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentTaxBracket, error)
	FindTaxBracketsByUserAndType(ctx context.Context, tx *gorm.DB, userID int64, investmentType models.InvestmentType) ([]models.InvestmentTaxBracket, error)
	CountTaxBracketsByUserAndType(ctx context.Context, tx *gorm.DB, userID int64, investmentType models.InvestmentType) (int64, error)
	InsertTaxBracket(ctx context.Context, tx *gorm.DB, record *models.InvestmentTaxBracket) (int64, error)
	UpdateTaxBracket(ctx context.Context, tx *gorm.DB, record models.InvestmentTaxBracket) (int64, error)
	DeleteTaxBracket(ctx context.Context, tx *gorm.DB, id, userID int64) (int64, error)
	FindTaxSettings(ctx context.Context, tx *gorm.DB, userID int64) (models.InvestmentTaxSettings, error)
	UpsertTaxSettings(ctx context.Context, tx *gorm.DB, record models.InvestmentTaxSettings) error
	FetchPortfolioAllocation(ctx context.Context, tx *gorm.DB, userID int64, currency string) ([]models.AllocationAssetRow, error)
	FetchIncomeAndFeesBetween(ctx context.Context, tx *gorm.DB, userID int64, currency string, from, to time.Time) (income, fees decimal.Decimal, err error)
	FetchAssetPriceMovesBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.AssetPriceMoveRow, error)
	FetchReturnFlows(ctx context.Context, tx *gorm.DB, userID int64, currency string) ([]models.ReturnFlowRow, error)
}

type InvestmentRepository struct {
	db *gorm.DB
}

func NewInvestmentRepository(db *gorm.DB) *InvestmentRepository {
	return &InvestmentRepository{db: db}
}

var _ InvestmentRepositoryInterface = (*InvestmentRepository)(nil)

func (r *InvestmentRepository) BeginTx(ctx context.Context) (*gorm.DB, error) {
	tx := r.db.WithContext(ctx).Begin()
	return tx, tx.Error
}

func (r *InvestmentRepository) CountInvestmentAssets(ctx context.Context, tx *gorm.DB, userID int64, filters []utils.Filter, includeClosed bool, accountID *int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var totalRecords int64
	q := db.WithContext(ctx).Model(&models.InvestmentAsset{}).
		Table("investment_assets_valued AS investment_assets").
		Where("investment_assets.user_id = ?", userID)

	if !includeClosed {
		q = q.Where("investment_assets.quantity > 0 AND (investment_assets.latest_price IS NULL OR investment_assets.current_value >= ?)", models.InvestmentAssetDustValue)
	}

	if accountID != nil {
		q = q.Where("investment_assets.account_id = ?", *accountID)
	}

	joins := utils.GetRequiredJoins(filters)
	for _, join := range joins {
		q = q.Joins(join)
	}

	q = utils.ApplyFilters(q, filters)

	err := q.Count(&totalRecords).Error
	if err != nil {
		return 0, err
	}
	return totalRecords, nil
}

func (r *InvestmentRepository) CountInvestmentTrades(ctx context.Context, tx *gorm.DB, userID int64, filters []utils.Filter, assetID *int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var totalRecords int64
	q := db.WithContext(ctx).Model(&models.InvestmentTrade{}).
		Table("investment_trades_valued AS investment_trades").
		Where("investment_trades.user_id = ?", userID)

	if assetID != nil {
		q = q.Where("investment_trades.asset_id = ?", *assetID)
	}

	joins := utils.GetRequiredJoins(filters)
	for _, join := range joins {
		q = q.Joins(join)
	}

	q = utils.ApplyFilters(q, filters)

	err := q.Count(&totalRecords).Error
	if err != nil {
		return 0, err
	}
	return totalRecords, nil
}

func (r *InvestmentRepository) FindInvestmentAssets(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, filters []utils.Filter, includeClosed bool, accountID *int64) ([]models.InvestmentAsset, error) {
	var records []models.InvestmentAsset
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	q := db.WithContext(ctx).Model(&models.InvestmentAsset{}).
		Table("investment_assets_valued AS investment_assets").
		Where("investment_assets.user_id = ?", userID).
		Preload("Account")

	if !includeClosed {
		q = q.Where("investment_assets.quantity > 0 AND (investment_assets.latest_price IS NULL OR investment_assets.current_value >= ?)", models.InvestmentAssetDustValue)
	}

	if accountID != nil {
		q = q.Where("investment_assets.account_id = ?", *accountID)
	}

	joins := utils.GetRequiredJoins(filters, ks.Joins...)

	for _, join := range joins {
		q = q.Joins(join)
	}

	q = utils.ApplyFilters(q, filters)

	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *InvestmentRepository) FindAllInvestmentAssets(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentAsset, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.InvestmentAsset
	query := db.Model(&models.InvestmentAsset{}).
		Table("investment_assets_valued AS investment_assets").
		Where("investment_assets.user_id = ?", userID)

	if err := query.Find(&records).Error; err != nil {
		return nil, err
	}

	return records, nil
}

func (r *InvestmentRepository) FindInvestmentAssetByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.InvestmentAsset, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.InvestmentAsset
	q := db.Model(&models.InvestmentAsset{}).
		Table("investment_assets_valued AS investment_assets").
		Preload("Account").
		Where("investment_assets.id = ? AND investment_assets.user_id = ?", ID, userID)

	q = q.First(&record)

	return record, q.Error
}

func (r *InvestmentRepository) FindAssetAccountIDs(ctx context.Context, tx *gorm.DB, userID int64, assetIDs ...int64) ([]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var accountIDs []int64
	err := db.WithContext(ctx).Raw(`
		SELECT DISTINCT account_id FROM investment_assets WHERE id IN ? AND user_id = ?
	`, assetIDs, userID).Scan(&accountIDs).Error
	return accountIDs, err
}

func (r *InvestmentRepository) FindAssetByTicker(ctx context.Context, tx *gorm.DB, ticker string, accID, userID int64) (models.InvestmentAsset, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.InvestmentAsset
	q := db.
		Preload("Account").
		Where("ticker = ? AND account_id = ? AND user_id = ?", ticker, accID, userID)

	q = q.First(&record)

	return record, q.Error
}

func (r *InvestmentRepository) FindAssetsByAccountID(ctx context.Context, tx *gorm.DB, accID, userID int64) ([]models.InvestmentAsset, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.InvestmentAsset
	q := db.
		Where("user_id = ? AND account_id = ?", userID, accID)

	q = q.Find(&records)

	return records, q.Error
}

func (r *InvestmentRepository) FindInvestmentTrades(ctx context.Context, tx *gorm.DB, userID int64, ks utils.Keyset, filters []utils.Filter, accountID *int64) ([]models.InvestmentTrade, error) {
	var records []models.InvestmentTrade
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	q := db.WithContext(ctx).Model(&models.InvestmentTrade{}).
		Table("investment_trades_valued AS investment_trades").
		Where("investment_trades.user_id = ?", userID).
		Preload("Asset")

	if accountID != nil {
		q = q.Where("investment_trades.asset_id = ?", *accountID)
	}

	joins := utils.GetRequiredJoins(filters, ks.Joins...)

	for _, join := range joins {
		q = q.Joins(join)
	}

	q = utils.ApplyFilters(q, filters)

	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *InvestmentRepository) FindInvestmentTradeByID(ctx context.Context, tx *gorm.DB, ID, userID int64) (models.InvestmentTrade, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var record models.InvestmentTrade
	q := db.Model(&models.InvestmentTrade{}).
		Table("investment_trades_valued AS investment_trades").
		Preload("Asset").
		Where("investment_trades.id = ? AND investment_trades.user_id = ?", ID, userID)

	q = q.First(&record)

	return record, q.Error
}

func (r *InvestmentRepository) FindInvestmentTradesByAssetID(ctx context.Context, tx *gorm.DB, assetID int64) ([]models.InvestmentTrade, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var trades []models.InvestmentTrade
	err := db.WithContext(ctx).
		Where("asset_id = ?", assetID).
		Order("txn_date ASC, id ASC").
		Find(&trades).Error
	return trades, err
}

func (r *InvestmentRepository) FindInvestmentAssetsByImportID(ctx context.Context, tx *gorm.DB, ID, userID int64) ([]models.InvestmentAsset, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.InvestmentAsset

	query := db.
		Model(&models.InvestmentAsset{}).
		Where(`import_id = ? AND user_id = ?`, ID, userID)

	err := query.Find(&records).Error

	return records, err
}

func (r *InvestmentRepository) FindInvestmentTradesByImportID(ctx context.Context, tx *gorm.DB, ID, userID int64) ([]models.InvestmentTrade, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var records []models.InvestmentTrade

	query := db.
		Model(&models.InvestmentTrade{}).
		Where(`import_id = ? AND user_id = ?`, ID, userID)

	err := query.Find(&records).Error

	return records, err
}

func (r *InvestmentRepository) InsertAsset(ctx context.Context, tx *gorm.DB, newRecord *models.InvestmentAsset) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(&newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

func (r *InvestmentRepository) InsertInvestmentTrade(ctx context.Context, tx *gorm.DB, newRecord *models.InvestmentTrade) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Create(&newRecord).Error; err != nil {
		return 0, err
	}
	return newRecord.ID, nil
}

func (r *InvestmentRepository) UpdateAssetAfterTrade(ctx context.Context, tx *gorm.DB, assetID int64, quantity decimal.Decimal, tradeType models.TradeType, tradeValueAtBuy decimal.Decimal, tradeFee decimal.Decimal) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var asset models.InvestmentAsset
	if err := db.First(&asset, assetID).Error; err != nil {
		return err
	}

	var newQuantity, newAverageBuyPrice, newTotalValueAtBuy, newTotalFees decimal.Decimal

	if tradeType == models.InvestmentBuy {
		newQuantity = asset.Quantity.Add(quantity)

		newTotalValue := asset.ValueAtBuy.Add(tradeValueAtBuy)
		if newQuantity.GreaterThan(decimal.Zero) {
			newAverageBuyPrice = newTotalValue.Div(newQuantity)
		}
		newTotalValueAtBuy = newTotalValue
		newTotalFees = asset.TotalFees.Add(tradeFee)
	} else {
		// Sell: decrease quantity and value at buy proportionally
		newQuantity = asset.Quantity.Sub(quantity)
		newAverageBuyPrice = asset.AverageBuyPrice

		soldProportion := quantity.Div(asset.Quantity)
		newTotalValueAtBuy = asset.ValueAtBuy.Sub(asset.ValueAtBuy.Mul(soldProportion))
		newTotalFees = asset.TotalFees.Sub(asset.TotalFees.Mul(soldProportion))
	}

	return db.Model(&models.InvestmentAsset{}).
		Where("id = ?", assetID).
		Updates(map[string]interface{}{
			"quantity":          newQuantity,
			"average_buy_price": newAverageBuyPrice,
			"value_at_buy":      newTotalValueAtBuy,
			"total_fees":        newTotalFees,
		}).Error
}

func (r *InvestmentRepository) UpdateInvestmentAsset(ctx context.Context, tx *gorm.DB, record models.InvestmentAsset) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	if err := db.Model(models.InvestmentAsset{}).
		Where("id = ?", record.ID).
		Updates(map[string]interface{}{
			"name":       record.Name,
			"updated_at": time.Now().UTC(),
		}).Error; err != nil {
		return 0, err
	}

	return record.ID, nil
}

func (r *InvestmentRepository) UpdateInvestmentTrade(ctx context.Context, tx *gorm.DB, record models.InvestmentTrade) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	updates := map[string]interface{}{
		"updated_at": time.Now().UTC(),
	}

	if record.Description != nil {
		updates["description"] = *record.Description
	} else {
		updates["description"] = gorm.Expr("NULL")
	}

	if err := db.Model(models.InvestmentTrade{}).
		Where("id = ?", record.ID).
		Updates(updates).Error; err != nil {
		return 0, err
	}

	return record.ID, nil
}

func (r *InvestmentRepository) CorrectTradeValueAtBuy(ctx context.Context, tx *gorm.DB, tradeID int64, valueAtBuy decimal.Decimal) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).Model(&models.InvestmentTrade{}).
		Where("id = ?", tradeID).
		Updates(map[string]interface{}{
			"value_at_buy": valueAtBuy,
			"updated_at":   time.Now().UTC(),
		}).Error
}

func (r *InvestmentRepository) SetTradeTransaction(ctx context.Context, tx *gorm.DB, tradeID, transactionID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).Model(&models.InvestmentTrade{}).
		Where("id = ?", tradeID).
		Updates(map[string]interface{}{
			"transaction_id": transactionID,
			"updated_at":     time.Now().UTC(),
		}).Error
}

func (r *InvestmentRepository) RecalculateAssetFromTrades(ctx context.Context, tx *gorm.DB, assetID, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var asset models.InvestmentAsset
	if err := db.Preload("Account").First(&asset, assetID).Error; err != nil {
		return err
	}

	// Get all trades for this asset
	var trades []models.InvestmentTrade
	if err := db.Where("asset_id = ? AND user_id = ?", assetID, userID).
		Order("txn_date ASC, id ASC").
		Find(&trades).Error; err != nil {
		return err
	}

	var stakingIncome []models.InvestmentIncome
	if err := db.Where("asset_id = ? AND user_id = ? AND income_type = ?", assetID, userID, models.IncomeTypeStaking).
		Order("txn_date ASC, id ASC").
		Find(&stakingIncome).Error; err != nil {
		return err
	}

	totalQuantity, totalValueAtBuy, totalFees := utils.WalkTradeTotals(utils.MergeStakingIntoTrades(trades, stakingIncome), nil)

	var avgBuyPrice decimal.Decimal
	if totalQuantity.GreaterThan(decimal.Zero) {
		avgBuyPrice = totalValueAtBuy.Div(totalQuantity)
	}

	// Update asset — cost-basis fields only. Value and PnL are read-time derived.
	return db.Model(&models.InvestmentAsset{}).
		Where("id = ?", assetID).
		Updates(map[string]interface{}{
			"quantity":          totalQuantity,
			"average_buy_price": avgBuyPrice,
			"value_at_buy":      totalValueAtBuy,
			"total_fees":        totalFees,
			"updated_at":        time.Now().UTC(),
		}).Error
}

func (r *InvestmentRepository) DeleteInvestmentTrade(ctx context.Context, tx *gorm.DB, id int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Delete(&models.InvestmentTrade{}, id).Error
}

func (r *InvestmentRepository) GetEarliestActivityDate(ctx context.Context, tx *gorm.DB, assetID, userID int64) (*time.Time, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var earliest sql.NullTime
	err := db.WithContext(ctx).Raw(`
		SELECT MIN(txn_date) FROM (
			SELECT txn_date FROM investment_trades WHERE asset_id = ? AND user_id = ?
			UNION ALL
			SELECT txn_date FROM investment_income WHERE asset_id = ? AND user_id = ?
		) activity
	`, assetID, userID, assetID, userID).Scan(&earliest).Error
	if err != nil || !earliest.Valid {
		return nil, err
	}
	return &earliest.Time, nil
}

func (r *InvestmentRepository) FindCashTransactionIDsByAssets(ctx context.Context, tx *gorm.DB, userID int64, assetIDs ...int64) ([]int64, error) {
	if len(assetIDs) == 0 {
		return nil, nil
	}
	db := tx
	if db == nil {
		db = r.db
	}

	var transactionIDs []int64
	err := db.WithContext(ctx).Raw(`
		SELECT transaction_id FROM investment_trades
		WHERE asset_id IN ? AND user_id = ? AND transaction_id IS NOT NULL
		UNION
		SELECT linked_transaction_id FROM investment_income
		WHERE asset_id IN ? AND user_id = ? AND linked_transaction_id IS NOT NULL
	`, assetIDs, userID, assetIDs, userID).Scan(&transactionIDs).Error
	return transactionIDs, err
}

func (r *InvestmentRepository) FindAllTradesByAssetID(ctx context.Context, tx *gorm.DB, assetID, userID int64) ([]models.InvestmentTrade, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var trades []models.InvestmentTrade
	err := db.Where("asset_id = ? AND user_id = ?", assetID, userID).
		Order("txn_date ASC, id ASC").
		Find(&trades).Error

	return trades, err
}

func (r *InvestmentRepository) FindAllTradesByUserID(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentTrade, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var trades []models.InvestmentTrade
	err := db.Preload("Asset.Account").
		Where("user_id = ?", userID).
		Order("txn_date ASC").
		Find(&trades).Error

	return trades, err
}

func (r *InvestmentRepository) FindTradeIDsWithoutCashTransaction(ctx context.Context, tx *gorm.DB, userID int64) ([]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var ids []int64
	err := db.Raw(`
		SELECT it.id
		FROM   investment_trades it
		LEFT   JOIN transactions t
		       ON t.id = it.transaction_id AND t.deleted_at IS NULL
		WHERE  it.user_id = ? AND t.id IS NULL
	`, userID).Scan(&ids).Error

	return ids, err
}

func (r *InvestmentRepository) GetUserIDsWithInvestments(ctx context.Context, tx *gorm.DB) ([]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var userIDs []int64
	err := db.Raw(`SELECT DISTINCT user_id FROM investment_assets ORDER BY user_id`).Scan(&userIDs).Error

	return userIDs, err
}

func (r *InvestmentRepository) FindTickersForPriceBackfill(ctx context.Context, tx *gorm.DB) ([]models.AssetBackfillRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.AssetBackfillRow
	err := db.Raw(`
		SELECT
			ia.ticker,
			ia.investment_type,
			ia.currency,
			MIN(it.txn_date) AS earliest_trade,
			MAX(tph.as_of) AS last_price_date
		FROM investment_assets ia
		JOIN investment_trades it ON it.asset_id = ia.id
		JOIN accounts a ON a.id = ia.account_id
		LEFT JOIN ticker_price_history tph ON tph.ticker = ia.ticker
		WHERE a.is_active = TRUE AND a.closed_at IS NULL
		GROUP BY ia.ticker, ia.investment_type, ia.currency
		HAVING MAX(tph.as_of) IS NULL OR MAX(tph.as_of) < CURRENT_DATE
	`).Scan(&rows).Error

	return rows, err
}

func (r *InvestmentRepository) FindTickersForPriceSync(ctx context.Context, tx *gorm.DB) ([]models.AssetPriceSyncRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.AssetPriceSyncRow
	err := db.Model(&models.InvestmentAsset{}).
		Joins("JOIN accounts ON accounts.id = investment_assets.account_id").
		Select("DISTINCT investment_assets.ticker, investment_assets.investment_type").
		Where("accounts.is_active = ?", true).
		Where("accounts.closed_at IS NULL").
		Find(&rows).Error

	return rows, err
}

func (r *InvestmentRepository) FindActiveCurrencyPairs(ctx context.Context, tx *gorm.DB) ([]models.CurrencyPair, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var pairs []models.CurrencyPair
	err := db.Raw(`
		SELECT DISTINCT ph.currency AS from_currency, a.currency AS to_currency
		FROM investment_assets ia
		JOIN accounts a ON a.id = ia.account_id
		JOIN ticker_price_history ph ON ph.ticker = ia.ticker
		WHERE a.is_active = TRUE AND a.closed_at IS NULL
		  AND ph.currency != a.currency
	`).Scan(&pairs).Error

	return pairs, err
}

func (r *InvestmentRepository) FindUserIDsWithActiveInvestments(ctx context.Context, tx *gorm.DB) ([]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var userIDs []int64
	err := db.Raw(`
		SELECT DISTINCT a.user_id
		FROM investment_assets ia
		JOIN accounts a ON a.id = ia.account_id
		WHERE a.is_active = TRUE AND a.closed_at IS NULL
	`).Scan(&userIDs).Error

	return userIDs, err
}

func (r *InvestmentRepository) FindActiveAssetsByTicker(ctx context.Context, tx *gorm.DB, ticker string) ([]models.InvestmentAsset, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var assets []models.InvestmentAsset
	err := db.Preload("Account").
		Select("investment_assets.*").
		Joins("JOIN accounts ON accounts.id = investment_assets.account_id").
		Where("investment_assets.ticker = ? AND investment_assets.quantity > 0", ticker).
		Where("accounts.is_active = ?", true).
		Where("accounts.closed_at IS NULL").
		Find(&assets).Error

	return assets, err
}

func (r *InvestmentRepository) DeleteAllTradesForAsset(ctx context.Context, tx *gorm.DB, assetID, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Where("asset_id = ? AND user_id = ?", assetID, userID).
		Delete(&models.InvestmentTrade{}).Error
}

func (r *InvestmentRepository) DeleteInvestmentAsset(ctx context.Context, tx *gorm.DB, id int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Delete(&models.InvestmentAsset{}, id).Error
}

func (r *InvestmentRepository) GetInvestmentTotalsUpToDate(ctx context.Context, tx *gorm.DB, assetID int64, asOf time.Time) (decimal.Decimal, decimal.Decimal, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var result struct {
		Quantity decimal.Decimal
		Spent    decimal.Decimal
	}

	err := db.WithContext(ctx).Raw(`
        SELECT
            COALESCE(SUM(CASE WHEN trade_type = 'buy' THEN quantity ELSE -quantity END), 0) as quantity,
            COALESCE(SUM(CASE WHEN trade_type = 'buy' THEN value_at_buy ELSE 0 END), 0) as spent
        FROM investment_trades
        WHERE asset_id = ? AND txn_date <= ?
    `, assetID, asOf).Scan(&result).Error

	return result.Quantity, result.Spent, err
}

func (r *InvestmentRepository) GetInvestmentTradesDateRange(ctx context.Context, tx *gorm.DB, accountID int64) (time.Time, time.Time, error) {
	db := tx
	if db == nil {
		db = r.db
	}

	var result struct {
		MinDate time.Time
		MaxDate time.Time
	}

	err := db.WithContext(ctx).
		Model(&models.InvestmentTrade{}).
		Joins("JOIN investment_assets ON investment_assets.id = investment_trades.asset_id").
		Where("investment_assets.account_id = ?", accountID).
		Select("MIN(txn_date) as min_date, MAX(txn_date) as max_date").
		Scan(&result).Error
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	return result.MinDate, result.MaxDate, nil
}

func (r *InvestmentRepository) GetAssetIDsForAccount(ctx context.Context, tx *gorm.DB, accountID, userID int64) ([]int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var ids []int64
	err := db.WithContext(ctx).
		Model(&models.InvestmentAsset{}).
		Where("account_id = ? AND user_id = ?", accountID, userID).
		Pluck("id", &ids).Error
	return ids, err
}

func (r *InvestmentRepository) GetTickerPriceHistory(ctx context.Context, tx *gorm.DB, ticker string) ([]models.TickerPriceHistory, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var prices []models.TickerPriceHistory
	err := db.WithContext(ctx).
		Where("ticker = ?", ticker).
		Order("as_of ASC").
		Find(&prices).Error
	return prices, err
}

func (r *InvestmentRepository) GetLatestTickerPrice(ctx context.Context, tx *gorm.DB, ticker string) (decimal.Decimal, string, bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var row models.TickerPriceHistory
	err := db.WithContext(ctx).
		Where("ticker = ?", ticker).
		Order("as_of DESC").
		First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return decimal.Zero, "", false, nil
	}
	if err != nil {
		return decimal.Zero, "", false, err
	}
	return row.Price, row.Currency, true, nil
}

func (r *InvestmentRepository) UpsertTickerPrice(ctx context.Context, tx *gorm.DB, entries []models.TickerPriceHistory) error {
	if len(entries) == 0 {
		return nil
	}
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "ticker"}, {Name: "as_of"}},
		DoUpdates: clause.AssignmentColumns([]string{"price", "currency"}),
	}).Create(&entries).Error
}

func (r *InvestmentRepository) UpsertExchangeRate(ctx context.Context, tx *gorm.DB, entry models.ExchangeRateHistory) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "from_currency"}, {Name: "to_currency"}, {Name: "as_of"}},
		DoUpdates: clause.AssignmentColumns([]string{"rate"}),
	}).Create(&entry).Error
}

func (r *InvestmentRepository) BulkUpdateAssetAccountID(ctx context.Context, tx *gorm.DB, fromAccountID, toAccountID, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).Model(&models.InvestmentAsset{}).
		Where("account_id = ? AND user_id = ?", fromAccountID, userID).
		Update("account_id", toAccountID).Error
}

func (r *InvestmentRepository) GetCachedExchangeRate(ctx context.Context, tx *gorm.DB, from, to string, asOf time.Time) (decimal.Decimal, bool, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var entry models.ExchangeRateHistory
	err := db.WithContext(ctx).
		Where("from_currency = ? AND to_currency = ? AND as_of = ?", from, to, asOf.UTC().Truncate(24*time.Hour)).
		First(&entry).Error
	if err == gorm.ErrRecordNotFound {
		return decimal.Zero, false, nil
	}
	if err != nil {
		return decimal.Zero, false, err
	}
	return entry.Rate, true, nil
}

func (r *InvestmentRepository) FindInvestmentIncomeByID(ctx context.Context, tx *gorm.DB, id, userID int64) (models.InvestmentIncome, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var record models.InvestmentIncome
	err := db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		First(&record).Error
	return record, err
}

func (r *InvestmentRepository) CreateInvestmentIncome(ctx context.Context, tx *gorm.DB, record *models.InvestmentIncome) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	if err := db.WithContext(ctx).Create(record).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

func (r *InvestmentRepository) CountInvestmentIncome(ctx context.Context, tx *gorm.DB, assetID, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var total int64
	err := db.WithContext(ctx).Model(&models.InvestmentIncome{}).
		Where("asset_id = ? AND user_id = ?", assetID, userID).
		Count(&total).Error
	return total, err
}

func (r *InvestmentRepository) GetInvestmentIncomeByAsset(ctx context.Context, tx *gorm.DB, assetID, userID int64, ks utils.Keyset) ([]models.InvestmentIncome, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var records []models.InvestmentIncome
	q := db.WithContext(ctx).
		Where("asset_id = ? AND user_id = ?", assetID, userID)
	err := utils.ApplyKeyset(q, ks).
		Find(&records).Error
	return records, err
}

func (r *InvestmentRepository) DeleteInvestmentIncome(ctx context.Context, tx *gorm.DB, id, userID int64) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&models.InvestmentIncome{}).Error
}

func (r *InvestmentRepository) GetForeignCurrencyIncome(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentIncome, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var records []models.InvestmentIncome
	err := db.WithContext(ctx).
		Where("user_id = ? AND currency <> ?", userID, "USD").
		Order("txn_date ASC").
		Find(&records).Error
	return records, err
}

func (r *InvestmentRepository) UpdateInvestmentIncomeExchangeRate(ctx context.Context, tx *gorm.DB, id, userID int64, rate decimal.Decimal) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).
		Model(&models.InvestmentIncome{}).
		Where("id = ? AND user_id = ?", id, userID).
		Update("exchange_rate_to_usd", rate).Error
}

func (r *InvestmentRepository) FindTaxBracketsByUser(ctx context.Context, tx *gorm.DB, userID int64) ([]models.InvestmentTaxBracket, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var records []models.InvestmentTaxBracket
	err := db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("investment_type ASC, min_days_held ASC").
		Find(&records).Error
	return records, err
}

func (r *InvestmentRepository) FindTaxBracketsByUserAndType(ctx context.Context, tx *gorm.DB, userID int64, investmentType models.InvestmentType) ([]models.InvestmentTaxBracket, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var records []models.InvestmentTaxBracket
	err := db.WithContext(ctx).
		Where("user_id = ? AND investment_type = ?", userID, investmentType).
		Order("min_days_held ASC").
		Find(&records).Error
	return records, err
}

func (r *InvestmentRepository) CountTaxBracketsByUserAndType(ctx context.Context, tx *gorm.DB, userID int64, investmentType models.InvestmentType) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var count int64
	err := db.WithContext(ctx).
		Model(&models.InvestmentTaxBracket{}).
		Where("user_id = ? AND investment_type = ?", userID, investmentType).
		Count(&count).Error
	return count, err
}

func (r *InvestmentRepository) InsertTaxBracket(ctx context.Context, tx *gorm.DB, record *models.InvestmentTaxBracket) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	if err := db.WithContext(ctx).Create(record).Error; err != nil {
		return 0, err
	}
	return record.ID, nil
}

func (r *InvestmentRepository) UpdateTaxBracket(ctx context.Context, tx *gorm.DB, record models.InvestmentTaxBracket) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	res := db.WithContext(ctx).
		Model(&models.InvestmentTaxBracket{}).
		Where("id = ? AND user_id = ?", record.ID, record.UserID).
		Updates(map[string]interface{}{
			"to_days":         record.ToDays,
			"taxable_percent": record.TaxablePercent,
			"label":           record.Label,
		})
	return res.RowsAffected, res.Error
}

func (r *InvestmentRepository) DeleteTaxBracket(ctx context.Context, tx *gorm.DB, id, userID int64) (int64, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	res := db.WithContext(ctx).
		Where("id = ? AND user_id = ?", id, userID).
		Delete(&models.InvestmentTaxBracket{})
	return res.RowsAffected, res.Error
}

func (r *InvestmentRepository) FindTaxSettings(ctx context.Context, tx *gorm.DB, userID int64) (models.InvestmentTaxSettings, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	var record models.InvestmentTaxSettings
	err := db.WithContext(ctx).
		Where("user_id = ?", userID).
		First(&record).Error
	if err == gorm.ErrRecordNotFound {
		return models.InvestmentTaxSettings{UserID: userID}, nil
	}
	return record, err
}

func (r *InvestmentRepository) UpsertTaxSettings(ctx context.Context, tx *gorm.DB, record models.InvestmentTaxSettings) error {
	db := tx
	if db == nil {
		db = r.db
	}
	return db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"loss_offsetting_enabled", "updated_at"}),
		}).
		Create(&record).Error
}

func (r *InvestmentRepository) FetchReturnFlows(ctx context.Context, tx *gorm.DB, userID int64, currency string) ([]models.ReturnFlowRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.ReturnFlowRow

	query := `
		WITH flows AS (
			SELECT
				t.asset_id,
				t.txn_date AS flow_date,
				-(t.value_at_buy
					+ CASE WHEN ia.investment_type = 'crypto' THEN 0 ELSE t.fee END
				 ) AS amount,
				t.exchange_rate_to_usd AS rate_to_usd,
				0 AS display_amount,
				FALSE AS is_terminal
			FROM investment_trades t
			JOIN investment_assets ia ON ia.id = t.asset_id
			JOIN accounts a ON a.id = ia.account_id
			WHERE t.user_id = ?
			  AND t.trade_type = 'buy'
			  AND a.is_active = TRUE
			  AND a.closed_at IS NULL

			UNION ALL

			SELECT
				t.asset_id,
				t.txn_date,
				t.realized_value,
				t.exchange_rate_to_usd,
				0,
				FALSE
			FROM investment_trades t
			JOIN investment_assets ia ON ia.id = t.asset_id
			JOIN accounts a ON a.id = ia.account_id
			WHERE t.user_id = ?
			  AND t.trade_type = 'sell'
			  AND a.is_active = TRUE
			  AND a.closed_at IS NULL

			UNION ALL

			SELECT
				i.asset_id,
				i.txn_date,
				i.amount - COALESCE(i.tax_withheld, 0),
				i.exchange_rate_to_usd,
				0,
				FALSE
			FROM investment_income i
			JOIN investment_assets ia ON ia.id = i.asset_id
			JOIN accounts a ON a.id = ia.account_id
			WHERE i.user_id = ?
			  AND i.income_type = 'dividend'
			  AND a.is_active = TRUE
			  AND a.closed_at IS NULL

			UNION ALL

			SELECT
				ia.id,
				CURRENT_DATE,
				lp.price * ia.quantity,
				COALESCE(erh_usd.rate, 1),
				lp.price * ia.quantity * COALESCE(erh_disp.rate, 1),
				TRUE
			FROM investment_assets ia
			JOIN accounts a ON a.id = ia.account_id
			LEFT JOIN ticker_latest_price lp ON lp.ticker = ia.ticker
			LEFT JOIN LATERAL (
				SELECT erh.rate
				FROM exchange_rate_history erh
				WHERE erh.from_currency = COALESCE(lp.currency, ia.currency)
				  AND erh.to_currency   = 'USD'
				  AND erh.as_of        <= CURRENT_DATE
				ORDER BY erh.as_of DESC
				LIMIT 1
			) erh_usd ON COALESCE(lp.currency, ia.currency) <> 'USD'
			LEFT JOIN LATERAL (
				SELECT erh.rate
				FROM exchange_rate_history erh
				WHERE erh.from_currency = COALESCE(lp.currency, ia.currency)
				  AND erh.to_currency   = ?
				  AND erh.as_of        <= CURRENT_DATE
				ORDER BY erh.as_of DESC
				LIMIT 1
			) erh_disp ON COALESCE(lp.currency, ia.currency) <> ?
			WHERE ia.user_id  = ?
			  AND ia.quantity > 0
			  AND lp.price IS NOT NULL
			  AND lp.price <> 0
			  AND a.is_active = TRUE
			  AND a.closed_at IS NULL
		)
		SELECT
			f.asset_id,
			ia.ticker,
			ia.name,
			f.flow_date,
			(f.amount * f.rate_to_usd)::text AS amount_text,
			f.display_amount::text           AS display_amount_text,
			f.is_terminal,
			(ia.quantity > 0 AND (lp.price IS NULL OR lp.price = 0)) AS held_unpriced
		FROM flows f
		JOIN investment_assets ia ON ia.id = f.asset_id
		LEFT JOIN ticker_latest_price lp ON lp.ticker = ia.ticker
		ORDER BY f.flow_date ASC, f.asset_id ASC
	`

	if err := db.Raw(query, userID, userID, userID, currency, currency, userID).Scan(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

func (r *InvestmentRepository) FetchPortfolioAllocation(ctx context.Context, tx *gorm.DB, userID int64, currency string) ([]models.AllocationAssetRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.AllocationAssetRow

	query := `
		SELECT
			ia.ticker,
			ia.name,
			ia.investment_type,
			a.id   AS account_id,
			a.name AS account_name,
			COALESCE(ph_latest.currency, ia.currency) AS source_currency,
			(ph_latest.price IS NOT NULL AND ph_latest.price <> 0) AS priced,
			(COALESCE(ph_latest.price, 0) * ia.quantity * COALESCE(erh_latest.rate, 1))::text  AS value_text
		FROM investment_assets ia
		JOIN accounts a ON a.id = ia.account_id
		LEFT JOIN ticker_latest_price ph_latest ON ph_latest.ticker = ia.ticker
		LEFT JOIN LATERAL (
			SELECT erh.rate
			FROM exchange_rate_history erh
			WHERE erh.from_currency = COALESCE(ph_latest.currency, ia.currency)
			  AND erh.to_currency   = ?
			  AND erh.as_of        <= CURRENT_DATE
			ORDER BY erh.as_of DESC
			LIMIT 1
		) erh_latest ON COALESCE(ph_latest.currency, ia.currency) <> ?
		WHERE ia.user_id  = ?
		  AND ia.quantity > 0
		  AND a.is_active = TRUE
		  AND a.closed_at IS NULL
	`

	if err := db.Raw(query, currency, currency, userID).Scan(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

// Income is counted after tax withheld, like the portfolio returns. A missing rate counts
// at 1, also like the portfolio returns.
func (r *InvestmentRepository) FetchIncomeAndFeesBetween(ctx context.Context, tx *gorm.DB, userID int64, currency string, from, to time.Time) (income, fees decimal.Decimal, err error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	query := `
		SELECT
			(SELECT COALESCE(SUM((i.amount - COALESCE(i.tax_withheld, 0)) * COALESCE(erh.rate, 1)), 0)
			 FROM investment_income i
			 JOIN investment_assets ia ON ia.id = i.asset_id
			 JOIN accounts a ON a.id = ia.account_id
			 LEFT JOIN LATERAL (
				SELECT e.rate FROM exchange_rate_history e
				WHERE e.from_currency = i.currency AND e.to_currency = ? AND e.as_of <= i.txn_date
				ORDER BY e.as_of DESC LIMIT 1
			 ) erh ON i.currency <> ?
			 WHERE i.user_id = ?
			   AND a.include_in_net_worth = TRUE
			   AND i.txn_date >= ? AND i.txn_date < ?
			)::text AS income_text,
			(SELECT COALESCE(SUM(t.fee * COALESCE(erh.rate, 1)), 0)
			 FROM investment_trades t
			 JOIN investment_assets ia ON ia.id = t.asset_id
			 JOIN accounts a ON a.id = ia.account_id
			 LEFT JOIN LATERAL (
				SELECT e.rate FROM exchange_rate_history e
				WHERE e.from_currency = t.currency AND e.to_currency = ? AND e.as_of <= t.txn_date
				ORDER BY e.as_of DESC LIMIT 1
			 ) erh ON t.currency <> ?
			 WHERE t.user_id = ?
			   AND a.include_in_net_worth = TRUE
			   AND t.txn_date >= ? AND t.txn_date < ?
			)::text AS fees_text
	`

	var incomeText, feesText string
	err = db.Raw(query,
		currency, currency, userID, from, to,
		currency, currency, userID, from, to,
	).Row().Scan(&incomeText, &feesText)
	if err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	if income, err = decimal.NewFromString(incomeText); err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	if fees, err = decimal.NewFromString(feesText); err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	return income, fees, nil
}

func (r *InvestmentRepository) FetchAssetPriceMovesBetween(ctx context.Context, tx *gorm.DB, userID int64, from, to time.Time) ([]models.AssetPriceMoveRow, error) {
	db := tx
	if db == nil {
		db = r.db
	}
	db = db.WithContext(ctx)

	var rows []models.AssetPriceMoveRow

	query := `
		SELECT
			ia.ticker,
			ia.name,
			sp.price::text AS start_price_text,
			ep.price::text AS end_price_text
		FROM investment_assets ia
		JOIN accounts a ON a.id = ia.account_id
		JOIN LATERAL (
			SELECT MIN(t.txn_date) AS first_trade, MAX(t.txn_date) AS last_trade
			FROM investment_trades t
			WHERE t.asset_id = ia.id
		) tr ON TRUE
		LEFT JOIN LATERAL (
			SELECT p.price FROM ticker_price_history p
			WHERE p.ticker = ia.ticker AND p.as_of <= GREATEST(?::date, tr.first_trade)
			ORDER BY p.as_of DESC LIMIT 1
		) sp ON TRUE
		LEFT JOIN LATERAL (
			SELECT p.price FROM ticker_price_history p
			WHERE p.ticker = ia.ticker AND p.as_of <= ?::date
			ORDER BY p.as_of DESC LIMIT 1
		) ep ON TRUE
		WHERE ia.user_id = ?
		  AND a.include_in_net_worth = TRUE
		  AND tr.first_trade <= ?::date
		  AND (ia.quantity > 0 OR tr.last_trade >= ?::date)
		ORDER BY ia.ticker, ia.id
	`

	err := db.Raw(query, from, to, userID, to, from).Scan(&rows).Error
	return rows, err
}
