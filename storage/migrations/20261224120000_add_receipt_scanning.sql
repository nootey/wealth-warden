-- +goose Up
-- +goose StatementBegin
ALTER TABLE settings_general
    ADD COLUMN invoicr_url TEXT NULL;

-- The account has no foreign key: truncating or purging accounts must never cascade into user settings.
ALTER TABLE settings_user
    ADD COLUMN receipt_scan_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN receipt_scan_api_key TEXT NULL,
    ADD COLUMN receipt_scan_account_id BIGINT NULL,
    ADD COLUMN receipt_scan_auto_confirm BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TYPE receipt_scan_status AS ENUM ('queued', 'processing', 'waiting', 'confirmed', 'rejected', 'failed');

CREATE TABLE receipt_scans (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    status receipt_scan_status NOT NULL DEFAULT 'queued',

    photo_name TEXT NOT NULL,
    photo_type VARCHAR(50) NOT NULL,

    -- One value per attempt. The categories are kept because invoicr rejects a repeated key with a changed request.
    idempotency_key VARCHAR(64) NOT NULL,
    categories JSONB NOT NULL DEFAULT '[]',
    invoicr_job_id TEXT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    result_status VARCHAR(30) NULL,
    result JSONB NULL,
    error TEXT NULL,

    shop VARCHAR(255) NULL,
    shop_key VARCHAR(255) NULL,
    receipt_date DATE NULL,
    amount NUMERIC(19,4) NULL,
    currency CHAR(3) NULL,
    category_id BIGINT NULL,

    transaction_id BIGINT NULL,
    auto_confirmed BOOLEAN NOT NULL DEFAULT FALSE,
    confirmed_at TIMESTAMPTZ NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT fk_receipt_scans_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_receipt_scans_category FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE SET NULL,
    CONSTRAINT fk_receipt_scans_transaction FOREIGN KEY (transaction_id) REFERENCES transactions(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX idx_receipt_scans_idempotency ON receipt_scans (idempotency_key);
CREATE UNIQUE INDEX idx_receipt_scans_transaction ON receipt_scans (transaction_id) WHERE transaction_id IS NOT NULL;
CREATE INDEX idx_receipt_scans_user_created ON receipt_scans (user_id, created_at DESC, id DESC);
CREATE INDEX idx_receipt_scans_user_shop ON receipt_scans (user_id, shop_key, confirmed_at DESC) WHERE status = 'confirmed';

CREATE TRIGGER set_receipt_scans_updated_at
    BEFORE UPDATE ON receipt_scans
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS receipt_scans;
DROP TYPE IF EXISTS receipt_scan_status;

ALTER TABLE settings_user
    DROP COLUMN IF EXISTS receipt_scan_enabled,
    DROP COLUMN IF EXISTS receipt_scan_api_key,
    DROP COLUMN IF EXISTS receipt_scan_account_id,
    DROP COLUMN IF EXISTS receipt_scan_auto_confirm;

ALTER TABLE settings_general
    DROP COLUMN IF EXISTS invoicr_url;
-- +goose StatementEnd
