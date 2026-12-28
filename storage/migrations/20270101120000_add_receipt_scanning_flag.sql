-- +goose Up
-- +goose StatementBegin
INSERT INTO feature_flags (key, description, mode)
VALUES ('receipt_scanning', 'Create transactions from photos of receipts. Each user also needs an API key for the provider.', 'off')
ON CONFLICT (key) DO UPDATE SET description = EXCLUDED.description;

ALTER TABLE settings_general
    ADD COLUMN receipt_scanning_provider VARCHAR(50) NOT NULL DEFAULT 'invoicr',
    ADD COLUMN receipt_scanning_provider_url TEXT NULL,
    ADD CONSTRAINT chk_settings_general_receipt_scanning_provider CHECK (receipt_scanning_provider IN ('invoicr'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE settings_general
    DROP COLUMN receipt_scanning_provider,
    DROP COLUMN receipt_scanning_provider_url;

DELETE FROM feature_flags WHERE key = 'receipt_scanning';
-- +goose StatementEnd
