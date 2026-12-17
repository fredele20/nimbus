package repository_test

import (
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func (s *LedgerRepositorySuite) requireSQLState(err error, code string) {
	s.T().Helper()

	s.Require().Error(err)

	var pgErr *pgconn.PgError

	s.Require().ErrorAs(err, &pgErr)
	s.Require().Equal(code, pgErr.Code)
}

func (s *LedgerRepositorySuite) postTransaction(transaction model.Transaction) error {
	return s.db.Model(&model.Transaction{}).
		Where("id = ?", transaction.ID).
		Updates(map[string]any{
			"status":    model.TransactionStatusPosted,
			"posted_at": time.Now().UTC(),
		}).Error
}

func (s *LedgerRepositorySuite) createBalancedTransaction(key string) model.Transaction {
	debitAccount := s.createPlatformAccount(key+"_ASSET", "NGN", model.AccountTypeAsset)

	creditAccount := s.createPlatformAccount(key+"_LIABILITY", "NGN", model.AccountTypeLiability)

	transaction := s.createTransaction(key)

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

	return transaction
}

// func (s *LedgerRepositorySuite) TestWalletAccountCurrencyMismatch() {
// 	userID := s.createUser()
// 	wallet := s.createWallet(userID, "NGN")

// 	account := model.Account{
// 		WalletID:    &wallet.ID,
// 		AccountType: model.AccountTypeLiability,
// 		Currency:    "USD",
// 	}

// 	err := s.db.Create(&account).Error

// 	s.requireSQLState(err, "23503")
// }

func (s *LedgerRepositorySuite) TestEntryAccountCurrencyMismatch() {
	account := s.createPlatformAccount("CURRENCY_MISMATCH", "NGN", model.AccountTypeAsset)

	transaction := s.createTransaction("currency-mismatch")

	entry := model.Entry{
		TransactionID: transaction.ID,
		AccountID:     account.ID,
		Direction:     model.EntryDirectionDebit,
		AmountMinor:   100000,
		Currency:      "USD",
	}

	err := s.db.Create(&entry).Error

	s.requireSQLState(err, "23503")
}

func (s *LedgerRepositorySuite) TestAccountIdentityImmutable() {
	account := s.createPlatformAccount("IMMUTABLE_ACCOUNT", "NGN", model.AccountTypeAsset)

	tests := []struct {
		name   string
		column string
		value  any
	}{
		{
			name:   "currency",
			column: "currency",
			value:  "USD",
		},
		{
			name:   "account type",
			column: "account_type",
			value:  model.AccountTypeLiability,
		},
		{
			name:   "account code",
			column: "code",
			value:  "MODIFIED_ACCOUNT",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			err := s.db.Model(&model.Account{}).
				Where("id = ?", account.ID).
				Update(tt.column, tt.value).Error

			s.requireSQLState(err, "23514")
		})
	}
}

func (s *LedgerRepositorySuite) TestAccountStatusCanChange() {
	account := s.createPlatformAccount(
		"CLOSE_ACCOUNT",
		"NGN",
		model.AccountTypeAsset,
	)

	err := s.db.Model(&model.Account{}).
		Where("id = ?", account.ID).
		Update("status", model.AccountStatusClosed).Error

	s.Require().NoError(err)

	found, err := s.repo.FindAccountByID(
		s.ctx,
		account.ID,
	)

	s.Require().NoError(err)
	s.Require().Equal(model.AccountStatusClosed, found.Status)
}

func (s *LedgerRepositorySuite) TestTransactionMustStartPending() {
	now := time.Now().UTC()

	transaction := model.Transaction{
		IdempotencyKey:  "direct-posting",
		TransactionType: "internal_transfer",
		Status:          model.TransactionStatusPosted,
		PostedAt:        &now,
	}

	err := s.db.Create(&transaction).Error

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestCannotPostEmptyTransaction() {
	transaction := s.createTransaction("empty-transaction")

	err := s.postTransaction(transaction)

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestCannotPostSingleEntryTransaction() {
	account := s.createPlatformAccount(
		"SINGLE_ENTRY_ACCOUNT",
		"NGN",
		model.AccountTypeAsset,
	)

	transaction := s.createTransaction("single-entry")

	entry := model.Entry{
		TransactionID: transaction.ID,
		AccountID:     account.ID,
		Direction:     model.EntryDirectionDebit,
		AmountMinor:   100000,
		Currency:      "NGN",
	}

	s.Require().NoError(s.db.Create(&entry).Error)

	err := s.postTransaction(transaction)

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestCannotPostUnbalancedTransaction() {
	debitAccount := s.createPlatformAccount(
		"UNBALANCED_DEBIT",
		"NGN",
		model.AccountTypeAsset,
	)

	creditAccount := s.createPlatformAccount(
		"UNBALANCED_CREDIT",
		"NGN",
		model.AccountTypeLiability,
	)

	transaction := s.createTransaction("unbalanced-transaction")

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
			AmountMinor:   90000,
			Currency:      "NGN",
		},
	}

	s.Require().NoError(s.db.Create(&entries).Error)

	err := s.postTransaction(transaction)

	s.requireSQLState(err, "23514")

	found, err := s.repo.FindTransactionByID(
		s.ctx,
		transaction.ID,
	)

	s.Require().NoError(err)
	s.Require().Equal(model.TransactionStatusPending, found.Status)
	s.Require().Nil(found.PostedAt)
}

func (s *LedgerRepositorySuite) TestTransactionMustBalancePerCurrency() {
	ngnAccount := s.createPlatformAccount(
		"NGN_ACCOUNT",
		"NGN",
		model.AccountTypeAsset,
	)

	usdAccount := s.createPlatformAccount(
		"USD_ACCOUNT",
		"USD",
		model.AccountTypeLiability,
	)

	transaction := s.createTransaction("cross-currency-unbalanced")

	entries := []model.Entry{
		{
			TransactionID: transaction.ID,
			AccountID:     ngnAccount.ID,
			Direction:     model.EntryDirectionDebit,
			AmountMinor:   100000,
			Currency:      "NGN",
		},
		{
			TransactionID: transaction.ID,
			AccountID:     usdAccount.ID,
			Direction:     model.EntryDirectionCredit,
			AmountMinor:   100000,
			Currency:      "USD",
		},
	}

	s.Require().NoError(s.db.Create(&entries).Error)

	err := s.postTransaction(transaction)

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestCanPostBalancedTransaction() {
	transaction := s.createBalancedTransaction("balanced")

	s.Require().NoError(s.postTransaction(transaction))

	found, err := s.repo.FindTransactionByID(
		s.ctx,
		transaction.ID,
	)

	s.Require().NoError(err)
	s.Require().Equal(model.TransactionStatusPosted, found.Status)
	s.Require().NotNil(found.PostedAt)
}

func (s *LedgerRepositorySuite) TestPostedTransactionImmutable() {
	transaction := s.createBalancedTransaction("immutable-posted")

	s.Require().NoError(s.postTransaction(transaction))

	tests := []struct {
		name    string
		updates map[string]any
	}{
		{
			name: "revert to pending",
			updates: map[string]any{
				"status":    model.TransactionStatusPending,
				"posted_at": nil,
			},
		},
		{
			name: "change idempotency key",
			updates: map[string]any{
				"idempotency_key": "modified-key",
			},
		},
		{
			name: "change transaction type",
			updates: map[string]any{
				"transaction_type": "withdrawal",
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			err := s.db.Model(&model.Transaction{}).
				Where("id = ?", transaction.ID).
				Updates(tt.updates).Error

			s.requireSQLState(err, "23514")
		})
	}
}

func (s *LedgerRepositorySuite) TestCannotAppendEntriesToPostedTransaction() {
	transaction := s.createBalancedTransaction("append-posted")

	s.Require().NoError(s.postTransaction(transaction))

	account := s.createPlatformAccount(
		"APPEND_ACCOUNT",
		"NGN",
		model.AccountTypeAsset,
	)

	entry := model.Entry{
		TransactionID: transaction.ID,
		AccountID:     account.ID,
		Direction:     model.EntryDirectionDebit,
		AmountMinor:   50000,
		Currency:      "NGN",
	}

	err := s.db.Create(&entry).Error

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestFailedTransactionImmutable() {
	transaction := s.createTransaction("failed-transaction")

	err := s.db.Model(&model.Transaction{}).
		Where("id = ?", transaction.ID).
		Update("status", model.TransactionStatusFailed).Error

	s.Require().NoError(err)

	err = s.db.Model(&model.Transaction{}).
		Where("id = ?", transaction.ID).
		Update("status", model.TransactionStatusPending).Error

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestCannotAppendEntriesToFailedTransaction() {
	transaction := s.createTransaction("append-failed")

	err := s.db.Model(&model.Transaction{}).
		Where("id = ?", transaction.ID).
		Update("status", model.TransactionStatusFailed).Error

	s.Require().NoError(err)

	account := s.createPlatformAccount(
		"FAILED_ACCOUNT",
		"NGN",
		model.AccountTypeAsset,
	)

	entry := model.Entry{
		TransactionID: transaction.ID,
		AccountID:     account.ID,
		Direction:     model.EntryDirectionDebit,
		AmountMinor:   100000,
		Currency:      "NGN",
	}

	err = s.db.Create(&entry).Error

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestCannotDeleteLedgerTransaction() {
	transaction := s.createTransaction("delete-transaction")

	err := s.db.Delete(&transaction).Error

	s.requireSQLState(err, "23514")
}

func (s *LedgerRepositorySuite) TestAtomicRollback() {
	account := s.createPlatformAccount(
		"ROLLBACK_ACCOUNT",
		"NGN",
		model.AccountTypeAsset,
	)

	key := "rollback-transaction"

	err := s.db.Transaction(func(tx *gorm.DB) error {
		transaction := model.Transaction{
			IdempotencyKey:  key,
			TransactionType: "internal_transfer",
			Status:          model.TransactionStatusPending,
		}

		if err := tx.Create(&transaction).Error; err != nil {
			return err
		}

		entry := model.Entry{
			TransactionID: transaction.ID,
			AccountID:     account.ID,
			Direction:     model.EntryDirectionDebit,
			AmountMinor:   100000,
			Currency:      "NGN",
		}

		if err := tx.Create(&entry).Error; err != nil {
			return err
		}

		// Posting must fail because the journal is unbalanced.
		return tx.Model(&model.Transaction{}).
			Where("id = ?", transaction.ID).
			Updates(map[string]any{
				"status":    model.TransactionStatusPosted,
				"posted_at": time.Now().UTC(),
			}).Error
	})

	s.requireSQLState(err, "23514")

	_, err = s.repo.FindTransactionByIdempotencyKey(
		s.ctx,
		key,
	)

	s.Require().ErrorIs(err, gorm.ErrRecordNotFound)

	var entryCount int64

	err = s.db.Model(&model.Entry{}).
		Where("account_id = ?", account.ID).
		Count(&entryCount).Error

	s.Require().NoError(err)
	s.Require().Zero(entryCount)
}
