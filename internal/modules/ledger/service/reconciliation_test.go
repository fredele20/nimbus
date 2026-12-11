package service_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type reconciliationRepositoryStub struct {
	reconcile func(context.Context) (
		model.ReconciliationReport,
		error,
	)
}

func (r *reconciliationRepositoryStub) Reconcile(
	ctx context.Context,
) (model.ReconciliationReport, error) {
	return r.reconcile(ctx)
}

func newTestReconciliationLogger() *slog.Logger {
	return slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)
}

func TestReconciliationServiceConsistentLedger(t *testing.T) {
	expected := model.ReconciliationReport{
		AccountsChecked:     10,
		TransactionsChecked: 50,
	}

	repo := &reconciliationRepositoryStub{
		reconcile: func(
			ctx context.Context,
		) (model.ReconciliationReport, error) {
			return expected, nil
		},
	}

	svc := service.NewReconciliationService(
		repo,
		newTestReconciliationLogger(),
		time.Second,
	)

	report, err := svc.Reconcile(context.Background())

	require.NoError(t, err)
	require.True(t, report.IsConsistent())
	require.Equal(t, expected, report)
}

func TestReconciliationServiceAccountDiscrepancy(t *testing.T) {
	expected := model.ReconciliationReport{
		AccountsChecked:     10,
		TransactionsChecked: 50,
		AccountDiscrepancies: []model.AccountBalanceDiscrepancy{
			{
				AccountID: uuid.New(),
				Currency:  "NGN",
				IssueType: model.ReconciliationIssueCreditMismatch,
			},
		},
	}

	repo := &reconciliationRepositoryStub{
		reconcile: func(
			ctx context.Context,
		) (model.ReconciliationReport, error) {
			return expected, nil
		},
	}

	svc := service.NewReconciliationService(
		repo,
		newTestReconciliationLogger(),
		time.Second,
	)

	report, err := svc.Reconcile(context.Background())

	require.ErrorIs(
		t,
		err,
		service.ErrLedgerInconsistent,
	)

	require.False(t, report.IsConsistent())
	require.Equal(t, expected, report)
}

func TestReconciliationServiceTransactionDiscrepancy(t *testing.T) {
	expected := model.ReconciliationReport{
		TransactionsChecked: 50,
		TransactionDiscrepancies: []model.TransactionDiscrepancy{
			{
				TransactionID: uuid.New(),
				Currency:      "NGN",
				IssueType:     model.ReconciliationIssueUnbalancedTransaction,
				EntryCount:    2,
			},
		},
	}

	repo := &reconciliationRepositoryStub{
		reconcile: func(
			ctx context.Context,
		) (model.ReconciliationReport, error) {
			return expected, nil
		},
	}

	svc := service.NewReconciliationService(
		repo,
		newTestReconciliationLogger(),
		time.Second,
	)

	report, err := svc.Reconcile(context.Background())

	require.ErrorIs(
		t,
		err,
		service.ErrLedgerInconsistent,
	)

	require.False(t, report.IsConsistent())
	require.Equal(t, expected, report)
}

func TestReconciliationServiceRepositoryFailure(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	repo := &reconciliationRepositoryStub{
		reconcile: func(
			ctx context.Context,
		) (model.ReconciliationReport, error) {
			return model.ReconciliationReport{}, expectedErr
		},
	}

	svc := service.NewReconciliationService(
		repo,
		newTestReconciliationLogger(),
		time.Second,
	)

	report, err := svc.Reconcile(context.Background())

	require.ErrorIs(t, err, expectedErr)

	require.NotErrorIs(
		t,
		err,
		service.ErrLedgerInconsistent,
	)

	require.Equal(
		t,
		model.ReconciliationReport{},
		report,
	)
}

func TestReconciliationServiceTimeout(t *testing.T) {
	repo := &reconciliationRepositoryStub{
		reconcile: func(
			ctx context.Context,
		) (model.ReconciliationReport, error) {
			<-ctx.Done()

			return model.ReconciliationReport{}, ctx.Err()
		},
	}

	svc := service.NewReconciliationService(
		repo,
		newTestReconciliationLogger(),
		20*time.Millisecond,
	)

	report, err := svc.Reconcile(context.Background())

	require.ErrorIs(t, err, context.DeadlineExceeded)

	require.Equal(
		t,
		model.ReconciliationReport{},
		report,
	)
}

func TestReconciliationServiceCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repo := &reconciliationRepositoryStub{
		reconcile: func(
			ctx context.Context,
		) (model.ReconciliationReport, error) {
			return model.ReconciliationReport{}, ctx.Err()
		},
	}

	svc := service.NewReconciliationService(
		repo,
		newTestReconciliationLogger(),
		time.Second,
	)

	report, err := svc.Reconcile(ctx)

	require.ErrorIs(t, err, context.Canceled)

	require.Equal(
		t,
		model.ReconciliationReport{},
		report,
	)
}

func TestReconciliationServiceDefaultTimeout(t *testing.T) {
	repo := &reconciliationRepositoryStub{
		reconcile: func(
			ctx context.Context,
		) (model.ReconciliationReport, error) {
			deadline, ok := ctx.Deadline()

			require.True(t, ok)

			remaining := time.Until(deadline)

			require.Positive(t, remaining)

			require.LessOrEqual(
				t,
				remaining,
				service.DefaultReconciliationTimeout,
			)

			return model.ReconciliationReport{}, nil
		},
	}

	svc := service.NewReconciliationService(
		repo,
		newTestReconciliationLogger(),
		0,
	)

	_, err := svc.Reconcile(context.Background())

	require.NoError(t, err)
}
