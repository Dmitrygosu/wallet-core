package transactionrepository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/transaction"
	"github.com/Dmitrygosu/wallet-core/pkg/dbstore"
)

// ErrDuplicateIdempotencyKey is returned when the initiator has already used the key.
var ErrDuplicateIdempotencyKey = errors.New("idempotency key already used")

const (
	uniqueViolation          = "23505"
	idempotencyKeyConstraint = "transactions_idempotency_key_uq"
)

type TransactionRepository struct {
	store dbstore.Store
}

func New(store dbstore.Store) *TransactionRepository {
	return &TransactionRepository{store: store}
}

func (r *TransactionRepository) Create(ctx context.Context, tx transaction.Transaction) error {
	const sql = `
		INSERT INTO transactions
			(id, initiator_id, from_wallet_id, to_wallet_id, amount, currency, type, idempotency_key, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9)
	`
	_, err := r.store.Exec(ctx, sql,
		tx.ID,
		tx.InitiatorID,
		tx.FromWallet,
		tx.ToWallet,
		tx.Amount.Amount,
		tx.Amount.Currency,
		tx.Type,
		tx.IdempotencyKey,
		tx.CreatedAt,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == idempotencyKeyConstraint {
		return ErrDuplicateIdempotencyKey
	}
	return err
}

// FindByIdempotencyKey returns the transaction created by initiator with key, or nil.
func (r *TransactionRepository) FindByIdempotencyKey(
	ctx context.Context, initiator uuid.UUID, key string,
) (*transaction.Transaction, error) {
	const sql = `
		SELECT id, initiator_id, from_wallet_id, to_wallet_id, amount, currency, type, idempotency_key, created_at
		FROM transactions
		WHERE initiator_id = $1 AND idempotency_key = $2
	`
	var (
		t        transaction.Transaction
		amount   decimal.Decimal
		currency string
	)
	err := r.store.QueryRow(ctx, sql, initiator, key).Scan(
		&t.ID, &t.InitiatorID, &t.FromWallet, &t.ToWallet, &amount, &currency, &t.Type, &t.IdempotencyKey, &t.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.Amount = money.New(amount, money.Currency(currency))
	return &t, nil
}
