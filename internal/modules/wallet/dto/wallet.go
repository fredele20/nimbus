package dto

import (
	"time"

	"github.com/fredele20/nimbus/internal/modules/wallet/model"
)

type CreateWalletRequest struct {
	Currency string `json:"currency" binding:"required"`
}

type AdminFreezeRequest struct {
	Reason string `json:"reason" binding:"required"`
}

type FinancialInstitutionResponse struct {
	Name        string `json:"name"`
	Code        string `json:"code"`
	CountryCode string `json:"country_code"`
}

type WalletAccountNumberResponse struct {
	ID            string                       `json:"id"`
	AccountNumber string                       `json:"account_number"`
	AccountName   string                       `json:"account_name"`
	Currency      string                       `json:"currency"`
	AccountType   model.WalletAccountType      `json:"account_type"`
	Status        model.WalletAccountStatus    `json:"status"`
	IsPrimary     bool                         `json:"is_primary"`
	Institution   FinancialInstitutionResponse `json:"institution"`
	CreatedAt     time.Time                    `json:"created_at"`
}

type WalletResponse struct {
	ID                string                        `json:"id"`
	UserID            string                        `json:"user_id"`
	Currency          string                        `json:"currency"`
	Status            model.WalletStatus            `json:"status"`
	RestrictionType   *model.RestrictionType        `json:"restriction_type,omitempty"`
	RestrictionReason *string                       `json:"restriction_reason,omitempty"`
	RestrictedAt      *time.Time                    `json:"restricted_at,omitempty"`
	AccountNumbers    []WalletAccountNumberResponse `json:"account_numbers"`
	CreatedAt         time.Time                     `json:"created_at"`
	UpdatedAt         time.Time                     `json:"updated_at"`
}

func FromWallet(w model.Wallet) WalletResponse {
	accountNumbers := make(
		[]WalletAccountNumberResponse,
		0,
		len(w.AccountNumbers),
	)

	for _, accountNumber := range w.AccountNumbers {
		response := WalletAccountNumberResponse{
			ID:            accountNumber.ID.String(),
			AccountNumber: accountNumber.AccountNumber,
			AccountName:   accountNumber.AccountName,
			Currency:      accountNumber.Currency,
			AccountType:   accountNumber.AccountType,
			Status:        accountNumber.Status,
			IsPrimary:     accountNumber.IsPrimary,
			CreatedAt:     accountNumber.CreatedAt,
		}

		if accountNumber.Institution != nil {
			response.Institution = FinancialInstitutionResponse{
				Name:        accountNumber.Institution.Name,
				Code:        accountNumber.Institution.Code,
				CountryCode: accountNumber.Institution.CountryCode,
			}
		}

		accountNumbers = append(accountNumbers, response)
	}

	return WalletResponse{
		ID:                w.ID.String(),
		UserID:            w.UserID.String(),
		Currency:          w.Currency,
		Status:            w.Status,
		RestrictionType:   w.RestrictionType,
		RestrictionReason: w.RestrictionReason,
		RestrictedAt:      w.RestrictedAt,
		AccountNumbers:    accountNumbers,
		CreatedAt:         w.CreatedAt,
		UpdatedAt:         w.UpdatedAt,
	}
}

func FromWallets(wallets []model.Wallet) []WalletResponse {
	result := make([]WalletResponse, 0, len(wallets))

	for _, wallet := range wallets {
		result = append(result, FromWallet(wallet))
	}

	return result
}

type FundWalletRequest struct {
	Currency       string `json:"currency" binding:"required,len=3"`
	AmountMinor    int64  `json:"amount_minor" binding:"required,gt=0"`
	IdempotencyKey string `json:"idempotency_key" binding:"required,min=1,max=180"`
}

type FundWallentResponse struct {
	Simulated     bool      `json:"simulated"`
	FundingType   string    `json:"funding_type"`
	WalletID      string    `json:"wallet_id"`
	TransactionID string    `json:"transaction_id"`
	AmountMinor   int64     `json:"amount_minor"`
	Currency      string    `json:"currency"`
	Status        string    `json:"status"`
	PostedAt      time.Time `json:"posted_at"`
	Replayed      bool      `json:"replayed"`
}
