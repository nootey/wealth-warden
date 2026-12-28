-- +goose Up
-- +goose StatementBegin
CREATE TABLE feature_flags (
    key VARCHAR(100) PRIMARY KEY,
    description TEXT NOT NULL DEFAULT '',
    mode VARCHAR(10) NOT NULL DEFAULT 'off',
    created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_feature_flags_mode CHECK (mode IN ('off', 'on', 'users'))
);

CREATE TRIGGER set_feature_flags_updated_at
    BEFORE UPDATE ON feature_flags
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE feature_flag_users (
    flag_key VARCHAR(100) NOT NULL,
    user_id BIGINT NOT NULL,

    PRIMARY KEY (flag_key, user_id),
    CONSTRAINT fk_feature_flag_users_flag FOREIGN KEY (flag_key) REFERENCES feature_flags(key) ON DELETE CASCADE,
    CONSTRAINT fk_feature_flag_users_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX idx_feature_flag_users_user_id ON feature_flag_users(user_id);

INSERT INTO feature_flags (key, description, mode) VALUES
    (
        'allow_signups',
        'New visitors can create an account. A visitor has no user ID yet, so "Chosen users" works like "Off" here.',
        COALESCE((SELECT CASE WHEN allow_signups THEN 'on' ELSE 'off' END FROM settings_general LIMIT 1), 'on')
    );

ALTER TABLE settings_general DROP COLUMN allow_signups;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE settings_general ADD COLUMN allow_signups BOOLEAN NOT NULL DEFAULT TRUE;
UPDATE settings_general
SET allow_signups = COALESCE((SELECT mode = 'on' FROM feature_flags WHERE key = 'allow_signups'), TRUE);

DROP TABLE IF EXISTS feature_flag_users;
DROP TRIGGER IF EXISTS set_feature_flags_updated_at ON feature_flags;
DROP TABLE IF EXISTS feature_flags;
-- +goose StatementEnd
