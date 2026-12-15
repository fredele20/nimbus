package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRunExecutesTaskImmediately(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var executions atomic.Int32

	task := func(ctx context.Context) error {
		executions.Add(1)
		cancel()

		return nil
	}

	err := Run(ctx, time.Hour, task, testLogger())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if got := executions.Load(); got != 1 {
		t.Fatalf("expected one execution, got %d", got)
	}
}

func TestRunRepeatsTaskAfterInterval(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var executions atomic.Int32

	task := func(ctx context.Context) error {
		if executions.Add(1) == 3 {
			cancel()
		}
		return nil
	}

	err := Run(ctx, 10*time.Millisecond, task, testLogger())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if got := executions.Load(); got != 3 {
		t.Fatalf("expected three executions, got %d", got)
	}
}

func TestRunContinuesAfterTaskFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var executions atomic.Int32

	task := func(ctx context.Context) error {
		execution := executions.Add(1)

		if execution == 1 {
			return errors.New("temporary database failure")
		}

		cancel()

		return nil
	}

	err := Run(ctx, 10*time.Millisecond, task, testLogger())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Cancled, got %v", err)
	}

	if got := executions.Load(); got != 2 {
		t.Fatalf("expected task to execute twice after first failure, got %d", got)
	}
}

func TestRunStopsWhenContextIsCancelledDuringTask(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	started := make(chan struct{})

	task := func(ctx context.Context) error {
		close(started)

		<-ctx.Done()

		return ctx.Err()
	}

	result := make(chan error, 1)

	go func() {
		result <- Run(ctx, time.Hour, task, testLogger())
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("task did not start")
	}

	cancel()

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop after context cancellation")
	}
}

func TestRunRejectsInvalidInterval(t *testing.T) {
	err := Run(context.Background(), 0, func(context.Context) error { return nil }, testLogger())

	if err == nil {
		t.Fatal("expected an error for zero interval")
	}
}

func TestRunRejectsNegativeInterval(t *testing.T) {
	err := Run(context.Background(), -time.Second, func(context.Context) error { return nil }, testLogger())

	if err == nil {
		t.Fatal("expected an error for negative interval")
	}
}

func TestRunRejectsNilTask(t *testing.T) {
	err := Run(context.Background(), time.Second, nil, testLogger())

	if err == nil {
		t.Fatal("expected an error for nil task")
	}
}

func TestRunRejectsNilContext(t *testing.T) {
	err := Run(context.Context(nil), time.Second, func(context.Context) error { return nil }, testLogger())

	if err == nil {
		t.Fatal("expected an error for nil context")
	}
}
