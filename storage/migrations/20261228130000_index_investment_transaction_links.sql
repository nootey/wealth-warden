-- +goose Up
-- +goose StatementBegin
-- Both columns are ON DELETE SET NULL, so without an index each deleted transaction scans the table.
CREATE INDEX idx_inv_trades_transaction ON investment_trades(transaction_id)
    WHERE transaction_id IS NOT NULL;
CREATE INDEX idx_inv_income_linked_transaction ON investment_income(linked_transaction_id)
    WHERE linked_transaction_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_inv_income_linked_transaction;
DROP INDEX IF EXISTS idx_inv_trades_transaction;
-- +goose StatementEnd
