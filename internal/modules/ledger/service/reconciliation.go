package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/google/uuid"
)

const DefaultReconciliationTimeout = 2 * time.Minute

var ErrLedgerInconsistent = errors.New("ledger reconciliation detected inconsistencies")

type ReconciliationService interface {
	Reconcile(ctx context.Context) (model.ReconciliationReport, error)
	ReconcileRun(ctx context.Context, runID uuid.UUID) (model.ReconciliationReport, error)
}

type reconciliationService struct {
	repo    repository.ReconciliationRepository
	logger  *slog.Logger
	timeout time.Duration
}

func NewReconciliationService(
	repo repository.ReconciliationRepository,
	logger *slog.Logger,
	timeout time.Duration,
) ReconciliationService {
	if timeout <= 0 {
		timeout = DefaultReconciliationTimeout
	}

	return &reconciliationService{
		repo: repo,
		logger: logger.With(
			"module", "ledger",
			"component", "reconciliation",
		),
		timeout: timeout,
	}
}

func (r *reconciliationService) Reconcile(ctx context.Context) (model.ReconciliationReport, error) {
	return r.ReconcileRun(ctx, uuid.New())
}

func (r *reconciliationService) ReconcileRun(ctx context.Context, runID uuid.UUID) (model.ReconciliationReport, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	logger := r.logger.With("reconciliation_id", runID.String())

	startedAt := time.Now()

	logger.InfoContext(ctx, "ledger reconciliation started", "timeout", r.timeout.String())

	report, err := r.repo.Reconcile(ctx)

	duration := time.Since(startedAt)

	if err != nil {
		logger.ErrorContext(
			ctx,
			"ledger reconciliation execution failed",
			"error", err,
			"duration_ms", duration.Milliseconds(),
		)

		return model.ReconciliationReport{}, fmt.Errorf("reconcile ledger: %w", err)
	}

	logger = logger.With(
		"account_checked", report.AccountsChecked,
		"transaction_checked", report.TransactionsChecked,
		"account_discrepancies", len(report.AccountDiscrepancies),
		"transaction_discrepancies", len(report.TransactionDiscrepancies),
		"duration_ms", duration.Milliseconds(),
	)

	if !report.IsConsistent() {
		logger.ErrorContext(ctx, "ledger reconciliation detected inconsistencies")

		r.logDiscrepancies(ctx, logger, report)

		return report, ErrLedgerInconsistent
	}

	logger.InfoContext(ctx, "ledger reconciliation completed successfully")

	return report, nil
}

func (r *reconciliationService) logDiscrepancies(ctx context.Context, logger *slog.Logger, report model.ReconciliationReport) {
	const maxLoggedDiscrepancies = 100

	logged := 0

	for _, issue := range report.AccountDiscrepancies {
		if logged >= maxLoggedDiscrepancies {
			break
		}

		logger.ErrorContext(
			ctx,
			"ledger account balance discrepancy detected",
			"account_id", issue.AccountID,
			"currency", issue.Currency,
			"issue_type", issue.IssueType,
		)

		logged++
	}

	for _, issue := range report.TransactionDiscrepancies {
		if logged >= maxLoggedDiscrepancies {
			break
		}

		logger.ErrorContext(
			ctx,
			"ledger transaction discrepancy detected",
			"transaction_id", issue.TransactionID,
			"currency", issue.Currency,
			"issue_type", issue.IssueType,
			"entry_count", issue.EntryCount,
		)
		logged++
	}

	total := len(report.AccountDiscrepancies) + len(report.TransactionDiscrepancies)
	if total > logged {
		logger.WarnContext(
			ctx,
			"additional reconciliation discrepancies omitted from logs",
			"total_discrepancies", total,
			"logged_discrepancies", logged,
			"omitted_discrepancies", total-logged,
		)
	}
}
