-- +goose Up
-- Who initiated an operation and the client's Idempotency-Key for it. A key is
-- unique per initiator, so a retried request can never be applied twice.
ALTER TABLE transactions ADD COLUMN initiator_id UUID;
ALTER TABLE transactions ADD COLUMN idempotency_key TEXT
    CONSTRAINT transactions_idempotency_key_length CHECK (char_length(idempotency_key) BETWEEN 1 AND 255);

CREATE UNIQUE INDEX transactions_idempotency_key_uq
    ON transactions (initiator_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS transactions_idempotency_key_uq;
ALTER TABLE transactions DROP COLUMN IF EXISTS idempotency_key;
ALTER TABLE transactions DROP COLUMN IF EXISTS initiator_id;
