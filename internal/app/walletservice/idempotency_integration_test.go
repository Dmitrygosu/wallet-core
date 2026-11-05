package walletservice_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/app/walletservice"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
)

func transferCmd(from *wallet.Wallet, to uuid.UUID, amount, key string) walletservice.TransferDTO {
	return walletservice.TransferDTO{
		InitiatorID: from.OwnerID, FromWalletID: from.ID, ToWalletID: to,
		Amount: dec(amount), Currency: money.USD, IdempotencyKey: key,
	}
}

func TestDeposit_RetryWithSameKeyAppliesOnce(t *testing.T) {
	svc, pool := newTestService(t)
	w := openWallet(t, svc, money.USD, "0")
	cmd := walletservice.DepositDTO{
		InitiatorID: w.OwnerID, ToWalletID: w.ID, Amount: dec("25"), Currency: money.USD, IdempotencyKey: "top-up-1",
	}

	first, err := svc.Deposit(context.Background(), cmd)
	require.NoError(t, err)
	second, err := svc.Deposit(context.Background(), cmd)
	require.NoError(t, err)

	assert.False(t, first.Replayed)
	assert.True(t, second.Replayed)
	assert.Equal(t, first.TransactionID, second.TransactionID)
	assert.True(t, balanceOf(t, pool, w.ID).Equal(dec("25")))
	assert.Equal(t, 1, countTransactions(t, pool, w))
}

// A retry must return the original result even if a re-execution would now fail.
func TestTransfer_ReplayDoesNotDependOnTheCurrentBalance(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "10")
	b := openWallet(t, svc, money.USD, "0")
	cmd := transferCmd(a, b.ID, "10", "pay-invoice-7")

	first, err := svc.Transfer(context.Background(), cmd)
	require.NoError(t, err)
	retry, err := svc.Transfer(context.Background(), cmd)
	require.NoError(t, err, "the wallet is empty now, but the retry must not be re-executed")

	assert.True(t, retry.Replayed)
	assert.Equal(t, first.TransactionID, retry.TransactionID)
	assert.True(t, balanceOf(t, pool, a.ID).IsZero())
	assert.True(t, balanceOf(t, pool, b.ID).Equal(dec("10")))
}

func TestIdempotencyKey_ReuseForADifferentRequestIsRejected(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "100")
	b := openWallet(t, svc, money.USD, "0")
	ctx := context.Background()

	_, err := svc.Transfer(ctx, transferCmd(a, b.ID, "1", "k-1"))
	require.NoError(t, err)

	_, err = svc.Transfer(ctx, transferCmd(a, b.ID, "2", "k-1"))
	require.ErrorIs(t, err, walletservice.ErrIdempotencyKeyReused, "different amount")

	_, err = svc.Deposit(ctx, walletservice.DepositDTO{
		InitiatorID: a.OwnerID, ToWalletID: a.ID, Amount: dec("1"), Currency: money.USD, IdempotencyKey: "k-1",
	})
	require.ErrorIs(t, err, walletservice.ErrIdempotencyKeyReused, "different operation")

	assert.True(t, balanceOf(t, pool, a.ID).Equal(dec("99")))
}

func TestIdempotencyKey_IsScopedToTheInitiator(t *testing.T) {
	svc, _ := newTestService(t)
	alice := openWallet(t, svc, money.USD, "10")
	bob := openWallet(t, svc, money.USD, "10")
	shop := openWallet(t, svc, money.USD, "0")

	first, err := svc.Transfer(context.Background(), transferCmd(alice, shop.ID, "5", "checkout"))
	require.NoError(t, err)
	second, err := svc.Transfer(context.Background(), transferCmd(bob, shop.ID, "5", "checkout"))
	require.NoError(t, err)

	assert.False(t, second.Replayed, "another owner's key must not be replayed")
	assert.NotEqual(t, first.TransactionID, second.TransactionID)
}

func TestIdempotencyKey_FailedRequestMayBeRetried(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "5")
	b := openWallet(t, svc, money.USD, "0")
	cmd := transferCmd(a, b.ID, "10", "retry-me")

	_, err := svc.Transfer(context.Background(), cmd)
	require.ErrorIs(t, err, wallet.ErrInsufficientFunds)

	_, err = svc.Deposit(context.Background(), walletservice.DepositDTO{
		InitiatorID: a.OwnerID, ToWalletID: a.ID, Amount: dec("5"), Currency: money.USD,
	})
	require.NoError(t, err)

	res, err := svc.Transfer(context.Background(), cmd)
	require.NoError(t, err)
	assert.False(t, res.Replayed)
	assert.True(t, balanceOf(t, pool, b.ID).Equal(dec("10")))
}

func TestConcurrentRetries_MoveMoneyOnce(t *testing.T) {
	svc, pool := newTestService(t)
	a := openWallet(t, svc, money.USD, "100")
	b := openWallet(t, svc, money.USD, "0")
	cmd := transferCmd(a, b.ID, "10", "double-click")

	const retries = 20
	results := make([]walletservice.Result, retries)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := svc.Transfer(context.Background(), cmd)
			assert.NoError(t, err)
			results[i] = res
		}(i)
	}
	wg.Wait()

	executed := 0
	for _, res := range results {
		if !res.Replayed {
			executed++
		}
		assert.Equal(t, results[0].TransactionID, res.TransactionID)
	}
	assert.Equal(t, 1, executed)
	assert.True(t, balanceOf(t, pool, a.ID).Equal(dec("90")))
	assert.True(t, balanceOf(t, pool, b.ID).Equal(dec("10")))
}

// Two top-ups of different wallets of one owner share a key. They lock
// disjoint rows, so they can race all the way to the INSERT; the unique index
// must let exactly one of them through.
func TestConcurrentKeyReuseOnDisjointWallets_OnlyOneWins(t *testing.T) {
	svc, pool := newTestService(t)
	ctx := context.Background()
	owner := uuid.New()

	for round := 0; round < 10; round++ {
		w1, err := svc.CreateWallet(ctx, walletservice.CreateWalletDTO{OwnerID: owner, Currency: money.USD})
		require.NoError(t, err)
		w2, err := svc.CreateWallet(ctx, walletservice.CreateWalletDTO{OwnerID: owner, Currency: money.USD})
		require.NoError(t, err)
		key := fmt.Sprintf("race-%d", round)

		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, target := range []uuid.UUID{w1.ID, w2.ID} {
			wg.Add(1)
			go func(i int, target uuid.UUID) {
				defer wg.Done()
				_, errs[i] = svc.Deposit(ctx, walletservice.DepositDTO{
					InitiatorID: owner, ToWalletID: target, Amount: dec("7"), Currency: money.USD, IdempotencyKey: key,
				})
			}(i, target)
		}
		wg.Wait()

		succeeded := 0
		for _, err := range errs {
			if err == nil {
				succeeded++
				continue
			}
			assert.True(t, errors.Is(err, walletservice.ErrIdempotencyKeyReused), "round %d: %v", round, err)
		}
		assert.Equal(t, 1, succeeded, "round %d", round)
		total := balanceOf(t, pool, w1.ID).Add(balanceOf(t, pool, w2.ID))
		assert.True(t, total.Equal(dec("7")), "round %d: the losing top-up must be rolled back", round)
	}
}
