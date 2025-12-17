package walletrepository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
	"github.com/Dmitrygosu/wallet-core/pkg/dbstore"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type WalletRepository struct {
	store dbstore.Store
}

func New(store dbstore.Store) *WalletRepository {
	return &WalletRepository{store: store}
}

func (r *WalletRepository) Create(ctx context.Context, w *wallet.Wallet) error {
	const sql = `
		INSERT INTO wallets (id, owner_id, amount, currency, version, created_at, updated_at) 
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := r.store.Exec(ctx, sql,
		w.ID,
		w.OwnerID,
		w.Balance.Amount,
		w.Balance.Currency,
		w.Version,
		w.CreatedAt,
		w.UpdatedAt,
	)
	return err
}

func (r *WalletRepository) Get(ctx context.Context, id uuid.UUID) (*wallet.Wallet, error) {
	const sql = `
		SELECT id, owner_id, amount, currency, version, created_at, updated_at 
		FROM wallets WHERE id = $1
	`
	
	var w wallet.Wallet
	var amount decimal.Decimal
	var currency string

	err := r.store.QueryRow(ctx, sql, id).Scan(
		&w.ID,
		&w.OwnerID,
		&amount,
		&currency,
		&w.Version,
		&w.CreatedAt,
		&w.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil //  return standard error
		}
		return nil, err
	}
	w.Balance = money.New(amount, money.Currency(currency))
	return &w, nil
}

func (r *WalletRepository) Update(ctx context.Context, w *wallet.Wallet) error {
	const sql = `
		UPDATE wallets 
		SET amount = $1, version = version + 1, updated_at = $2 
		WHERE id = $3 AND version = $4
	`
	
	tag, err := r.store.Exec(ctx, sql, w.Balance.Amount, time.Now().UTC(), w.ID, w.Version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("optimistic locking failure: wallet modified concurrently")
	}
	w.Version++
	w.UpdatedAt = time.Now().UTC()
	return nil
}
