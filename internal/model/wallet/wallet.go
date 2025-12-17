package wallet

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
	"github.com/shopspring/decimal"
)

var (
	ErrInsufficientFunds = errors.New("insufficient funds")
)

type Wallet struct {
	ID        uuid.UUID
	OwnerID   uuid.UUID
	Balance   money.Money
	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int64
}

func New(ownerID uuid.UUID, currency money.Currency) *Wallet {
	return &Wallet{
		ID:        uuid.New(),
		OwnerID:   ownerID,
		Balance:   money.New(decimal.Zero, currency),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		Version:   1,
	}
}

func (w *Wallet) Deposit(amount money.Money) error {
	newMoney, err := w.Balance.Add(amount)
	if err != nil {
		return err
	}
	w.Balance = newMoney
	w.UpdatedAt = time.Now().UTC()
	return nil
}

func (w *Wallet) Withdraw(amount money.Money) error {
	newMoney, err := w.Balance.Sub(amount)
	if err != nil {
		return err
	}
	if newMoney.IsNegative() {
		return ErrInsufficientFunds
	}
	w.Balance = newMoney
	w.UpdatedAt = time.Now().UTC()
	return nil
}
