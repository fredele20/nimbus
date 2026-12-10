package repository_test

import (
	"context"
	"database/sql"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"gorm.io/gorm"
)

func (s *LedgerRepositorySuite) TestPostingRejectsStaleTransactionSnapshot() {
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Second)
	defer cancel()

	transaction := s.createBalancedTransaction("stale-transaction-snapshot")

	entries, err := s.repo.FindEntriesByTransactionID(ctx, transaction.ID)

	s.Require().NoError(err)
	s.Require().Len(entries, 2)

	// Transaction A starts with REPEATABLE READ.
	txA := s.db.WithContext(ctx).Begin(&sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})

	s.Require().NoError(txA.Error)

	defer txA.Rollback()

	// Establish Transaction A's snapshot.
	var entryCount int64

	err = txA.Model(&model.Entry{}).
		Where("transaction_id = ?", transaction.ID).
		Count(&entryCount).Error

	s.Require().NoError(err)
	s.Require().Equal(int64(2), entryCount)

	// Transaction B inserts an additional debit entry.
	// This makes the journal unbalanced.
	err = s.db.WithContext(ctx).Transaction(
		func(txB *gorm.DB) error {
			entry := model.Entry{
				TransactionID: transaction.ID,
				AccountID:     entries[0].AccountID,
				Direction:     model.EntryDirectionDebit,
				AmountMinor:   50000,
				Currency:      "NGN",
			}

			return txB.Create(&entry).Error
		},
	)

	s.Require().NoError(err)

	// Transaction A still sees its original snapshot.
	err = txA.Model(&model.Entry{}).
		Where("transaction_id = ?", transaction.ID).
		Count(&entryCount).Error

	s.Require().NoError(err)
	s.Require().Equal(int64(2), entryCount)

	// Transaction A attempts to post using its stale snapshot.
	err = txA.Model(&model.Transaction{}).
		Where("id = ?", transaction.ID).
		Updates(map[string]any{
			"status":    model.TransactionStatusPosted,
			"posted_at": time.Now().UTC(),
		}).Error

	// PostgreSQL must reject the stale transaction.
	s.requireSQLState(err, "40001")

	s.Require().NoError(txA.Rollback().Error)

	// Verify that the journal remains pending.
	found, err := s.repo.FindTransactionByID(ctx, transaction.ID)

	s.Require().NoError(err)

	s.Require().Equal(model.TransactionStatusPending, found.Status)

	s.Require().Nil(found.PostedAt)

	// All three entries must still exist.
	persistedEntries, err := s.repo.FindEntriesByTransactionID(ctx, transaction.ID)

	s.Require().NoError(err)
	s.Require().Len(persistedEntries, 3)

	// No balance projection must have been updated.
	for _, entry := range persistedEntries {
		s.assertAccountBalance(entry.AccountID, 0, 0, 0)
	}

	// A fresh posting attempt must also fail because
	// the journal is now unbalanced.
	err = s.postTransaction(transaction)

	s.requireSQLState(err, "23514")
}
