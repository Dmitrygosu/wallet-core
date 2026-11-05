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

	from, err := wRepo.Get(ctx, cmd.FromWalletID)
	if err != nil {
		return uuid.Nil, err
	}
	if from == nil {
		return uuid.Nil, ErrWalletNotFound
	}

	to, err := wRepo.Get(ctx, cmd.ToWalletID)
	if err != nil {
		return uuid.Nil, err
	}
	if to == nil {
		return uuid.Nil, ErrWalletNotFound
	}

	if err := from.Withdraw(transferAmount); err != nil {
		return uuid.Nil, err
	}
	if err := to.Deposit(transferAmount); err != nil {
		return uuid.Nil, err
	}

	transactionRecord := transaction.NewTransfer(from.ID, to.ID, transferAmount)

	if err := wRepo.Update(ctx, from); err != nil {
		return uuid.Nil, err
	}
	if err := wRepo.Update(ctx, to); err != nil {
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

	w, err := wRepo.Get(ctx, cmd.ToWalletID)
	if err != nil {
		return uuid.Nil, err
	}
	if w == nil {
		return uuid.Nil, ErrWalletNotFound
	}

	if err := w.Deposit(amount); err != nil {
		return uuid.Nil, err
	}

	record := transaction.NewDeposit(w.ID, amount)

	if err := wRepo.Update(ctx, w); err != nil {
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
