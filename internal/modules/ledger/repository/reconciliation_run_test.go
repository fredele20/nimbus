package repository_test

import (
	"sync"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func (s *LedgerRepositorySuite) startReconciliationRun() model.ReconciliationRun {
	s.T().Helper()

	run, err := s.reconciliationRunRepo.StartRun(s.ctx, model.ReconciliationTriggerScheduled)

	s.Require().NoError(err)
	s.Require().NotEqual(uuid.Nil, run.ID)

	return run
}

func (s *LedgerRepositorySuite) TestStartReconciliationRun() {
	run := s.startReconciliationRun()

	s.Require().Equal(model.ReconciliationRunStatusRunning, run.Status)
	s.Require().Equal(model.ReconciliationTriggerScheduled, run.TriggerType)

	s.Require().False(run.StartedAt.IsZero())
	s.Require().Nil(run.CompletedAt)
	s.Require().Nil(run.FailureReason)

	s.Require().Zero(run.AccountsChecked)
	s.Require().Zero(run.TransactionsChecked)
	s.Require().Zero(run.AccountDiscrepancyCount)
	s.Require().Zero(run.TransactionDiscrepancyCount)
}

func (s *LedgerRepositorySuite) TestStartReconciliationRunInvalidTrigger() {
	_, err := s.reconciliationRunRepo.StartRun(s.ctx, model.ReconciliationTriggerType("invalid"))

	s.Require().ErrorIs(err, repository.ErrInvalidReconciliationTrigger)
}

func (s *LedgerRepositorySuite) TestCompleteConsistentReconciliationRun() {
	s.createPostingWallet()

	run := s.startReconciliationRun()
	report := s.reconcileLedger()

	err := s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report)

	s.Require().NoError(err)

	saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, run.ID)

	s.Require().NoError(err)

	s.Require().Equal(model.ReconciliationRunStatusConsistent, saved.Status)

	s.Require().True(saved.IsTerminal())
	s.Require().NotNil(saved.CompletedAt)
	s.Require().Nil(saved.FailureReason)

	s.Require().Equal(report.AccountsChecked, saved.AccountsChecked)

	s.Require().Equal(report.TransactionsChecked, saved.TransactionsChecked)

	s.Require().Zero(saved.AccountDiscrepancyCount)
	s.Require().Zero(saved.TransactionDiscrepancyCount)

	discrepancies, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 0, 0)

	s.Require().NoError(err)
	s.Require().Empty(discrepancies)
}

func (s *LedgerRepositorySuite) TestCompleteInconsistentReconciliationRun() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		UPDATE ledger_account_balances
		SET credit_total_minor = 1200000
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	run := s.startReconciliationRun()
	report := s.reconcileLedger()

	s.Require().False(report.IsConsistent())

	err = s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report)

	s.Require().NoError(err)

	saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, run.ID)

	s.Require().NoError(err)
	s.Require().Equal(model.ReconciliationRunStatusInconsistent, saved.Status)
	s.Require().Equal(int64(1), saved.AccountDiscrepancyCount)
	s.Require().Zero(saved.TransactionDiscrepancyCount)

	discrepancies, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 100, 0)

	s.Require().NoError(err)
	s.Require().Len(discrepancies, 1)

	issue := discrepancies[0]

	s.Require().Equal(run.ID, issue.RunID)
	s.Require().NotNil(issue.AccountID)
	s.Require().Equal(account.ID, *issue.AccountID)
	s.Require().Nil(issue.TransactionID)
	s.Require().Equal(model.ReconciliationIssueCreditMismatch, issue.IssueType)
	s.Require().NotNil(issue.Currency)
	s.Require().Equal("NGN", *issue.Currency)
	s.Require().NotNil(issue.ExpectedCreditMinor)
	s.Require().NotNil(issue.ActualCreditMinor)
	s.Require().True(issue.ExpectedCreditMinor.Equal(decimal.NewFromInt(1000000)))
	s.Require().True(issue.ActualCreditMinor.Equal(decimal.NewFromInt(1200000)))
}

func (s *LedgerRepositorySuite) TestCompleteReconciliationRunWithMissingBalance() {
	account := s.createPostingWallet()

	err := s.db.Exec(`
		DELETE FROM ledger_account_balances
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	run := s.startReconciliationRun()
	report := s.reconcileLedger()

	s.Require().NoError(s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report))

	discrepancies, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 100, 0)

	s.Require().NoError(err)
	s.Require().Len(discrepancies, 1)

	issue := discrepancies[0]

	s.Require().Equal(model.ReconciliationIssueMissingBalance, issue.IssueType)

	s.Require().Nil(issue.ActualDebitMinor)
	s.Require().Nil(issue.ActualCreditMinor)

	s.Require().NotNil(issue.ExpectedDebitMinor)
	s.Require().NotNil(issue.ExpectedCreditMinor)

	s.Require().True(issue.ExpectedDebitMinor.IsZero())
	s.Require().True(issue.ExpectedCreditMinor.IsZero())
}

func (s *LedgerRepositorySuite) TestCompleteReconciliationRunWithTransactionDiscrepancies() {
	run := s.startReconciliationRun()

	transactionID := uuid.New()

	report := model.ReconciliationReport{
		StartedAt:           time.Now().UTC(),
		CompletedAt:         time.Now().UTC(),
		TransactionsChecked: 1,

		TransactionDiscrepancies: []model.TransactionDiscrepancy{
			{
				TransactionID:    transactionID,
				IssueType:        model.ReconciliationIssueInsufficientEntries,
				EntryCount:       0,
				DebitTotalMinor:  decimal.Zero,
				CreditTotalMinor: decimal.Zero,
			},
		},
	}

	s.Require().NoError(s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report))

	saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, run.ID)

	s.Require().NoError(err)
	s.Require().Equal(model.ReconciliationRunStatusInconsistent, saved.Status)
	s.Require().Equal(int64(1), saved.TransactionDiscrepancyCount)

	discrepancies, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 100, 0)

	s.Require().NoError(err)
	s.Require().Len(discrepancies, 1)

	issue := discrepancies[0]

	s.Require().Nil(issue.AccountID)
	s.Require().NotNil(issue.TransactionID)
	s.Require().Equal(transactionID, *issue.TransactionID)
	s.Require().Nil(issue.Currency)
	s.Require().NotNil(issue.EntryCount)
	s.Require().Zero(*issue.EntryCount)
	s.Require().NotNil(issue.DebitTotalMinor)
	s.Require().NotNil(issue.CreditTotalMinor)
	s.Require().True(issue.DebitTotalMinor.IsZero())
	s.Require().True(issue.CreditTotalMinor.IsZero())
}

func (s *LedgerRepositorySuite) TestFailReconciliationRun() {
	run := s.startReconciliationRun()

	reason := "database connection unavailable"

	s.Require().NoError(s.reconciliationRunRepo.FailRun(s.ctx, run.ID, reason))

	saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, run.ID)

	s.Require().NoError(err)
	s.Require().Equal(model.ReconciliationRunStatusFailed, saved.Status)
	s.Require().True(saved.IsTerminal())
	s.Require().NotNil(saved.CompletedAt)
	s.Require().NotNil(saved.FailureReason)
	s.Require().Equal(reason, *saved.FailureReason)
}

func (s *LedgerRepositorySuite) TestFailReconciliationRunRejectsEmptyReason() {
	run := s.startReconciliationRun()

	err := s.reconciliationRunRepo.FailRun(s.ctx, run.ID, "   ")

	s.Require().ErrorIs(err, repository.ErrInvalidReconciliationFailureReason)
}

func (s *LedgerRepositorySuite) TestCannotFinalizeReconciliationRunTwice() {
	run := s.startReconciliationRun()
	report := s.reconcileLedger()

	s.Require().NoError(s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report))

	err := s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report)

	s.Require().ErrorIs(err, repository.ErrReconciliationRunNotRunning)

	err = s.reconciliationRunRepo.FailRun(s.ctx, run.ID, "unexpected failure")

	s.Require().ErrorIs(err, repository.ErrReconciliationRunNotRunning)
}

func (s *LedgerRepositorySuite) TestAbandonRunningReconciliationRuns() {
	first := s.startReconciliationRun()
	second := s.startReconciliationRun()
	completed := s.startReconciliationRun()

	report := s.reconcileLedger()

	s.Require().NoError(s.reconciliationRunRepo.CompleteRun(s.ctx, completed.ID, report))

	// The test database is isolated and no coordinator
	// or background reconciliation worker is running.
	affected, err := s.reconciliationRunRepo.AbandonRunningRuns(s.ctx)

	s.Require().NoError(err)
	s.Require().Equal(int64(2), affected)

	for _, runID := range []uuid.UUID{
		first.ID,
		second.ID,
	} {
		saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, runID)

		s.Require().NoError(err)
		s.Require().Equal(model.ReconciliationRunStatusAbandoned, saved.Status)
		s.Require().NotNil(saved.CompletedAt)
		s.Require().NotNil(saved.FailureReason)
	}

	saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, completed.ID)
	s.Require().NoError(err)
	s.Require().Equal(model.ReconciliationRunStatusConsistent, saved.Status)

	affected, err = s.reconciliationRunRepo.AbandonRunningRuns(s.ctx)
	s.Require().NoError(err)
	s.Require().Zero(affected)
}

func (s *LedgerRepositorySuite) TestFindLatestReconciliationRun() {
	first := s.startReconciliationRun()
	second := s.startReconciliationRun()

	// Establish deterministic ordering without sleeping.
	err := s.db.Exec(`
		UPDATE ledger_reconciliation_runs
		SET started_at = started_at - INTERVAL '1 hour'
		WHERE id = ?
	`, first.ID).Error

	s.Require().NoError(err)

	latest, err := s.reconciliationRunRepo.FindLatestRun(s.ctx)
	s.Require().NoError(err)
	s.Require().Equal(second.ID, latest.ID)
}

func (s *LedgerRepositorySuite) TestFindNonexistentReconciliationRun() {

	_, err := s.reconciliationRunRepo.FindRunByID(s.ctx, uuid.New())

	s.Require().ErrorIs(err, repository.ErrReconciliationRunNotFound)
}

func (s *LedgerRepositorySuite) TestFindLatestReconciliationRunEmptyHistory() {

	_, err := s.reconciliationRunRepo.FindLatestRun(s.ctx)

	s.Require().ErrorIs(err, repository.ErrReconciliationRunNotFound)
}

func (s *LedgerRepositorySuite) TestReconciliationDiscrepancyPagination() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		UPDATE ledger_account_balances
		SET
			debit_total_minor = debit_total_minor + 50000,
			credit_total_minor = credit_total_minor + 50000
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	run := s.startReconciliationRun()
	report := s.reconcileLedger()

	s.Require().NoError(s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report))

	firstPage, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 1, 0)

	s.Require().NoError(err)
	s.Require().Len(firstPage, 1)

	secondPage, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 1, 1)

	s.Require().NoError(err)
	s.Require().Len(secondPage, 1)
	s.Require().NotEqual(firstPage[0].ID, secondPage[0].ID)

	thirdPage, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 1, 2)

	s.Require().NoError(err)
	s.Require().Empty(thirdPage)
}

func (s *LedgerRepositorySuite) TestReconciliationReportPersistenceRollback() {
	account := s.createPostingWallet()

	s.fundPostingWallet(account.ID, 1000000)

	err := s.db.Exec(`
		UPDATE ledger_account_balances
		SET credit_total_minor = 1200000
		WHERE account_id = ?
	`, account.ID).Error

	s.Require().NoError(err)

	run := s.startReconciliationRun()
	report := s.reconcileLedger()

	s.Require().Len(report.AccountDiscrepancies, 1)

	// Force a unique constraint violation in a later batch.
	// The first batch contains valid, distinct discrepancies.
	issue := report.AccountDiscrepancies[0]

	report.AccountDiscrepancies = nil

	for range 500 {
		distinctIssue := issue
		distinctIssue.AccountID = uuid.New()
		report.AccountDiscrepancies = append(report.AccountDiscrepancies, distinctIssue)
	}

	report.AccountDiscrepancies = append(report.AccountDiscrepancies, report.AccountDiscrepancies[0])

	report.AccountsChecked = 500

	err = s.reconciliationRunRepo.CompleteRun(s.ctx, run.ID, report)

	s.Require().Error(err)

	saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, run.ID)

	s.Require().NoError(err)
	s.Require().Equal(model.ReconciliationRunStatusRunning, saved.Status)
	s.Require().Nil(saved.CompletedAt)
	s.Require().Zero(saved.AccountDiscrepancyCount)

	discrepancies, err := s.reconciliationRunRepo.FindDiscrepanciesByRunID(s.ctx, run.ID, 100, 0)
	s.Require().NoError(err)
	s.Require().Empty(discrepancies)
}

func (s *LedgerRepositorySuite) TestConcurrentReconciliationRunFinalization() {
	run := s.startReconciliationRun()
	report := s.reconcileLedger()

	const workerCount = 10

	start := make(chan struct{})
	results := make(chan error, workerCount)

	var workers sync.WaitGroup

	workers.Add(workerCount)

	for range workerCount {
		go func() {
			defer workers.Done()

			<-start

			results <- s.reconciliationRunRepo.CompleteRun(
				s.ctx,
				run.ID,
				report,
			)
		}()
	}

	close(start)

	workers.Wait()

	close(results)

	var succeeded int
	var rejected int

	for err := range results {
		if err == nil {
			succeeded++
			continue
		}

		s.Require().ErrorIs(err, repository.ErrReconciliationRunNotRunning)

		rejected++
	}

	s.Require().Equal(1, succeeded)
	s.Require().Equal(workerCount-1, rejected)

	saved, err := s.reconciliationRunRepo.FindRunByID(s.ctx, run.ID)

	s.Require().NoError(err)
	s.Require().Equal(model.ReconciliationRunStatusConsistent, saved.Status)
}
