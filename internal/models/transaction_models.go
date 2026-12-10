package models

import (
	"slices"
	"time"

	"github.com/shopspring/decimal"
)

var ClientVisibleTxnTypes = []TransactionType{TxnTypeLedger, TxnTypeAdjustment, TxnTypeOpening}

type (
	TransactionType       string
	TransactionDirection  string
	BulkTransactionAction string
	CategoryNecessity     string
	TransferStatus        string
	TemplateState         string
	TemplateScheduleType  string
)

const (
	TxnTypeLedger           TransactionType = "ledger"            // Standard type
	TxnTypeTransfer         TransactionType = "transfer"          // Legs of a transfer
	TxnTypeAdjustment       TransactionType = "adjustment"        // Manual balance adjustment
	TxnTypeTrade            TransactionType = "trade"             // Investment trades
	TxnTypeInvestmentIncome TransactionType = "investment_income" // Dividends
	TxnTypeOpening          TransactionType = "opening"           // The amount an account started with

	TxnDirectionIncome  TransactionDirection = "income"
	TxnDirectionExpense TransactionDirection = "expense"

	BulkActionSetCategory    BulkTransactionAction = "set_category"
	BulkActionSetDescription BulkTransactionAction = "set_description"
	BulkActionDelete         BulkTransactionAction = "delete"

	CategoryNecessityNeed CategoryNecessity = "need"
	CategoryNecessityWant CategoryNecessity = "want"

	TransferStatusSuccess TransferStatus = "success"

	TemplateStateActive    TemplateState = "active"
	TemplateStatePaused    TemplateState = "paused"
	TemplateStateCompleted TemplateState = "completed"
	TemplateStateExpired   TemplateState = "expired"
	TemplateStateExecuted  TemplateState = "executed"

	TemplateScheduleRecurring TemplateScheduleType = "recurring"
	TemplateScheduleOnce      TemplateScheduleType = "once"
)

func (s TemplateState) IsFinished() bool {
	return s == TemplateStateCompleted || s == TemplateStateExpired || s == TemplateStateExecuted
}

func (t TemplateScheduleType) FinishedState() TemplateState {
	if t == TemplateScheduleOnce {
		return TemplateStateExecuted
	}
	return TemplateStateCompleted
}

func (d TransactionDirection) IsValid() bool {
	return d == TxnDirectionIncome || d == TxnDirectionExpense
}

func DirectionForClassification(classification string) (TransactionDirection, bool) {
	switch classification {
	case "income":
		return TxnDirectionIncome, true
	case "expense":
		return TxnDirectionExpense, true
	default:
		return "", false
	}
}

func NecessityForClassification(classification string, preferred ...*CategoryNecessity) *CategoryNecessity {
	if classification != "expense" {
		return nil
	}
	for _, n := range preferred {
		if n != nil {
			return n
		}
	}
	n := CategoryNecessityWant
	return &n
}

func (n *CategoryNecessity) String() string {
	if n == nil {
		return ""
	}
	return string(*n)
}

func (t TransactionType) IsUserEditable() bool {
	return t == TxnTypeLedger || t == TxnTypeTransfer || t == TxnTypeOpening || t == TxnTypeAdjustment
}

func (t TransactionType) IsPartiallyEditable() bool {
	return t == TxnTypeAdjustment || t == TxnTypeOpening
}

func (t TransactionType) PartiallyEditableFields() string {
	if t == TxnTypeOpening {
		return "amount"
	}
	return "amount and date"
}

func (t TransactionType) IsUserDeletable() bool {
	return t == TxnTypeLedger || t == TxnTypeTransfer || t == TxnTypeAdjustment
}

func (t TransactionType) IsBulkFieldEditable() bool {
	return t == TxnTypeLedger
}

func (t TransactionType) IsBulkDeletable() bool {
	return t == TxnTypeLedger || t == TxnTypeAdjustment
}

type Transaction struct {
	ID              int64                `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID          int64                `gorm:"not null;index:idx_transactions_user_date" json:"user_id"`
	AccountID       int64                `gorm:"not null;index:idx_transactions_account_date" json:"account_id"`
	CategoryID      *int64               `gorm:"index:idx_transactions_category" json:"category_id,omitempty"`
	ImportID        *int64               `json:"import_id,omitempty"`
	Direction       TransactionDirection `gorm:"not null;enum(income,expense)" json:"direction"`
	Amount          decimal.Decimal      `gorm:"type:decimal(19,4);not null" json:"amount"`
	Currency        string               `gorm:"type:char(3);not null;default:'EUR'" json:"currency"`
	TxnDate         time.Time            `gorm:"not null;index" json:"txn_date"`
	Description     *string              `gorm:"type:varchar(255)" json:"description,omitempty"`
	TransactionType TransactionType      `gorm:"not null;default:'ledger'" json:"transaction_type"`
	IdempotencyKey  *string              `gorm:"type:varchar(64)" json:"idempotency_key,omitempty"`
	ExternalTxnID   *string              `gorm:"type:varchar(256)" json:"external_txn_id,omitempty"`
	TemplateID      *int64               `json:"template_id,omitempty"`
	Account         Account              `json:"account"`
	Category        Category             `json:"category,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
	DeletedAt       *time.Time           `json:"deleted_at"`
}

func NewOpeningTransaction(userID, accountID int64, categoryID *int64, currency string, openedAt time.Time, amount decimal.Decimal) Transaction {
	direction := TxnDirectionIncome
	if amount.IsNegative() {
		direction = TxnDirectionExpense
		amount = amount.Neg()
	}

	desc := "Opening balance"

	return Transaction{
		UserID:          userID,
		AccountID:       accountID,
		CategoryID:      categoryID,
		Direction:       direction,
		Amount:          amount,
		Currency:        currency,
		TxnDate:         openedAt,
		Description:     &desc,
		TransactionType: TxnTypeOpening,
	}
}

type Transfer struct {
	ID                   int64           `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID               int64           `gorm:"not null" json:"user_id"`
	TransactionInflowID  int64           `gorm:"not null;index:idx_transfer_transaction_inflow" json:"transaction_inflow_id"`
	TransactionOutflowID int64           `gorm:"not null;index:idx_transfer_transaction_outflow" json:"transaction_outflow_id"`
	ImportID             *int64          `json:"import_id,omitempty"`
	Amount               decimal.Decimal `gorm:"type:decimal(19,4);not null" json:"amount"`
	Currency             string          `gorm:"type:char(3);not null;default:'EUR'" json:"currency"`
	Status               TransferStatus  `gorm:"not null" json:"status"`
	Notes                *string         `gorm:"type:text" json:"notes"`
	IdempotencyKey       *string         `gorm:"type:varchar(64)" json:"idempotency_key,omitempty"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
	DeletedAt            *time.Time      `json:"deleted_at"`

	// Relations
	TransactionInflow  Transaction `gorm:"foreignKey:TransactionInflowID;references:ID" json:"to"`
	TransactionOutflow Transaction `gorm:"foreignKey:TransactionOutflowID;references:ID" json:"from"`
}

type TransactionTemplate struct {
	ID           int64                 `gorm:"primaryKey;autoIncrement" json:"id"`
	Name         string                `gorm:"varchar(150)" json:"name"`
	UserID       int64                 `gorm:"not null" json:"user_id"`
	AccountID    int64                 `gorm:"not null" json:"account_id"`
	ToAccountID  *int64                `json:"to_account_id,omitempty"`
	CategoryID   *int64                `json:"category_id,omitempty"`
	TemplateType string                `gorm:"not null;default:'transaction'" json:"template_type"`
	ScheduleType TemplateScheduleType  `gorm:"not null;default:'recurring'" json:"schedule_type"`
	Direction    *TransactionDirection `gorm:"enum(income,expense)" json:"direction,omitempty"`
	Amount       decimal.Decimal       `gorm:"type:decimal(19,4);not null" json:"amount"`
	Frequency    string                `gorm:"not null:enum(weekly,biweekly,monthly,quarterly,annually)" json:"frequency"`
	DayOfMonth   int                   `gorm:"not null;default:0" json:"day_of_month"`
	NextRunAt    time.Time             `gorm:"not null" json:"next_run_at"`
	LastRunAt    *time.Time            `json:"last_run_at"`
	RunCount     int                   `gorm:"not null;default:0" json:"run_count"`
	EndDate      *time.Time            `json:"end_date"`
	MaxRuns      *int                  `json:"max_runs"`
	IsActive     bool                  `gorm:"not null;default:true" json:"is_active"`
	State        TemplateState         `gorm:"-" json:"state"`
	Account      Account               `json:"account"`
	ToAccount    *Account              `gorm:"foreignKey:ToAccountID" json:"to_account,omitempty"`
	Category     *Category             `json:"category,omitempty"`
	CreatedAt    time.Time             `json:"created_at"`
	UpdatedAt    time.Time             `json:"updated_at"`
}

var TransactionSort = SortSpec[Transaction]{
	Source: "transactions",
	Fields: map[string]SortKey[Transaction]{
		"txn_date":    {Column: "transactions.txn_date", Value: func(t Transaction) any { return t.TxnDate }},
		"created_at":  {Column: "transactions.created_at", Value: func(t Transaction) any { return t.CreatedAt }},
		"amount":      {Column: "transactions.amount", Value: func(t Transaction) any { return t.Amount }},
		"direction":   {Column: "transactions.direction", Value: func(t Transaction) any { return t.Direction }},
		"description": {Column: "transactions.description", Value: func(t Transaction) any { return t.Description }},
		"category":    {Column: "categories.name", Value: func(t Transaction) any { return t.Category.Name }},
		"account":     {Column: "accounts.name", Value: func(t Transaction) any { return t.Account.Name }},
	},
	ID:      SortKey[Transaction]{Column: "transactions.id", Value: func(t Transaction) any { return t.ID }},
	Default: "txn_date",
}

var TransferSort = SortSpec[Transfer]{
	Source: "transfers",
	Fields: map[string]SortKey[Transfer]{
		"created_at": {Column: "transfers.created_at", Value: func(t Transfer) any { return t.CreatedAt }},
		"amount":     {Column: "transfers.amount", Value: func(t Transfer) any { return t.Amount }},
		"notes":      {Column: "transfers.notes", Value: func(t Transfer) any { return t.Notes }},
		"txn_date":   {Column: "from_txn.txn_date", Value: func(t Transfer) any { return t.TransactionOutflow.TxnDate }},
		"from":       {Column: "from_accounts.name", Value: func(t Transfer) any { return t.TransactionOutflow.Account.Name }},
		"to":         {Column: "to_accounts.name", Value: func(t Transfer) any { return t.TransactionInflow.Account.Name }},
	},
	ID:      SortKey[Transfer]{Column: "transfers.id", Value: func(t Transfer) any { return t.ID }},
	Default: "created_at",
}

var TransactionTemplateSort = SortSpec[TransactionTemplate]{
	Source: "transaction_templates",
	// Active templates list first.
	Fixed: []SortKey[TransactionTemplate]{
		{Column: "NOT transaction_templates.is_active", Value: func(t TransactionTemplate) any { return !t.IsActive }},
	},
	Fields: map[string]SortKey[TransactionTemplate]{
		"name":        {Column: "transaction_templates.name", Value: func(t TransactionTemplate) any { return t.Name }},
		"amount":      {Column: "transaction_templates.amount", Value: func(t TransactionTemplate) any { return t.Amount }},
		"frequency":   {Column: "transaction_templates.frequency", Value: func(t TransactionTemplate) any { return t.Frequency }},
		"next_run_at": {Column: "transaction_templates.next_run_at", Value: func(t TransactionTemplate) any { return t.NextRunAt }},
		"created_at":  {Column: "transaction_templates.created_at", Value: func(t TransactionTemplate) any { return t.CreatedAt }},
		"account":     {Column: "accounts.name", Value: func(t TransactionTemplate) any { return t.Account.Name }},
		"to_account": {
			Column: "to_accounts.name",
			Value: func(t TransactionTemplate) any {
				if t.ToAccount == nil {
					return nil
				}
				return t.ToAccount.Name
			},
		},
		"category": {
			Column: "categories.name",
			Value: func(t TransactionTemplate) any {
				if t.Category == nil {
					return nil
				}
				return t.Category.Name
			},
		},
	},
	ID:      SortKey[TransactionTemplate]{Column: "transaction_templates.id", Value: func(t TransactionTemplate) any { return t.ID }},
	Default: "next_run_at",
}

type Category struct {
	ID             int64              `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID         *int64             `gorm:"index:idx_categories_user_class" json:"user_id"`
	Name           string             `gorm:"type:varchar(100);not null" json:"name"`
	DisplayName    string             `gorm:"type:varchar(100);not null" json:"display_name"`
	Classification string             `gorm:"not null;default:'expense';index:idx_categories_user_class" json:"classification"`
	Necessity      *CategoryNecessity `gorm:"type:category_necessity" json:"necessity"`
	ParentID       *int64             `gorm:"index" json:"parent_id,omitempty"`
	IsDefault      bool               `json:"is_default"`
	ImportID       *int64             `json:"import_id,omitempty"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
	DeletedAt      *time.Time         `json:"deleted_at"`
}

type CategoryGroup struct {
	ID             int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID         *int64    `gorm:"index:idx_categories_user_class" json:"user_id"`
	Name           string    `gorm:"type:varchar(100);not null" json:"name"`
	Classification string    `gorm:"not null" json:"classification"`
	Description    *string   `json:"description"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	Categories []Category `gorm:"many2many:category_group_members;joinForeignKey:group_id;joinReferences:category_id" json:"categories"`
}

type CategoryOrGroup struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	IsGroup        bool    `json:"is_group"`
	Classification string  `json:"classification"`
	CategoryIDs    []int64 `json:"category_ids"`
}

type DefaultCategoryDef struct {
	Name           string
	Classification string
	Children       []string
	Needs          []string
}

func (d DefaultCategoryDef) ChildNecessity(name string) *CategoryNecessity {
	if !slices.Contains(d.Needs, name) {
		return nil
	}
	n := CategoryNecessityNeed
	return &n
}

var DefaultCategories = []DefaultCategoryDef{
	{
		Name:           "(Uncategorized)",
		Classification: "uncategorized",
		Children:       []string{},
	},
	{
		Name:           "(Adjustment)",
		Classification: "adjustment",
		Children:       []string{},
	},
	{
		Name:           "Income",
		Classification: "income",
		Children:       []string{"Salary", "Food and transport", "Bonus", "Side hustle", "Refunds", "Other"},
	},
	{
		Name:           "Expense",
		Classification: "expense",
		Children: []string{
			"Car - transportation", "Car - general", "Health", "Hygiene", "Entertainment",
			"Fees", "Food", "Rent", "Utilities", "Ecommerce", "Tech", "Clothes", "Gifts", "Other",
		},
		Needs: []string{"Health", "Hygiene", "Food", "Rent", "Utilities"},
	},
}

func FindDefaultCategoryDef(classification string) (*DefaultCategoryDef, bool) {
	for i := range DefaultCategories {
		if DefaultCategories[i].Classification == classification {
			return &DefaultCategories[i], true
		}
	}
	return nil, false
}

type InsertResult struct {
	ID          int64
	IsDuplicate bool
	Transaction *Transaction
}

type TransactionBatchTotals struct {
	Count    int64           `json:"count"`
	Income   decimal.Decimal `json:"income"`
	Expenses decimal.Decimal `json:"expenses"`
}

type TemplateSummary struct {
	MonthlyExpense    decimal.Decimal `json:"monthly_expense"`
	MonthlyIncome     decimal.Decimal `json:"monthly_income"`
	ThisMonthExpense  decimal.Decimal `json:"this_month_expense"`
	ThisMonthIncome   decimal.Decimal `json:"this_month_income"`
	MonthlyTransfer   decimal.Decimal `json:"monthly_transfer"`
	ThisMonthTransfer decimal.Decimal `json:"this_month_transfer"`
	CurrentIncome     decimal.Decimal `json:"current_income"`
	CurrentExpense    decimal.Decimal `json:"current_expense"`
	ProjectedNet      decimal.Decimal `json:"projected_net"`
}

type TemplateSummaryQuery struct {
	Year  int `form:"year" validate:"omitempty,min=1900,max=3000"`
	Month int `form:"month" validate:"omitempty,min=1,max=12"`
}

type TemplateFlowTotal struct {
	TransactionType TransactionType
	Direction       TransactionDirection
	TemplateID      *int64
	Total           decimal.Decimal
}

type TransactionReq struct {
	AccountID      int64                `json:"account_id" validate:"required"`
	CategoryID     *int64               `json:"category_id,omitempty"`
	Direction      TransactionDirection `json:"direction" validate:"required"`
	Amount         decimal.Decimal      `json:"amount" validate:"required"`
	TxnDate        time.Time            `json:"txn_date" validate:"required"`
	Description    *string              `json:"description,omitempty"`
	IdempotencyKey *string              `json:"idempotency_key,omitempty"`
	TemplateID     *int64               `json:"-"`
}

type BulkTransactionReq struct {
	IDs         []int64               `json:"ids" validate:"required"`
	Action      BulkTransactionAction `json:"action" validate:"required,oneof=set_category set_description delete"`
	CategoryID  *int64                `json:"category_id,omitempty"`
	Description *string               `json:"description,omitempty"`
}

type BulkTransactionResult struct {
	Processed int64 `json:"processed"`
	Skipped   int64 `json:"skipped"`
}

type BulkInsertTransactionReq struct {
	AccountID int64              `json:"account_id" validate:"required"`
	TxnDate   time.Time          `json:"txn_date" validate:"required"`
	Rows      []BulkInsertRowReq `json:"rows" validate:"required,min=1,max=50,dive"`
}

type BulkInsertRowReq struct {
	CategoryID     *int64               `json:"category_id,omitempty"`
	Direction      TransactionDirection `json:"direction" validate:"required"`
	Amount         decimal.Decimal      `json:"amount" validate:"required"`
	Description    *string              `json:"description,omitempty"`
	IdempotencyKey *string              `json:"idempotency_key,omitempty"`
}

type TransferReq struct {
	SourceID       int64           `json:"source_id" validate:"required"`
	DestinationID  int64           `json:"destination_id" validate:"required"`
	Amount         decimal.Decimal `json:"amount" validate:"required"`
	Notes          *string         `json:"notes"`
	CreatedAt      time.Time       `json:"created_at"`
	IdempotencyKey *string         `json:"idempotency_key,omitempty"`
}

type TrRestoreReq struct {
	ID int64 `json:"id" validate:"required"`
}

type RenameTemplateReq struct {
	Name string `json:"name" validate:"required,max=100"`
}

type CategoryReq struct {
	DisplayName    string             `json:"display_name" validate:"required,max=100"`
	Classification string             `json:"classification" validate:"required"`
	Necessity      *CategoryNecessity `json:"necessity" validate:"omitempty,oneof=need want"`
}

type CategoryGroupReq struct {
	Name               string      `json:"name" validate:"required,max=100"`
	Classification     string      `json:"classification" validate:"required"`
	Description        *string     `json:"description"`
	SelectedCategories interface{} `json:"selected_categories" validate:"required"`
}

type UpdateTransferReq struct {
	Amount    decimal.Decimal `json:"amount" validate:"required"`
	Notes     *string         `json:"notes"`
	CreatedAt time.Time       `json:"created_at" validate:"required"`
}

type TemplateTimezoneUpdate struct {
	ID         int64
	NextRunAt  time.Time
	DayOfMonth int
}

type TransactionTemplateReq struct {
	Name         string                `json:"name" validate:"required,max=100"`
	TemplateType string                `json:"template_type" validate:"required"`
	ScheduleType TemplateScheduleType  `json:"schedule_type" validate:"required,oneof=recurring once"`
	AccountID    int64                 `json:"account_id" validate:"required"`
	ToAccountID  *int64                `json:"to_account_id,omitempty"`
	CategoryID   *int64                `json:"category_id,omitempty"`
	Direction    *TransactionDirection `json:"direction,omitempty"`
	Amount       decimal.Decimal       `json:"amount" validate:"required"`
	Frequency    string                `json:"frequency" validate:"required"`
	NextRunAt    time.Time             `json:"next_run_at" validate:"required"`
	EndDate      *time.Time            `json:"end_date"`
	MaxRuns      *int                  `json:"max_runs"`
	IsActive     bool                  `json:"is_active" validate:"required"`
}
