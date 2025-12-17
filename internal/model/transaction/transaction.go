package transaction

import (
	"time"

	"github.com/google/uuid"
	"github.com/Dmitrygosu/wallet-core/internal/model/money"
)

type Type string

const (
	TxTypeDeposit  Type = "DEPOSIT"
	TxTypeWithdraw Type = "WITHDRAW"
	TxTypeTransfer Type = "TRANSFER"
)

type Transaction struct {
	ID        uuid.UUID
	FromWallet *uuid.UUID
	ToWallet   *uuid.UUID
	Amount     money.Money
	Type       Type
	CreatedAt  time.Time
}

func NewTransfer(from, to uuid.UUID, amount money.Money) Transaction {
	return Transaction{
		ID:         uuid.New(),
		FromWallet: &from,
		ToWallet:   &to,
		Amount:     amount,
		Type:       TxTypeTransfer,
		CreatedAt:  time.Now().UTC(),
	}
}

func NewDeposit(to uuid.UUID, amount money.Money) Transaction {
	return Transaction{
		ID:        uuid.New(),
		ToWallet:  &to,
		Amount:    amount,
		Type:      TxTypeDeposit,
		CreatedAt: time.Now().UTC(),
	}
}
