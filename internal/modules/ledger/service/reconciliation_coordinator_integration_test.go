package service_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/fredele20/nimbus/internal/modules/ledger/model"
	"github.com/fredele20/nimbus/internal/modules/ledger/repository"
	"github.com/fredele20/nimbus/internal/modules/ledger/service"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/fredele20/nimbus/internal/platform/testdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestReconciliationCoordinatorIntegration(t *testing.T) {
	t.Run("persists a successful reconciliation run", func(t *testing.T) {
		db := newReconciliationIntegrationDB(t)

		runRepo := repository.NewReconciliationRunRepository(db)
		reconciliationRepo := repository.NewReconciliationRepository(db)

		coordinator := newIntegrationCoordinator(
			db,
			runRepo,
			reconciliationRepo,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerManual,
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
		require.True(t, result.Report.IsConsistent())

		persistedRun, err := runRepo.FindRunByID(
			context.Background(),
			result.RunID,
		)

		require.NoError(t, err)
		require.Equal(
			t,
			model.ReconciliationRunStatusConsistent,
			persistedRun.Status,
		)
		require.Equal(
			t,
			model.ReconciliationTriggerManual,
			persistedRun.TriggerType,
		)
		require.NotNil(t, persistedRun.CompletedAt)
	})

	t.Run("skips concurrent execution while another coordinator holds the lock", func(t *testing.T) {
		db := newReconciliationIntegrationDB(t)

		runRepo := repository.NewReconciliationRunRepository(db)
		reconciliationRepo := repository.NewReconciliationRepository(db)

		blockingRepo := &blockingReconciliationRepository{
			ReconciliationRepository: reconciliationRepo,
			entered:                  make(chan struct{}),
			release:                  make(chan struct{}),
		}

		locker := newIntegrationLocker(db)
		logger := integrationLogger()

		firstCoordinator := service.NewReconciliationCoordinator(
			locker,
			runRepo,
			service.NewReconciliationService(
				blockingRepo,
				logger,
				time.Minute,
			),
			logger,
			time.Second*10,
		)

		secondCoordinator := service.NewReconciliationCoordinator(
			locker,
			runRepo,
			service.NewReconciliationService(
				reconciliationRepo,
				logger,
				time.Minute,
			),
			logger,
			time.Second*10,
		)

		// Run the first coordinator asynchronously. It will acquire
		// the real PostgreSQL advisory lock and block during reconciliation.
		firstResult := make(chan error, 1)

		go func() {
			_, err := firstCoordinator.Execute(
				context.Background(),
				model.ReconciliationTriggerScheduled,
			)
			firstResult <- err
		}()

		select {
		case <-blockingRepo.entered:
			// The first coordinator now holds the advisory lock.
		case <-time.After(10 * time.Second):
			t.Fatal("first coordinator did not reach reconciliation")
		}

		// The second coordinator must fail to acquire the same lock.
		secondResult, err := secondCoordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerManual,
		)

		require.NoError(t, err)
		require.True(t, secondResult.Skipped)
		require.Equal(
			t,
			"reconciliation already running",
			secondResult.SkipReason,
		)

		var runCount int64
		require.NoError(t,
			db.Model(&model.ReconciliationRun{}).Count(&runCount).Error,
		)
		require.Equal(t, int64(1), runCount)

		// Allow the first coordinator to finish and release its lock.
		close(blockingRepo.release)

		select {
		case err := <-firstResult:
			require.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Fatal("first coordinator did not finish")
		}

		// The lock must have been released. A new execution should now work.
		thirdResult, err := secondCoordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerManual,
		)

		require.NoError(t, err)
		require.False(t, thirdResult.Skipped)
		require.Equal(
			t,
			model.ReconciliationRunStatusConsistent,
			thirdResult.Status,
		)
	})

	t.Run("abandons stale running runs before starting a new run", func(t *testing.T) {
		db := newReconciliationIntegrationDB(t)

		runRepo := repository.NewReconciliationRunRepository(db)
		reconciliationRepo := repository.NewReconciliationRepository(db)

		staleRun, err := runRepo.StartRun(
			context.Background(),
			model.ReconciliationTriggerScheduled,
		)
		require.NoError(t, err)

		coordinator := newIntegrationCoordinator(
			db,
			runRepo,
			reconciliationRepo,
		)

		result, err := coordinator.Execute(
			context.Background(),
			model.ReconciliationTriggerManual,
		)

		require.NoError(t, err)
		require.False(t, result.Skipped)
		require.NotEqual(t, staleRun.ID, result.RunID)

		persistedStaleRun, err := runRepo.FindRunByID(
			context.Background(),
			staleRun.ID,
		)

		require.NoError(t, err)
		require.Equal(
			t,
			model.ReconciliationRunStatusAbandoned,
			persistedStaleRun.Status,
		)
		require.NotNil(t, persistedStaleRun.CompletedAt)

		persistedNewRun, err := runRepo.FindRunByID(
			context.Background(),
			result.RunID,
		)

		require.NoError(t, err)
		require.Equal(
			t,
			model.ReconciliationRunStatusConsistent,
			persistedNewRun.Status,
		)
	})
}

func newReconciliationIntegrationDB(t *testing.T) *gorm.DB {
	t.Helper()

	db := testdb.NewPostgres(t)

	sqlDB, err := db.DB()
	require.NoError(t, err)

	// The advisory locker reserves one connection while the coordinator
	// performs database operations through GORM on other connections.
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)

	return db
}

func newIntegrationLocker(db *gorm.DB) database.AdvisoryLocker {
	sqlDB, err := db.DB()
	if err != nil {
		panic(err)
	}

	return database.NewAdvisoryLocker(sqlDB)
}

func integrationLogger() *slog.Logger {
	return slog.New(
		slog.NewTextHandler(io.Discard, nil),
	)
}

func newIntegrationCoordinator(
	db *gorm.DB,
	runRepo repository.ReconciliationRunRepository,
	reconciliationRepo repository.ReconciliationRepository,
) service.ReconciliationCoordinator {
	logger := integrationLogger()

	return service.NewReconciliationCoordinator(
		newIntegrationLocker(db),
		runRepo,
		service.NewReconciliationService(
			reconciliationRepo,
			logger,
			time.Minute,
		),
		logger,
		10*time.Second,
	)
}

type blockingReconciliationRepository struct {
	repository.ReconciliationRepository
	entered chan struct{}
	release chan struct{}
}

func (r *blockingReconciliationRepository) Reconcile(
	ctx context.Context,
) (model.ReconciliationReport, error) {
	close(r.entered)

	select {
	case <-r.release:
		return r.ReconciliationRepository.Reconcile(ctx)

	case <-ctx.Done():
		return model.ReconciliationReport{}, ctx.Err()
	}
}
