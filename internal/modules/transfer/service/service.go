package service

import (
	"context"
	"errors"
	"github.com/google/uuid"

	transferDTO "github.com/fredele20/nimbus/internal/modules/transfer/dto"
)

var (
	ErrInvalidTransfer      = errors.New("invalid transfer request")
	ErrSameWallet           = errors.New("source and recipient wallets must be different")
	ErrSourceWalletNotFound = errors.New("source wallet not found")
	ErrRecipientNotFound    = errors.New("recipient wallet not found")
	ErrCurrencyMismatch     = errors.New("wallet currencies do not match")
	ErrInvalidLedgerAccount = errors.New("wallet ledger account is invalid")
)

const TransactionTypeWalletTransfer = "wallet_transfer"

type Service interface {
	Create(ctx context.Context, userID uuid.UUID, request transferDTO.CreateTransferRequest) (transferDTO.TransferResponse, error)
}
