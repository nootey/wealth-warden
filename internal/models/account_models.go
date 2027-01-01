package models

import (
	"time"

	"github.com/shopspring/decimal"
)

type Account struct {
	ID                int64            `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID            int64            `gorm:"not null;index:idx_accounts_user" json:"user_id"`
	Name              string           `gorm:"type:varchar(150);not null" json:"name"`
	AccountTypeID     int64            `gorm:"not null" json:"account_type_id" validate:"required"`
	AccountType       AccountType      `json:"account_type"`
	Balance           AccountBalance   `gorm:"-" json:"balance"`
	Currency          string           `gorm:"type:char(3);not null;default:'EUR'" json:"currency"`
	IsActive          bool             `gorm:"type:boolean;not null;default:true" json:"is_active"`
	IsDefault         bool             `gorm:"type:boolean;not null;default:false" json:"is_default"`
	IncludeInNetWorth bool             `gorm:"type:boolean;not null;default:true" json:"include_in_net_worth"`
	CreditLimit       *decimal.Decimal `gorm:"type:decimal(19,4)" json:"credit_limit,omitempty"`
	ImportID          *int64           `json:"import_id,omitempty"`
	ExpectedBalance   decimal.Decimal  `gorm:"type:decimal(19,4);not null;default:0" json:"expected_balance"`
	BalanceProjection string           `gorm:"not null;enum(fixed,multiplier,percentage)" json:"balance_projection"`
	OpenedAt          time.Time        `gorm:"not null" json:"opened_at"`
	UpdatedAt         time.Time        `gorm:"autoUpdateTime" json:"updated_at"`
	ClosedAt          *time.Time       `gorm:"column:closed_at;index" json:"closed_at"`
	Vehicle           *Vehicle         `gorm:"-" json:"vehicle,omitempty"`
}

var AccountSort = SortSpec[Account]{
	Fields: map[string]SortKey[Account]{
		"name":      {Column: "accounts.name", Value: func(a Account) any { return a.Name }},
		"opened_at": {Column: "accounts.opened_at", Value: func(a Account) any { return a.OpenedAt }},
	},
	ID:      SortKey[Account]{Column: "accounts.id", Value: func(a Account) any { return a.ID }},
	Default: "opened_at",
}

type AccountWithOpening struct {
	Account
	StartBalance decimal.Decimal `json:"start_balance"`
}

type AccountType struct {
	ID             int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Type           string    `gorm:"type:varchar(150);not null" json:"type" validate:"required"`
	Subtype        string    `gorm:"column:sub_type;type:varchar(100)" json:"sub_type" validate:"required"`
	Classification string    `gorm:"type:varchar(20)" json:"classification" validate:"required"`
	CreatedAt      time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt      time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (t AccountType) IsCar() bool {
	return t.Type == VehicleAccountType && t.Subtype == VehicleAccountSubtype
}

type AccountReq struct {
	Name              string           `json:"name" validate:"required,max=100"`
	AccountTypeID     int64            `json:"account_type_id" validate:"required"`
	Type              string           `json:"type" validate:"required"`
	Subtype           string           `json:"sub_type" validate:"required"`
	Classification    string           `json:"classification" validate:"required"`
	Balance           *decimal.Decimal `json:"balance"`
	CreditLimit       *decimal.Decimal `json:"credit_limit"`
	IncludeInNetWorth *bool            `json:"include_in_net_worth"`
	OpenedAt          time.Time        `json:"opened_at"`
	Vehicle           *VehicleReq      `json:"vehicle"` // nil keeps the saved details
}

type AccountProjectionReq struct {
	ExpectedBalance   decimal.Decimal `json:"expected_balance" validate:"required"`
	BalanceProjection string          `json:"balance_projection" validate:"required"`
}

type AccountLookup struct {
	ID       int64      `json:"id"`
	Name     string     `json:"name"`
	Currency string     `json:"currency"`
	ClosedAt *time.Time `json:"closed_at"`
}
