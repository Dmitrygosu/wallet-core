package walletrepository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
	"github.com/Dmitrygosu/wallet-core/pkg/dbstore"
)

const walletColumns = `id, owner_id, amount, currency, version, created_at, updated_at`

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

// Get returns the wallet or nil when it does not exist.
func (r *WalletRepository) Get(ctx context.Context, id uuid.UUID) (*wallet.Wallet, error) {
	w, err := scanWallet(r.store.QueryRow(ctx, `SELECT `+walletColumns+` FROM wallets WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return w, err
}

// LockForUpdate loads the wallets with the given ids and locks their rows until
// the surrounding transaction ends. Rows are locked in ascending id order, so
// transfers between the same wallets in opposite directions cannot deadlock.
// Missing wallets are simply absent from the result.
func (r *WalletRepository) LockForUpdate(ctx context.Context, ids ...uuid.UUID) (map[uuid.UUID]*wallet.Wallet, error) {
	rows, err := r.store.Query(ctx,
		`SELECT `+walletColumns+` FROM wallets WHERE id = ANY($1) ORDER BY id FOR UPDATE`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	locked := make(map[uuid.UUID]*wallet.Wallet, len(ids))
	for rows.Next() {
		w, err := scanWallet(rows)
		if err != nil {
			return nil, err
		}
		locked[w.ID] = w
	}
	return locked, rows.Err()
}

// UpdateBalance persists the balance of a wallet locked by LockForUpdate.
// The version check never fails under the row lock; it guards against callers
// that update a wallet they did not lock.
func (r *WalletRepository) UpdateBalance(ctx context.Context, w *wallet.Wallet) error {
	const sql = `
		UPDATE wallets
		SET amount = $1, version = version + 1, updated_at = $2
		WHERE id = $3 AND version = $4
	`
	now := time.Now().UTC()
	tag, err := r.store.Exec(ctx, sql, w.Balance.Amount, now, w.ID, w.Version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("wallet %s was modified concurrently", w.ID)
	}
	w.Version++
	w.UpdatedAt = now
	return nil
}

func scanWallet(row pgx.Row) (*wallet.Wallet, error) {
	var (
		w        wallet.Wallet
		amount   decimal.Decimal
		currency string
	)
	if err := row.Scan(&w.ID, &w.OwnerID, &amount, &currency, &w.Version, &w.CreatedAt, &w.UpdatedAt); err != nil {
		return nil, err
	}
	w.Balance = money.New(amount, money.Currency(currency))
	return &w, nil
}
