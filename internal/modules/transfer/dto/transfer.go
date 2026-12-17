package dto

import (
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/google/uuid"
)

type CreateTransferRequest struct {
	SourceWalletID    uuid.UUID `json:"source_wallet_id" binding:"required"`
	RecipientWalletID uuid.UUID `json:"recipient_wallet_id" binding:"required"`
	AmountMinor       int64     `json:"amount_minor" binding:"required"`
	IdempotencyKey    string    `json:"idempotency_key" binding:"required"`
}

type TransferResponse struct {
	TransferID        uuid.UUID               `json:"transfer_id"`
	SourceWalletID    uuid.UUID               `json:"source_wallet_id"`
	RecipientWalletID uuid.UUID               `json:"recipient_wallet_id"`
	AmountMinor       int64                   `json:"amount_minor"`
	Currency          string                  `json:"currency"`
	Status            model.TransactionStatus `json:"status"`
	PostedAt          *time.Time              `json:"posted_at,omitempty"`
	Replayed          bool                    `json:"replayed"`
}

func FromPostingResult(sourceWalletID, recipientWalletID uuid.UUID, amountMinor int64, currency string, result dto.PostingResult) TransferResponse {
	return TransferResponse{
		TransferID:        result.Transaction.ID,
		SourceWalletID:    sourceWalletID,
		RecipientWalletID: recipientWalletID,
		AmountMinor:       amountMinor,
		Currency:          currency,
		Status:            result.Transaction.Status,
		PostedAt:          result.Transaction.PostedAt,
		Replayed:          result.Replayed,
	}
}
