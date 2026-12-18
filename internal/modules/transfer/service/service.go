package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	ledgerDTO "github.com/fredele20/nimbus/internal/modules/ledger/dto"
	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	ledgerRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	ledgerService "github.com/fredele20/nimbus/internal/modules/ledger/service"
	transferDTO "github.com/fredele20/nimbus/internal/modules/transfer/dto"
	walletModel "github.com/fredele20/nimbus/internal/modules/wallet/model"
	walletRepository "github.com/fredele20/nimbus/internal/modules/wallet/repository"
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

type service struct {
	walletRepo    walletRepository.Repository
	ledgerRepo    ledgerRepository.Repository
	ledgerService ledgerService.Service
}

type Service interface {
	Create(ctx context.Context, userID uuid.UUID, request transferDTO.CreateTransferRequest) (transferDTO.TransferResponse, error)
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

func (s *service) Create(ctx context.Context, userID uuid.UUID, request transferDTO.CreateTransferRequest) (transferDTO.TransferResponse, error) {
	request.IdempotencyKey = strings.TrimSpace(request.IdempotencyKey)

	if userID == uuid.Nil ||
		request.SourceWalletID == uuid.Nil ||
		request.RecipientWalletID == uuid.Nil ||
		request.AmountMinor <= 0 ||
		request.IdempotencyKey == "" ||
		utf8.RuneCountInString(request.IdempotencyKey) > 255 {
		return transferDTO.TransferResponse{}, ErrInvalidTransfer
	}

	if request.SourceWalletID == request.RecipientWalletID {
		return transferDTO.TransferResponse{}, ErrSameWallet
	}

	sourceWallet, err := s.walletRepo.FindByID(ctx, request.SourceWalletID, userID)
	if err != nil {
		return transferDTO.TransferResponse{}, ErrSourceWalletNotFound
	}

	recipientWallet, err := s.walletRepo.FindByWalletID(ctx, request.RecipientWalletID)
	if err != nil {
		return transferDTO.TransferResponse{}, ErrRecipientNotFound
	}

	if sourceWallet.Currency != recipientWallet.Currency {
		return transferDTO.TransferResponse{}, ErrCurrencyMismatch
	}

	sourceAccount, err := s.ledgerRepo.FindAccountByWalletID(ctx, sourceWallet.ID)
	if err != nil {
		return transferDTO.TransferResponse{}, ErrInvalidLedgerAccount
	}

	recipientAccount, err := s.ledgerRepo.FindAccountByWalletID(ctx, recipientWallet.ID)
	if err != nil {
		return transferDTO.TransferResponse{}, ErrInvalidLedgerAccount
	}

	if !isWalletLiabilityAccount(sourceAccount, sourceWallet) || !isWalletLiabilityAccount(recipientAccount, recipientWallet) {
		return transferDTO.TransferResponse{}, ErrInvalidLedgerAccount
	}

	postingRequest := ledgerDTO.PostingRequest{
		IdempotencyKey:  request.IdempotencyKey,
		TransactionType: TransactionTypeWalletTransfer,
		Entries: []ledgerDTO.PostingEntry{
			{
				AccountID:   sourceAccount.ID,
				Direction:   ledgerModel.EntryDirectionDebit,
				AmountMinor: request.AmountMinor,
				Currency:    sourceWallet.Currency,
			},
			{
				AccountID:   recipientAccount.ID,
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
		recipientWallet.ID,
		request.AmountMinor,
		sourceWallet.Currency,
		result,
	), nil
}

func isWalletLiabilityAccount(account ledgerModel.Account, wallet walletModel.Wallet) bool {
	return account.WalletID != nil &&
		*account.WalletID == wallet.ID &&
		account.AccountType == ledgerModel.AccountTypeLiability &&
		account.Currency == wallet.Currency
}
