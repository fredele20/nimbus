package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	ledgerDTO "github.com/fredele20/nimbus/internal/modules/ledger/dto"
	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	ledgerRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	ledgerService "github.com/fredele20/nimbus/internal/modules/ledger/service"
	transferDTO "github.com/fredele20/nimbus/internal/modules/transfer/dto"
	walletModel "github.com/fredele20/nimbus/internal/modules/wallet/model"
	walletRepository "github.com/fredele20/nimbus/internal/modules/wallet/repository"
)

var (
	ErrInvalidTransfer          = errors.New("invalid transfer request")
	ErrSameWallet               = errors.New("source and recipient wallets must be different")
	ErrSourceWalletNotFound     = errors.New("source wallet not found")
	ErrRecipientNotFound        = errors.New("recipient wallet not found")
	ErrCurrencyMismatch         = errors.New("wallet currencies do not match")
	ErrInvalidLedgerAccount     = errors.New("wallet ledger account is invalid")
	ErrInvalidAccountLookup     = errors.New("invalid account lookup request")
	ErrRecipientAccountNotFound = errors.New("recipient account not found")
)

const TransactionTypeWalletTransfer = "wallet_transfer"

type service struct {
	walletRepo    walletRepository.Repository
	ledgerRepo    ledgerRepository.Repository
	ledgerService ledgerService.Service
}

type Service interface {
	Create(ctx context.Context, userID uuid.UUID, request transferDTO.CreateTransferRequest) (transferDTO.TransferResponse, error)
	Lookup(ctx context.Context, request transferDTO.LookupAccountRequest) (transferDTO.AccountLookupResponse, error)
}

func New(
	walletRepo walletRepository.Repository,
	ledgerRepo ledgerRepository.Repository,
	ledgerService ledgerService.Service,
) Service {
	return &service{
		walletRepo:    walletRepo,
		ledgerRepo:    ledgerRepo,
		ledgerService: ledgerService,
	}
}

func (s *service) Lookup(ctx context.Context, request transferDTO.LookupAccountRequest) (transferDTO.AccountLookupResponse, error) {
	countryCode := strings.ToUpper(strings.TrimSpace(request.CountryCode))
	institutionCode := strings.ToUpper(strings.TrimSpace(request.InstitutionCode))
	accountNumber := strings.TrimSpace(request.AccountNumber)

	if !validCountryCode(countryCode) ||
		institutionCode == "" ||
		utf8.RuneCountInString(institutionCode) > 30 ||
		accountNumber == "" ||
		utf8.RuneCountInString(accountNumber) > 34 {
		return transferDTO.AccountLookupResponse{}, ErrInvalidAccountLookup
	}

	account, err := s.walletRepo.FindAccountNumberForLookup(ctx, countryCode, institutionCode, accountNumber)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return transferDTO.AccountLookupResponse{}, ErrRecipientAccountNotFound
		}

		return transferDTO.AccountLookupResponse{}, err
	}

	if account.Institution == nil {
		return transferDTO.AccountLookupResponse{}, ErrRecipientAccountNotFound
	}

	return transferDTO.FromAccountNumber(account), nil
}

func (s *service) Create(ctx context.Context, userID uuid.UUID, request transferDTO.CreateTransferRequest) (transferDTO.TransferResponse, error) {
	request.IdempotencyKey = strings.TrimSpace(request.IdempotencyKey)
	request.CountryCode = strings.ToUpper(strings.TrimSpace(request.CountryCode))
	request.InstitutionCode = strings.ToUpper(strings.TrimSpace(request.InstitutionCode))
	request.AccountNumber = strings.TrimSpace(request.AccountNumber)

	if userID == uuid.Nil ||
		!validCountryCode(request.CountryCode) ||
		request.InstitutionCode == "" ||
		utf8.RuneCountInString(request.InstitutionCode) > 30 ||
		request.AccountNumber == "" ||
		utf8.RuneCountInString(request.AccountNumber) > 34 ||
		request.AmountMinor <= 0 ||
		request.IdempotencyKey == "" ||
		utf8.RuneCountInString(request.IdempotencyKey) > 255 {
		return transferDTO.TransferResponse{}, ErrInvalidTransfer
	}

	recipientAccountNumber, err := s.walletRepo.FindAccountNumberForLookup(ctx, request.CountryCode, request.InstitutionCode, request.AccountNumber)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return transferDTO.TransferResponse{}, ErrRecipientNotFound
		}

		return transferDTO.TransferResponse{}, err
	}

	if recipientAccountNumber.Institution == nil {
		return transferDTO.TransferResponse{}, ErrRecipientNotFound
	}

	recipientWallet, err := s.walletRepo.FindByWalletID(
		ctx,
		recipientAccountNumber.WalletID,
	)
	if err != nil {
		return transferDTO.TransferResponse{}, ErrRecipientNotFound
	}

	if recipientAccountNumber.Currency != recipientWallet.Currency {
		return transferDTO.TransferResponse{}, ErrCurrencyMismatch
	}

	sourceWallet, err := s.walletRepo.FindByUserAndCurrency(ctx, userID, recipientWallet.Currency)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return transferDTO.TransferResponse{}, ErrSourceWalletNotFound
		}

		return transferDTO.TransferResponse{}, err
	}

	if sourceWallet.ID == recipientWallet.ID {
		return transferDTO.TransferResponse{}, ErrSameWallet
	}

	sourceLedgerAccount, err := s.ledgerRepo.FindAccountByWalletID(ctx, sourceWallet.ID)
	if err != nil {
		return transferDTO.TransferResponse{}, ErrInvalidLedgerAccount
	}

	recipientLedgerAccount, err := s.ledgerRepo.FindAccountByWalletID(ctx, recipientWallet.ID)
	if err != nil {
		return transferDTO.TransferResponse{}, ErrInvalidLedgerAccount
	}

	if !isWalletLiabilityAccount(sourceLedgerAccount, sourceWallet) || !isWalletLiabilityAccount(recipientLedgerAccount, recipientWallet) {
		return transferDTO.TransferResponse{}, ErrInvalidLedgerAccount
	}

	postingRequest := ledgerDTO.PostingRequest{
		IdempotencyKey:  request.IdempotencyKey,
		TransactionType: TransactionTypeWalletTransfer,
		Entries: []ledgerDTO.PostingEntry{
			{
				AccountID:   sourceLedgerAccount.ID,
				Direction:   ledgerModel.EntryDirectionDebit,
				AmountMinor: request.AmountMinor,
				Currency:    sourceWallet.Currency,
			},
			{
				AccountID:   recipientLedgerAccount.ID,
				Direction:   ledgerModel.EntryDirectionCredit,
				AmountMinor: request.AmountMinor,
				Currency:    recipientWallet.Currency,
			},
		},
	}

	result, err := s.ledgerService.Post(ctx, postingRequest)
	if err != nil {
		return transferDTO.TransferResponse{}, err
	}

	return transferDTO.FromPostingResult(
		sourceWallet.ID,
		transferDTO.FromAccountNumber(recipientAccountNumber),
		request.AmountMinor,
		sourceWallet.Currency,
		result,
	), nil
}

func validCountryCode(countryCode string) bool {
	if len(countryCode) != 2 {
		return false
	}

	for _, character := range countryCode {
		if character < 'A' || character > 'Z' {
			return false
		}
	}

	return true
}

func isWalletLiabilityAccount(account ledgerModel.Account, wallet walletModel.Wallet) bool {
	return account.WalletID != nil &&
		*account.WalletID == wallet.ID &&
		account.AccountType == ledgerModel.AccountTypeLiability &&
		account.Currency == wallet.Currency
}
