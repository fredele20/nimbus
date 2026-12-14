package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"
)

const advisoryLockCleanupTimeout = 5 * time.Second

var (
	ErrAdvisoryLockUnavailable = errors.New("advisory lock unavailable")
	ErrAdvisoryLockNotHeld     = errors.New("advisory lock not held")
)

type AdvisoryLocker interface {
	WithLock(ctx context.Context, key int64, fn func(context.Context) error) error
}

type advisoryLocker struct {
	db *sql.DB
}

func NewAdvisoryLocker(db *sql.DB) AdvisoryLocker {
	return &advisoryLocker{
		db: db,
	}
}

func (l *advisoryLocker) WithLock(ctx context.Context, key int64, fn func(context.Context) error) (err error) {
	conn, err := l.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire advisory lock connection: %w", err)
	}

	defer conn.Close()

	var acquired bool

	err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", key).Scan(&acquired)
	if err != nil {
		discardConnection(conn)
		return fmt.Errorf("acquire advisory lock: %w", err)
	}

	if !acquired {
		return ErrAdvisoryLockUnavailable
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), advisoryLockCleanupTimeout)
		defer cancel()

		var released bool

		releaseErr := conn.QueryRowContext(cleanupCtx, "SELECT pg_advisory_unlock($1)", key).Scan(&released)

		if releaseErr != nil {
			discardConnection(conn)
			err = errors.Join(err, fmt.Errorf("release advisory lock: %w", releaseErr))
			return
		}

		if !released {
			discardConnection(conn)
			err = errors.Join(err, ErrAdvisoryLockNotHeld)
		}
	}()

	return fn(ctx)
}

func discardConnection(conn *sql.Conn) {
	_ = conn.Raw(func(driverConn any) error {
		return driver.ErrBadConn
	})
}
