package models

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/shopspring/decimal"
)

type ReceiptScanStatus string

const (
	ReceiptScanQueued     ReceiptScanStatus = "queued"
	ReceiptScanProcessing ReceiptScanStatus = "processing"
	ReceiptScanWaiting    ReceiptScanStatus = "waiting"
	ReceiptScanConfirmed  ReceiptScanStatus = "confirmed"
	ReceiptScanRejected   ReceiptScanStatus = "rejected"
	ReceiptScanFailed     ReceiptScanStatus = "failed"
)

type ReceiptScan struct {
	ID             int64             `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID         int64             `gorm:"not null" json:"user_id"`
	Status         ReceiptScanStatus `gorm:"not null" json:"status"`
	PhotoName      string            `json:"-"`
	PhotoType      string            `json:"-"`
	IdempotencyKey string            `json:"-"`
	Categories     json.RawMessage   `gorm:"type:jsonb" json:"-"`
	ProviderJobID  *string           `gorm:"column:provider_job_id" json:"provider_job_id"`
	StartedAt      time.Time         `json:"started_at"`
	ResultStatus   *string           `json:"result_status"`
	Result         json.RawMessage   `gorm:"type:jsonb" json:"result,omitempty"`
	Error          *string           `json:"error"`
	Shop           *string           `json:"shop"`
	ShopKey        *string           `json:"-"`
	ReceiptDate    *time.Time        `gorm:"type:date" json:"receipt_date"`
	Amount         *decimal.Decimal  `gorm:"type:decimal(19,4)" json:"amount"`
	Currency       *string           `gorm:"type:char(3)" json:"currency"`
	CategoryID     *int64            `json:"category_id"`
	TransactionID  *int64            `json:"transaction_id"`
	AutoConfirmed  bool              `json:"auto_confirmed"`
	ConfirmedAt    *time.Time        `json:"confirmed_at"`
	PhotoRemovedAt *time.Time        `json:"photo_removed_at"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`

	Items []ReceiptScanItem `gorm:"foreignKey:ScanID" json:"items,omitempty"`
}

// TransactionIDs needs the items to be loaded. Merged items share one transaction.
func (s ReceiptScan) TransactionIDs() []int64 {
	var ids []int64
	if s.TransactionID != nil {
		ids = append(ids, *s.TransactionID)
	}
	for _, item := range s.Items {
		if item.TransactionID != nil && !slices.Contains(ids, *item.TransactionID) {
			ids = append(ids, *item.TransactionID)
		}
	}
	return ids
}

type ReceiptScanItem struct {
	ID            int64           `gorm:"primaryKey;autoIncrement" json:"id"`
	ScanID        int64           `gorm:"not null" json:"-"`
	Position      int             `json:"-"`
	Name          string          `json:"name"`
	NameKey       string          `json:"-"`
	Amount        decimal.Decimal `gorm:"type:decimal(19,4)" json:"amount"`
	CategoryID    *int64          `json:"category_id"`
	TransactionID *int64          `json:"transaction_id"`
}

type KnownReceiptItem struct {
	NameKey    string
	CategoryID int64
}

var ReceiptScanSort = SortSpec[ReceiptScan]{
	Fields: map[string]SortKey[ReceiptScan]{
		"created_at": {Column: "receipt_scans.created_at", Value: func(s ReceiptScan) any { return s.CreatedAt }},
	},
	ID:      SortKey[ReceiptScan]{Column: "receipt_scans.id", Value: func(s ReceiptScan) any { return s.ID }},
	Default: "created_at",
}

type ReceiptScanConfirmReq struct {
	AccountID   int64           `json:"account_id" validate:"required"`
	Shop        string          `json:"shop" validate:"max=255"`
	ReceiptDate string          `json:"receipt_date" validate:"required,datetime=2006-01-02"`
	Amount      decimal.Decimal `json:"amount" validate:"required"`
	Currency    string          `json:"currency" validate:"required,len=3"`
	CategoryID  *int64          `json:"category_id"`
	// One transaction for the whole amount if empty.
	Transactions []ReceiptScanTxnReq `json:"transactions" validate:"max=200,dive"`
}

type ReceiptScanTxnReq struct {
	ItemIDs    []int64         `json:"item_ids"` // the printed lines in this transaction, none if the user added it
	Name       string          `json:"name" validate:"required,max=255"`
	Amount     decimal.Decimal `json:"amount" validate:"required"`
	CategoryID *int64          `json:"category_id"`
}
