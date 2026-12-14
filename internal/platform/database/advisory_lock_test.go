package database_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fredele20/nimbus/internal/platform/database"
	"github.com/fredele20/nimbus/internal/platform/testdb"
	"github.com/stretchr/testify/require"
)

func TestAdvisoryLocker(t *testing.T) {
	db := testdb.NewPostgres(t)

	sqlDB, err := db.DB()
	require.NoError(t, err)

	sqlDB.SetMaxOpenConns(5)

	locker := database.NewAdvisoryLocker(sqlDB)

	const key int64 = 90001

	t.Run("acquire and release", func(t *testing.T) {
		ctx := context.Background()

		called := false
		err := locker.WithLock(ctx, key, func(ctx context.Context) error {
			called = true
			return nil
		},
		)

		require.NoError(t, err)
		require.True(t, called)

		err = locker.WithLock(ctx, key, func(ctx context.Context) error {
			return nil
		},
		)
		require.NoError(t, err)
	})

	t.Run("reject concurrent acquisition", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		acquired := make(chan struct{})
		release := make(chan struct{})
		result := make(chan error, 1)

		go func() {
			result <- locker.WithLock(ctx, key, func(ctx context.Context) error {
				close(acquired)

				select {
				case <-release:
					return nil

				case <-ctx.Done():
					return ctx.Err()
				}
			},
			)
		}()

		defer func() {
			close(release)
			err := <-result
			require.NoError(t, err)
		}()

		select {
		case <-acquired:

		case <-ctx.Done():
			t.Fatal("first lock was not acquired")
		}

		called := false

		err := locker.WithLock(ctx, key, func(ctx context.Context) error {
			called = true
			return nil
		},
		)

		require.ErrorIs(t, err, database.ErrAdvisoryLockUnavailable)

		require.False(t, called)
	})

	t.Run("release after callback error", func(t *testing.T) {
		ctx := context.Background()

		expectedErr := errors.New("execution failed")

		err := locker.WithLock(ctx, key, func(ctx context.Context) error {
			return expectedErr
		},
		)

		require.ErrorIs(t, err, expectedErr)

		err = locker.WithLock(ctx, key, func(ctx context.Context) error {
			return nil
		},
		)

		require.NoError(t, err)
	})

	t.Run("release after context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		err := locker.WithLock(ctx, key, func(ctx context.Context) error {
			cancel()

			return ctx.Err()
		},
		)

		require.ErrorIs(t, err, context.Canceled)

		err = locker.WithLock(context.Background(), key, func(ctx context.Context) error {
			return nil
		},
		)

		require.NoError(t, err)
	})

	t.Run("release after panic", func(t *testing.T) {
		ctx := context.Background()

		require.Panics(t, func() {
			_ = locker.WithLock(ctx, key, func(ctx context.Context) error {
				panic("unexpected execution panic")
			},
			)
		})

		err := locker.WithLock(ctx, key, func(ctx context.Context) error {
			return nil
		},
		)

		require.NoError(t, err)
	})

	t.Run("different keys do not conflict", func(t *testing.T) {
		ctx := context.Background()

		err := locker.WithLock(ctx, key, func(ctx context.Context) error {
			return locker.WithLock(ctx, key+1,
				func(ctx context.Context) error {
					return nil
				},
			)
		},
		)

		require.NoError(t, err)
	})
}
