package repository_test

import (
	"errors"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func (s *LedgerRepositorySuite) assertAccountBalance(accountID uuid.UUID, expectedDebit, expectedCredit, expectedVersion int64,
) {
	s.T().Helper()

	balance, err := s.repo.FindAccountBalance(s.ctx, accountID)

	s.Require().NoError(err)

	s.Require().Equal(accountID, balance.AccountID)

	s.Require().True(balance.DebitTotalMinor.Equal(decimal.NewFromInt(expectedDebit)))

	s.Require().True(balance.CreditTotalMinor.Equal(decimal.NewFromInt(expectedCredit)))

	s.Require().Equal(expectedVersion, balance.Version)

	s.Require().False(balance.UpdatedAt.IsZero())
}

func (s *LedgerRepositorySuite) TestBalanceInitializedAutomatically() {
	account := s.createPlatformAccount("BALANCE_INITIALIZATION", "NGN", model.AccountTypeAsset)

	s.assertAccountBalance(account.ID, 0, 0, 0)
}

func (s *LedgerRepositorySuite) TestWalletBalanceInitializedAutomatically() {
	userID := s.createUser()

	wallet := s.createWallet(userID, "NGN")

	account := s.createWalletAccount(wallet.ID, "NGN")

	s.assertAccountBalance(account.ID, 0, 0, 0)

	balance, err := s.repo.FindWalletBalance(s.ctx,	wallet.ID, userID)

	s.Require().NoError(err)
	s.Require().Equal(wallet.ID, balance.WalletID)
	s.Require().Equal(account.ID, balance.AccountID)
	s.Require().Equal("NGN", balance.Currency)
	s.Require().True(balance.BalanceMinor.IsZero())
	s.Require().Zero(balance.Version)
}

func (s *LedgerRepositorySuite) TestFindNonexistentAccountBalance() {
	_, err := s.repo.FindAccountBalance(
		s.ctx,
		uuid.New(),
	)

	s.Require().ErrorIs(err, gorm.ErrRecordNotFound)
}

func (s *LedgerRepositorySuite) TestPendingTransactionDoesNotAffectBalance() {
	debitAccount := s.createPlatformAccount("PENDING_BALANCE_DEBIT", "NGN", model.AccountTypeAsset,
	)

	creditAccount := s.createPlatformAccount("PENDING_BALANCE_CREDIT", "NGN", model.AccountTypeLiability,
	)

	transaction := s.createTransaction("pending-balance")

	entries := []model.Entry{
		{
			TransactionID: transaction.ID,
			AccountID:     debitAccount.ID,
			Direction:     model.EntryDirectionDebit,
			AmountMinor:   100000,
			Currency:      "NGN",
		},
		{
			TransactionID: transaction.ID,
			AccountID:     creditAccount.ID,
			Direction:     model.EntryDirectionCredit,
			AmountMinor:   100000,
			Currency:      "NGN",
		},
	}

	s.Require().NoError(s.db.Create(&entries).Error)

	s.assertAccountBalance(debitAccount.ID, 0, 0, 0)
	s.assertAccountBalance(creditAccount.ID, 0, 0, 0)
}

func (s *LedgerRepositorySuite) TestPostedTransactionUpdatesBalances() {
	debitAccount := s.createPlatformAccount("POSTED_BALANCE_DEBIT", "NGN", model.AccountTypeAsset)

	creditAccount := s.createPlatformAccount("POSTED_BALANCE_CREDIT", "NGN", model.AccountTypeLiability)

	transaction := s.createTransaction("posted-balance")

	entries := []model.Entry{
		{
			TransactionID: transaction.ID,
			AccountID:     debitAccount.ID,
			Direction:     model.EntryDirectionDebit,
			AmountMinor:   500000,
			Currency:      "NGN",
		},
		{
			TransactionID: transaction.ID,
			AccountID:     creditAccount.ID,
			Direction:     model.EntryDirectionCredit,
			AmountMinor:   500000,
			Currency:      "NGN",
		},
	}

	s.Require().NoError(s.db.Create(&entries).Error)

	s.Require().NoError(s.postTransaction(transaction))

	s.assertAccountBalance(debitAccount.ID, 500000, 0, 1)

	s.assertAccountBalance(creditAccount.ID, 0, 500000, 1)
}

func (s *LedgerRepositorySuite) TestFailedTransactionDoesNotAffectBalance() {
	transaction := s.createBalancedTransaction("failed-balance")

	entries, err := s.repo.FindEntriesByTransactionID(s.ctx, transaction.ID)

	s.Require().NoError(err)
	s.Require().Len(entries, 2)

	err = s.db.Model(&model.Transaction{}).
		Where("id = ?", transaction.ID).
		Update("status", model.TransactionStatusFailed).
		Error

	s.Require().NoError(err)

	for _, entry := range entries {
		s.assertAccountBalance(entry.AccountID, 0, 0, 0)
	}
}

func (s *LedgerRepositorySuite) TestWalletFundingAndTransferBalances() {
	aliceID := s.createUser()
	bobID := s.createUser()

	aliceWallet := s.createWallet(aliceID, "NGN")
	bobWallet := s.createWallet(bobID, "NGN")

	aliceAccount := s.createWalletAccount(aliceWallet.ID, "NGN")

	bobAccount := s.createWalletAccount(bobWallet.ID, "NGN")

	settlementAccount := s.createPlatformAccount("BALANCE_NGN_SETTLEMENT", "NGN", model.AccountTypeAsset)

	// Fund Alice's wallet with NGN 50,000.
	funding := s.createTransaction("balance-funding")

	fundingEntries := []model.Entry{
		{
			TransactionID: funding.ID,
			AccountID:     settlementAccount.ID,
			Direction:     model.EntryDirectionDebit,
			AmountMinor:   5000000,
			Currency:      "NGN",
		},
		{
			TransactionID: funding.ID,
			AccountID:     aliceAccount.ID,
			Direction:     model.EntryDirectionCredit,
			AmountMinor:   5000000,
			Currency:      "NGN",
		},
	}

	s.Require().NoError(s.db.Create(&fundingEntries).Error)

	s.Require().NoError(s.postTransaction(funding))

	// Alice transfers NGN 15,000 to Bob.
	transfer := s.createTransaction("balance-transfer")

	transferEntries := []model.Entry{
		{
			TransactionID: transfer.ID,
			AccountID:     aliceAccount.ID,
			Direction:     model.EntryDirectionDebit,
			AmountMinor:   1500000,
			Currency:      "NGN",
		},
		{
			TransactionID: transfer.ID,
			AccountID:     bobAccount.ID,
			Direction:     model.EntryDirectionCredit,
			AmountMinor:   1500000,
			Currency:      "NGN",
		},
	}

	s.Require().NoError(s.db.Create(&transferEntries).Error)

	s.Require().NoError(s.postTransaction(transfer))

	s.assertAccountBalance(aliceAccount.ID, 1500000, 5000000, 2)

	s.assertAccountBalance(bobAccount.ID, 0, 1500000, 1)

	s.assertAccountBalance(settlementAccount.ID, 5000000, 0, 1)

	aliceBalance, err := s.repo.FindWalletBalance(s.ctx, aliceWallet.ID, aliceID)

	s.Require().NoError(err)

	s.Require().Equal("3500000", aliceBalance.BalanceMinor.String())

	bobBalance, err := s.repo.FindWalletBalance(s.ctx, bobWallet.ID, bobID)

	s.Require().NoError(err)

	s.Require().Equal("1500000", bobBalance.BalanceMinor.String())
}

func (s *LedgerRepositorySuite) TestWalletBalanceEnforcesOwnership() {
	ownerID := s.createUser()
	anotherUserID := s.createUser()

	wallet := s.createWallet(ownerID, "NGN")

	s.createWalletAccount(wallet.ID, "NGN")

	_, err := s.repo.FindWalletBalance(s.ctx, wallet.ID, anotherUserID)

	s.Require().ErrorIs(err, gorm.ErrRecordNotFound)
}

func (s *LedgerRepositorySuite) TestWalletBalanceExcludesDeletedWallet() {
	userID := s.createUser()

	wallet := s.createWallet(userID, "NGN")

	s.createWalletAccount(wallet.ID, "NGN")

	err := s.db.Exec(`
		UPDATE wallets
		SET deleted_at = NOW()
		WHERE id = ?
	`, wallet.ID).Error

	s.Require().NoError(err)

	_, err = s.repo.FindWalletBalance(s.ctx, wallet.ID, userID)

	s.Require().ErrorIs(err, gorm.ErrRecordNotFound)
}

func (s *LedgerRepositorySuite) TestCannotApplyPostedBalanceTwice() {
	transaction := s.createBalancedTransaction("duplicate-balance-posting")

	s.Require().NoError(s.postTransaction(transaction))

	entries, err := s.repo.FindEntriesByTransactionID(s.ctx, transaction.ID)

	s.Require().NoError(err)
	s.Require().Len(entries, 2)

	err = s.postTransaction(transaction)

	s.requireSQLState(err, "23514")

	for _, entry := range entries {
		switch entry.Direction {
		case model.EntryDirectionDebit:
			s.assertAccountBalance(
				entry.AccountID,
				entry.AmountMinor,
				0,
				1,
			)

		case model.EntryDirectionCredit:
			s.assertAccountBalance(
				entry.AccountID,
				0,
				entry.AmountMinor,
				1,
			)
		}
	}
}

func (s *LedgerRepositorySuite) TestBalanceUpdatesRollback() {
	transaction := s.createBalancedTransaction("balance-rollback")

	entries, err := s.repo.FindEntriesByTransactionID(s.ctx, transaction.ID)

	s.Require().NoError(err)
	s.Require().Len(entries, 2)

	forcedError := errors.New("force transaction rollback")

	err = s.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Model(&model.Transaction{}).
			Where("id = ?", transaction.ID).
			Updates(map[string]any{
				"status":    model.TransactionStatusPosted,
				"posted_at": time.Now().UTC(),
			}).Error

		if err != nil {
			return err
		}

		// Confirm that the trigger has already updated
		// the balance inside this database transaction.
		var balance model.AccountBalance

		err = tx.Where(
			"account_id = ?",
			entries[0].AccountID,
		).First(&balance).Error

		if err != nil {
			return err
		}

		if balance.Version != 1 {
			return errors.New("balance was not updated")
		}

		return forcedError
	})

	s.Require().ErrorIs(err, forcedError)

	for _, entry := range entries {
		s.assertAccountBalance(entry.AccountID, 0, 0, 0)
	}

	found, err := s.repo.FindTransactionByID(s.ctx, transaction.ID)

	s.Require().NoError(err)

	s.Require().Equal(model.TransactionStatusPending, found.Status)

	s.Require().Nil(found.PostedAt)
}
