package models

import "time"

const (
	FeatureAllowSignups      = "allow_signups"
	FeatureReceiptScanning   = "receipt_scanning"
	FeatureVehicleValuations = "vehicle_valuations"
)

type FeatureFlagMode string

const (
	FeatureFlagOff   FeatureFlagMode = "off"
	FeatureFlagOn    FeatureFlagMode = "on"
	FeatureFlagUsers FeatureFlagMode = "users"
)

type FeatureFlag struct {
	Key         string          `gorm:"primaryKey" json:"key"`
	Description string          `json:"description"`
	Mode        FeatureFlagMode `json:"mode"`
	Users       []UserLookup    `gorm:"-" json:"users"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type FeatureFlagUser struct {
	FlagKey string `gorm:"primaryKey"`
	UserID  int64  `gorm:"primaryKey"`
}

type FeatureFlagUserRow struct {
	FlagKey string
	ID      int64
	Email   string
}

type FeatureFlagReq struct {
	Mode    FeatureFlagMode `json:"mode" validate:"required,oneof=off on users"`
	UserIDs []int64         `json:"user_ids" validate:"max=1000"`
}
