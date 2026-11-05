package walletservice

import (
	"context"
	"errors"
	"fmt"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/transaction"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
	"github.com/Dmitrygosu/wallet-core/internal/repository/transactionrepository"
	"github.com/Dmitrygosu/wallet-core/internal/repository/walletrepository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

var (
	ErrWalletNotFound = errors.New("wallet not found")
	ErrSameAccount    = errors.New("cannot transfer to the same account")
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
	repo := walletrepository.New(s.pool)
	if err := repo.Create(ctx, w); err != nil {
		return nil, err
	}
	return w, nil
}

type TransferDTO struct {
	FromWalletID uuid.UUID
	ToWalletID   uuid.UUID
	Amount       decimal.Decimal
	Currency     money.Currency
}

func (s *Service) Transfer(ctx context.Context, cmd TransferDTO) (uuid.UUID, error) {
	if cmd.FromWalletID == cmd.ToWalletID {
		return uuid.Nil, ErrSameAccount
	}
	transferAmount, err := money.NewPositive(cmd.Amount, cmd.Currency)
	if err != nil {
		return uuid.Nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	wRepo := walletrepository.New(tx)
	tRepo := transactionrepository.New(tx)

	// Both rows stay locked until commit; the repository locks them in id order.
	locked, err := wRepo.LockForUpdate(ctx, cmd.FromWalletID, cmd.ToWalletID)
	if err != nil {
		return uuid.Nil, err
	}
	from, to := locked[cmd.FromWalletID], locked[cmd.ToWalletID]
	if from == nil || to == nil {
		return uuid.Nil, ErrWalletNotFound
	}

	if err := from.Withdraw(transferAmount); err != nil {
		return uuid.Nil, err
	}
	if err := to.Deposit(transferAmount); err != nil {
		return uuid.Nil, err
	}

	transactionRecord := transaction.NewTransfer(from.ID, to.ID, transferAmount)

	if err := wRepo.UpdateBalance(ctx, from); err != nil {
		return uuid.Nil, err
	}
	if err := wRepo.UpdateBalance(ctx, to); err != nil {
		return uuid.Nil, err
	}

	if err := tRepo.Create(ctx, transactionRecord); err != nil {
		return uuid.Nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("commit failed: %w", err)
	}

	return transactionRecord.ID, nil
}

type DepositDTO struct {
	ToWalletID uuid.UUID
	Amount     decimal.Decimal
	Currency   money.Currency
}

func (s *Service) Deposit(ctx context.Context, cmd DepositDTO) (uuid.UUID, error) {
	amount, err := money.NewPositive(cmd.Amount, cmd.Currency)
	if err != nil {
		return uuid.Nil, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx)

	wRepo := walletrepository.New(tx)
	tRepo := transactionrepository.New(tx)

	locked, err := wRepo.LockForUpdate(ctx, cmd.ToWalletID)
	if err != nil {
		return uuid.Nil, err
	}
	w := locked[cmd.ToWalletID]
	if w == nil {
		return uuid.Nil, ErrWalletNotFound
	}

	if err := w.Deposit(amount); err != nil {
		return uuid.Nil, err
	}

	record := transaction.NewDeposit(w.ID, amount)

	if err := wRepo.UpdateBalance(ctx, w); err != nil {
		return uuid.Nil, err
	}
	if err := tRepo.Create(ctx, record); err != nil {
		return uuid.Nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return record.ID, nil
}
