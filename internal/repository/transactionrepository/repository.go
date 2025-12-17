package transactionrepository

import (
	"context"

	"github.com/Dmitrygosu/wallet-core/internal/model/transaction"
	"github.com/Dmitrygosu/wallet-core/pkg/dbstore"
)

type TransactionRepository struct {
	store dbstore.Store
}

func New(store dbstore.Store) *TransactionRepository {
	return &TransactionRepository{store: store}
}

func (r *TransactionRepository) Create(ctx context.Context, tx transaction.Transaction) error {
	const sql = `
		INSERT INTO transactions (id, from_wallet_id, to_wallet_id, amount, currency, type, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := r.store.Exec(ctx, sql,
		tx.ID,
		tx.FromWallet,
		tx.ToWallet,
		tx.Amount.Amount,
		tx.Amount.Currency,
		tx.Type,
		tx.CreatedAt,
	)
	return err
}
