// Package transaction describes the ledger records written for every money movement.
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
	ID          uuid.UUID
	InitiatorID uuid.UUID
	FromWallet  *uuid.UUID
	ToWallet    *uuid.UUID
	Amount      money.Money
	Type        Type
	// IdempotencyKey is the client-supplied Idempotency-Key; empty when none was sent.
	IdempotencyKey string
	CreatedAt      time.Time
}

func NewTransfer(initiator, from, to uuid.UUID, amount money.Money, idempotencyKey string) Transaction {
	return Transaction{
		ID:             uuid.New(),
		InitiatorID:    initiator,
		FromWallet:     &from,
		ToWallet:       &to,
		Amount:         amount,
		Type:           TxTypeTransfer,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      time.Now().UTC(),
	}
}

func NewDeposit(initiator, to uuid.UUID, amount money.Money, idempotencyKey string) Transaction {
	return Transaction{
		ID:             uuid.New(),
		InitiatorID:    initiator,
		ToWallet:       &to,
		Amount:         amount,
		Type:           TxTypeDeposit,
		IdempotencyKey: idempotencyKey,
		CreatedAt:      time.Now().UTC(),
	}
}

// SameRequest reports whether other describes the same operation, which is
// what a retry with the same Idempotency-Key must be.
func (t Transaction) SameRequest(other Transaction) bool {
	return t.Type == other.Type &&
		t.InitiatorID == other.InitiatorID &&
		sameWallet(t.FromWallet, other.FromWallet) &&
		sameWallet(t.ToWallet, other.ToWallet) &&
		t.Amount.Currency == other.Amount.Currency &&
		t.Amount.Amount.Equal(other.Amount.Amount)
}

func sameWallet(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
