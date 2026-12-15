package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Task represents a unit of background work.
//
// A task receives a context so it can respond to cancellation and execution deadlines
type Task func(context.Context) error

func Run(ctx context.Context, interval time.Duration, task Task, logger *slog.Logger) error {
	if ctx == nil {
		return errors.New("scheduler context is required")
	}

	if interval <= 0 {
		return errors.New("scheduler interval must be greater than zero")
	}

	if task == nil {
		return errors.New("scheduler task is required")
	}

	if logger == nil {
		logger = slog.Default()
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := task(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}

			logger.Error("scheduled task failed", "error", err)
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		timer := time.NewTimer(interval)

		select {
		case <-ctx.Done():
			// Stop the timer so it doesn't remain active after the scheduler has been cancelled
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return ctx.Err()

		case <-timer.C:
			// The interval has elepsed. The next loop iteration executes the task again
		}
	}
}
