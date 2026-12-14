package service_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/fredele20/nimbus/internal/modules/ledger/service"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type advisoryLockerStub struct {
	err error
}

func (s *advisoryLockerStub) WithLock(
	ctx context.Context,
	key int64,
	fn func(context.Context) error,
) error {
	if s.err != nil {
		return s.err
	}

	return fn(ctx)
}

type reconciliationRunRepositoryStub struct {
	repository.ReconciliationRunRepository

	run model.ReconciliationRun

	abandonErr  error
	startErr    error
	completeErr error
	failErr     error
	findErr     error

	abandoned int64
	started   int
	completed int
	failed    int

	failureReason string
}

func (s *reconciliationRunRepositoryStub) AbandonRunningRuns(
	ctx context.Context,
) (int64, error) {
	if s.abandonErr != nil {
		return 0, s.abandonErr
	}

	return s.abandoned, nil
}

func (s *reconciliationRunRepositoryStub) StartRun(
	ctx context.Context,
	trigger model.ReconciliationTriggerType,
) (model.ReconciliationRun, error) {
	s.started++

	if s.startErr != nil {
		return model.ReconciliationRun{}, s.startErr
	}

	s.run = model.ReconciliationRun{
		Status:      model.ReconciliationRunStatusRunning,
		TriggerType: trigger,
		StartedAt:   time.Now().UTC(),
	}

	s.run.ID = uuid.New()

	return s.run, nil
}

func (s *reconciliationRunRepositoryStub) CompleteRun(
	ctx context.Context,
	runID uuid.UUID,
	report model.ReconciliationReport,
) error {
	s.completed++

	if s.completeErr != nil {
		return s.completeErr
	}

	s.run.CompletedAt = &report.CompletedAt
	s.run.AccountsChecked = report.AccountsChecked
	s.run.TransactionsChecked = report.TransactionsChecked
	s.run.AccountDiscrepancyCount = int64(len(report.AccountDiscrepancies))
	s.run.TransactionDiscrepancyCount = int64(len(report.TransactionDiscrepancies))

	if report.IsConsistent() {
		s.run.Status = model.ReconciliationRunStatusConsistent
	} else {
		s.run.Status = model.ReconciliationRunStatusInconsistent
	}

	return nil
}

func (s *reconciliationRunRepositoryStub) FailRun(
	ctx context.Context,
	runID uuid.UUID,
	reason string,
) error {
	s.failed++
	s.failureReason = reason

	if s.failErr != nil {
		return s.failErr
	}

	s.run.Status = model.ReconciliationRunStatusFailed
	s.run.FailureReason = &reason

	return nil
}

func (s *reconciliationRunRepositoryStub) FindRunByID(
	ctx context.Context,
	runID uuid.UUID,
) (model.ReconciliationRun, error) {
	if s.findErr != nil {
		return model.ReconciliationRun{}, s.findErr
	}

	return s.run, nil
}

type reconciliationServiceStub struct {
	service.ReconciliationService

	report model.ReconciliationReport
	err    error

	calls int
	runID uuid.UUID
}

func (s *reconciliationServiceStub) ReconcileRun(
	ctx context.Context,
	runID uuid.UUID,
) (model.ReconciliationReport, error) {
	s.calls++
	s.runID = runID

	return s.report, s.err
}

func newCoordinatorTestLogger() *slog.Logger {
	return slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)
}

func newReconciliationCoordinator(
	locker database.AdvisoryLocker,
	runRepo repository.ReconciliationRunRepository,
	reconciliation service.ReconciliationService,
) service.ReconciliationCoordinator {
	return service.NewReconciliationCoordinator(
		locker,
		runRepo,
		reconciliation,
		newCoordinatorTestLogger(),
		0,
	)
}

func TestReconciliationCoordinator(t *testing.T) {
	t.Run("successful reconciliation", func(t *testing.T) {
		runRepo := &reconciliationRunRepositoryStub{}

		reconciliation := &reconciliationServiceStub{
			report: model.ReconciliationReport{
				StartedAt:           time.Now().UTC(),
				CompletedAt:         time.Now().UTC(),
				AccountsChecked:     10,
				TransactionsChecked: 50,
			},
		}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.NoError(t, err)
		require.False(t, result.Skipped)
		require.NotEqual(t, uuid.Nil, result.RunID)
		require.Equal(
			t,
			model.ReconciliationRunStatusConsistent,
			result.Status,
		)

		require.NotNil(t, result.Report)
		require.EqualValues(t, 10, result.Report.AccountsChecked)
		require.EqualValues(t, 50, result.Report.TransactionsChecked)

		require.Equal(t, 1, runRepo.started)
		require.Equal(t, 1, runRepo.completed)
		require.Zero(t, runRepo.failed)

		require.Equal(t, 1, reconciliation.calls)
		require.Equal(t, result.RunID, reconciliation.runID)
	})

	t.Run("inconsistent ledger persists report", func(t *testing.T) {
		runRepo := &reconciliationRunRepositoryStub{}

		reconciliation := &reconciliationServiceStub{
			report: model.ReconciliationReport{
				StartedAt:   time.Now().UTC(),
				CompletedAt: time.Now().UTC(),
				AccountDiscrepancies: []model.AccountBalanceDiscrepancy{
					{},
				},
			},
			err: service.ErrLedgerInconsistent,
		}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerManual,
		)

		require.ErrorIs(t, err, service.ErrLedgerInconsistent)
		require.Equal(
			t,
			model.ReconciliationRunStatusInconsistent,
			result.Status,
		)

		require.NotNil(t, result.Report)
		require.False(t, result.Report.IsConsistent())

		require.Equal(t, 1, runRepo.completed)
		require.Zero(t, runRepo.failed)
	})

	t.Run("another execution holds the lock", func(t *testing.T) {
		runRepo := &reconciliationRunRepositoryStub{}

		reconciliation := &reconciliationServiceStub{}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{
				err: database.ErrAdvisoryLockUnavailable,
			},
			runRepo,
			reconciliation,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.NoError(t, err)
		require.True(t, result.Skipped)
		require.Equal(
			t,
			"reconciliation already running",
			result.SkipReason,
		)

		require.Zero(t, runRepo.started)
		require.Zero(t, reconciliation.calls)
	})

	t.Run("recovers abandoned runs before starting", func(t *testing.T) {
		runRepo := &reconciliationRunRepositoryStub{
			abandoned: 2,
		}

		reconciliation := &reconciliationServiceStub{
			report: model.ReconciliationReport{
				StartedAt:   time.Now().UTC(),
				CompletedAt: time.Now().UTC(),
			},
		}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.NoError(t, err)
		require.Equal(
			t,
			model.ReconciliationRunStatusConsistent,
			result.Status,
		)
		require.Equal(t, 1, runRepo.started)
	})

	t.Run("abandoned run recovery failure stops execution", func(t *testing.T) {
		expectedErr := errors.New("database unavailable")

		runRepo := &reconciliationRunRepositoryStub{
			abandonErr: expectedErr,
		}

		reconciliation := &reconciliationServiceStub{}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		_, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.ErrorIs(t, err, expectedErr)
		require.Zero(t, runRepo.started)
		require.Zero(t, reconciliation.calls)
	})

	t.Run("run creation failure stops execution", func(t *testing.T) {
		expectedErr := errors.New("unable to create run")

		runRepo := &reconciliationRunRepositoryStub{
			startErr: expectedErr,
		}

		reconciliation := &reconciliationServiceStub{}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		_, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.ErrorIs(t, err, expectedErr)
		require.Zero(t, reconciliation.calls)
	})

	t.Run("reconciliation failure marks run failed", func(t *testing.T) {
		expectedErr := errors.New("database query failed")

		runRepo := &reconciliationRunRepositoryStub{}

		reconciliation := &reconciliationServiceStub{
			err: expectedErr,
		}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.ErrorIs(t, err, expectedErr)
		require.Equal(
			t,
			model.ReconciliationRunStatusFailed,
			result.Status,
		)
		require.Equal(t, 1, runRepo.failed)
		require.Zero(t, runRepo.completed)
	})

	t.Run("report persistence failure attempts failure finalization", func(t *testing.T) {
		persistenceErr := errors.New("report insert failed")

		runRepo := &reconciliationRunRepositoryStub{
			completeErr: persistenceErr,
		}

		reconciliation := &reconciliationServiceStub{
			report: model.ReconciliationReport{
				StartedAt:   time.Now().UTC(),
				CompletedAt: time.Now().UTC(),
			},
		}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.ErrorIs(t, err, persistenceErr)
		require.Equal(
			t,
			model.ReconciliationRunStatusFailed,
			result.Status,
		)

		require.Equal(t, 1, runRepo.completed)
		require.Equal(t, 1, runRepo.failed)
	})

	t.Run("failure finalization failure preserves original error", func(t *testing.T) {
		executionErr := errors.New("reconciliation query failed")
		finalizationErr := errors.New("unable to update run")

		runRepo := &reconciliationRunRepositoryStub{
			failErr: finalizationErr,
		}

		reconciliation := &reconciliationServiceStub{
			err: executionErr,
		}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)

		require.ErrorIs(t, err, executionErr)
		require.ErrorIs(t, err, finalizationErr)

		require.Equal(
			t,
			model.ReconciliationRunStatusRunning,
			result.Status,
		)
	})

	t.Run("invalid trigger is rejected", func(t *testing.T) {
		runRepo := &reconciliationRunRepositoryStub{}

		reconciliation := &reconciliationServiceStub{}

		coordinator := newReconciliationCoordinator(
			&advisoryLockerStub{},
			runRepo,
			reconciliation,
		)

		_, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerType("invalid"),
		)

		require.ErrorIs(
			t,
			err,
			repository.ErrInvalidReconciliationTrigger,
		)

		require.Zero(t, runRepo.started)
	})
}

// Compile-time confirmation that the result DTO remains usable.
var _ = dto.ReconciliationExecutionResult{}
