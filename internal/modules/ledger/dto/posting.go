package dto

import (
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/google/uuid"
)

type PostingEntry struct {
	AccountID   uuid.UUID            `json:"account_id"`
	Direction   model.EntryDirection `json:"direction"`
	AmountMinor int64                `json:"amount_minor"`
	Currency    string               `json:"currency"`
}

type PostingRequest struct {
	IdempotencyKey  string         `json:"idempotency_key"`
	TransactionType string         `json:"transaction_type"`
	Reference       *string        `json:"reference,omitempty"`
	Entries         []PostingEntry `json:"entries"`
}

type PostingResult struct {
	Transaction model.Transaction `json:"transaction"`
	Entries     []model.Entry     `json:"entries"`
	Replayed    bool              `json:"replayed"`
}
