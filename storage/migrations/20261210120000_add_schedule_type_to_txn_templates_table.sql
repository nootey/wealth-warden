-- +goose Up
-- +goose StatementBegin
CREATE TYPE schedule_type_enum AS ENUM ('recurring', 'once');

ALTER TABLE transaction_templates
    ADD COLUMN schedule_type schedule_type_enum NOT NULL DEFAULT 'recurring';

UPDATE transaction_templates SET schedule_type = 'once' WHERE max_runs = 1;

ALTER TABLE transaction_templates
    ADD CONSTRAINT chk_ttpl_once_runs_once CHECK (schedule_type = 'recurring' OR max_runs = 1);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE transaction_templates
    DROP CONSTRAINT IF EXISTS chk_ttpl_once_runs_once,
    DROP COLUMN IF EXISTS schedule_type;

DROP TYPE IF EXISTS schedule_type_enum;
-- +goose StatementEnd
