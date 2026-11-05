// Package wallet implements the Wallet aggregate.
package wallet

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/Dmitrygosu/wallet-core/internal/model/money"
)

var ErrInsufficientFunds = errors.New("insufficient funds")

// Wallet holds a balance in a single currency for one owner.
type Wallet struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Balance   money.Money
	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int64
}

// New opens an empty wallet.
func New(ownerID uuid.UUID, currency money.Currency) *Wallet {
	now := time.Now().UTC()
	return &Wallet{
		ID:        uuid.New(),
		OwnerID:   ownerID,
		Balance:   money.New(decimal.Zero, currency),
		CreatedAt: now,
		UpdatedAt: now,
		Version:   1,
	}
}

// Deposit adds a positive amount to the balance.
func (w *Wallet) Deposit(amount money.Money) error {
	if !amount.IsPositive() {
		return money.ErrInvalidAmount
	}
	newBalance, err := w.Balance.Add(amount)
	if err != nil {
		return err
	}
	w.Balance = newBalance
	w.UpdatedAt = time.Now().UTC()
	return nil
}

// Withdraw subtracts a positive amount; the balance can never become negative.
func (w *Wallet) Withdraw(amount money.Money) error {
	if !amount.IsPositive() {
		return money.ErrInvalidAmount
	}
	newBalance, err := w.Balance.Sub(amount)
	if err != nil {
		return err
	}
	if newBalance.IsNegative() {
		return ErrInsufficientFunds
	}
	w.Balance = newBalance
	w.UpdatedAt = time.Now().UTC()
	return nil
}
