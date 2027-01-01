package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"wealth-warden/pkg/webhook"

	"github.com/go-playground/validator/v10"
)

func ValidateConfig(cfg *Config) error {
	validate := validator.New()

	if err := validate.Struct(cfg); err != nil {
		return err
	}

	if cfg.Release && cfg.Redis.Password == "" {
		return errors.New("release mode requires a redis password")
	}

	if cfg.EncryptionKey != "" {
		if key, err := base64.StdEncoding.DecodeString(cfg.EncryptionKey); err != nil || len(key) != 32 {
			return errors.New("encryption_key must be 32 bytes in base64 (openssl rand -base64 32)")
		}
	}

	if cfg.ReceiptScanningWebhookSecret != "" {
		if _, err := webhook.ParseSecret(cfg.ReceiptScanningWebhookSecret); err != nil {
			return fmt.Errorf("receipt_scanning_webhook_secret: %w", err)
		}
	}

	if cfg.VehicleValuationsWebhookSecret != "" {
		if _, err := webhook.ParseSecret(cfg.VehicleValuationsWebhookSecret); err != nil {
			return fmt.Errorf("vehicle_valuations_webhook_secret: %w", err)
		}
	}

	return nil
}
