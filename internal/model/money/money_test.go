package money_test

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
)

func TestNewPositive(t *testing.T) {
	tests := []struct {
		name     string
		amount   string
		currency money.Currency
		wantErr  error
	}{
		{name: "whole amount", amount: "100", currency: money.USD},
		{name: "two decimal places", amount: "0.01", currency: money.RUB},
		{name: "trailing zeros are fine", amount: "10.500", currency: money.EUR},
		{name: "zero", amount: "0", currency: money.USD, wantErr: money.ErrInvalidAmount},
		{name: "negative", amount: "-100", currency: money.USD, wantErr: money.ErrInvalidAmount},
		{name: "sub-cent", amount: "0.001", currency: money.USD, wantErr: money.ErrInvalidAmount},
		{name: "unsupported currency", amount: "1", currency: "BTC", wantErr: money.ErrUnsupportedCurrency},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := money.NewPositive(decimal.RequireFromString(tt.amount), tt.currency)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.True(t, m.Amount.Equal(decimal.RequireFromString(tt.amount)))
			assert.Equal(t, tt.currency, m.Currency)
		})
	}
}

func TestAddSub(t *testing.T) {
	ten := money.New(decimal.NewFromInt(10), money.USD)
	three := money.New(decimal.NewFromInt(3), money.USD)

	sum, err := ten.Add(three)
	require.NoError(t, err)
	assert.True(t, sum.Amount.Equal(decimal.NewFromInt(13)))

	diff, err := three.Sub(ten)
	require.NoError(t, err)
	assert.True(t, diff.IsNegative())
}

func TestCurrencyMismatch(t *testing.T) {
	usd := money.New(decimal.NewFromInt(1), money.USD)
	eur := money.New(decimal.NewFromInt(1), money.EUR)

	_, err := usd.Add(eur)
	require.ErrorIs(t, err, money.ErrCurrencyMismatch)
	_, err = usd.Sub(eur)
	require.ErrorIs(t, err, money.ErrCurrencyMismatch)
}
