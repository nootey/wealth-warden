-- +goose Up
-- +goose StatementBegin
ALTER TABLE settings_user
    ADD COLUMN receipt_scan_retention_days INT NOT NULL DEFAULT 14,
    ADD CONSTRAINT chk_settings_user_receipt_scan_retention CHECK (receipt_scan_retention_days BETWEEN 0 AND 3650);

ALTER TABLE receipt_scans
    ADD COLUMN photo_removed_at TIMESTAMPTZ NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE receipt_scans
    DROP COLUMN IF EXISTS photo_removed_at;

ALTER TABLE settings_user
    DROP COLUMN IF EXISTS receipt_scan_retention_days;
-- +goose StatementEnd
