-- +goose Up
-- +goose StatementBegin
-- One row per printed line. Merged lines point to the same transaction, and name_key keeps the printed
-- name, so the next receipt finds the category even if the user renamed or merged the item.
CREATE TABLE receipt_scan_items (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    scan_id BIGINT NOT NULL,
    position INT NOT NULL,
    name VARCHAR(255) NOT NULL,
    name_key VARCHAR(255) NOT NULL,
    amount NUMERIC(19,4) NOT NULL,
    category_id BIGINT NULL,
    transaction_id BIGINT NULL,

    CONSTRAINT fk_receipt_scan_items_scan FOREIGN KEY (scan_id) REFERENCES receipt_scans(id) ON DELETE CASCADE,
    CONSTRAINT fk_receipt_scan_items_category FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE SET NULL,
    CONSTRAINT fk_receipt_scan_items_transaction FOREIGN KEY (transaction_id) REFERENCES transactions(id) ON DELETE SET NULL
);

CREATE INDEX idx_receipt_scan_items_scan ON receipt_scan_items (scan_id, position);
CREATE INDEX idx_receipt_scan_items_name_key ON receipt_scan_items (name_key) WHERE transaction_id IS NOT NULL;
CREATE INDEX idx_receipt_scan_items_transaction ON receipt_scan_items (transaction_id) WHERE transaction_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS receipt_scan_items;
-- +goose StatementEnd
