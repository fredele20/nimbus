package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	ledgerModel "github.com/fredele20/nimbus/internal/modules/ledger/model"
	ledgerRepository "github.com/fredele20/nimbus/internal/modules/ledger/repository"
	ledgerService "github.com/fredele20/nimbus/internal/modules/ledger/service"
	"github.com/fredele20/nimbus/internal/platform/config"
	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/fredele20/nimbus/internal/platform/logger"
	platformWorker "github.com/fredele20/nimbus/internal/platform/worker"
)

func RunWorker() error {
	cfg, err := config.LoadWorker()
	if err != nil {
		return fmt.Errorf("load worker configuration: %w", err)
	}

	log := logger.New(cfg).With("application", "nimbus-worker")

	// Create a context that is cancelled when the process receives SIGINT or SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Info(
		"starting background worker",
		"reconciliation_interval",
		cfg.Worker.LedgerReconciliationInterval.String(),
	)

	// Establish the PostgreSQL connection.
	db, err := database.New(cfg.Database, log)
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get underlying SQL database: %w", err)
	}

	// GORM may establish its underlying SQL connection lazily.
	// Explicitly ping PostgreSQL so startup fails immediately
	// if the database is unavailable.
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()

		return fmt.Errorf("verify database connection: %w", err)
	}

	// Close PostgreSQL only afer the scheduler and its current task have returned
	defer func() {
		if err := sqlDB.Close(); err != nil {
			log.Warn("failed to close database connection", "error", err)
		}
	}()

	// Construct the distributed advisory locker using the underlying database connection pool
	locker := database.NewAdvisoryLocker(sqlDB)

	// Construct ledger repositories.
	reconciliationRepo := ledgerRepository.NewReconciliationRepository(db)

	reconciliationRunRepo := ledgerRepository.NewReconciliationRunRepository(db)

	// Construct the reconciliation service
	reconciliationService := ledgerService.NewReconciliationService(reconciliationRepo, log, ledgerService.DefaultReconciliationTimeout)

	coordinator := ledgerService.NewReconciliationCoordinator(locker, reconciliationRunRepo, reconciliationService, log, 0)

	log.Info("ledger reconciliation dependencies initialized")

	err = platformWorker.Run(ctx, cfg.Worker.LedgerReconciliationInterval, func(taskCtx context.Context) error {
		result, err := coordinator.Execute(taskCtx, ledgerModel.ReconciliationTriggerScheduled)

		if result.Skipped {
			log.InfoContext(taskCtx, "scheduled reconciliation skipped", "reason", result.SkipReason)

			return err
		}

		if err != nil {
			return fmt.Errorf("execute scheduled ledger reconciliation: %w", err)
		}

		log.InfoContext(
			taskCtx,
			"scheduled reconciliation execution completed",
			"run_id",
			result.RunID.String(),
			"status",
			result.Status,
		)

		return nil
	}, log)

	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		log.Info("worker shutdown requested")
		return nil
	}

	if err != nil {
		return fmt.Errorf("run reconciliation scheduler: %w", err)
	}

	log.Info("background worker stopped")

	return nil
}
