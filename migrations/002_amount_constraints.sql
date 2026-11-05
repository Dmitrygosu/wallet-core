-- +goose Up
-- Defence in depth: even if application code regresses, the database refuses
-- negative balances and zero/negative transaction amounts.
ALTER TABLE wallets
    ADD CONSTRAINT wallets_amount_non_negative CHECK (amount >= 0);
ALTER TABLE transactions
    ADD CONSTRAINT transactions_amount_positive CHECK (amount > 0);

-- +goose Down
ALTER TABLE transactions DROP CONSTRAINT IF EXISTS transactions_amount_positive;
ALTER TABLE wallets DROP CONSTRAINT IF EXISTS wallets_amount_non_negative;
