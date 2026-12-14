package repository_test

import (
	"context"
	"sync"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func (s *LedgerRepositorySuite) reconcileLedger() model.ReconciliationReport {
	s.T().Helper()

	report, err := s.reconciliationRepo.Reconcile(s.ctx)

	s.Require().NoError(err)
	s.Require().False(report.StartedAt.IsZero())
	s.Require().False(report.CompletedAt.IsZero())
	s.Require().False(report.CompletedAt.Before(report.StartedAt))

	return report
}

func (s *LedgerRepositorySuite) assertConsistentLedger(report model.ReconciliationReport) {
	s.T().Helper()

	s.Require().True(report.IsConsistent())
	s.Require().Empty(report.AccountDiscrepancies)
	s.Require().Empty(report.TransactionDiscrepancies)
}

func (s *LedgerRepositorySuite) TestReconcileEmptyLedger() {
	report := s.reconcileLedger()

	s.assertConsistentLedger(report)

	s.Require().Zero(report.AccountsChecked)
	s.Require().Zero(report.TransactionsChecked)
}

func (s *LedgerRepositorySuite) TestReconcileUnusedAccounts() {
	s.createPostingWallet()

	s.createPlatformAccount("UNUSED_SETTLEMENT", "NGN", model.AccountTypeAsset)

	report := s.reconcileLedger()

	s.assertConsistentLedger(report)

	s.Require().Equal(int64(2), report.AccountsChecked)
	s.Require().Zero(report.TransactionsChecked)
}

func (s *LedgerRepositorySuite) TestReconcileSuccessfulPostings() {
	sender := s.createPostingWallet()
	receiver := s.createPostingWallet()

	s.fundPostingWallet(sender.ID, 1000000)

	postingRepo := repository.NewPostingRepository(s.db)

	request := newPostingRequest("reconciliation-transfer", "internal_transfer", sender.ID, receiver.ID, 300000)

	_, err := postingRepo.Post(s.ctx, request)

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.assertConsistentLedger(report)

	s.Require().Equal(int64(3), report.AccountsChecked)
	s.Require().Equal(int64(2), report.TransactionsChecked)
}

func (s *LedgerRepositorySuite) TestReconcileIgnoresPendingTransactions() {
	s.createBalancedTransaction("reconciliation-pending")

	report := s.reconcileLedger()

	s.assertConsistentLedger(report)

	s.Require().Equal(int64(2), report.AccountsChecked)
	s.Require().Zero(report.TransactionsChecked)
}

func (s *LedgerRepositorySuite) TestReconcileIgnoresFailedTransactions() {
	transaction := s.createBalancedTransaction("reconciliation-failed")

	err := s.db.Model(&model.Transaction{}).
		Where("id = ?", transaction.ID).
		Update("status", model.TransactionStatusFailed).
		Error

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.assertConsistentLedger(report)

	s.Require().Equal(int64(2), report.AccountsChecked)
	s.Require().Zero(report.TransactionsChecked)
}

func (s *LedgerRepositorySuite) TestReconcileMissingBalanceProjection() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		DELETE FROM ledger_account_balances
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())
	s.Require().Len(report.AccountDiscrepancies, 1)
	s.Require().Empty(report.TransactionDiscrepancies)

	issue := report.AccountDiscrepancies[0]

	s.Require().Equal(account.ID, issue.AccountID)
	s.Require().Equal("NGN", issue.Currency)

	s.Require().Equal(model.ReconciliationIssueMissingBalance, issue.IssueType)

	s.Require().True(issue.ExpectedDebitMinor.IsZero())

	s.Require().True(issue.ExpectedCreditMinor.Equal(decimal.NewFromInt(1000000)))

	s.Require().Nil(issue.ActualDebitMinor)
	s.Require().Nil(issue.ActualCreditMinor)
}

func (s *LedgerRepositorySuite) TestReconcileIncorrectDebitTotal() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		UPDATE ledger_account_balances
		SET debit_total_minor = 50000
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())
	s.Require().Len(report.AccountDiscrepancies, 1)
	s.Require().Empty(report.TransactionDiscrepancies)

	issue := report.AccountDiscrepancies[0]

	s.Require().Equal(account.ID, issue.AccountID)

	s.Require().Equal(model.ReconciliationIssueDebitMismatch, issue.IssueType)

	s.Require().True(issue.ExpectedDebitMinor.IsZero())

	s.Require().NotNil(issue.ActualDebitMinor)

	s.Require().True(issue.ActualDebitMinor.Equal(decimal.NewFromInt(50000)))
}

func (s *LedgerRepositorySuite) TestReconcileIncorrectCreditTotal() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		UPDATE ledger_account_balances
		SET credit_total_minor = 1200000
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())
	s.Require().Len(report.AccountDiscrepancies, 1)
	s.Require().Empty(report.TransactionDiscrepancies)

	issue := report.AccountDiscrepancies[0]

	s.Require().Equal(account.ID, issue.AccountID)

	s.Require().Equal(model.ReconciliationIssueCreditMismatch, issue.IssueType)

	s.Require().True(issue.ExpectedCreditMinor.Equal(decimal.NewFromInt(1000000)))

	s.Require().NotNil(issue.ActualCreditMinor)

	s.Require().True(issue.ActualCreditMinor.Equal(decimal.NewFromInt(1200000)))
}

func (s *LedgerRepositorySuite) TestReconcileCorrectNetBalanceWithIncorrectTotals() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		UPDATE ledger_account_balances
		SET
			debit_total_minor = debit_total_minor + 200000,
			credit_total_minor = credit_total_minor + 200000
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())
	s.Require().Len(report.AccountDiscrepancies, 2)

	issueTypes := make([]model.ReconciliationIssueType, 0, len(report.AccountDiscrepancies))

	for _, issue := range report.AccountDiscrepancies {
		s.Require().Equal(account.ID, issue.AccountID)

		s.Require().NotNil(issue.ActualDebitMinor)
		s.Require().NotNil(issue.ActualCreditMinor)

		expectedBalance := issue.ExpectedCreditMinor.Sub(issue.ExpectedDebitMinor)

		actualBalance := issue.ActualCreditMinor.Sub(*issue.ActualDebitMinor)

		s.Require().True(expectedBalance.Equal(actualBalance))

		issueTypes = append(issueTypes, issue.IssueType)
	}

	s.Require().ElementsMatch([]model.ReconciliationIssueType{
		model.ReconciliationIssueDebitMismatch,
		model.ReconciliationIssueCreditMismatch,
	},
		issueTypes,
	)
}

func (s *LedgerRepositorySuite) TestReconcileDoesNotModifyCorruptedBalance() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		UPDATE ledger_account_balances
		SET credit_total_minor = 1500000
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	before, err := s.repo.FindAccountBalance(s.ctx, account.ID)

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())

	after, err := s.repo.FindAccountBalance(s.ctx, account.ID)

	s.Require().NoError(err)

	s.Require().Equal(before, after)
}

func (s *LedgerRepositorySuite) TestReconcileUnbalancedPostedTransaction() {
	transaction := s.createBalancedTransaction("reconciliation-unbalanced")

	s.Require().NoError(s.postTransaction(transaction))

	// Deliberately bypass database integrity protections.
	// This must only happen in the isolated test database.
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`
			ALTER TABLE ledger_entries
			DISABLE TRIGGER USER
		`).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			UPDATE ledger_entries
			SET amount_minor = amount_minor + 50000
			WHERE transaction_id = ?
			  AND direction = 'debit'
		`, transaction.ID).Error; err != nil {
			return err
		}

		return tx.Exec(`
			ALTER TABLE ledger_entries
			ENABLE TRIGGER USER
		`).Error
	})

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())
	s.Require().Len(report.TransactionDiscrepancies, 1)
	s.Require().Len(report.AccountDiscrepancies, 1)

	issue := report.TransactionDiscrepancies[0]

	s.Require().Equal(transaction.ID, issue.TransactionID)
	s.Require().Equal("NGN", issue.Currency)
	s.Require().Equal(int64(2), issue.EntryCount)

	s.Require().Equal(model.ReconciliationIssueUnbalancedTransaction, issue.IssueType)

	s.Require().False(issue.DebitTotalMinor.Equal(issue.CreditTotalMinor))
}

func (s *LedgerRepositorySuite) TestReconcilePostedTransactionWithoutEntries() {
	transaction := s.createBalancedTransaction("reconciliation-empty-posted")

	s.Require().NoError(s.postTransaction(transaction))

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`
			ALTER TABLE ledger_entries
			DISABLE TRIGGER USER
		`).Error; err != nil {
			return err
		}

		if err := tx.Exec(`
			DELETE FROM ledger_entries
			WHERE transaction_id = ?
		`, transaction.ID).Error; err != nil {
			return err
		}

		return tx.Exec(`
			ALTER TABLE ledger_entries
			ENABLE TRIGGER USER
		`).Error
	})

	s.Require().NoError(err)

	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())
	s.Require().Len(report.TransactionDiscrepancies, 1)
	s.Require().Len(report.AccountDiscrepancies, 2)

	issue := report.TransactionDiscrepancies[0]

	s.Require().Equal(transaction.ID, issue.TransactionID)
	s.Require().Zero(issue.EntryCount)

	s.Require().Equal(model.ReconciliationIssueInsufficientEntries, issue.IssueType)
}

func (s *LedgerRepositorySuite) TestReconcileDuringConcurrentPostings() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()

	receiver := s.createPostingWallet()

	settlement := s.createPlatformAccount("RECONCILIATION_SETTLEMENT", "NGN", model.AccountTypeAsset)

	postingRepo := repository.NewPostingRepository(s.db)
	reconciliationRepo := repository.NewReconciliationRepository(s.db)

	const postingCount = 20
	const reconciliationCount = 10
	const amount int64 = 100000

	requests := make([]dto.PostingRequest, 0, postingCount)

	for range postingCount {
		requests = append(requests, newPostingRequest(uuid.NewString(), "wallet_funding", settlement.ID, receiver.ID, amount))
	}

	type reconciliationResult struct {
		Report model.ReconciliationReport
		Err    error
	}

	postingResults := make(chan error, postingCount)

	reconciliationResults := make(chan reconciliationResult, reconciliationCount)

	start := make(chan struct{})

	var ready sync.WaitGroup
	var workers sync.WaitGroup

	workerCount := postingCount + reconciliationCount

	ready.Add(workerCount)
	workers.Add(workerCount)

	for _, request := range requests {
		go func(request dto.PostingRequest) {
			defer workers.Done()

			ready.Done()

			<-start

			_, err := postingRepo.Post(ctx, request)

			postingResults <- err
		}(request)
	}

	for range reconciliationCount {
		go func() {
			defer workers.Done()

			ready.Done()

			<-start

			report, err := reconciliationRepo.Reconcile(ctx)

			reconciliationResults <- reconciliationResult{
				Report: report,
				Err:    err,
			}
		}()
	}

	ready.Wait()

	close(start)

	workers.Wait()

	close(postingResults)
	close(reconciliationResults)

	for err := range postingResults {
		s.Require().NoError(err)
	}

	for result := range reconciliationResults {
		s.Require().NoError(result.Err)

		s.assertConsistentLedger(result.Report)

		s.Require().Equal(int64(2), result.Report.AccountsChecked)

		s.Require().GreaterOrEqual(result.Report.TransactionsChecked, int64(0))

		s.Require().LessOrEqual(result.Report.TransactionsChecked, int64(postingCount))
	}

	report := s.reconcileLedger()

	s.assertConsistentLedger(report)

	s.Require().Equal(int64(postingCount), report.TransactionsChecked)

	expectedTotal := int64(postingCount) * amount

	s.assertAccountBalance(receiver.ID, 0, expectedTotal, int64(postingCount))

	s.assertAccountBalance(settlement.ID, expectedTotal, 0, int64(postingCount))
}

func (s *LedgerRepositorySuite) TestReconcileCancelledContext() {
	ctx, cancel := context.WithCancel(s.ctx)

	cancel()

	repo := repository.NewReconciliationRepository(s.db)

	report, err := repo.Reconcile(ctx)

	s.Require().ErrorIs(err, context.Canceled)

	s.Require().Equal(model.ReconciliationReport{}, report)
}

func (s *LedgerRepositorySuite) TestReconcileRetriesWithFreshSnapshotAfterLockContention() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Transaction A acquires the scan lock and keeps it until
	// the test explicitly commits it.
	lockingTx := s.db.Begin()
	s.Require().NoError(lockingTx.Error)

	var acquired bool
	err := lockingTx.Raw(
		"SELECT pg_try_advisory_xact_lock(?)",
		database.AdvisoryLockKeyLedgerReconciliationScan,
	).Scan(&acquired).Error

	s.Require().NoError(err)
	s.Require().True(acquired)

	// Start reconciliation while Transaction A owns the lock.
	type reconciliationResult struct {
		report model.ReconciliationReport
		err    error
	}

	resultCh := make(chan reconciliationResult, 1)

	go func() {
		report, err := s.reconciliationRepo.Reconcile(ctx)
		resultCh <- reconciliationResult{
			report: report,
			err:    err,
		}
	}()

	// Give the reconciliation goroutine time to encounter
	// the held lock and enter its retry cycle.
	time.Sleep(150 * time.Millisecond)

	select {
	case result := <-resultCh:
		s.Require().NoError(result.err)
		s.Fail("reconciliation completed while another transaction held the scan lock")

	default:
	}

	// Insert an account after the first reconciliation attempt
	// has encountered the lock contention.
	code := "snapshot-test-" + uuid.NewString()

	account := model.Account{
		Code:        &code,
		AccountType: model.AccountTypeAsset,
		Currency:    "NGN",
		Status:      model.AccountStatusActive,
	}

	s.Require().NoError(s.db.WithContext(ctx).Create(&account).Error)

	// Releasing Transaction A releases its transaction-scoped
	// advisory lock.
	s.Require().NoError(lockingTx.Commit().Error)

	// The retry must use a fresh transaction snapshot and see
	// the account inserted above.
	select {
	case result := <-resultCh:
		s.Require().NoError(result.err)
		s.Require().Equal(int64(1), result.report.AccountsChecked)

	case <-ctx.Done():
		s.FailNow("reconciliation did not finish after the scan lock was released")
	}
}
