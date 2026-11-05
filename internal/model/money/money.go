// Package money implements the Money value object.
package money

import (
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
)

// Currency is an ISO 4217 currency code.
type Currency string

const (
	USD Currency = "USD"
	EUR Currency = "EUR"
	RUB Currency = "RUB"
)

// MinorUnits is the number of decimal places allowed for every supported currency.
const MinorUnits = 2

var (
	ErrCurrencyMismatch    = errors.New("currency mismatch")
	ErrInvalidAmount       = errors.New("amount must be positive and have at most 2 decimal places")
	ErrUnsupportedCurrency = errors.New("unsupported currency")
)

// IsSupported reports whether the service can hold money in c.
func (c Currency) IsSupported() bool {
	switch c {
	case USD, EUR, RUB:
		return true
	default:
		return false
	}
}

// Money is an immutable amount in a single currency.
type Money struct {
	Amount   decimal.Decimal
	Currency Currency
}

// New builds Money without validation. Use it for values loaded from storage;
// anything that comes from a client must go through NewPositive.
func New(amount decimal.Decimal, currency Currency) Money {
	return Money{Amount: amount, Currency: currency}
}

// NewPositive validates an amount supplied by a client: it must be greater than
// zero, fit into the currency's minor units and use a supported currency.
func NewPositive(amount decimal.Decimal, currency Currency) (Money, error) {
	if !currency.IsSupported() {
		return Money{}, fmt.Errorf("%w: %q", ErrUnsupportedCurrency, currency)
	}
	if !amount.IsPositive() || !amount.Round(MinorUnits).Equal(amount) {
		return Money{}, ErrInvalidAmount
	}
	return New(amount, currency), nil
}

// Add returns m + other.
func (m Money) Add(other Money) (Money, error) {
	if m.Currency != other.Currency {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.Currency, other.Currency)
	}
	return New(m.Amount.Add(other.Amount), m.Currency), nil
}

// Sub returns m - other.
func (m Money) Sub(other Money) (Money, error) {
	if m.Currency != other.Currency {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.Currency, other.Currency)
	}
	return New(m.Amount.Sub(other.Amount), m.Currency), nil
}

// IsPositive reports whether the amount is greater than zero.
func (m Money) IsPositive() bool {
	return m.Amount.IsPositive()
}

// IsNegative reports whether the amount is below zero.
func (m Money) IsNegative() bool {
	return m.Amount.IsNegative()
}
