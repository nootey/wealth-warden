-- +goose Up
-- +goose StatementBegin
ALTER TABLE settings_user
    ADD COLUMN vehicle_valuation_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN vehicle_valuation_api_key TEXT NULL,
    ADD COLUMN vehicle_valuation_deduction_pct NUMERIC(5,2) NOT NULL DEFAULT 5,
    ADD CONSTRAINT chk_settings_user_vehicle_valuation_deduction CHECK (vehicle_valuation_deduction_pct BETWEEN 0 AND 90);

CREATE TABLE vehicles (
    account_id BIGINT PRIMARY KEY,
    make VARCHAR(60) NULL,
    model VARCHAR(60) NULL,
    year INT NULL,
    km INT NULL,
    fuel VARCHAR(20) NOT NULL DEFAULT 'any',
    gearbox VARCHAR(20) NOT NULL DEFAULT 'any',
    hp INT NULL,
    notes TEXT NULL,
    price_sync_disabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT fk_vehicles_account FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE,
    CONSTRAINT chk_vehicles_price_sync CHECK (
        price_sync_disabled OR (make IS NOT NULL AND model IS NOT NULL AND year IS NOT NULL AND km IS NOT NULL)
    )
);

CREATE TRIGGER set_vehicles_updated_at
    BEFORE UPDATE ON vehicles
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TYPE vehicle_valuation_status AS ENUM ('queued', 'processing', 'done', 'failed');

CREATE TABLE vehicle_valuations (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    account_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    status vehicle_valuation_status NOT NULL DEFAULT 'queued',

    -- The details are kept because the provider can reject a repeated key with a changed request.
    idempotency_key VARCHAR(64) NOT NULL,
    details JSONB NOT NULL,
    provider_job_id TEXT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    error TEXT NULL,

    market_price NUMERIC(19,4) NULL,
    deduction_pct NUMERIC(5,2) NULL,
    price NUMERIC(19,4) NULL,
    confidence VARCHAR(20) NULL,
    transaction_id BIGINT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT fk_vehicle_valuations_account FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE,
    CONSTRAINT fk_vehicle_valuations_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_vehicle_valuations_transaction FOREIGN KEY (transaction_id) REFERENCES transactions(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX idx_vehicle_valuations_idempotency ON vehicle_valuations (idempotency_key);
CREATE UNIQUE INDEX idx_vehicle_valuations_active ON vehicle_valuations (account_id) WHERE status IN ('queued', 'processing');
CREATE INDEX idx_vehicle_valuations_account ON vehicle_valuations (account_id, id DESC);
CREATE INDEX idx_vehicle_valuations_job ON vehicle_valuations (provider_job_id) WHERE provider_job_id IS NOT NULL;
CREATE INDEX idx_vehicle_valuations_transaction ON vehicle_valuations (transaction_id) WHERE transaction_id IS NOT NULL;

CREATE TRIGGER set_vehicle_valuations_updated_at
    BEFORE UPDATE ON vehicle_valuations
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS vehicle_valuations;
DROP TYPE IF EXISTS vehicle_valuation_status;
DROP TABLE IF EXISTS vehicles;

ALTER TABLE settings_user
    DROP COLUMN IF EXISTS vehicle_valuation_enabled,
    DROP COLUMN IF EXISTS vehicle_valuation_api_key,
    DROP COLUMN IF EXISTS vehicle_valuation_deduction_pct;
-- +goose StatementEnd
