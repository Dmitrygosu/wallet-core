// Package walletservice implements the wallet use cases.
package walletservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/transaction"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
	"github.com/Dmitrygosu/wallet-core/internal/repository/transactionrepository"
	"github.com/Dmitrygosu/wallet-core/internal/repository/walletrepository"
)

var (
	ErrWalletNotFound = errors.New("wallet not found")
	ErrSameAccount    = errors.New("cannot transfer to the same wallet")
	ErrForbidden      = errors.New("wallet belongs to another owner")
)

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type CreateWalletDTO struct {
	OwnerID  uuid.UUID
	Currency money.Currency
}

func (s *Service) CreateWallet(ctx context.Context, cmd CreateWalletDTO) (*wallet.Wallet, error) {
	if !cmd.Currency.IsSupported() {
		return nil, money.ErrUnsupportedCurrency
	}
	w := wallet.New(cmd.OwnerID, cmd.Currency)
	if err := walletrepository.New(s.pool).Create(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

// GetWallet returns a wallet of ownerID. Wallets of other owners are reported
// as not found, so their existence is not disclosed.
func (s *Service) GetWallet(ctx context.Context, ownerID, walletID uuid.UUID) (*wallet.Wallet, error) {
	w, err := walletrepository.New(s.pool).Get(ctx, walletID)
	if err != nil {
		return nil, err
	}
	if w == nil || w.OwnerID != ownerID {
		return nil, ErrWalletNotFound
	}
	return w, nil
}

type TransferDTO struct {
	InitiatorID  uuid.UUID
	FromWalletID uuid.UUID
	ToWalletID   uuid.UUID
	Amount       decimal.Decimal
	Currency     money.Currency
}

// Transfer moves money from a wallet of the initiator to any other wallet.
func (s *Service) Transfer(ctx context.Context, cmd TransferDTO) (uuid.UUID, error) {
	if cmd.FromWalletID == cmd.ToWalletID {
		return uuid.Nil, ErrSameAccount
	}
	amount, err := money.NewPositive(cmd.Amount, cmd.Currency)
	if err != nil {
		return uuid.Nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	wallets := walletrepository.New(tx)

	// Both rows stay locked until commit; the repository locks them in id order.
	locked, err := wallets.LockForUpdate(ctx, cmd.FromWalletID, cmd.ToWalletID)
	if err != nil {
		return uuid.Nil, err
	}
	from, to := locked[cmd.FromWalletID], locked[cmd.ToWalletID]
	if from == nil || to == nil {
		return uuid.Nil, ErrWalletNotFound
	}
	if from.OwnerID != cmd.InitiatorID {
		return uuid.Nil, ErrForbidden
	}

	if err := from.Withdraw(amount); err != nil {
		return uuid.Nil, err
	}
	if err := to.Deposit(amount); err != nil {
		return uuid.Nil, err
	}
	if err := wallets.UpdateBalance(ctx, from); err != nil {
		return uuid.Nil, err
	}
	if err := wallets.UpdateBalance(ctx, to); err != nil {
		return uuid.Nil, err
	}

	record := transaction.NewTransfer(from.ID, to.ID, amount)
	if err := transactionrepository.New(tx).Create(ctx, record); err != nil {
		return uuid.Nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("commit: %w", err)
	}
	return record.ID, nil
}

type DepositDTO struct {
	InitiatorID uuid.UUID
	ToWalletID  uuid.UUID
	Amount      decimal.Decimal
	Currency    money.Currency
}

// Deposit tops up a wallet of the initiator. In a real system the top-up would
// be confirmed by a payment gateway; here the owner is trusted.
func (s *Service) Deposit(ctx context.Context, cmd DepositDTO) (uuid.UUID, error) {
	amount, err := money.NewPositive(cmd.Amount, cmd.Currency)
	if err != nil {
		return uuid.Nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	wallets := walletrepository.New(tx)

	locked, err := wallets.LockForUpdate(ctx, cmd.ToWalletID)
	if err != nil {
		return uuid.Nil, err
	}
	w := locked[cmd.ToWalletID]
	if w == nil {
		return uuid.Nil, ErrWalletNotFound
	}
	if w.OwnerID != cmd.InitiatorID {
		return uuid.Nil, ErrForbidden
	}

	if err := w.Deposit(amount); err != nil {
		return uuid.Nil, err
	}
	if err := wallets.UpdateBalance(ctx, w); err != nil {
		return uuid.Nil, err
	}

	record := transaction.NewDeposit(w.ID, amount)
	if err := transactionrepository.New(tx).Create(ctx, record); err != nil {
		return uuid.Nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("commit: %w", err)
	}
	return record.ID, nil
}
