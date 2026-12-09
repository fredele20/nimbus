package repository_test

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func newPostingRequest(key, transactionType string, debitAccountID, creditAccountID uuid.UUID, amount int64) dto.PostingRequest {
	return dto.PostingRequest{
		IdempotencyKey:  key,
		TransactionType: transactionType,
		Entries: []dto.PostingEntry{
			{
				AccountID:   debitAccountID,
				Direction:   model.EntryDirectionDebit,
				AmountMinor: amount,
				Currency:    "NGN",
			},
			{
				AccountID:   creditAccountID,
				Direction:   model.EntryDirectionCredit,
				AmountMinor: amount,
				Currency:    "NGN",
			},
		},
	}
}

func (s *LedgerRepositorySuite) createPostingWallet() model.Account {
	s.T().Helper()

	userID := s.createUser()
	wallet := s.createWallet(userID, "NGN")

	return s.createWalletAccount(wallet.ID, "NGN")
}

func (s *LedgerRepositorySuite) fundPostingWallet(accountID uuid.UUID, amount int64) {
	s.T().Helper()

	settlementAccount := s.createPlatformAccount("SETTLEMENT_"+uuid.NewString(), "NGN", model.AccountTypeAsset)

	request := newPostingRequest(uuid.NewString(), "wallet_funding", settlementAccount.ID, accountID, amount)

	result, err := s.postingRepo.Post(s.ctx, request)

	s.Require().NoError(err)
	s.Require().False(result.Replayed)
	s.Require().Equal(model.TransactionStatusPosted, result.Transaction.Status)
}

func (s *LedgerRepositorySuite) assertPostingNotPersisted(key string) {
	s.T().Helper()

	_, err := s.repo.FindTransactionByIdempotencyKey(s.ctx, key)

	s.Require().ErrorIs(err, gorm.ErrRecordNotFound)
}

func (s *LedgerRepositorySuite) TestPostWalletFunding() {
	walletAccount := s.createPostingWallet()

	settlementAccount := s.createPlatformAccount("FUNDING_SETTLEMENT", "NGN", model.AccountTypeAsset)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("wallet-funding", "wallet_funding", settlementAccount.ID, walletAccount.ID, 5000000)

	result, err := repo.Post(s.ctx, request)

	s.Require().NoError(err)
	s.Require().False(result.Replayed)
	s.Require().NotEqual(uuid.Nil, result.Transaction.ID)
	s.Require().NotNil(result.Transaction.PostedAt)
	s.Require().Len(result.Entries, 2)

	s.Require().Equal(model.TransactionStatusPosted, result.Transaction.Status)

	s.assertAccountBalance(settlementAccount.ID, 5000000, 0, 1)

	s.assertAccountBalance(walletAccount.ID, 0, 5000000, 1)
}

func (s *LedgerRepositorySuite) TestPostInternalTransfer() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	request := newPostingRequest("internal-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	result, err := s.postingRepo.Post(s.ctx, request)

	s.Require().NoError(err)
	s.Require().False(result.Replayed)
	s.Require().Len(result.Entries, 2)

	s.assertAccountBalance(sender.ID, 300000, 1000000, 2)

	s.assertAccountBalance(receiver.ID, 0, 300000, 1)
}

func (s *LedgerRepositorySuite) TestPostInsufficientFunds() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("insufficient-funds", "internal_transfer", sender.ID, receiver.ID, 1500000)

	_, err := repo.Post(s.ctx, request)

	s.Require().ErrorIs(err, repository.ErrInsufficientFunds)

	s.assertAccountBalance(sender.ID, 0, 1000000, 1)

	s.assertAccountBalance(receiver.ID, 0, 0, 0)

	s.assertPostingNotPersisted(request.IdempotencyKey)
}

func (s *LedgerRepositorySuite) TestPostExactBalanceTransfer() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("exact-balance-transfer", "internal_transfer", sender.ID, receiver.ID, 1000000)

	_, err := repo.Post(s.ctx, request)

	s.Require().NoError(err)

	s.assertAccountBalance(sender.ID, 1000000, 1000000, 2)

	s.assertAccountBalance(receiver.ID, 0, 1000000, 1)
}

func (s *LedgerRepositorySuite) TestPostIdempotentReplay() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("idempotent-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	first, err := repo.Post(s.ctx, request)

	s.Require().NoError(err)
	s.Require().False(first.Replayed)

	second, err := repo.Post(s.ctx, request)

	s.Require().NoError(err)
	s.Require().True(second.Replayed)

	s.Require().Equal(first.Transaction.ID, second.Transaction.ID)

	s.Require().ElementsMatch(first.Entries, second.Entries)

	s.assertAccountBalance(sender.ID, 300000, 1000000, 2)

	s.assertAccountBalance(receiver.ID, 0, 300000, 1)
}

func (s *LedgerRepositorySuite) TestPostIdempotencyConflict() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("conflicting-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	_, err := repo.Post(s.ctx, request)

	s.Require().NoError(err)

	conflicting := request.Normalize()

	conflicting.Entries[0].AmountMinor = 400000
	conflicting.Entries[1].AmountMinor = 400000

	_, err = repo.Post(s.ctx, conflicting)

	s.Require().ErrorIs(err, repository.ErrIdempotencyConflict)

	s.assertAccountBalance(sender.ID, 300000, 1000000, 2)

	s.assertAccountBalance(receiver.ID, 0, 300000, 1)
}

func (s *LedgerRepositorySuite) TestPostReorderedEntriesReplay() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("reordered-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	first, err := repo.Post(s.ctx, request)

	s.Require().NoError(err)

	reordered := request.Normalize()

	reordered.Entries[0], reordered.Entries[1] =
		reordered.Entries[1], reordered.Entries[0]

	second, err := repo.Post(s.ctx, reordered)

	s.Require().NoError(err)
	s.Require().True(second.Replayed)

	s.Require().Equal(first.Transaction.ID, second.Transaction.ID)

	s.assertAccountBalance(sender.ID, 300000, 1000000, 2)
}

func (s *LedgerRepositorySuite) TestPostFrozenWallet() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	err := s.db.Exec(`
		UPDATE wallets
		SET status = 'frozen'
		WHERE id = ?
	`, *sender.WalletID).Error

	s.Require().NoError(err)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("frozen-wallet-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	_, err = repo.Post(s.ctx, request)

	s.Require().ErrorIs(err, repository.ErrWalletUnavailable)

	s.assertAccountBalance(sender.ID, 0, 1000000, 1)

	s.assertAccountBalance(receiver.ID, 0, 0, 0)

	s.assertPostingNotPersisted(request.IdempotencyKey)
}

func (s *LedgerRepositorySuite) TestPostClosedLedgerAccount() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	err := s.db.Model(&model.Account{}).
		Where("id = ?", receiver.ID).
		Update("status", model.AccountStatusClosed).
		Error

	s.Require().NoError(err)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("closed-account-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	_, err = repo.Post(s.ctx, request)

	s.Require().ErrorIs(err, repository.ErrLedgerAccountInactive)

	s.assertAccountBalance(sender.ID, 0, 1000000, 1)

	s.assertAccountBalance(receiver.ID, 0, 0, 0)

	s.assertPostingNotPersisted(request.IdempotencyKey)
}

func (s *LedgerRepositorySuite) TestPostAccountCurrencyMismatch() {
	sender := s.createPostingWallet()

	receiver := s.createPlatformAccount("USD_SETTLEMENT", "USD", model.AccountTypeAsset)

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("currency-mismatch-posting", "internal_transfer", sender.ID, receiver.ID, 300000)

	_, err := repo.Post(s.ctx, request)

	s.Require().ErrorIs(err, repository.ErrAccountCurrencyMismatch)

	s.assertAccountBalance(sender.ID, 0, 1000000, 1)

	s.assertAccountBalance(receiver.ID, 0, 0, 0)

	s.assertPostingNotPersisted(request.IdempotencyKey)
}

func (s *LedgerRepositorySuite) TestPostNonexistentAccount() {
	sender := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("nonexistent-account-posting", "internal_transfer", sender.ID, uuid.New(), 300000)

	_, err := repo.Post(s.ctx, request)

	s.Require().ErrorIs(err, repository.ErrLedgerAccountNotFound)

	s.assertAccountBalance(sender.ID, 0, 1000000, 1)

	s.assertPostingNotPersisted(request.IdempotencyKey)
}

func (s *LedgerRepositorySuite) TestPostCombinedDebitsExceedBalance() {
	sender := s.createPostingWallet()
	receiverA := s.createPostingWallet()
	receiverB := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	repo := repository.NewPostingRepository(s.db)

	request := dto.PostingRequest{
		IdempotencyKey:  "combined-debits",
		TransactionType: "batch_transfer",
		Entries: []dto.PostingEntry{
			{
				AccountID:   sender.ID,
				Direction:   model.EntryDirectionDebit,
				AmountMinor: 600000,
				Currency:    "NGN",
			},
			{
				AccountID:   receiverA.ID,
				Direction:   model.EntryDirectionCredit,
				AmountMinor: 600000,
				Currency:    "NGN",
			},
			{
				AccountID:   sender.ID,
				Direction:   model.EntryDirectionDebit,
				AmountMinor: 600000,
				Currency:    "NGN",
			},
			{
				AccountID:   receiverB.ID,
				Direction:   model.EntryDirectionCredit,
				AmountMinor: 600000,
				Currency:    "NGN",
			},
		},
	}

	_, err := repo.Post(s.ctx, request)

	s.Require().ErrorIs(err, repository.ErrInsufficientFunds)

	s.assertAccountBalance(sender.ID, 0, 1000000, 1)

	s.assertAccountBalance(receiverA.ID, 0, 0, 0)
	s.assertAccountBalance(receiverB.ID, 0, 0, 0)

	s.assertPostingNotPersisted(request.IdempotencyKey)
}

type concurrentPostingResult struct {
	Key    string
	Result dto.PostingResult
	Err    error
}

func (s *LedgerRepositorySuite) runConcurrentPostings(
	requests ...dto.PostingRequest,
) []concurrentPostingResult {
	s.T().Helper()

	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()

	repo := repository.NewPostingRepository(s.db)

	start := make(chan struct{})

	results := make(chan concurrentPostingResult, len(requests))

	var ready sync.WaitGroup
	var workers sync.WaitGroup

	ready.Add(len(requests))
	workers.Add(len(requests))

	for _, request := range requests {
		go func(request dto.PostingRequest) {
			defer workers.Done()

			ready.Done()

			<-start

			result, err := repo.Post(ctx, request)

			results <- concurrentPostingResult{
				Key:    request.IdempotencyKey,
				Result: result,
				Err:    err,
			}
		}(request)
	}

	ready.Wait()

	close(start)

	workers.Wait()

	close(results)

	output := make([]concurrentPostingResult, 0, len(requests))

	for result := range results {
		output = append(output, result)
	}

	return output
}

func (s *LedgerRepositorySuite) TestConcurrentTransfersPreventDoubleSpending() {
	sender := s.createPostingWallet()
	receiverA := s.createPostingWallet()
	receiverB := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	requestA := newPostingRequest("concurrent-transfer-a", "internal_transfer", sender.ID, receiverA.ID, 700000)

	requestB := newPostingRequest("concurrent-transfer-b", "internal_transfer", sender.ID, receiverB.ID, 700000)

	results := s.runConcurrentPostings(requestA, requestB)

	var successful int
	var insufficientFunds int
	var successfulKey string

	for _, result := range results {
		switch {
		case result.Err == nil:
			successful++
			successfulKey = result.Key

			s.Require().False(result.Result.Replayed)

		case errors.Is(result.Err, repository.ErrInsufficientFunds):
			insufficientFunds++

			s.assertPostingNotPersisted(result.Key)

		default:
			s.T().Fatalf("unexpected posting error: %v", result.Err)
		}
	}

	s.Require().Equal(1, successful)
	s.Require().Equal(1, insufficientFunds)

	s.assertAccountBalance(sender.ID, 700000, 1000000, 2)

	if successfulKey == requestA.IdempotencyKey {
		s.assertAccountBalance(receiverA.ID, 0, 700000, 1)
		s.assertAccountBalance(receiverB.ID, 0, 0, 0)
	} else {
		s.assertAccountBalance(receiverA.ID, 0, 0, 0)
		s.assertAccountBalance(receiverB.ID, 0, 700000, 1)
	}
}

func (s *LedgerRepositorySuite) TestConcurrentIdenticalPostings() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	request := newPostingRequest("concurrent-idempotent-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	const requestCount = 10

	requests := make([]dto.PostingRequest, requestCount)

	for i := range requests {
		requests[i] = request
	}

	results := s.runConcurrentPostings(requests...)

	s.Require().Len(results, requestCount)

	var originalCount int
	var replayCount int

	transactionID := results[0].Result.Transaction.ID

	for _, result := range results {
		s.Require().NoError(result.Err)

		s.Require().Equal(transactionID, result.Result.Transaction.ID)

		if result.Result.Replayed {
			replayCount++
		} else {
			originalCount++
		}
	}

	s.Require().NotEqual(uuid.Nil, transactionID)
	s.Require().Equal(1, originalCount)
	s.Require().Equal(requestCount-1, replayCount)

	var entryCount int64

	err := s.db.Model(&model.Entry{}).
		Where("transaction_id = ?", transactionID).
		Count(&entryCount).Error

	s.Require().NoError(err)
	s.Require().Equal(int64(2), entryCount)

	s.assertAccountBalance(sender.ID, 300000, 1000000, 2)

	s.assertAccountBalance(receiver.ID, 0, 300000, 1)
}

func (s *LedgerRepositorySuite) TestConcurrentCreditsDoNotLoseUpdates() {
	receiver := s.createPostingWallet()

	settlement := s.createPlatformAccount("CONCURRENT_SETTLEMENT", "NGN", model.AccountTypeAsset)

	const requestCount = 10
	const amount int64 = 100000

	requests := make([]dto.PostingRequest, 0, requestCount)

	for i := 0; i < requestCount; i++ {
		requests = append(requests, newPostingRequest(uuid.NewString(), "wallet_funding", settlement.ID, receiver.ID, amount))
	}

	results := s.runConcurrentPostings(requests...)

	s.Require().Len(results, requestCount)

	for _, result := range results {
		s.Require().NoError(result.Err)
		s.Require().False(result.Result.Replayed)
	}

	expectedTotal := int64(requestCount) * amount

	s.assertAccountBalance(receiver.ID, 0, expectedTotal, int64(requestCount))

	s.assertAccountBalance(settlement.ID, expectedTotal, 0, int64(requestCount))
}
