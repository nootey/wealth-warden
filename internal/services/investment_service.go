package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"wealth-warden/internal/apperr"
	"wealth-warden/internal/jobqueue"
	"wealth-warden/internal/models"
	"wealth-warden/internal/repositories"
	"wealth-warden/pkg/finance"
	"wealth-warden/pkg/utils"

	"github.com/shopspring/decimal"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const priceBackfillFlushSize = 100

type InvestmentServiceInterface interface {
	RebuildInvestmentDerivedData(ctx context.Context, userID int64) error
	CorrectFeeAccountingAndRebuild(ctx context.Context, userID int64) error
	BackfillIncomeExchangeRates(ctx context.Context, userID int64) (updated, skipped int, err error)
	FetchInvestmentAssetsPaginated(ctx context.Context, userID int64, p utils.PaginationParams, includeClosed bool, accountID *int64) ([]models.InvestmentAsset, *utils.Paginator, error)
	FetchAllInvestmentAssets(ctx context.Context, userID int64) ([]models.InvestmentAsset, error)
	FetchInvestmentAssetByID(ctx context.Context, userID int64, id int64) (*models.InvestmentAsset, error)
	FetchInvestmentTradesPaginated(ctx context.Context, userID int64, p utils.PaginationParams, accountID *int64) ([]models.InvestmentTrade, *utils.Paginator, error)
	FetchInvestmentTradeByID(ctx context.Context, userID int64, id int64) (*models.InvestmentTrade, error)
	InsertAsset(ctx context.Context, userID int64, req *models.InvestmentAssetReq) (int64, error)
	InsertInvestmentTrade(ctx context.Context, userID int64, req *models.InvestmentTradeReq) (int64, error)
	UpdateInvestmentAsset(ctx context.Context, userID int64, id int64, req *models.InvestmentAssetReq) (int64, error)
	UpdateInvestmentTrade(ctx context.Context, userID int64, id int64, req *models.InvestmentTradeReq) (int64, error)
	DeleteInvestmentAsset(ctx context.Context, userID int64, id int64) error
	DeleteInvestmentTrade(ctx context.Context, userID int64, id int64) error
	GetExchangeRate(ctx context.Context, fromCurrency, toCurrency string, date *time.Time) (decimal.Decimal, error)
	RecalculateAssetPnL(ctx context.Context, userID, assetID int64) error
	GetAssetIDsForAccount(ctx context.Context, userID, accountID int64) ([]int64, error)
	GetUserIDsWithInvestments(ctx context.Context) ([]int64, error)
	GetTickersForPriceBackfill(ctx context.Context) ([]models.AssetBackfillRow, error)
	GetTickersForPriceSync(ctx context.Context) ([]models.AssetPriceSyncRow, error)
	ApplyTickerPrice(ctx context.Context, ticker string, price decimal.Decimal, currency string, now time.Time) ([]models.AssetPriceChange, error)
	GetActiveCurrencyPairs(ctx context.Context) ([]models.CurrencyPair, error)
	GetUserIDsWithActiveInvestments(ctx context.Context) ([]int64, error)
	BackfillTickerPriceHistory(ctx context.Context, ticker string, from, to time.Time) error
	UpdateSnapshotMarketValues(ctx context.Context, userID int64, from time.Time) error
	CreateInvestmentIncome(ctx context.Context, userID int64, req *models.InvestmentIncomeReq) (int64, error)
	DeleteInvestmentIncome(ctx context.Context, userID int64, id int64) error
	FetchInvestmentIncomeByAsset(ctx context.Context, userID int64, assetID int64, p utils.PaginationParams) ([]models.InvestmentIncome, *utils.Paginator, error)
	MigrateZeroCostTradesForAsset(ctx context.Context, userID, assetID int64, trades []models.InvestmentTrade) error
	FetchTaxBrackets(ctx context.Context, userID int64) ([]models.InvestmentTaxBracket, error)
	InsertTaxBracket(ctx context.Context, userID int64, req *models.InvestmentTaxBracketReq) (int64, error)
	UpdateTaxBracket(ctx context.Context, userID int64, id int64, req *models.InvestmentTaxBracketReq) error
	DeleteTaxBracket(ctx context.Context, userID int64, id int64) error
	FetchTaxSettings(ctx context.Context, userID int64) (models.InvestmentTaxSettings, error)
	SaveTaxSettings(ctx context.Context, userID int64, req *models.InvestmentTaxSettingsReq) error
	CopyTaxBrackets(ctx context.Context, userID int64, fromType, toType models.InvestmentType) error
	FetchPortfolioAllocation(ctx context.Context, userID int64, currency string) (*models.PortfolioAllocation, error)
	FetchPortfolioReturns(ctx context.Context, userID int64, currency string) (*models.PortfolioReturns, error)
}

type InvestmentService struct {
	logger           *zap.Logger
	repo             repositories.InvestmentRepositoryInterface
	accRepo          repositories.AccountRepositoryInterface
	balanceRepo      repositories.BalanceRepositoryInterface
	txnRepo          repositories.TransactionRepositoryInterface
	settingsRepo     *repositories.SettingsRepository
	jobDispatcher    jobqueue.Dispatcher
	priceFetchClient finance.PriceFetcher
}

func NewInvestmentService(
	logger *zap.Logger,
	repo *repositories.InvestmentRepository,
	accRepo *repositories.AccountRepository,
	balanceRepo *repositories.BalanceRepository,
	txnRepo *repositories.TransactionRepository,
	settingsRepo *repositories.SettingsRepository,
	jobDispatcher jobqueue.Dispatcher,
	priceFetchClient finance.PriceFetcher,
) *InvestmentService {
	return &InvestmentService{
		logger:           logger,
		repo:             repo,
		accRepo:          accRepo,
		balanceRepo:      balanceRepo,
		txnRepo:          txnRepo,
		settingsRepo:     settingsRepo,
		jobDispatcher:    jobDispatcher,
		priceFetchClient: priceFetchClient,
	}
}

var (
	ErrAssetNotFound      = apperr.New(apperr.NotFound, "Asset not found")
	ErrTradeNotFound      = apperr.New(apperr.NotFound, "Trade not found")
	ErrIncomeNotFound     = apperr.New(apperr.NotFound, "Income record not found")
	ErrTaxBracketNotFound = apperr.New(apperr.NotFound, "Tax bracket not found")
	ErrAssetChanged       = apperr.New(apperr.Conflict, "The asset was changed by another request, try again")
)

var _ InvestmentServiceInterface = (*InvestmentService)(nil)

func (s *InvestmentService) FetchInvestmentAssetsPaginated(ctx context.Context, userID int64, p utils.PaginationParams, includeClosed bool, accountID *int64) ([]models.InvestmentAsset, *utils.Paginator, error) {
	ks, err := utils.NewKeyset(models.InvestmentAssetSort, p)
	if err != nil {
		return nil, nil, err
	}

	totalRecords, err := s.repo.CountInvestmentAssets(ctx, nil, userID, p.Filters, includeClosed, accountID)
	if err != nil {
		return nil, nil, err
	}

	records, err := s.repo.FindInvestmentAssets(ctx, nil, userID, ks, p.Filters, includeClosed, accountID)
	if err != nil {
		return nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.InvestmentAssetSort, totalRecords)
	for i := range records {
		records[i].IsClosed = utils.IsAssetClosed(records[i])
	}
	return records, paginator, nil
}

func (s *InvestmentService) FetchAllInvestmentAssets(ctx context.Context, userID int64) ([]models.InvestmentAsset, error) {
	records, err := s.repo.FindAllInvestmentAssets(ctx, nil, userID)
	if err != nil {
		return nil, err
	}
	for i := range records {
		records[i].IsClosed = utils.IsAssetClosed(records[i])
	}
	return records, nil
}

func (s *InvestmentService) FetchInvestmentAssetByID(ctx context.Context, userID int64, id int64) (*models.InvestmentAsset, error) {
	record, err := s.repo.FindInvestmentAssetByID(ctx, nil, id, userID)
	if err != nil {
		return nil, err
	}
	record.IsClosed = utils.IsAssetClosed(record)

	brackets, err := s.repo.FindTaxBracketsByUserAndType(ctx, nil, userID, record.InvestmentType)
	if err != nil {
		return nil, err
	}
	if len(brackets) > 0 {
		settings, err := s.repo.FindTaxSettings(ctx, nil, userID)
		if err != nil {
			return nil, err
		}
		trades, err := s.repo.FindAllTradesByAssetID(ctx, nil, record.ID, userID)
		if err != nil {
			return nil, err
		}
		currentPrice, _, _, err := s.repo.GetLatestTickerPrice(ctx, nil, record.Ticker)
		if err != nil {
			return nil, err
		}
		summary := utils.ComputeAssetTaxSummary(record, currentPrice, trades, brackets, settings, time.Now().UTC())
		record.TaxSummary = &summary
	}

	return &record, nil
}

func (s *InvestmentService) FetchInvestmentTradesPaginated(ctx context.Context, userID int64, p utils.PaginationParams, assetID *int64) ([]models.InvestmentTrade, *utils.Paginator, error) {
	ks, err := utils.NewKeyset(models.InvestmentTradeSort, p)
	if err != nil {
		return nil, nil, err
	}

	totalRecords, err := s.repo.CountInvestmentTrades(ctx, nil, userID, p.Filters, assetID)
	if err != nil {
		return nil, nil, err
	}

	records, err := s.repo.FindInvestmentTrades(ctx, nil, userID, ks, p.Filters, assetID)
	if err != nil {
		return nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.InvestmentTradeSort, totalRecords)
	return records, paginator, nil
}

func (s *InvestmentService) FetchInvestmentTradeByID(ctx context.Context, userID int64, id int64) (*models.InvestmentTrade, error) {
	record, err := s.repo.FindInvestmentTradeByID(ctx, nil, id, userID)
	if err != nil {
		return nil, err
	}

	brackets, err := s.repo.FindTaxBracketsByUserAndType(ctx, nil, userID, record.Asset.InvestmentType)
	if err != nil {
		return nil, err
	}
	if len(brackets) > 0 {
		if record.TradeType == models.InvestmentBuy {
			info := utils.ComputeBuyTradeTaxInfo(record, brackets, time.Now().UTC())
			record.TaxInfo = &info
		} else {
			allTrades, err := s.repo.FindAllTradesByAssetID(ctx, nil, record.AssetID, userID)
			if err != nil {
				return nil, err
			}
			info := utils.ComputeSellTradeTaxInfo(record, allTrades, brackets)
			record.TaxInfo = &info
		}
	}

	return &record, nil
}

func (s *InvestmentService) InsertAsset(ctx context.Context, userID int64, req *models.InvestmentAssetReq) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	account, err := s.accRepo.FindAccountByID(ctx, tx, req.AccountID, userID, false)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrInvalidAccountID
		}
		return 0, err
	}
	if err := utils.ValidateAccount(account, ""); err != nil {
		tx.Rollback()
		return 0, err
	}

	// Validate ticker and fetch price
	var currentPrice *decimal.Decimal
	var formattedTicker string
	var fetchedPriceCurrency string

	if s.priceFetchClient != nil {

		formattedTicker, err = finance.NormalizeTicker(req.Ticker, req.InvestmentType)
		if err != nil {
			tx.Rollback()
			return 0, err
		}

		priceData, err := s.priceFetchClient.GetAssetPrice(ctx, formattedTicker, req.InvestmentType)
		if err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("failed to fetch price for ticker '%s': %w", formattedTicker, err)
		}

		price := decimal.NewFromFloat(priceData.Price)
		currentPrice = &price
		fetchedPriceCurrency = priceData.Currency

	} else {
		// Client not available - allow creation but without price
		currentPrice = nil
	}

	hold := models.InvestmentAsset{
		UserID:          userID,
		AccountID:       account.ID,
		InvestmentType:  req.InvestmentType,
		Name:            req.Name,
		Ticker:          formattedTicker,
		Quantity:        req.Quantity,
		Currency:        req.Currency,
		AverageBuyPrice: decimal.Zero,
	}

	holdID, err := s.repo.InsertAsset(ctx, tx, &hold)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if currentPrice != nil && fetchedPriceCurrency != "" {
		today := time.Now().UTC().Truncate(24 * time.Hour)
		if err := s.repo.UpsertTickerPrice(ctx, tx, []models.TickerPriceHistory{{Ticker: formattedTicker, AsOf: today, Price: *currentPrice, Currency: fetchedPriceCurrency}}); err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("failed to seed price history for new asset: %w", err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	changes := utils.InitChanges()
	quantityString := hold.Quantity.String()

	utils.CompareChanges("", strconv.FormatInt(holdID, 10), changes, "id")
	utils.CompareChanges("", account.Name, changes, "account")
	utils.CompareChanges("", hold.Name, changes, "name")
	utils.CompareChanges("", hold.Ticker, changes, "ticker")
	utils.CompareChanges("", string(hold.InvestmentType), changes, "type")
	utils.CompareChanges("", quantityString, changes, "quantity")

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "investment_asset",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return 0, err
	}

	return holdID, nil
}

func (s *InvestmentService) RecordCurrentPrice(ctx context.Context, ticker string, investmentType models.InvestmentType) error {
	if s.priceFetchClient == nil {
		return nil
	}

	priceData, err := s.priceFetchClient.GetAssetPrice(ctx, ticker, investmentType)
	if err != nil {
		return fmt.Errorf("ticker %s: %w", ticker, err)
	}

	price := decimal.NewFromFloat(priceData.Price)
	asOf := time.Unix(priceData.LastUpdate, 0).UTC().Truncate(24 * time.Hour)

	return s.repo.UpsertTickerPrice(ctx, nil, []models.TickerPriceHistory{{Ticker: ticker, AsOf: asOf, Price: price, Currency: priceData.Currency}})
}

func (s *InvestmentService) InsertInvestmentTrade(ctx context.Context, userID int64, req *models.InvestmentTradeReq) (int64, error) {
	// Rate lookups can hit the external API, so they run before the tx opens.
	asset, err := s.repo.FindInvestmentAssetByID(ctx, nil, req.AssetID, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrAssetNotFound
		}
		return 0, err
	}

	exchangeRate, err := s.GetExchangeRate(ctx, req.Currency, asset.Account.Currency, &req.TxnDate)
	if err != nil {
		return 0, err
	}

	exchangeRateToUSD, err := s.GetExchangeRate(ctx, req.Currency, "USD", &req.TxnDate)
	if err != nil {
		return 0, err
	}

	fee := decimal.NewFromFloat(0.00)
	if req.Fee != nil {
		fee = *req.Fee
	}

	effectiveQuantity, valueAtBuy := s.calculateTradeValue(req, asset.InvestmentType, fee)
	txnDate := req.TxnDate.UTC().Truncate(24 * time.Hour)

	var cashAmount decimal.Decimal
	if req.TradeType == models.InvestmentBuy {
		grossCost := valueAtBuy
		if asset.InvestmentType != models.InvestmentCrypto {
			grossCost = grossCost.Add(fee)
		}
		cashAmount = grossCost
		if req.Currency != asset.Account.Currency {
			cashAmount = grossCost.Mul(exchangeRate)
		}
	} else {
		// Sell: cash returns via realized P&L
		cashAmount, err = s.sellProceeds(ctx, asset, effectiveQuantity, req.PricePerUnit, fee, asset.InvestmentType, txnDate, req.Currency)
		if err != nil {
			return 0, err
		}
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, asset.AccountID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	// Read again under the lock: a concurrent trade may have changed the holdings since the read above
	current, err := s.repo.FindInvestmentAssetByID(ctx, tx, req.AssetID, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrAssetNotFound
		}
		return 0, err
	}
	if current.AccountID != asset.AccountID {
		tx.Rollback()
		return 0, ErrAssetChanged
	}
	asset = current

	if req.TradeType == models.InvestmentSell && req.Quantity.GreaterThan(asset.Quantity) {
		tx.Rollback()
		return 0, apperr.New(apperr.Validation, fmt.Sprintf("cannot sell %s: insufficient quantity (have %s, trying to sell %s)",
			asset.Ticker,
			asset.Quantity.String(),
			req.Quantity.String()))
	}

	// Validate buy affordability — balance already reflects cash only
	if req.TradeType == models.InvestmentBuy {
		availableBalance := balances[asset.AccountID]

		purchaseCost := req.Quantity.Mul(req.PricePerUnit)
		if req.Fee != nil {
			if asset.InvestmentType == models.InvestmentStock || asset.InvestmentType == models.InvestmentETF {
				purchaseCost = purchaseCost.Add(*req.Fee)
			}
		}

		purchaseCostInAccountCurrency := purchaseCost
		if req.Currency != asset.Account.Currency {
			purchaseCostInAccountCurrency = purchaseCost.Mul(exchangeRate)
		}

		// Skip check for zero-cost trades (staking rewards, dividends recorded at price 0).
		if purchaseCostInAccountCurrency.IsPositive() && purchaseCostInAccountCurrency.GreaterThan(availableBalance) {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, fmt.Sprintf("insufficient funds: need %s %s but only %s %s available",
				purchaseCostInAccountCurrency.StringFixed(2),
				asset.Account.Currency,
				availableBalance.StringFixed(2),
				asset.Account.Currency))
		}
	}

	// The full req.Quantity leaves holdings on a sell; the fee (in coin units for
	// crypto) only reduces cash proceeds, it does not stay in the position.
	holdingsQuantity := effectiveQuantity
	if req.TradeType == models.InvestmentSell {
		holdingsQuantity = req.Quantity
	}

	// A sell records the proceeds it realises and the basis it removes; both are
	// historical facts. A buy carries only its cost basis. Value and PnL are
	// derived from the latest ticker price at read time.
	var txnRealizedValue decimal.Decimal
	txnValueAtBuy := valueAtBuy

	if req.TradeType == models.InvestmentSell {
		if asset.InvestmentType == models.InvestmentCrypto {
			txnRealizedValue = effectiveQuantity.Mul(req.PricePerUnit)
		} else {
			txnRealizedValue = req.Quantity.Mul(req.PricePerUnit).Sub(fee)
		}
		txnValueAtBuy = asset.AverageBuyPrice.Mul(req.Quantity)
	}

	txn := models.InvestmentTrade{
		UserID:            userID,
		AssetID:           req.AssetID,
		TxnDate:           req.TxnDate,
		TradeType:         req.TradeType,
		Quantity:          holdingsQuantity,
		PricePerUnit:      req.PricePerUnit,
		Fee:               fee,
		ValueAtBuy:        txnValueAtBuy,
		RealizedValue:     txnRealizedValue,
		Currency:          req.Currency,
		ExchangeRateToUSD: exchangeRateToUSD,
		Description:       req.Description,
	}

	txnID, err := s.repo.InsertInvestmentTrade(ctx, tx, &txn)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	category, err := s.txnRepo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("failed to find uncategorized category: %w", err)
	}

	if err := s.linkTradeTransaction(ctx, tx, userID, txnID, asset, req.TradeType, txnDate, cashAmount, &category.ID); err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, asset.AccountID, asset.Account.Currency, txnDate); err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := s.repo.UpdateAssetAfterTrade(ctx, tx, asset.ID, holdingsQuantity, req.TradeType, valueAtBuy, fee); err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges("", strconv.FormatInt(txnID, 10), changes, "id")
	utils.CompareChanges("", asset.Ticker, changes, "asset")
	utils.CompareChanges("", txn.Quantity.String(), changes, "quantity")
	utils.CompareChanges("", txn.PricePerUnit.String(), changes, "price_per_unit")
	utils.CompareChanges("", txn.Fee.String(), changes, "fee")
	utils.CompareChanges("", txn.TxnDate.UTC().Format(time.RFC3339), changes, "date")
	utils.CompareChanges("", string(txn.TradeType), changes, "type")
	utils.CompareChanges("", txn.Currency, changes, "currency")

	if txn.Description != nil {
		utils.CompareChanges("", *txn.Description, changes, "description")
	}

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "create",
		Category:    "investment_trade",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return 0, err
	}

	if err := s.jobDispatcher.Dispatch(ctx, jobqueue.SyncAssetAfterTradeArgs{
		UserID:         userID,
		AssetID:        asset.ID,
		Ticker:         asset.Ticker,
		InvestmentType: asset.InvestmentType,
		TradeDate:      txnDate,
	}); err != nil {
		s.logger.Warn("Failed to dispatch post-trade sync job",
			zap.Error(err), zap.Int64("user_id", userID), zap.Int64("asset_id", asset.ID))
	}

	return txnID, nil
}

func (s *InvestmentService) sellProceeds(ctx context.Context, asset models.InvestmentAsset, quantitySold, salePrice, fee decimal.Decimal, investmentType models.InvestmentType, txnDate time.Time, tradeCurrency string) (decimal.Decimal, error) {
	var proceeds decimal.Decimal
	if investmentType == models.InvestmentCrypto {
		proceeds = quantitySold.Mul(salePrice)
	} else {
		proceeds = quantitySold.Mul(salePrice).Sub(fee)
	}

	if tradeCurrency == asset.Account.Currency {
		return proceeds, nil
	}

	exchangeRate, err := s.GetExchangeRate(ctx, tradeCurrency, asset.Account.Currency, &txnDate)
	if err != nil {
		return decimal.Zero, err
	}
	return proceeds.Mul(exchangeRate), nil
}

func (s *InvestmentService) linkTradeTransaction(ctx context.Context, tx *gorm.DB, userID, tradeID int64, asset models.InvestmentAsset, tradeType models.TradeType, txnDate time.Time, amount decimal.Decimal, categoryID *int64) error {
	txn := models.NewTradeCashTransaction(userID, asset.AccountID, categoryID, asset.Ticker, asset.Account.Currency, tradeType, txnDate, amount)

	return linkTradeCashTransaction(ctx, tx, s.txnRepo, s.repo, tradeID, txn)
}

func linkTradeCashTransaction(ctx context.Context, tx *gorm.DB, txnRepo repositories.TransactionRepositoryInterface, invRepo repositories.InvestmentRepositoryInterface, tradeID int64, cashTxn models.Transaction) error {
	txnID, err := txnRepo.InsertTransaction(ctx, tx, &cashTxn)
	if err != nil {
		return fmt.Errorf("failed to create linked trade transaction: %w", err)
	}

	if err := invRepo.SetTradeTransaction(ctx, tx, tradeID, txnID); err != nil {
		return fmt.Errorf("failed to link trade transaction: %w", err)
	}

	return nil
}

func (s *InvestmentService) unlinkTradeTransaction(ctx context.Context, tx *gorm.DB, userID int64, trade models.InvestmentTrade) error {
	if trade.TransactionID == nil {
		return nil
	}
	return s.txnRepo.DeleteTransaction(ctx, tx, *trade.TransactionID, userID)
}

func (s *InvestmentService) resolveUserTradeRates(ctx context.Context, userID int64) (map[utils.TradeExchangeRateKey]decimal.Decimal, error) {
	trades, err := s.repo.FindAllTradesByUserID(ctx, nil, userID)
	if err != nil {
		return nil, err
	}

	rates := make(map[utils.TradeExchangeRateKey]decimal.Decimal)
	for _, trade := range trades {
		if trade.Currency == trade.Asset.Account.Currency {
			continue
		}
		key := utils.NewTradeExchangeRateKey(trade)
		if _, ok := rates[key]; ok {
			continue
		}
		rate, err := s.GetExchangeRate(ctx, key.From, key.To, &trade.TxnDate)
		if err != nil {
			return nil, err
		}
		rates[key] = rate
	}
	return rates, nil
}

func (s *InvestmentService) RebuildInvestmentDerivedData(ctx context.Context, userID int64) error {
	rates, err := s.resolveUserTradeRates(ctx, userID)
	if err != nil {
		return err
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if err := s.balanceRepo.LockUserBalances(ctx, tx, userID); err != nil {
		tx.Rollback()
		return err
	}

	trades, err := s.repo.FindAllTradesByUserID(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return err
	}

	if err := s.rebuildDerivedData(ctx, tx, userID, trades, rates); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit().Error
}

func (s *InvestmentService) CorrectFeeAccountingAndRebuild(ctx context.Context, userID int64) error {
	// The correction changes value_at_buy only, so the uncorrected trades name
	// the same rates.
	rates, err := s.resolveUserTradeRates(ctx, userID)
	if err != nil {
		return err
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	if err := s.balanceRepo.LockUserBalances(ctx, tx, userID); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.correctTradeFeeAccounting(ctx, tx, userID); err != nil {
		tx.Rollback()
		return err
	}

	corrected, err := s.repo.FindAllTradesByUserID(ctx, tx, userID)
	if err != nil {
		tx.Rollback()
		return err
	}

	if err := s.rebuildDerivedData(ctx, tx, userID, corrected, rates); err != nil {
		tx.Rollback()
		return err
	}

	return tx.Commit().Error
}

func (s *InvestmentService) rebuildDerivedData(
	ctx context.Context,
	tx *gorm.DB,
	userID int64,
	trades []models.InvestmentTrade,
	rates map[utils.TradeExchangeRateKey]decimal.Decimal,
) error {
	if err := s.balanceRepo.ClearInvestmentSnapshots(ctx, tx, userID); err != nil {
		return err
	}

	if err := s.ensureTradeTransactions(ctx, tx, userID, trades, rates); err != nil {
		return err
	}

	if err := s.rebuildSnapshots(ctx, tx, userID); err != nil {
		return err
	}

	// Must take the tx: on its own connection this blocks on rows the open
	// transaction holds, and that transaction waits for it to return.
	return s.balanceRepo.UpdateSnapshotMarketValues(ctx, tx, userID, nil)
}

func (s *InvestmentService) ensureTradeTransactions(
	ctx context.Context,
	tx *gorm.DB,
	userID int64,
	trades []models.InvestmentTrade,
	rates map[utils.TradeExchangeRateKey]decimal.Decimal,
) error {
	if len(trades) == 0 {
		return nil
	}

	missing, err := s.repo.FindTradeIDsWithoutCashTransaction(ctx, tx, userID)
	if err != nil {
		return err
	}
	needsCash := make(map[int64]bool, len(missing))
	for _, id := range missing {
		needsCash[id] = true
	}

	earliestByAccount := make(map[int64]time.Time)
	accountCurrency := make(map[int64]string)

	var unlinked []models.InvestmentTrade

	for _, trade := range trades {
		txnDate := trade.TxnDate.UTC().Truncate(24 * time.Hour)

		if earliest, ok := earliestByAccount[trade.Asset.AccountID]; !ok || txnDate.Before(earliest) {
			earliestByAccount[trade.Asset.AccountID] = txnDate
		}
		accountCurrency[trade.Asset.AccountID] = trade.Asset.Account.Currency

		if needsCash[trade.ID] {
			unlinked = append(unlinked, trade)
		}
	}

	if len(unlinked) > 0 {
		category, err := s.txnRepo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
		if err != nil {
			return fmt.Errorf("failed to find uncategorized category: %w", err)
		}

		if err := s.withClosedAccountPostingAllowed(ctx, tx, func() error {
			return s.linkTrades(ctx, tx, userID, unlinked, rates, &category.ID)
		}); err != nil {
			return err
		}
	}

	for accountID, earliestDate := range earliestByAccount {
		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, accountID, accountCurrency[accountID], earliestDate); err != nil {
			return err
		}
	}

	return nil
}

func (s *InvestmentService) linkTrades(
	ctx context.Context,
	tx *gorm.DB,
	userID int64,
	trades []models.InvestmentTrade,
	rates map[utils.TradeExchangeRateKey]decimal.Decimal,
	categoryID *int64,
) error {
	for _, trade := range trades {
		txnDate := trade.TxnDate.UTC().Truncate(24 * time.Hour)
		accCurrency := trade.Asset.Account.Currency

		amount := trade.RealizedValue

		if trade.TradeType == models.InvestmentBuy {
			// Not quantity * price_per_unit: NUMERIC(19,4) rounds a sub-cent
			// asset to 0 and its cost vanishes.
			amount = trade.ValueAtBuy
			if trade.Asset.InvestmentType != models.InvestmentCrypto {
				amount = amount.Add(trade.Fee)
			}
		}

		if trade.Currency != accCurrency {
			rate, ok := rates[utils.NewTradeExchangeRateKey(trade)]
			if !ok {
				return apperr.New(apperr.Internal, fmt.Sprintf("no exchange rate resolved for trade %d (%s to %s)", trade.ID, trade.Currency, accCurrency))
			}
			amount = amount.Mul(rate)
		}

		if err := s.linkTradeTransaction(ctx, tx, userID, trade.ID, trade.Asset, trade.TradeType, txnDate, amount, categoryID); err != nil {
			return err
		}
	}

	return nil
}

func (s *InvestmentService) withClosedAccountPostingAllowed(ctx context.Context, tx *gorm.DB, fn func() error) error {
	db := tx.WithContext(ctx)

	if err := db.Exec("SET LOCAL ww.allow_closed_posting = 'on'").Error; err != nil {
		return fmt.Errorf("failed to suspend the closed-account guard: %w", err)
	}
	defer func() {
		if err := db.Exec("SET LOCAL ww.allow_closed_posting = 'off'").Error; err != nil {
			s.logger.Error("failed to restore the closed-account guard", zap.Error(err))
		}
	}()

	return fn()
}

func (s *InvestmentService) rebuildSnapshots(ctx context.Context, tx *gorm.DB, userID int64) error {
	accounts, err := s.accRepo.FindAllAccounts(ctx, tx, userID, true, false)
	if err != nil {
		return err
	}

	for _, acc := range accounts {
		earliest, err := s.accRepo.GetAccountOpeningAsOf(ctx, tx, acc.ID)
		if errors.Is(err, sql.ErrNoRows) {
			continue // no balance rows, nothing to rebuild from
		}
		if err != nil {
			return fmt.Errorf("failed to get opening date for account %d: %w", acc.ID, err)
		}

		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, acc.ID, acc.Currency, earliest); err != nil {
			return fmt.Errorf("failed to rebuild balances for account %d: %w", acc.ID, err)
		}
	}

	return nil
}

func (s *InvestmentService) correctTradeFeeAccounting(ctx context.Context, tx *gorm.DB, userID int64) error {
	trades, err := s.repo.FindAllTradesByUserID(ctx, tx, userID)
	if err != nil {
		return err
	}

	affectedAssetIDs := map[int64]bool{}

	for _, trade := range trades {
		if trade.TradeType != models.InvestmentBuy {
			continue
		}
		if trade.Asset.InvestmentType != models.InvestmentStock && trade.Asset.InvestmentType != models.InvestmentETF {
			continue
		}
		if !trade.Fee.IsPositive() {
			continue
		}

		corrected := trade.Quantity.Mul(trade.PricePerUnit)
		if err := s.repo.CorrectTradeValueAtBuy(ctx, tx, trade.ID, corrected); err != nil {
			return err
		}
		affectedAssetIDs[trade.AssetID] = true
	}

	for assetID := range affectedAssetIDs {
		if err := s.repo.RecalculateAssetFromTrades(ctx, tx, assetID, userID); err != nil {
			return err
		}
	}

	return nil
}

func (s *InvestmentService) GetExchangeRate(ctx context.Context, fromCurrency, toCurrency string, date *time.Time) (decimal.Decimal, error) {
	if fromCurrency == toCurrency {
		return decimal.NewFromFloat(1.0), nil
	}

	if s.priceFetchClient == nil {
		return decimal.Zero, errors.New("price fetch client not initialized")
	}

	// For historical rates, check the DB cache first
	if date != nil {
		cached, found, err := s.repo.GetCachedExchangeRate(ctx, nil, fromCurrency, toCurrency, *date)
		if err != nil {
			return decimal.Zero, err
		}
		if found {
			return cached, nil
		}

		rate, err := s.priceFetchClient.GetExchangeRateOnDate(ctx, fromCurrency, toCurrency, *date)
		if err != nil {
			return decimal.Zero, err
		}

		result := decimal.NewFromFloat(rate)
		if upsertErr := s.repo.UpsertExchangeRate(ctx, nil, models.ExchangeRateHistory{
			FromCurrency: fromCurrency,
			ToCurrency:   toCurrency,
			AsOf:         *date,
			Rate:         result,
		}); upsertErr != nil {
			s.logger.Warn("Failed to cache exchange rate", zap.Error(upsertErr))
		}

		return result, nil
	}

	// Live rate — never cache
	rate, err := s.priceFetchClient.GetExchangeRate(ctx, fromCurrency, toCurrency)
	if err != nil {
		return decimal.Zero, err
	}

	return decimal.NewFromFloat(rate), nil
}

func (s *InvestmentService) calculateTradeValue(req *models.InvestmentTradeReq, investmentType models.InvestmentType, fee decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	effectiveQuantity := req.Quantity
	var valueAtBuy decimal.Decimal

	if investmentType == models.InvestmentCrypto {
		// Crypto: (quantity - fee) * price_per_unit
		effectiveQuantity = req.Quantity.Sub(fee)
		valueAtBuy = effectiveQuantity.Mul(req.PricePerUnit)
	} else {
		// Stock/ETF: pure trade value; fee is accounted for separately in cash outflows
		valueAtBuy = req.Quantity.Mul(req.PricePerUnit)
	}

	return effectiveQuantity, valueAtBuy
}

func (s *InvestmentService) UpdateInvestmentAsset(ctx context.Context, userID int64, id int64, req *models.InvestmentAssetReq) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	// Load existing asset
	exHold, err := s.repo.FindInvestmentAssetByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrAssetNotFound
		}
		return 0, err
	}

	hold := models.InvestmentAsset{
		ID:     exHold.ID,
		UserID: userID,
		Name:   req.Name,
	}

	holdID, err := s.repo.UpdateInvestmentAsset(ctx, tx, hold)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	changes := utils.InitChanges()
	utils.CompareChanges(exHold.Name, hold.Name, changes, "name")

	if changes.HasChanges() {
		changes.Stamp("id", strconv.FormatInt(holdID, 10))
		changes.Stamp("asset", exHold.Ticker)
		err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "update",
			Category:    "investment_asset",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		})
		if err != nil {
			return 0, err
		}
	}

	return holdID, nil
}

func (s *InvestmentService) UpdateInvestmentTrade(ctx context.Context, userID int64, id int64, req *models.InvestmentTradeReq) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	// Load existing record
	exTxn, err := s.repo.FindInvestmentTradeByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrTradeNotFound
		}
		return 0, err
	}

	// Load existing relations
	asset, err := s.repo.FindInvestmentAssetByID(ctx, tx, exTxn.AssetID, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrAssetNotFound
		}
		return 0, err
	}

	txn := models.InvestmentTrade{
		ID:          exTxn.ID,
		UserID:      userID,
		AssetID:     asset.ID,
		Description: req.Description,
	}

	txnID, err := s.repo.UpdateInvestmentTrade(ctx, tx, txn)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	changes := utils.InitChanges()

	oldDesc := ""
	if exTxn.Description != nil {
		oldDesc = *exTxn.Description
	}

	newDesc := ""
	if txn.Description != nil {
		newDesc = *txn.Description
	}

	utils.CompareChanges(oldDesc, newDesc, changes, "description")

	if changes.HasChanges() {
		changes.Stamp("id", strconv.FormatInt(txnID, 10))
		changes.Stamp("asset", asset.Ticker)
		err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
			Event:       "update",
			Category:    "investment_trade",
			Description: nil,
			Payload:     changes,
			Causer:      &userID,
		})
		if err != nil {
			return 0, err
		}
	}

	return txnID, nil
}

func (s *InvestmentService) DeleteInvestmentAsset(ctx context.Context, userID int64, id int64) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	accountIDs, err := s.repo.FindAssetAccountIDs(ctx, tx, userID, id)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	asset, err := s.repo.FindInvestmentAssetByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAssetNotFound
		}
		return err
	}
	if _, locked := balances[asset.AccountID]; !locked {
		tx.Rollback()
		return ErrAssetChanged
	}

	earliestDate, err := s.repo.GetEarliestActivityDate(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		return err
	}

	// Reverse all cash flows written by trades and dividends for this asset
	cashTxnIDs, err := s.repo.FindCashTransactionIDsByAssets(ctx, tx, userID, id)
	if err != nil {
		tx.Rollback()
		return err
	}
	if err := s.txnRepo.DeleteTransactions(ctx, tx, cashTxnIDs, userID); err != nil {
		tx.Rollback()
		return err
	}

	// Bulk delete all trades for this asset
	if err := s.repo.DeleteAllTradesForAsset(ctx, tx, id, userID); err != nil {
		tx.Rollback()
		return err
	}

	// Delete the asset
	if err := s.repo.DeleteInvestmentAsset(ctx, tx, id); err != nil {
		tx.Rollback()
		return err
	}

	// Rebuild balances and snapshots from the earliest trade or income date
	if earliestDate != nil {
		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, asset.AccountID, asset.Account.Currency, *earliestDate); err != nil {
			tx.Rollback()
			return err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if earliestDate != nil {
		if err := s.balanceRepo.UpdateSnapshotMarketValues(ctx, nil, userID, earliestDate); err != nil {
			s.logger.Warn("Failed to refresh market values after asset delete",
				zap.Error(err), zap.Int64("user_id", userID), zap.Int64("asset_id", id))
		}
	}

	changes := utils.InitChanges()
	utils.CompareChanges(asset.Ticker, "", changes, "ticker")
	utils.CompareChanges(asset.Name, "", changes, "name")

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "delete",
		Category:    "investment_asset",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *InvestmentService) DeleteInvestmentTrade(ctx context.Context, userID int64, id int64) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	exTxn, err := s.repo.FindInvestmentTradeByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTradeNotFound
		}
		return err
	}

	accountIDs, err := s.repo.FindAssetAccountIDs(ctx, tx, userID, exTxn.AssetID)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	asset, err := s.repo.FindInvestmentAssetByID(ctx, tx, exTxn.AssetID, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAssetNotFound
		}
		return err
	}
	if _, locked := balances[asset.AccountID]; !locked {
		tx.Rollback()
		return ErrAssetChanged
	}

	// Validate deletion: check if removing this buy would cause negative quantity
	if exTxn.TradeType == models.InvestmentBuy {
		newQuantity := asset.Quantity.Sub(exTxn.Quantity)
		if newQuantity.LessThan(decimal.Zero) {
			tx.Rollback()
			return apperr.New(apperr.Conflict, fmt.Sprintf("cannot delete buy trade: would result in negative quantity (current: %s, removing: %s)",
				asset.Quantity.String(),
				exTxn.Quantity.String()))
		}
	}

	txnDate := exTxn.TxnDate.UTC().Truncate(24 * time.Hour)

	if err := s.unlinkTradeTransaction(ctx, tx, userID, exTxn); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.repo.DeleteInvestmentTrade(ctx, tx, id); err != nil {
		tx.Rollback()
		return err
	}

	// Recalculate asset from remaining trades
	if err := s.repo.RecalculateAssetFromTrades(ctx, tx, asset.ID, userID); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, asset.AccountID, asset.Account.Currency, txnDate); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if err := s.balanceRepo.UpdateSnapshotMarketValues(ctx, nil, userID, &txnDate); err != nil {
		s.logger.Warn("Failed to refresh market values after trade delete",
			zap.Error(err), zap.Int64("user_id", userID), zap.Int64("trade_id", id))
	}

	changes := utils.InitChanges()
	utils.CompareChanges(asset.Ticker, "", changes, "asset")
	utils.CompareChanges(exTxn.Quantity.String(), "", changes, "quantity")
	utils.CompareChanges(exTxn.PricePerUnit.String(), "", changes, "price_per_unit")
	utils.CompareChanges(string(exTxn.TradeType), "", changes, "type")

	err = s.jobDispatcher.Dispatch(ctx, jobqueue.ActivityLogArgs{
		Event:       "delete",
		Category:    "investment_trade",
		Description: nil,
		Payload:     changes,
		Causer:      &userID,
	})
	if err != nil {
		return err
	}

	return nil
}

func (s *InvestmentService) RecalculateAssetPnL(ctx context.Context, userID, assetID int64) error {
	if s.priceFetchClient != nil {
		asset, err := s.repo.FindInvestmentAssetByID(ctx, nil, assetID, userID)
		if err != nil {
			return err
		}
		priceData, err := s.priceFetchClient.GetAssetPrice(ctx, asset.Ticker, asset.InvestmentType)
		if err == nil && priceData != nil && priceData.Price > 0 {
			today := time.Now().UTC().Truncate(24 * time.Hour)
			price := decimal.NewFromFloat(priceData.Price)
			if err := s.repo.UpsertTickerPrice(ctx, nil, []models.TickerPriceHistory{
				{Ticker: asset.Ticker, AsOf: today, Price: price, Currency: priceData.Currency},
			}); err != nil {
				return err
			}
		}
	}
	return s.repo.RecalculateAssetFromTrades(ctx, nil, assetID, userID)
}

func (s *InvestmentService) GetAssetIDsForAccount(ctx context.Context, userID, accountID int64) ([]int64, error) {
	return s.repo.GetAssetIDsForAccount(ctx, nil, accountID, userID)
}

func (s *InvestmentService) GetUserIDsWithInvestments(ctx context.Context) ([]int64, error) {
	return s.repo.GetUserIDsWithInvestments(ctx, nil)
}

func (s *InvestmentService) GetTickersForPriceBackfill(ctx context.Context) ([]models.AssetBackfillRow, error) {
	return s.repo.FindTickersForPriceBackfill(ctx, nil)
}

func (s *InvestmentService) GetTickersForPriceSync(ctx context.Context) ([]models.AssetPriceSyncRow, error) {
	return s.repo.FindTickersForPriceSync(ctx, nil)
}

func (s *InvestmentService) ApplyTickerPrice(ctx context.Context, ticker string, price decimal.Decimal, currency string, now time.Time) ([]models.AssetPriceChange, error) {
	if price.IsZero() || price.IsNegative() {
		return nil, fmt.Errorf("invalid price for ticker %s: %s", ticker, price.String())
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()

	assets, err := s.repo.FindActiveAssetsByTicker(ctx, tx, ticker)
	if err != nil {
		tx.Rollback()
		return nil, err
	}

	today := now.UTC().Truncate(24 * time.Hour)

	oldPrice, oldCurrency, oldFound, err := s.repo.GetLatestTickerPrice(ctx, tx, ticker)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	var oldPtr *decimal.Decimal
	if oldFound {
		oldPtr = &oldPrice
	}

	// The spark batch fetch has no currency; reuse the last known one for the
	// ticker. A ticker with no price history yet is left for the backfill job.
	if currency == "" {
		currency = oldCurrency
	}
	if currency == "" {
		tx.Rollback()
		return nil, fmt.Errorf("no known currency for ticker %s; skipping until price history is seeded", ticker)
	}

	if utils.IsExtremePriceDrop(oldPtr, price) {
		s.logger.Warn("Extreme price drop detected — skipping update to prevent data corruption",
			zap.String("ticker", ticker),
			zap.String("old_price", oldPrice.String()),
			zap.String("new_price", price.String()))
		tx.Rollback()
		return nil, nil
	}

	if err := s.repo.UpsertTickerPrice(ctx, tx, []models.TickerPriceHistory{
		{Ticker: ticker, AsOf: today, Price: price, Currency: currency},
	}); err != nil {
		tx.Rollback()
		return nil, err
	}

	// One ticker row is written; per-holder value and PnL are derived at read
	// time. The holder list is still returned so callers can notify price surges.
	changes := make([]models.AssetPriceChange, 0, len(assets))
	for _, asset := range assets {
		changes = append(changes, models.AssetPriceChange{
			AssetID:  asset.ID,
			UserID:   asset.UserID,
			Ticker:   asset.Ticker,
			OldPrice: oldPtr,
			NewPrice: price,
		})
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}

	return changes, nil
}

func (s *InvestmentService) GetActiveCurrencyPairs(ctx context.Context) ([]models.CurrencyPair, error) {
	return s.repo.FindActiveCurrencyPairs(ctx, nil)
}

func (s *InvestmentService) GetUserIDsWithActiveInvestments(ctx context.Context) ([]int64, error) {
	return s.repo.FindUserIDsWithActiveInvestments(ctx, nil)
}

func (s *InvestmentService) UpdateSnapshotMarketValues(ctx context.Context, userID int64, from time.Time) error {
	return s.balanceRepo.UpdateSnapshotMarketValues(ctx, nil, userID, utils.SnapshotRecomputeFrom(from))
}

func (s *InvestmentService) FetchInvestmentIncomeByAsset(ctx context.Context, userID int64, assetID int64, p utils.PaginationParams) ([]models.InvestmentIncome, *utils.Paginator, error) {
	ks, err := utils.NewKeyset(models.InvestmentIncomeSort, p)
	if err != nil {
		return nil, nil, err
	}

	totalRecords, err := s.repo.CountInvestmentIncome(ctx, nil, assetID, userID)
	if err != nil {
		return nil, nil, err
	}

	records, err := s.repo.GetInvestmentIncomeByAsset(ctx, nil, assetID, userID, ks)
	if err != nil {
		return nil, nil, utils.KeysetError(ks, err)
	}

	records, paginator := utils.Paginate(records, ks, models.InvestmentIncomeSort, totalRecords)
	return records, paginator, nil
}

func (s *InvestmentService) CreateInvestmentIncome(ctx context.Context, userID int64, req *models.InvestmentIncomeReq) (int64, error) {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	asset, err := s.repo.FindInvestmentAssetByID(ctx, tx, req.AssetID, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, ErrAssetNotFound
		}
		return 0, err
	}

	if req.IncomeType == models.IncomeTypeStaking {
		if req.Quantity == nil || !req.Quantity.IsPositive() {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, "quantity is required and must be positive for staking rewards")
		}
	} else {
		if req.Amount == nil || !req.Amount.IsPositive() {
			tx.Rollback()
			return 0, apperr.New(apperr.Validation, "amount is required and must be positive for dividend income")
		}
	}

	// Staking rewards carry their value on receipt as cost basis, so a missing price is fatal
	var incomeAmount decimal.Decimal
	if req.IncomeType == models.IncomeTypeStaking {
		priceData, err := s.priceFetchClient.GetAssetPriceOnDate(ctx, asset.Ticker, asset.InvestmentType, req.TxnDate)
		if err != nil || priceData == nil || priceData.Price <= 0 {
			tx.Rollback()
			s.logger.Warn("Failed to price staking reward",
				zap.Int64("user_id", userID),
				zap.Int64("asset_id", asset.ID),
				zap.String("ticker", asset.Ticker),
				zap.Time("txn_date", req.TxnDate),
				zap.Error(err))
			return 0, apperr.Wrap(apperr.Validation, fmt.Sprintf("could not fetch a price for %s on %s, try again later",
				asset.Ticker, req.TxnDate.Format("2006-01-02")), err)
		}
		incomeAmount = req.Quantity.Mul(decimal.NewFromFloat(priceData.Price))
	} else {
		incomeAmount = *req.Amount
	}

	exchangeRateToUSD, err := s.GetExchangeRate(ctx, req.Currency, "USD", &req.TxnDate)
	if err != nil {
		tx.Rollback()
		return 0, fmt.Errorf("failed to get exchange rate: %w", err)
	}

	record := models.InvestmentIncome{
		UserID:            userID,
		AssetID:           asset.ID,
		TxnDate:           req.TxnDate.UTC().Truncate(24 * time.Hour),
		IncomeType:        req.IncomeType,
		Quantity:          req.Quantity,
		Amount:            incomeAmount,
		TaxWithheld:       req.TaxWithheld,
		Currency:          req.Currency,
		ExchangeRateToUSD: exchangeRateToUSD,
		Notes:             req.Notes,
	}

	// Locked after the price lookups, so the account isn't held during external calls
	if _, err := s.balanceRepo.LockBalances(ctx, tx, userID, asset.AccountID); err != nil {
		tx.Rollback()
		return 0, err
	}
	accountIDs, err := s.repo.FindAssetAccountIDs(ctx, tx, userID, asset.ID)
	if err != nil {
		tx.Rollback()
		return 0, err
	}
	if len(accountIDs) != 1 || accountIDs[0] != asset.AccountID {
		tx.Rollback()
		return 0, ErrAssetChanged
	}

	id, err := s.repo.CreateInvestmentIncome(ctx, tx, &record)
	if err != nil {
		tx.Rollback()
		return 0, err
	}

	if req.IncomeType == models.IncomeTypeStaking {
		if err := s.repo.RecalculateAssetFromTrades(ctx, tx, asset.ID, userID); err != nil {
			tx.Rollback()
			return 0, err
		}
	}

	if req.IncomeType == models.IncomeTypeDividend {
		category, err := s.txnRepo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
		if err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("failed to find uncategorized category: %w", err)
		}
		grossAmount := *req.Amount
		if req.TaxWithheld != nil {
			grossAmount = grossAmount.Sub(*req.TaxWithheld)
		}
		dividendAmount := grossAmount
		if req.Currency != asset.Account.Currency {
			rate, err := s.GetExchangeRate(ctx, req.Currency, asset.Account.Currency, &req.TxnDate)
			if err != nil {
				tx.Rollback()
				return 0, fmt.Errorf("failed to get exchange rate for dividend: %w", err)
			}
			dividendAmount = grossAmount.Mul(rate)
		}
		desc := "Dividend: " + asset.Ticker
		txn := &models.Transaction{
			UserID:          userID,
			AccountID:       asset.AccountID,
			CategoryID:      &category.ID,
			Direction:       "income",
			Amount:          dividendAmount,
			Currency:        asset.Account.Currency,
			TxnDate:         record.TxnDate,
			Description:     &desc,
			TransactionType: models.TxnTypeInvestmentIncome,
		}
		txnID, err := s.txnRepo.InsertTransaction(ctx, tx, txn)
		if err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("failed to create linked dividend transaction: %w", err)
		}
		if err := tx.Model(&models.InvestmentIncome{}).Where("id = ?", id).Update("linked_transaction_id", txnID).Error; err != nil {
			tx.Rollback()
			return 0, fmt.Errorf("failed to link dividend transaction: %w", err)
		}

		if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, asset.AccountID, asset.Account.Currency, record.TxnDate); err != nil {
			tx.Rollback()
			return 0, err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return 0, err
	}

	if req.IncomeType == models.IncomeTypeStaking {
		txnDate := req.TxnDate.UTC().Truncate(24 * time.Hour)
		if err := s.jobDispatcher.Dispatch(ctx, jobqueue.SyncAssetAfterTradeArgs{
			UserID:         userID,
			AssetID:        asset.ID,
			Ticker:         asset.Ticker,
			InvestmentType: asset.InvestmentType,
			TradeDate:      txnDate,
		}); err != nil {
			s.logger.Warn("Failed to dispatch post-income sync job",
				zap.Error(err), zap.Int64("user_id", userID), zap.Int64("asset_id", asset.ID))
		}
	}

	return id, nil
}

func (s *InvestmentService) DeleteInvestmentIncome(ctx context.Context, userID int64, id int64) error {
	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	income, err := s.repo.FindInvestmentIncomeByID(ctx, tx, id, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrIncomeNotFound
		}
		return err
	}

	accountIDs, err := s.repo.FindAssetAccountIDs(ctx, tx, userID, income.AssetID)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	asset, err := s.repo.FindInvestmentAssetByID(ctx, tx, income.AssetID, userID)
	if err != nil {
		tx.Rollback()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrAssetNotFound
		}
		return err
	}
	if _, locked := balances[asset.AccountID]; !locked {
		tx.Rollback()
		return ErrAssetChanged
	}

	if income.LinkedTransactionID != nil {
		if err := s.txnRepo.DeleteTransaction(ctx, tx, *income.LinkedTransactionID, userID); err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to delete linked dividend transaction: %w", err)
		}
	}

	if err := s.repo.DeleteInvestmentIncome(ctx, tx, id, userID); err != nil {
		tx.Rollback()
		return err
	}

	if income.IncomeType == models.IncomeTypeStaking {
		if err := s.repo.RecalculateAssetFromTrades(ctx, tx, asset.ID, userID); err != nil {
			tx.Rollback()
			return err
		}
	}

	incomeDate := income.TxnDate.UTC().Truncate(24 * time.Hour)

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, asset.AccountID, asset.Account.Currency, incomeDate); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if income.IncomeType == models.IncomeTypeStaking {
		if err := s.balanceRepo.UpdateSnapshotMarketValues(ctx, nil, userID, &incomeDate); err != nil {
			s.logger.Warn("Failed to refresh market values after income delete",
				zap.Error(err), zap.Int64("user_id", userID), zap.Int64("income_id", id))
		}
	}

	return nil
}

func (s *InvestmentService) BackfillTickerPriceHistory(ctx context.Context, ticker string, from, to time.Time) error {
	if s.priceFetchClient == nil {
		return nil
	}

	from = from.UTC().Truncate(24 * time.Hour)
	to = to.UTC().Truncate(24 * time.Hour)
	if from.After(to) {
		return nil
	}

	existing, err := s.repo.GetTickerPriceHistory(ctx, nil, ticker)
	if err != nil {
		return err
	}

	existingSet := make(map[string]bool, len(existing))
	for _, p := range existing {
		existingSet[p.AsOf.UTC().Truncate(24*time.Hour).Format(time.DateOnly)] = true
	}

	prices, err := s.priceFetchClient.GetAssetPriceRange(ctx, ticker, from, to)
	if err != nil {
		return fmt.Errorf("ticker %s: %w", ticker, err)
	}

	var batch []models.TickerPriceHistory
	written := 0

	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := s.repo.UpsertTickerPrice(ctx, nil, batch); err != nil {
			return err
		}
		written += len(batch)
		batch = nil
		return nil
	}

	for _, p := range prices {
		if existingSet[p.Date.Format(time.DateOnly)] {
			continue
		}

		price := decimal.NewFromFloat(p.Price)
		if price.IsZero() || price.IsNegative() {
			continue
		}

		batch = append(batch, models.TickerPriceHistory{
			Ticker:   ticker,
			AsOf:     p.Date,
			Price:    price,
			Currency: p.Currency,
		})

		if len(batch) >= priceBackfillFlushSize {
			if err := flush(); err != nil {
				return err
			}
		}
	}

	if err := flush(); err != nil {
		return err
	}

	s.logger.Debug("Price history backfilled",
		zap.String("ticker", ticker),
		zap.Int("fetched", len(prices)),
		zap.Int("written", written))

	return nil
}

func (s *InvestmentService) FetchTaxBrackets(ctx context.Context, userID int64) ([]models.InvestmentTaxBracket, error) {
	return s.repo.FindTaxBracketsByUser(ctx, nil, userID)
}

func (s *InvestmentService) InsertTaxBracket(ctx context.Context, userID int64, req *models.InvestmentTaxBracketReq) (int64, error) {
	existing, err := s.repo.FindTaxBracketsByUserAndType(ctx, nil, userID, req.InvestmentType)
	if err != nil {
		return 0, err
	}
	for _, b := range existing {
		newCoversExisting := req.ToDays == nil || *req.ToDays >= b.MinDaysHeld
		existingCoversNew := b.ToDays == nil || *b.ToDays >= req.MinDaysHeld
		if newCoversExisting && existingCoversNew {
			toDays := "∞"
			if b.ToDays != nil {
				toDays = strconv.Itoa(*b.ToDays)
			}
			return 0, apperr.New(apperr.Validation, fmt.Sprintf("bracket overlaps with existing bracket (days %d–%s)", b.MinDaysHeld, toDays))
		}
	}
	record := models.InvestmentTaxBracket{
		UserID:         userID,
		InvestmentType: req.InvestmentType,
		MinDaysHeld:    req.MinDaysHeld,
		ToDays:         req.ToDays,
		TaxablePercent: req.TaxablePercent,
		Label:          req.Label,
	}
	return s.repo.InsertTaxBracket(ctx, nil, &record)
}

func (s *InvestmentService) UpdateTaxBracket(ctx context.Context, userID int64, id int64, req *models.InvestmentTaxBracketReq) error {
	rows, err := s.repo.UpdateTaxBracket(ctx, nil, models.InvestmentTaxBracket{
		ID:             id,
		UserID:         userID,
		TaxablePercent: req.TaxablePercent,
		ToDays:         req.ToDays,
		Label:          req.Label,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrTaxBracketNotFound
	}
	return nil
}

func (s *InvestmentService) DeleteTaxBracket(ctx context.Context, userID int64, id int64) error {
	rows, err := s.repo.DeleteTaxBracket(ctx, nil, id, userID)
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrTaxBracketNotFound
	}
	return nil
}

func (s *InvestmentService) FetchTaxSettings(ctx context.Context, userID int64) (models.InvestmentTaxSettings, error) {
	return s.repo.FindTaxSettings(ctx, nil, userID)
}

func (s *InvestmentService) SaveTaxSettings(ctx context.Context, userID int64, req *models.InvestmentTaxSettingsReq) error {
	return s.repo.UpsertTaxSettings(ctx, nil, models.InvestmentTaxSettings{
		UserID:                userID,
		LossOffsettingEnabled: req.LossOffsettingEnabled,
	})
}

func (s *InvestmentService) CopyTaxBrackets(ctx context.Context, userID int64, fromType, toType models.InvestmentType) error {
	target, err := s.repo.FindTaxBracketsByUserAndType(ctx, nil, userID, toType)
	if err != nil {
		return err
	}
	if len(target) > 0 {
		return apperr.New(apperr.Conflict, fmt.Sprintf("%s already has brackets configured", toType))
	}

	source, err := s.repo.FindTaxBracketsByUserAndType(ctx, nil, userID, fromType)
	if err != nil {
		return err
	}
	if len(source) == 0 {
		return apperr.New(apperr.Conflict, fmt.Sprintf("%s has no brackets to copy", fromType))
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}

	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	for _, b := range source {
		record := models.InvestmentTaxBracket{
			UserID:         userID,
			InvestmentType: toType,
			MinDaysHeld:    b.MinDaysHeld,
			ToDays:         b.ToDays,
			TaxablePercent: b.TaxablePercent,
			Label:          b.Label,
		}
		if _, err := s.repo.InsertTaxBracket(ctx, tx, &record); err != nil {
			tx.Rollback()
			return err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}
	return nil
}

func (s *InvestmentService) MigrateZeroCostTradesForAsset(ctx context.Context, userID, assetID int64, trades []models.InvestmentTrade) error {
	if len(trades) == 0 {
		return nil
	}

	tx, err := s.repo.BeginTx(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p)
		}
	}()

	accountIDs, err := s.repo.FindAssetAccountIDs(ctx, tx, userID, assetID)
	if err != nil {
		tx.Rollback()
		return err
	}
	balances, err := s.balanceRepo.LockBalances(ctx, tx, userID, accountIDs...)
	if err != nil {
		tx.Rollback()
		return err
	}

	asset, err := s.repo.FindInvestmentAssetByID(ctx, tx, assetID, userID)
	if err != nil {
		tx.Rollback()
		return apperr.Wrap(apperr.Internal, fmt.Sprintf("failed to find asset %d", assetID), err)
	}
	if _, locked := balances[asset.AccountID]; !locked {
		tx.Rollback()
		return ErrAssetChanged
	}

	incomeType := models.IncomeTypeStaking
	if asset.InvestmentType != models.InvestmentCrypto {
		incomeType = models.IncomeTypeDividend
	}

	var uncategorizedCatID *int64
	if incomeType == models.IncomeTypeDividend {
		cat, err := s.txnRepo.EnsureRootCategory(ctx, tx, "uncategorized", userID)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to find uncategorized category: %w", err)
		}
		uncategorizedCatID = &cat.ID
	}

	earliestDate := trades[0].TxnDate.UTC().Truncate(24 * time.Hour)

	for _, trade := range trades {
		txnDate := trade.TxnDate.UTC().Truncate(24 * time.Hour)
		if txnDate.Before(earliestDate) {
			earliestDate = txnDate
		}

		var amount decimal.Decimal
		priceData, err := s.priceFetchClient.GetAssetPriceOnDate(ctx, asset.Ticker, asset.InvestmentType, txnDate)
		if err == nil && priceData != nil && priceData.Price > 0 {
			amount = trade.Quantity.Mul(decimal.NewFromFloat(priceData.Price))
		}

		record := models.InvestmentIncome{
			UserID:     userID,
			AssetID:    assetID,
			TxnDate:    txnDate,
			IncomeType: incomeType,
			Currency:   trade.Currency,
			Amount:     amount,
		}
		if incomeType == models.IncomeTypeStaking {
			record.Quantity = &trade.Quantity
		}

		incomeID, err := s.repo.CreateInvestmentIncome(ctx, tx, &record)
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to create income record for trade %d: %w", trade.ID, err)
		}

		if incomeType == models.IncomeTypeDividend && amount.IsPositive() {
			dividendAmount := amount
			if trade.Currency != asset.Account.Currency {
				rate, err := s.GetExchangeRate(ctx, trade.Currency, asset.Account.Currency, &txnDate)
				if err != nil {
					tx.Rollback()
					return fmt.Errorf("exchange rate error for trade %d: %w", trade.ID, err)
				}
				dividendAmount = amount.Mul(rate)
			}
			desc := "Dividend: " + asset.Ticker
			txn := &models.Transaction{
				UserID:          userID,
				AccountID:       asset.AccountID,
				CategoryID:      uncategorizedCatID,
				Direction:       "income",
				Amount:          dividendAmount,
				Currency:        asset.Account.Currency,
				TxnDate:         txnDate,
				Description:     &desc,
				TransactionType: models.TxnTypeInvestmentIncome,
			}
			txnID, err := s.txnRepo.InsertTransaction(ctx, tx, txn)
			if err != nil {
				tx.Rollback()
				return fmt.Errorf("failed to create dividend transaction for trade %d: %w", trade.ID, err)
			}
			if err := tx.Model(&models.InvestmentIncome{}).Where("id = ?", incomeID).Update("linked_transaction_id", txnID).Error; err != nil {
				tx.Rollback()
				return fmt.Errorf("failed to link dividend transaction for trade %d: %w", trade.ID, err)
			}
		}

		if err := s.unlinkTradeTransaction(ctx, tx, userID, trade); err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to unlink trade %d: %w", trade.ID, err)
		}

		if err := s.repo.DeleteInvestmentTrade(ctx, tx, trade.ID); err != nil {
			tx.Rollback()
			return fmt.Errorf("failed to delete trade %d: %w", trade.ID, err)
		}
	}

	if err := s.repo.RecalculateAssetFromTrades(ctx, tx, assetID, userID); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.balanceRepo.RebuildBalances(ctx, tx, userID, asset.AccountID, asset.Account.Currency, earliestDate); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return err
	}

	if err := s.balanceRepo.UpdateSnapshotMarketValues(ctx, nil, userID, &earliestDate); err != nil {
		s.logger.Warn("Failed to refresh market values after zero-cost trade migration",
			zap.Error(err), zap.Int64("user_id", userID), zap.Int64("asset_id", assetID))
	}

	return nil
}

func (s *InvestmentService) BackfillIncomeExchangeRates(ctx context.Context, userID int64) (updated, skipped int, err error) {
	records, err := s.repo.GetForeignCurrencyIncome(ctx, nil, userID)
	if err != nil {
		return 0, 0, err
	}

	for _, record := range records {
		rate, err := s.GetExchangeRate(ctx, record.Currency, "USD", &record.TxnDate)
		if err != nil {
			s.logger.Warn("Failed to fetch income exchange rate",
				zap.Int64("user_id", userID),
				zap.Int64("income_id", record.ID),
				zap.String("currency", record.Currency),
				zap.Time("txn_date", record.TxnDate),
				zap.Error(err))
			skipped++
			continue
		}

		if err := s.repo.UpdateInvestmentIncomeExchangeRate(ctx, nil, record.ID, userID, rate); err != nil {
			return updated, skipped, err
		}
		updated++
	}

	return updated, skipped, nil
}

func (s *InvestmentService) FetchPortfolioReturns(ctx context.Context, userID int64, currency string) (*models.PortfolioReturns, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
		if err != nil {
			return nil, err
		}
		currency = settings.DefaultCurrency
	}

	rows, err := s.repo.FetchReturnFlows(ctx, nil, userID, currency)
	if err != nil {
		return nil, err
	}

	type holding struct {
		ticker  string
		name    string
		flows   []utils.CashFlow
		current decimal.Decimal
	}

	holdings := make(map[int64]*holding)
	order := make([]int64, 0)
	unpriced := make(map[int64]bool)
	portfolioFlows := make([]utils.CashFlow, 0, len(rows))

	for _, row := range rows {
		// A held asset with no price has buys but no closing value. Counting its
		// flows would read the holding as a total loss.
		if row.HeldUnpriced {
			unpriced[row.AssetID] = true
			continue
		}

		amount, err := decimal.NewFromString(row.AmountText)
		if err != nil {
			return nil, fmt.Errorf("invalid flow amount for %s: %w", row.Ticker, err)
		}

		flow := utils.CashFlow{Date: row.FlowDate, Amount: amount}

		item, ok := holdings[row.AssetID]
		if !ok {
			item = &holding{ticker: row.Ticker, name: row.Name}
			holdings[row.AssetID] = item
			order = append(order, row.AssetID)
		}

		item.flows = append(item.flows, flow)
		if row.IsTerminal {
			current, err := decimal.NewFromString(row.DisplayAmountText)
			if err != nil {
				return nil, fmt.Errorf("invalid current value for %s: %w", row.Ticker, err)
			}
			item.current = current
		}

		portfolioFlows = append(portfolioFlows, flow)
	}

	assets := make([]models.PortfolioReturnRow, 0, len(order))
	for _, assetID := range order {
		item := holdings[assetID]
		row := models.PortfolioReturnRow{
			Key:          item.ticker,
			Label:        item.name,
			CurrentValue: item.current,
		}

		if rate, err := utils.XIRR(item.flows); err != nil {
			row.Reason = utils.XIRRReason(err)
		} else {
			row.Rate = &rate
		}

		assets = append(assets, row)
	}

	sort.SliceStable(assets, func(i, j int) bool {
		return assets[i].CurrentValue.GreaterThan(assets[j].CurrentValue)
	})

	portfolio := models.PortfolioReturnRow{Key: "portfolio", Label: "Portfolio"}
	for _, row := range assets {
		portfolio.CurrentValue = portfolio.CurrentValue.Add(row.CurrentValue)
	}
	if rate, err := utils.XIRR(portfolioFlows); err != nil {
		portfolio.Reason = utils.XIRRReason(err)
	} else {
		portfolio.Rate = &rate
	}

	return &models.PortfolioReturns{
		Currency:       currency,
		UnpricedAssets: len(unpriced),
		Portfolio:      portfolio,
		Assets:         assets,
	}, nil
}

func (s *InvestmentService) FetchPortfolioAllocation(ctx context.Context, userID int64, currency string) (*models.PortfolioAllocation, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	if currency == "" {
		settings, err := s.settingsRepo.FetchUserSettings(ctx, nil, userID)
		if err != nil {
			return nil, err
		}
		currency = settings.DefaultCurrency
	}

	rows, err := s.repo.FetchPortfolioAllocation(ctx, nil, userID, currency)
	if err != nil {
		return nil, err
	}

	byType := make(map[string]*models.AllocationRow)
	byTicker := make(map[string]*models.AllocationRow)
	byCurrency := make(map[string]*models.AllocationRow)
	byAccount := make(map[string]*models.AllocationRow)

	total := decimal.Zero
	unpriced := 0

	for _, row := range rows {
		if !row.Priced {
			unpriced++
			continue
		}

		value, err := decimal.NewFromString(row.ValueText)
		if err != nil {
			return nil, fmt.Errorf("invalid allocation value for %s: %w", row.Ticker, err)
		}
		if !value.IsPositive() {
			continue
		}

		investmentTypeLabels := map[models.InvestmentType]string{
			models.InvestmentStock:  "Stock",
			models.InvestmentETF:    "ETF",
			models.InvestmentCrypto: "Crypto",
		}

		label, ok := investmentTypeLabels[row.InvestmentType]
		if !ok {
			label = string(row.InvestmentType)
		}

		total = total.Add(value)
		utils.AddAllocation(byType, string(row.InvestmentType), label, value)
		utils.AddAllocation(byTicker, row.Ticker, row.Name, value)
		utils.AddAllocation(byCurrency, row.SourceCurrency, row.SourceCurrency, value)
		utils.AddAllocation(byAccount, strconv.FormatInt(row.AccountID, 10), row.AccountName, value)
	}

	return &models.PortfolioAllocation{
		Currency:       currency,
		TotalValue:     total,
		UnpricedAssets: unpriced,
		Groups: map[string][]models.AllocationRow{
			"type":     utils.AllocationRows(byType, total),
			"ticker":   utils.AllocationRows(byTicker, total),
			"currency": utils.AllocationRows(byCurrency, total),
			"account":  utils.AllocationRows(byAccount, total),
		},
	}, nil
}
