package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	ledgerDTO "github.com/fredele20/nimbus/internal/modules/ledger/dto"
	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	ledgerRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	ledgerService "github.com/fredele20/nimbus/internal/modules/ledger/service"
	"github.com/fredele20/nimbus/internal/modules/wallet/dto"
	walletModel "github.com/fredele20/nimbus/internal/modules/wallet/model"
	walletRepository "github.com/fredele20/nimbus/internal/modules/wallet/repository"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	maxSandboxFundingMinor int64 = 100_000_000
	sandboxFundingType           = "sandbox_wallet_funding"
)

type fundingService struct {
	walletRepo walletRepository.Repository
	ledgerRepo ledgerRepository.Repository
	ledgerSvc  ledgerService.Service
}

type FundingInterface interface {
	Fund(ctx context.Context, userID uuid.UUID, request dto.FundWalletRequest) (dto.FundWallentResponse, error)
}

func NewFunding(
	walletRepo walletRepository.Repository,

	ledgerRepo ledgerRepository.Repository,
	ledgerSvc ledgerService.Service,
) FundingInterface {
	return &fundingService{
		walletRepo: walletRepo,
		ledgerRepo: ledgerRepo,
		ledgerSvc:  ledgerSvc,
	}
}

func (f *fundingService) Fund(ctx context.Context, userID uuid.UUID, request dto.FundWalletRequest) (dto.FundWallentResponse, error) {
	if userID == uuid.Nil {
		return dto.FundWallentResponse{}, ErrInvalidUserID
	}

	request.Currency = strings.ToUpper(strings.TrimSpace(request.Currency))
	request.IdempotencyKey = strings.TrimSpace(request.IdempotencyKey)

	if _, err := validateCurrency(request.Currency); err != nil {
		return dto.FundWallentResponse{}, err
	}

	if request.AmountMinor <= 0 || request.AmountMinor > maxSandboxFundingMinor {
		return dto.FundWallentResponse{}, ErrInvalidFundingAmount
	}

	if request.IdempotencyKey == "" || len(request.IdempotencyKey) > 180 {
		return dto.FundWallentResponse{}, ErrInvalidFundingRequest
	}

	wallet, err := f.walletRepo.FindByUserAndCurrency(ctx, userID, request.Currency)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.FundWallentResponse{}, ErrWalletNotFound
		}

		return dto.FundWallentResponse{}, err
	}

	if wallet.Status != walletModel.WalletStatusActive {
		return dto.FundWallentResponse{}, ErrWalletNotActive
	}

	walletAccount, err := f.ledgerRepo.FindAccountByWalletID(ctx, wallet.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.FundWallentResponse{}, ErrFundingAccountUnavailable
		}

		return dto.FundWallentResponse{}, err
	}

	if walletAccount.AccountType != ledgerModel.AccountTypeLiability ||
		walletAccount.Status != ledgerModel.AccountStatusActive ||
		walletAccount.Currency != request.Currency {
		return dto.FundWallentResponse{}, ErrFundingAccountUnavailable
	}

	platformAccountCode := "SANDBOX_FUNDING_EXPENSE_" + request.Currency

	platformAccount, err := f.ledgerRepo.FindAccountByCode(ctx, platformAccountCode)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.FundWallentResponse{}, ErrFundingAccountUnavailable
		}

		return dto.FundWallentResponse{}, err
	}

	if platformAccount.AccountType != ledgerModel.AccountTypeExpense ||
		platformAccount.Status != ledgerModel.AccountStatusActive ||
		platformAccount.Currency != request.Currency ||
		platformAccount.WalletID != nil {
		return dto.FundWallentResponse{}, ErrFundingAccountUnavailable
	}

	// Namespace the key by user so two users cannot collide
	idempotencyKey := fmt.Sprintf("sandbox-fund:%s:%s", userID.String(), request.IdempotencyKey)

	reference := "sandbox-funding:" + wallet.ID.String()

	postingRequest := ledgerDTO.PostingRequest{
		IdempotencyKey:  idempotencyKey,
		TransactionType: sandboxFundingType,
		Reference:       &reference,
		Entries: []ledgerDTO.PostingEntry{
			{
				AccountID:   platformAccount.ID,
				Direction:   ledgerModel.EntryDirectionDebit,
				AmountMinor: request.AmountMinor,
				Currency:    request.Currency,
			},
			{
				AccountID:   walletAccount.ID,
				Direction:   ledgerModel.EntryDirectionCredit,
				AmountMinor: request.AmountMinor,
				Currency:    request.Currency,
			},
		},
	}

	postingResult, err := f.ledgerSvc.Post(ctx, postingRequest)
	if err != nil {
		if errors.Is(err, ledgerRepository.ErrWalletUnavailable) {
			return dto.FundWallentResponse{}, ErrWalletNotActive
		}

		if errors.Is(err, ledgerRepository.ErrIdempotencyConflict) {
			return dto.FundWallentResponse{}, ErrFundingIdempotencyConflict
		}

		return dto.FundWallentResponse{}, err
	}

	postedAt := time.Time{}
	if postingResult.Transaction.PostedAt != nil {
		postedAt = *postingResult.Transaction.PostedAt
	}

	return dto.FundWallentResponse{
		Simulated:     true,
		FundingType:   "sandbox",
		WalletID:      wallet.ID.String(),
		TransactionID: postingResult.Transaction.ID.String(),
		AmountMinor:   request.AmountMinor,
		Currency:      request.Currency,
		Status:        string(postingResult.Transaction.Status),
		PostedAt:      postedAt,
		Replayed:      postingResult.Replayed,
	}, nil
}
