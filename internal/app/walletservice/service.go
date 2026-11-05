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
	ErrWalletNotFound       = errors.New("wallet not found")
	ErrSameAccount          = errors.New("cannot transfer to the same wallet")
	ErrForbidden            = errors.New("wallet belongs to another owner")
	ErrIdempotencyKeyReused = errors.New("idempotency key was already used for a different request")
)

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Result describes a completed money movement.
type Result struct {
	TransactionID uuid.UUID
	// Replayed is true when the request repeated an Idempotency-Key and the
	// original result is returned without moving money again.
	Replayed bool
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
	InitiatorID    uuid.UUID
	FromWalletID   uuid.UUID
	ToWalletID     uuid.UUID
	Amount         decimal.Decimal
	Currency       money.Currency
	IdempotencyKey string
}

// Transfer moves money from a wallet of the initiator to any other wallet.
func (s *Service) Transfer(ctx context.Context, cmd TransferDTO) (Result, error) {
	if cmd.FromWalletID == cmd.ToWalletID {
		return Result{}, ErrSameAccount
	}
	amount, err := money.NewPositive(cmd.Amount, cmd.Currency)
	if err != nil {
		return Result{}, err
	}

	var from, to *wallet.Wallet
	return s.execute(ctx, transaction.NewTransfer(cmd.InitiatorID, cmd.FromWalletID, cmd.ToWalletID, amount, cmd.IdempotencyKey),
		movement{
			lock: func(ctx context.Context, wallets *walletrepository.WalletRepository) error {
				// Both rows stay locked until commit; the repository locks them in id order.
				locked, err := wallets.LockForUpdate(ctx, cmd.FromWalletID, cmd.ToWalletID)
				if err != nil {
					return err
				}
				from, to = locked[cmd.FromWalletID], locked[cmd.ToWalletID]
				if from == nil || to == nil {
					return ErrWalletNotFound
				}
				if from.OwnerID != cmd.InitiatorID {
					return ErrForbidden
				}
				return nil
			},
			apply: func(ctx context.Context, wallets *walletrepository.WalletRepository) error {
				if err := from.Withdraw(amount); err != nil {
					return err
				}
				if err := to.Deposit(amount); err != nil {
					return err
				}
				if err := wallets.UpdateBalance(ctx, from); err != nil {
					return err
				}
				return wallets.UpdateBalance(ctx, to)
			},
		})
}

type DepositDTO struct {
	InitiatorID    uuid.UUID
	ToWalletID     uuid.UUID
	Amount         decimal.Decimal
	Currency       money.Currency
	IdempotencyKey string
}

// Deposit tops up a wallet of the initiator. In a real system the top-up would
// be confirmed by a payment gateway; here the owner is trusted.
func (s *Service) Deposit(ctx context.Context, cmd DepositDTO) (Result, error) {
	amount, err := money.NewPositive(cmd.Amount, cmd.Currency)
	if err != nil {
		return Result{}, err
	}

	var target *wallet.Wallet
	return s.execute(ctx, transaction.NewDeposit(cmd.InitiatorID, cmd.ToWalletID, amount, cmd.IdempotencyKey),
		movement{
			lock: func(ctx context.Context, wallets *walletrepository.WalletRepository) error {
				locked, err := wallets.LockForUpdate(ctx, cmd.ToWalletID)
				if err != nil {
					return err
				}
				target = locked[cmd.ToWalletID]
				if target == nil {
					return ErrWalletNotFound
				}
				if target.OwnerID != cmd.InitiatorID {
					return ErrForbidden
				}
				return nil
			},
			apply: func(ctx context.Context, wallets *walletrepository.WalletRepository) error {
				if err := target.Deposit(amount); err != nil {
					return err
				}
				return wallets.UpdateBalance(ctx, target)
			},
		})
}

// movement is a money operation split in two phases: lock locks and validates
// the wallets involved, apply changes their balances.
type movement struct {
	lock  func(context.Context, *walletrepository.WalletRepository) error
	apply func(context.Context, *walletrepository.WalletRepository) error
}

// execute runs a movement and writes its ledger record in one database transaction.
//
// The Idempotency-Key is checked after the wallets are locked and before any
// money moves: a retry therefore waits for the original request to commit and
// then returns its result, even if the balance has changed since. Only
// successful operations are recorded, so a request that failed (for example on
// insufficient funds) may be retried with the same key.
func (s *Service) execute(ctx context.Context, record transaction.Transaction, m movement) (Result, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op

	wallets := walletrepository.New(tx)
	transactions := transactionrepository.New(tx)

	if err := m.lock(ctx, wallets); err != nil {
		return Result{}, err
	}
	if record.IdempotencyKey != "" {
		if res, found, err := replay(ctx, transactions, record); found || err != nil {
			return res, err
		}
	}
	if err := m.apply(ctx, wallets); err != nil {
		return Result{}, err
	}

	err = transactions.Create(ctx, record)
	if errors.Is(err, transactionrepository.ErrDuplicateIdempotencyKey) {
		// A concurrent request with the same key locked other wallets and
		// committed first. Its record is visible outside this transaction.
		_ = tx.Rollback(ctx)
		res, found, err := replay(ctx, transactionrepository.New(s.pool), record)
		if err == nil && !found {
			err = fmt.Errorf("idempotency key %q is used by a concurrent request", record.IdempotencyKey)
		}
		return res, err
	}
	if err != nil {
		return Result{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit: %w", err)
	}
	return Result{TransactionID: record.ID}, nil
}

// replay looks up an earlier operation with the same initiator and key.
func replay(
	ctx context.Context, transactions *transactionrepository.TransactionRepository, record transaction.Transaction,
) (Result, bool, error) {
	prev, err := transactions.FindByIdempotencyKey(ctx, record.InitiatorID, record.IdempotencyKey)
	switch {
	case err != nil:
		return Result{}, false, err
	case prev == nil:
		return Result{}, false, nil
	case !prev.SameRequest(record):
		return Result{}, true, ErrIdempotencyKeyReused
	default:
		return Result{TransactionID: prev.ID, Replayed: true}, true, nil
	}
}
