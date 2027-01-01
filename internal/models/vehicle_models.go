package models

import (
	"encoding/json"
	"time"

	"github.com/shopspring/decimal"
)

// Only cars have a provider for their price.
const (
	VehicleAccountType    = "vehicle"
	VehicleAccountSubtype = "car"
)

type Vehicle struct {
	AccountID int64   `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Make      *string `json:"make"`
	Model     *string `json:"model"`
	Year      *int    `json:"year"`
	Km        *int    `json:"km"`
	Fuel      string  `json:"fuel"`
	Gearbox   string  `json:"gearbox"`
	HP        *int    `gorm:"column:hp" json:"hp"`
	Notes     *string `json:"notes"`
	// Always true while a required detail is missing.
	PriceSyncDisabled bool              `json:"price_sync_disabled"`
	LastValuation     *VehicleValuation `gorm:"-" json:"last_valuation"`
	CreatedAt         time.Time         `json:"-"`
	UpdatedAt         time.Time         `json:"-"`
}

func (v Vehicle) HasRequiredDetails() bool {
	return v.Make != nil && v.Model != nil && v.Year != nil && v.Km != nil
}

type VehicleToSync struct {
	Vehicle
	UserID int64
}

type VehicleReq struct {
	Make              string `json:"make" validate:"max=60"`
	Model             string `json:"model" validate:"max=60"`
	Year              *int   `json:"year" validate:"omitempty,min=1900"`
	Km                *int   `json:"km" validate:"omitempty,min=0,max=2000000"`
	Fuel              string `json:"fuel" validate:"required,oneof=any petrol diesel electric hybrid"`
	Gearbox           string `json:"gearbox" validate:"required,oneof=any manual automatic"`
	HP                *int   `json:"hp" validate:"omitempty,min=1,max=2500"`
	Notes             string `json:"notes" validate:"max=1000"`
	PriceSyncDisabled bool   `json:"price_sync_disabled"`
}

type VehicleValuationStatus string

const (
	VehicleValuationQueued     VehicleValuationStatus = "queued"
	VehicleValuationProcessing VehicleValuationStatus = "processing"
	VehicleValuationDone       VehicleValuationStatus = "done"
	VehicleValuationFailed     VehicleValuationStatus = "failed"
)

func (s VehicleValuationStatus) IsActive() bool {
	return s == VehicleValuationQueued || s == VehicleValuationProcessing
}

type VehicleValuation struct {
	ID             int64                  `gorm:"primaryKey;autoIncrement" json:"id"`
	AccountID      int64                  `json:"account_id"`
	UserID         int64                  `json:"-"`
	Status         VehicleValuationStatus `json:"status"`
	IdempotencyKey string                 `json:"-"`
	Details        json.RawMessage        `gorm:"type:jsonb" json:"-"`
	ProviderJobID  *string                `json:"-"`
	StartedAt      time.Time              `json:"started_at"`
	Error          *string                `json:"error"`
	MarketPrice    *decimal.Decimal       `json:"market_price"`
	DeductionPct   *decimal.Decimal       `json:"deduction_pct"`
	Price          *decimal.Decimal       `json:"price"`
	Confidence     *string                `json:"confidence"`
	TransactionID  *int64                 `json:"-"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
}
