package walletservice_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/bootstrap"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
)

// These tests need a real Postgres (TEST_DATABASE_URL) and are skipped without it.
// Every test works with freshly created wallets and only asserts on its own rows,
// so packages can run their integration tests against one database in parallel.
func newTestService(t *testing.T) (*walletservice.Service, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	cfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	require.NoError(t, bootstrap.Migrate(ctx, pool))

	return walletservice.New(pool), pool
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// openWallet creates a wallet for a new owner and tops it up to balance.
func openWallet(t *testing.T, svc *walletservice.Service, currency money.Currency, balance string) *wallet.Wallet {
	t.Helper()
	ctx := context.Background()
	w, err := svc.CreateWallet(ctx, walletservice.CreateWalletDTO{OwnerID: uuid.New(), Currency: currency})
	require.NoError(t, err)
	if b := dec(balance); b.IsPositive() {
		_, err = svc.Deposit(ctx, walletservice.DepositDTO{
			InitiatorID: w.OwnerID, ToWalletID: w.ID, Amount: b, Currency: currency,
		})
		require.NoError(t, err)
	}
	return w
}

func balanceOf(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) decimal.Decimal {
	t.Helper()
	var amount decimal.Decimal
	require.NoError(t, pool.QueryRow(context.Background(), `SELECT amount FROM wallets WHERE id = $1`, id).Scan(&amount))
	return amount
}

// countTransactions counts the transactions that touch any of the given wallets.
func countTransactions(t *testing.T, pool *pgxpool.Pool, wallets ...*wallet.Wallet) int {
	t.Helper()
	ids := make([]uuid.UUID, 0, len(wallets))
	for _, w := range wallets {
		ids = append(ids, w.ID)
	}
	var n int
	err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM transactions WHERE from_wallet_id = ANY($1) OR to_wallet_id = ANY($1)`, ids).Scan(&n)
	require.NoError(t, err)
	return n
}

// transfer sends money from a wallet on behalf of its owner.
func transfer(svc *walletservice.Service, from *wallet.Wallet, to uuid.UUID, amount string) error {
	_, err := svc.Transfer(context.Background(), walletservice.TransferDTO{
		InitiatorID: from.OwnerID, FromWalletID: from.ID, ToWalletID: to, Amount: dec(amount), Currency: money.USD,
	})
	return err
}

func TestTransfer_MovesMoney(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "100")
	b := openWallet(t, svc, money.USD, "0")

	require.NoError(t, transfer(svc, a, b.ID, "30.25"))

	assert.True(t, balanceOf(t, pool, a.ID).Equal(dec("69.75")))
	assert.True(t, balanceOf(t, pool, b.ID).Equal(dec("30.25")))
	assert.Equal(t, 2, countTransactions(t, pool, a, b), "deposit + transfer")
}

func TestTransfer_FailuresLeaveNoTrace(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "10")
	b := openWallet(t, svc, money.USD, "0")
	eur := openWallet(t, svc, money.EUR, "0")

	cases := []struct {
		name    string
		to      uuid.UUID
		amount  string
		wantErr error
	}{
		{name: "insufficient funds", to: b.ID, amount: "10.01", wantErr: wallet.ErrInsufficientFunds},
		{name: "negative amount", to: b.ID, amount: "-100", wantErr: money.ErrInvalidAmount},
		{name: "zero amount", to: b.ID, amount: "0", wantErr: money.ErrInvalidAmount},
		{name: "currency mismatch", to: eur.ID, amount: "1", wantErr: money.ErrCurrencyMismatch},
		{name: "unknown recipient", to: uuid.New(), amount: "1", wantErr: walletservice.ErrWalletNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, transfer(svc, a, tc.to, tc.amount), tc.wantErr)

			assert.True(t, balanceOf(t, pool, a.ID).Equal(dec("10")), "sender balance must not change")
			assert.True(t, balanceOf(t, pool, b.ID).IsZero(), "recipient balance must not change")
			assert.Equal(t, 1, countTransactions(t, pool, a, b, eur), "only the initial deposit is recorded")
		})
	}
}

func TestOwnershipIsEnforced(t *testing.T) {
	svc, pool := newTestService(t)
	victim := openWallet(t, svc, money.USD, "100")
	attacker := openWallet(t, svc, money.USD, "0")
	ctx := context.Background()

	_, err := svc.Transfer(ctx, walletservice.TransferDTO{
		InitiatorID: attacker.OwnerID, FromWalletID: victim.ID, ToWalletID: attacker.ID,
		Amount: dec("100"), Currency: money.USD,
	})
	require.ErrorIs(t, err, walletservice.ErrForbidden, "cannot spend someone else's money")

	_, err = svc.Deposit(ctx, walletservice.DepositDTO{
		InitiatorID: attacker.OwnerID, ToWalletID: victim.ID, Amount: dec("1"), Currency: money.USD,
	})
	require.ErrorIs(t, err, walletservice.ErrForbidden, "cannot top up someone else's wallet")

	_, err = svc.GetWallet(ctx, attacker.OwnerID, victim.ID)
	require.ErrorIs(t, err, walletservice.ErrWalletNotFound, "foreign wallets are invisible")

	own, err := svc.GetWallet(ctx, victim.OwnerID, victim.ID)
	require.NoError(t, err)
	assert.True(t, own.Balance.Amount.Equal(dec("100")))
	assert.True(t, balanceOf(t, pool, attacker.ID).IsZero())
}

// Opposite transfers lock the same two rows. Without a consistent lock order
// Postgres aborts one of them with a deadlock error (SQLSTATE 40P01).
func TestConcurrentOppositeTransfers_DoNotDeadlock(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "1000")
	b := openWallet(t, svc, money.USD, "1000")

	const perDirection = 50
	var wg sync.WaitGroup
	errs := make(chan error, 2*perDirection)
	for i := 0; i < perDirection; i++ {
		wg.Add(2)
		go func() { defer wg.Done(); errs <- transfer(svc, a, b.ID, "1") }()
		go func() { defer wg.Done(); errs <- transfer(svc, b, a.ID, "1") }()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	assert.True(t, balanceOf(t, pool, a.ID).Equal(dec("1000")))
	assert.True(t, balanceOf(t, pool, b.ID).Equal(dec("1000")))
	assert.Equal(t, 2+2*perDirection, countTransactions(t, pool, a, b))
}

func TestConcurrentTransfers_NeverOverdraw(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "10")
	b := openWallet(t, svc, money.USD, "0")

	const attempts = 40
	var wg sync.WaitGroup
	var mu sync.Mutex
	succeeded, rejected := 0, 0
	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := transfer(svc, a, b.ID, "1")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, wallet.ErrInsufficientFunds):
				rejected++
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()

	assert.Equal(t, 10, succeeded)
	assert.Equal(t, attempts-10, rejected)
	assert.True(t, balanceOf(t, pool, a.ID).IsZero())
	assert.True(t, balanceOf(t, pool, b.ID).Equal(dec("10")))
}

func TestDatabaseRejectsNegativeBalance(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "5")

	_, err := pool.Exec(context.Background(), `UPDATE wallets SET amount = -1 WHERE id = $1`, a.ID)

	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	assert.Equal(t, "23514", pgErr.Code, "check_violation")
}
