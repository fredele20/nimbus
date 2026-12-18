package dto

import (
	"time"

	ledgerDTO "github.com/fredele20/nimbus/internal/modules/ledger/dto"
	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	walletModel "github.com/fredele20/nimbus/internal/modules/wallet/model"
	"github.com/google/uuid"
)

type CreateTransferRequest struct {
	SourceWalletID  uuid.UUID `json:"source_wallet_id" binding:"required"`
	CountryCode     string    `json:"country_code" binding:"required,len=2"`
	InstitutionCode string    `json:"institution_code" binding:"required,max=30"`
	AccountNumber   string    `json:"account_number" binding:"required,max=34"`
	AmountMinor     int64     `json:"amount_minor" binding:"required"`
	IdempotencyKey  string    `json:"idempotency_key" binding:"required"`
}

type TransferResponse struct {
	TransferID             uuid.UUID                     `json:"transfer_id"`
	SourceWalletID         uuid.UUID                     `json:"source_wallet_id"`
	RecipientAccountNumber string                        `json:"recipient_account_number"`
	RecipientAccountName   string                        `json:"recipient_account_name"`
	RecipientInstitution   LookupInstitutionResponse     `json:"recipient_institution"`
	AmountMinor            int64                         `json:"amount_minor"`
	Currency               string                        `json:"currency"`
	Status                 ledgerModel.TransactionStatus `json:"status"`
	PostedAt               *time.Time                    `json:"posted_at,omitempty"`
	Replayed               bool                          `json:"replayed"`
}

type LookupAccountRequest struct {
	CountryCode     string `form:"country_code" binding:"required,len=2"`
	InstitutionCode string `form:"institution_code" binding:"required,max=30"`
	AccountNumber   string `form:"account_number" binding:"required,max=34"`
}

type LookupInstitutionResponse struct {
	Name        string `json:"name"`
	Code        string `json:"code"`
	CountryCode string `json:"country_code"`
}

type AccountLookupResponse struct {
	AccountNumber string                        `json:"account_number"`
	AccountName   string                        `json:"account_name"`
	Currency      string                        `json:"currency"`
	AccountType   walletModel.WalletAccountType `json:"account_type"`
	Institution   LookupInstitutionResponse     `json:"institution"`
}

func FromAccountNumber(account walletModel.WalletAccountNumber) AccountLookupResponse {
	result := AccountLookupResponse{
		AccountNumber: account.AccountNumber,
		AccountName:   account.AccountName,
		Currency:      account.Currency,
		AccountType:   account.AccountType,
	}

	if account.Institution != nil {
		result.Institution = LookupInstitutionResponse{
			Name:        account.Institution.Name,
			Code:        account.Institution.Code,
			CountryCode: account.Institution.CountryCode,
		}
	}

	return result
}

func FromPostingResult(
	sourceWalletID uuid.UUID,
	recipient AccountLookupResponse,
	amountMinor int64,
	currency string,
	result ledgerDTO.PostingResult,
) TransferResponse {
	return TransferResponse{
		TransferID:             result.Transaction.ID,
		SourceWalletID:         sourceWalletID,
		RecipientAccountNumber: recipient.AccountNumber,
		RecipientAccountName:   recipient.AccountName,
		RecipientInstitution:   recipient.Institution,
		AmountMinor:            amountMinor,
		Currency:               currency,
		Status:                 result.Transaction.Status,
		PostedAt:               result.Transaction.PostedAt,
		Replayed:               result.Replayed,
	}
}
