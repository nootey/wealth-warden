-- +goose Up
-- +goose StatementBegin
INSERT INTO feature_flags (key, description, mode)
VALUES ('vehicle_valuations', 'Update the value of vehicles from market prices every day. Each user also needs an API key for the provider.', 'off')
ON CONFLICT (key) DO UPDATE SET description = EXCLUDED.description;

ALTER TABLE settings_general
    ADD COLUMN vehicle_valuation_provider VARCHAR(50) NOT NULL DEFAULT 'car-price-estimator',
    ADD COLUMN vehicle_valuation_provider_url TEXT NULL,
    ADD CONSTRAINT chk_settings_general_vehicle_valuation_provider CHECK (vehicle_valuation_provider IN ('car-price-estimator'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE settings_general
    DROP COLUMN vehicle_valuation_provider,
    DROP COLUMN vehicle_valuation_provider_url;

DELETE FROM feature_flags WHERE key = 'vehicle_valuations';
-- +goose StatementEnd
