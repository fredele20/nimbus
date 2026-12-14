package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/dto"
	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/fredele20/nimbus/internal/platform/database"
)

const DefaultReconciliationFinalizationTimeout = 30 * time.Second

type ReconciliationCoordinator interface {
	Execute(ctx context.Context, trigger model.ReconciliationTriggerType) (dto.ReconciliationExecutionResult, error)
}

type reconciliationCoordinator struct {
	locker              database.AdvisoryLocker
	runRepo             repository.ReconciliationRunRepository
	reconciliation      ReconciliationService
	logger              *slog.Logger
	finalizationTimeout time.Duration
}

func NewReconciliationCoordinator(
	locker database.AdvisoryLocker,
	runRepo repository.ReconciliationRunRepository,
	reconciliation ReconciliationService,
	logger *slog.Logger,
	finalizationTimeout time.Duration,
) ReconciliationCoordinator {
	if finalizationTimeout <= 0 {
		finalizationTimeout =
			DefaultReconciliationFinalizationTimeout
	}

	return &reconciliationCoordinator{
		locker:              locker,
		runRepo:             runRepo,
		reconciliation:      reconciliation,
		logger:              logger.With("module", "ledger", "component", "reconciliation_coordinator"),
		finalizationTimeout: finalizationTimeout,
	}
}

func (c *reconciliationCoordinator) Execute(ctx context.Context, trigger model.ReconciliationTriggerType) (dto.ReconciliationExecutionResult, error) {
	switch trigger {
	case model.ReconciliationTriggerScheduled,
		model.ReconciliationTriggerManual:
	default:
		return dto.ReconciliationExecutionResult{},
			repository.ErrInvalidReconciliationTrigger
	}

	var result dto.ReconciliationExecutionResult

	err := c.locker.WithLock(ctx, database.AdvisoryLockKeyLedgerReconciliation, func(lockCtx context.Context) error {
		var executionErr error

		result, executionErr = c.execute(
			lockCtx,
			trigger,
		)

		return executionErr
	},
	)

	if errors.Is(err, database.ErrAdvisoryLockUnavailable) {
		c.logger.InfoContext(ctx, "reconciliation execution skipped", "reason", "another execution holds the lock", "trigger_type", trigger)

		return dto.ReconciliationExecutionResult{
			Skipped:    true,
			SkipReason: "reconciliation already running",
		}, nil
	}

	if err != nil {
		return result, err
	}

	return result, nil
}

func (c *reconciliationCoordinator) execute(ctx context.Context, trigger model.ReconciliationTriggerType) (dto.ReconciliationExecutionResult, error) {
	abandoned, err := c.runRepo.AbandonRunningRuns(ctx)
	if err != nil {
		return dto.ReconciliationExecutionResult{},
			fmt.Errorf("recover abandoned reconciliation runs: %w", err)
	}

	if abandoned > 0 {
		c.logger.WarnContext(ctx, "abandoned reconciliation runs recovered", "count", abandoned)
	}

	run, err := c.runRepo.StartRun(ctx, trigger)
	if err != nil {
		return dto.ReconciliationExecutionResult{},
			fmt.Errorf("start reconciliation run: %w", err)
	}

	result := dto.ReconciliationExecutionResult{
		RunID:  run.ID,
		Status: model.ReconciliationRunStatusRunning,
	}

	logger := c.logger.With("reconciliation_id", run.ID.String(), "trigger_type", trigger)

	report, executionErr := c.reconciliation.ReconcileRun(ctx, run.ID)

	if executionErr != nil &&
		!errors.Is(executionErr, ErrLedgerInconsistent) {
		return c.handleFailure(ctx, logger, result, executionErr, "reconciliation execution failed")
	}

	result.Report = &report

	finalizationCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.finalizationTimeout)

	persistenceErr := c.runRepo.CompleteRun(finalizationCtx, run.ID, report)

	cancel()

	if persistenceErr != nil {
		logger.ErrorContext(ctx, "reconciliation report persistence failed", "error", persistenceErr)

		return c.handleFailure(ctx, logger, result, errors.Join(executionErr, persistenceErr), "reconciliation report persistence failed")
	}

	if report.IsConsistent() {
		result.Status = model.ReconciliationRunStatusConsistent
	} else {
		result.Status = model.ReconciliationRunStatusInconsistent
	}

	logger.InfoContext(
		ctx,
		"reconciliation run finalized",
		"status", result.Status,
		"accounts_checked", report.AccountsChecked,
		"transactions_checked", report.TransactionsChecked,
		"account_discrepancies", len(report.AccountDiscrepancies),
		"transaction_discrepancies", len(report.TransactionDiscrepancies),
	)

	return result, executionErr
}

func (c *reconciliationCoordinator) handleFailure(ctx context.Context, logger *slog.Logger, result dto.ReconciliationExecutionResult, executionErr error, reason string) (dto.ReconciliationExecutionResult, error) {
	finalizationCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.finalizationTimeout)
	defer cancel()

	err := c.runRepo.FailRun(finalizationCtx, result.RunID, reason)

	if err == nil {
		result.Status = model.ReconciliationRunStatusFailed

		return result, executionErr
	}

	// A previous commit may have succeeded even though
	// the application received a database connection error.
	// Check the persisted state before reporting the outcome.
	run, lookupErr := c.runRepo.FindRunByID(finalizationCtx, result.RunID)

	if lookupErr == nil {
		result.Status = run.Status
	}

	logger.ErrorContext(
		ctx,
		"unable to finalize failed reconciliation run",
		"error", err,
		"lookup_error", lookupErr,
		"execution_error", executionErr,
		"persisted_status", result.Status,
	)

	return result, errors.Join(executionErr, fmt.Errorf("persist reconciliation failure: %w", err), lookupErr)
}
