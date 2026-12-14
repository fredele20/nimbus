package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	DefaultReconciliationPageSize = 100
	MaxReconciliationPageSize     = 500
	reconciliationInsertBatchSize = 500
)

var (
	ErrInvalidReconciliationRunID         = errors.New("invalid reconciliation run ID")
	ErrInvalidReconciliationTrigger       = errors.New("invalid reconciliation trigger type")
	ErrReconciliationRunNotFound          = errors.New("reconciliation run not found")
	ErrReconciliationRunNotRunning        = errors.New("reconciliation run is not running")
	ErrInvalidReconciliationReport        = errors.New("invalid reconciliation report")
	ErrInvalidReconciliationFailureReason = errors.New("invalid reconciliation failure reason")
	ErrInvalidReconciliationPagination    = errors.New("invalid reconciliation pagination")
)

type ReconciliationRunRepository interface {
	StartRun(ctx context.Context, trigger model.ReconciliationTriggerType) (model.ReconciliationRun, error)
	CompleteRun(ctx context.Context, runID uuid.UUID, report model.ReconciliationReport) error
	FailRun(ctx context.Context, runID uuid.UUID, reason string) error
	AbandonRunningRuns(ctx context.Context) (int64, error)
	FindRunByID(ctx context.Context, runID uuid.UUID) (model.ReconciliationRun, error)
	FindLatestRun(ctx context.Context) (model.ReconciliationRun, error)
	FindDiscrepanciesByRunID(ctx context.Context, runID uuid.UUID, limit, offset int) ([]model.ReconciliationDiscrepancy, error)
}

type reconciliationRunRepository struct {
	db   *gorm.DB
	runs *database.Repository[model.ReconciliationRun]
}

func NewReconciliationRunRepository(db *gorm.DB) ReconciliationRunRepository {
	return &reconciliationRunRepository{
		db:   db,
		runs: database.NewRepository[model.ReconciliationRun](db),
	}
}

func (r *reconciliationRunRepository) StartRun(ctx context.Context, trigger model.ReconciliationTriggerType) (model.ReconciliationRun, error) {
	switch trigger {
	case model.ReconciliationTriggerScheduled,
		model.ReconciliationTriggerManual:
	default:
		return model.ReconciliationRun{}, ErrInvalidReconciliationTrigger
	}

	run := model.ReconciliationRun{
		Status:      model.ReconciliationRunStatusRunning,
		TriggerType: trigger,
	}

	if err := r.runs.Create(ctx, &run); err != nil {
		return model.ReconciliationRun{}, err
	}

	return run, nil
}

func (r *reconciliationRunRepository) CompleteRun(ctx context.Context, runID uuid.UUID, report model.ReconciliationReport) error {
	if runID == uuid.Nil {
		return ErrInvalidReconciliationRunID
	}

	if err := validateReconciliationReport(report); err != nil {
		return err
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		run, err := r.lockRunningRun(ctx, tx, runID)
		if err != nil {
			return err
		}

		if report.CompletedAt.Before(run.StartedAt) {
			return ErrInvalidReconciliationReport
		}

		discrepancies := buildReconciliationDiscrepancies(runID, report)
		if len(discrepancies) > 0 {
			err := tx.WithContext(ctx).CreateInBatches(&discrepancies, reconciliationInsertBatchSize).Error
			if err != nil {
				return err
			}
		}

		status := model.ReconciliationRunStatusConsistent

		if !report.IsConsistent() {
			status = model.ReconciliationRunStatusInconsistent
		}

		result := tx.WithContext(ctx).
			Model(&model.ReconciliationRun{}).
			Where("id = ?", runID).Where("status = ?", model.ReconciliationRunStatusRunning).
			Updates(map[string]any{
				"status":                        status,
				"completed_at":                  report.CompletedAt.UTC(),
				"accounts_checked":              report.AccountsChecked,
				"transactions_checked":          report.TransactionsChecked,
				"account_discrepancy_count":     int64(len(report.AccountDiscrepancies)),
				"transaction_discrepancy_count": int64(len(report.TransactionDiscrepancies)),
			})
		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected != 1 {
			return ErrReconciliationRunNotRunning
		}

		return nil
	})
}

func (r *reconciliationRunRepository) FailRun(ctx context.Context, runID uuid.UUID, reason string) error {
	if runID == uuid.Nil {
		return ErrInvalidReconciliationRunID
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrInvalidReconciliationFailureReason
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := r.lockRunningRun(ctx, tx, runID)
		if err != nil {
			return err
		}

		result := tx.WithContext(ctx).
			Model(&model.ReconciliationRun{}).
			Where("id = ?", runID).
			Where("status = ?", model.ReconciliationRunStatusRunning).
			Updates(map[string]any{
				"status": model.ReconciliationRunStatusFailed,
				"completed_at": gorm.Expr(
					"GREATEST(clock_timestamp(), started_at)",
				),
				"failure_reason": reason,
			})

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected != 1 {
			return ErrReconciliationRunNotRunning
		}

		return nil
	})
}

// AbandonRunningRuns must only be called by the execution
// coordinator while holding the exclusive reconciliation lock.
//
// The coordinator must acquire the lock before recovering
// abandoned runs and before creating a new run.
func (r *reconciliationRunRepository) AbandonRunningRuns(ctx context.Context) (int64, error) {
	result := r.db.WithContext(ctx).Model(&model.ReconciliationRun{}).Where("status = ?", model.ReconciliationRunStatusRunning).
		Updates(map[string]any{
			"status":         model.ReconciliationRunStatusAbandoned,
			"completed_at":   gorm.Expr("GREATEST(clock_timestamp(), started_at)"),
			"failure_reason": "previous reconciliation execution interrupted",
		})

	if result.Error != nil {
		return 0, result.Error
	}

	return result.RowsAffected, nil
}

func (r *reconciliationRunRepository) FindRunByID(ctx context.Context, runID uuid.UUID) (model.ReconciliationRun, error) {
	if runID == uuid.Nil {
		return model.ReconciliationRun{}, ErrInvalidReconciliationRunID
	}

	run, err := r.runs.FindOneByID(ctx, runID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ReconciliationRun{}, ErrReconciliationRunNotFound
	}

	if err != nil {
		return model.ReconciliationRun{}, err
	}

	return run, nil
}

func (r *reconciliationRunRepository) FindLatestRun(ctx context.Context) (model.ReconciliationRun, error) {
	var run model.ReconciliationRun

	err := r.db.WithContext(ctx).
		Order("started_at DESC").
		Order("id DESC").
		Take(&run).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ReconciliationRun{}, ErrReconciliationRunNotFound
	}

	if err != nil {
		return model.ReconciliationRun{}, err
	}

	return run, nil
}

func (r *reconciliationRunRepository) FindDiscrepanciesByRunID(ctx context.Context, runID uuid.UUID, limit, offset int) ([]model.ReconciliationDiscrepancy, error) {
	if runID == uuid.Nil {
		return nil, ErrInvalidReconciliationRunID
	}

	if limit < 0 || offset < 0 {
		return nil, ErrInvalidReconciliationPagination
	}

	if limit == 0 {
		limit = DefaultReconciliationPageSize
	}

	if limit > MaxReconciliationPageSize {
		limit = MaxReconciliationPageSize
	}

	discrepancies := make([]model.ReconciliationDiscrepancy, 0)

	err := r.db.WithContext(ctx).Where("run_id = ?", runID).
		Order("created_at ASC").
		Order("id ASC").
		Limit(limit).
		Offset(offset).
		Find(&discrepancies).Error

	if err != nil {
		return nil, err
	}

	return discrepancies, nil
}

func (r *reconciliationRunRepository) lockRunningRun(ctx context.Context, tx *gorm.DB, runID uuid.UUID) (model.ReconciliationRun, error) {
	var run model.ReconciliationRun

	err := tx.WithContext(ctx).Clauses(clause.Locking{
		Strength: "UPDATE",
	}).Where("id = ?", runID).Take(&run).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ReconciliationRun{}, ErrReconciliationRunNotFound
	}

	if err != nil {
		return model.ReconciliationRun{}, err
	}

	if run.Status != model.ReconciliationRunStatusRunning {
		return model.ReconciliationRun{}, ErrReconciliationRunNotRunning
	}

	return run, nil
}

func validateReconciliationReport(report model.ReconciliationReport) error {
	if report.StartedAt.IsZero() || report.CompletedAt.IsZero() {
		return ErrInvalidReconciliationReport
	}

	if report.CompletedAt.Before(report.StartedAt) {
		return ErrInvalidReconciliationReport
	}

	if report.AccountsChecked < 0 || report.TransactionsChecked < 0 {
		return ErrInvalidReconciliationReport
	}

	for _, issue := range report.TransactionDiscrepancies {
		if issue.TransactionID == uuid.Nil {
			return ErrInvalidReconciliationReport
		}
	}

	return nil
}

func buildReconciliationDiscrepancies(runID uuid.UUID, report model.ReconciliationReport) []model.ReconciliationDiscrepancy {
	if len(report.AccountDiscrepancies) == 0 && len(report.TransactionDiscrepancies) == 0 {
		return nil
	}
	
	discrepancies := make([]model.ReconciliationDiscrepancy, 0, len(report.AccountDiscrepancies)+len(report.TransactionDiscrepancies))

	for _, issue := range report.AccountDiscrepancies {
		discrepancies = append(discrepancies, model.ReconciliationDiscrepancy{
			RunID:               runID,
			AccountID:           &issue.AccountID,
			IssueType:           issue.IssueType,
			Currency:            &issue.Currency,
			ExpectedDebitMinor:  &issue.ExpectedDebitMinor,
			ActualDebitMinor:    issue.ActualDebitMinor,
			ExpectedCreditMinor: &issue.ExpectedCreditMinor,
			ActualCreditMinor:   issue.ActualCreditMinor,
		})
	}

	for _, issue := range report.TransactionDiscrepancies {
		var currency *string

		if issue.Currency != "" {
			currency = &issue.Currency
		}
		discrepancies = append(discrepancies, model.ReconciliationDiscrepancy{
			RunID:            runID,
			TransactionID:    &issue.TransactionID,
			IssueType:        issue.IssueType,
			Currency:         currency,
			EntryCount:       &issue.EntryCount,
			DebitTotalMinor:  &issue.DebitTotalMinor,
			CreditTotalMinor: &issue.CreditTotalMinor,
		})
	}

	return discrepancies
}
