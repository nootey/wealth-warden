package models

import (
	"time"

	"github.com/shopspring/decimal"
)

type ReceiptScanningProvider string

const ReceiptScanningProviderInvoicr ReceiptScanningProvider = "invoicr"

type VehicleValuationProvider string

const VehicleValuationProviderCarPriceEstimator VehicleValuationProvider = "car-price-estimator"

type SettingsGeneral struct {
	ID                          int64                    `gorm:"primaryKey" json:"id"`
	SupportEmail                *string                  `gorm:"column:support_email" json:"support_email"`
	DefaultLocale               string                   `gorm:"column:default_locale" json:"default_locale"`
	DefaultTZ                   string                   `gorm:"column:default_timezone" json:"default_timezone"`
	MaxUserAccounts             int                      `gorm:"column:max_accounts_per_user" json:"max_user_accounts"`
	ReceiptScanningProvider     ReceiptScanningProvider  `gorm:"column:receipt_scanning_provider" json:"receipt_scanning_provider"`
	ReceiptScanningProviderURL  *string                  `gorm:"column:receipt_scanning_provider_url" json:"receipt_scanning_provider_url"`
	VehicleValuationProvider    VehicleValuationProvider `gorm:"column:vehicle_valuation_provider" json:"vehicle_valuation_provider"`
	VehicleValuationProviderURL *string                  `gorm:"column:vehicle_valuation_provider_url" json:"vehicle_valuation_provider_url"`
	CreatedAt                   time.Time                `gorm:"column:created_at" json:"created_at"`
	UpdatedAt                   time.Time                `gorm:"column:updated_at" json:"updated_at"`
}

func (SettingsGeneral) TableName() string {
	return "settings_general"
}

type SettingsUser struct {
	UserID                       int64           `gorm:"column:user_id;primaryKey" json:"id"`
	Theme                        string          `gorm:"column:theme" json:"theme"`
	Accent                       *string         `gorm:"column:accent" json:"accent"`
	Language                     string          `gorm:"column:language" json:"language"`
	Timezone                     string          `gorm:"column:timezone" json:"timezone"`
	DefaultCurrency              string          `gorm:"column:default_currency" json:"default_currency"`
	DefaultSheetSeparator        string          `gorm:"column:default_sheet_separator" json:"default_sheet_separator"`
	ReceiptScanEnabled           bool            `gorm:"column:receipt_scan_enabled" json:"receipt_scan_enabled"`
	ReceiptScanAPIKey            *string         `gorm:"column:receipt_scan_api_key" json:"-"` // encrypted
	ReceiptScanAccountID         *int64          `gorm:"column:receipt_scan_account_id" json:"-"`
	ReceiptScanAutoConf          bool            `gorm:"column:receipt_scan_auto_confirm" json:"-"`
	ReceiptScanRetention         int             `gorm:"column:receipt_scan_retention_days;default:14" json:"-"` // 0 keeps the photos
	VehicleValuationEnabled      bool            `gorm:"column:vehicle_valuation_enabled" json:"-"`
	VehicleValuationAPIKey       *string         `gorm:"column:vehicle_valuation_api_key" json:"-"` // encrypted
	VehicleValuationDeductionPct decimal.Decimal `gorm:"column:vehicle_valuation_deduction_pct;default:5" json:"-"`
	CreatedAt                    time.Time       `gorm:"column:created_at" json:"created_at"`
	UpdatedAt                    time.Time       `gorm:"column:updated_at" json:"updated_at"`
}

func (SettingsUser) TableName() string {
	return "settings_user"
}

type TimezoneInfo struct {
	Value       string `json:"value"`       // e.g., "America/New_York"
	Label       string `json:"label"`       // e.g., "(UTC-05:00) America/New_York"
	Offset      int    `json:"offset"`      // Offset in seconds
	DisplayName string `json:"displayName"` // Human-readable name
}

type CurrencyInfo struct {
	Value string `json:"value"` // ISO 4217 code, e.g., "EUR"
	Label string `json:"label"` // e.g., "EUR - Euro"
}

type GeneralSettingsReq struct {
	SupportEmail    string `json:"support_email" validate:"omitempty,email,max=255"`
	DefaultLocale   string `json:"default_locale" validate:"required,max=20"`
	DefaultTZ       string `json:"default_timezone" validate:"required,timezone"`
	MaxUserAccounts int    `json:"max_user_accounts" validate:"min=1,max=32767"`
}

type PreferenceSettingsReq struct {
	Theme                 string  `json:"theme"`
	Accent                *string `json:"accent" validate:"omitempty,oneof=babyblue blurple amber green"`
	Language              string  `json:"language"`
	Timezone              string  `json:"timezone"`
	DefaultCurrency       string  `json:"default_currency"`
	DefaultSheetSeparator string  `json:"default_sheet_separator"`
}

type ReceiptScanSettings struct {
	Available     bool   `json:"available"` // the server has an encryption key and a webhook secret
	URLSet        bool   `json:"url_set"`
	Enabled       bool   `json:"enabled"`
	HasAPIKey     bool   `json:"has_api_key"`
	AccountID     *int64 `json:"account_id"`
	AutoConfirm   bool   `json:"auto_confirm"`
	RetentionDays int    `json:"retention_days"`
}

type ReceiptScanSettingsReq struct {
	Enabled       bool    `json:"enabled"`
	APIKey        *string `json:"api_key" validate:"omitempty,max=500"` // nil keeps the saved key, an empty one removes it
	AccountID     *int64  `json:"account_id"`
	AutoConfirm   bool    `json:"auto_confirm"`
	RetentionDays int     `json:"retention_days" validate:"min=0,max=3650"` // 0 keeps the photos
}

type ReceiptScanProviderReq struct {
	Provider ReceiptScanningProvider `json:"provider" validate:"required,oneof=invoicr"`
	URL      string                  `json:"url" validate:"max=500"`
}

type ReceiptScanTestReq struct {
	APIKey *string `json:"api_key" validate:"omitempty,max=500"` // nil tests the saved key
}

type VehicleValuationSettings struct {
	Available    bool            `json:"available"` // the server has an encryption key and a webhook secret
	URLSet       bool            `json:"url_set"`
	Enabled      bool            `json:"enabled"`
	HasAPIKey    bool            `json:"has_api_key"`
	DeductionPct decimal.Decimal `json:"deduction_pct"`
}

type VehicleValuationSettingsReq struct {
	Enabled      bool             `json:"enabled"`
	APIKey       *string          `json:"api_key" validate:"omitempty,max=500"` // nil keeps the saved key, an empty one removes it
	DeductionPct *decimal.Decimal `json:"deduction_pct" validate:"required"`
}

type VehicleValuationProviderReq struct {
	Provider VehicleValuationProvider `json:"provider" validate:"required,oneof=car-price-estimator"`
	URL      string                   `json:"url" validate:"max=500"`
}

type VehicleValuationTestReq struct {
	APIKey *string `json:"api_key" validate:"omitempty,max=500"` // nil tests the saved key
}

type CompleteSetupReq struct {
	DefaultCurrency string `json:"default_currency" validate:"required"`
	Timezone        string `json:"timezone" validate:"required"`
	Language        string `json:"language" validate:"required"`
	Theme           string `json:"theme" validate:"required"`
	Accent          string `json:"accent" validate:"omitempty,oneof=babyblue blurple amber green"`
}

type ProfileSettingsReq struct {
	DisplayName          string  `json:"display_name" validate:"required,max=255"`
	Email                string  `json:"email" validate:"required,email,max=255"`
	EmailUpdated         bool    `json:"email_updated"`
	Password             *string `json:"password"`
	PasswordConfirmation *string `json:"password_confirmation"`
}
