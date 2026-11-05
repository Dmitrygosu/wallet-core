package wallet_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/Dmitrygosu/wallet-core/internal/model/wallet"
)

func usd(amount string) money.Money {
	return money.New(decimal.RequireFromString(amount), money.USD)
}

func TestDepositAndWithdraw(t *testing.T) {
	w := wallet.New(uuid.New(), money.USD)

	require.NoError(t, w.Deposit(usd("100.50")))
	require.NoError(t, w.Withdraw(usd("0.50")))

	assert.True(t, w.Balance.Amount.Equal(decimal.NewFromInt(100)))
}

func TestWithdraw_InsufficientFundsKeepsBalance(t *testing.T) {
	w := wallet.New(uuid.New(), money.USD)
	require.NoError(t, w.Deposit(usd("10")))

	err := w.Withdraw(usd("10.01"))

	require.ErrorIs(t, err, wallet.ErrInsufficientFunds)
	assert.True(t, w.Balance.Amount.Equal(decimal.NewFromInt(10)))
}

// Regression: a negative amount used to pass validation, so "withdrawing" -100
// credited the sender and "depositing" -100 drained the recipient below zero.
func TestNonPositiveAmountsAreRejected(t *testing.T) {
	for _, amount := range []string{"0", "-100"} {
		w := wallet.New(uuid.New(), money.USD)
		require.NoError(t, w.Deposit(usd("50")))

		require.ErrorIs(t, w.Deposit(usd(amount)), money.ErrInvalidAmount, "deposit %s", amount)
		require.ErrorIs(t, w.Withdraw(usd(amount)), money.ErrInvalidAmount, "withdraw %s", amount)
		assert.True(t, w.Balance.Amount.Equal(decimal.NewFromInt(50)))
	}
}

func TestCurrencyMismatchIsRejected(t *testing.T) {
	w := wallet.New(uuid.New(), money.USD)
	eur := money.New(decimal.NewFromInt(5), money.EUR)

	require.ErrorIs(t, w.Deposit(eur), money.ErrCurrencyMismatch)
	require.ErrorIs(t, w.Withdraw(eur), money.ErrCurrencyMismatch)
}
