package lock

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DistributedLock is a cluster-wide lock: only one instance acquires a key at
// a time. Acquire returns immediately with acquired=false when the lock is
// held elsewhere; callers poll until it is free. Release frees the key.
type DistributedLock interface {
	Acquire(ctx context.Context, key string, ttl time.Duration) (bool, error)
	Release(ctx context.Context, key string) error
}

// PostgresDistributedLock implements DistributedLock with Postgres session
// advisory locks. A held key owns a dedicated pooled connection for the
// lifetime of the lock, because session advisory locks are bound to the
// session that acquired them. The TTL is not used: the lock is released
// explicitly or when the session ends.
type PostgresDistributedLock struct {
	pool  *pgxpool.Pool
	mu    sync.Mutex
	conns map[string]*pgxpool.Conn
}

func NewPostgres(pool *pgxpool.Pool) *PostgresDistributedLock {
	return &PostgresDistributedLock{pool: pool, conns: map[string]*pgxpool.Conn{}}
}

func (l *PostgresDistributedLock) Acquire(ctx context.Context, key string, _ time.Duration) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, held := l.conns[key]; held {
		return false, nil
	}
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return false, err
	}
	var acquired bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext($1))", key).Scan(&acquired); err != nil {
		conn.Release()
		return false, err
	}
	if !acquired {
		conn.Release()
		return false, nil
	}
	l.conns[key] = conn
	return true, nil
}

func (l *PostgresDistributedLock) Release(ctx context.Context, key string) error {
	l.mu.Lock()
	conn, held := l.conns[key]
	if held {
		delete(l.conns, key)
	}
	l.mu.Unlock()
	if !held {
		return nil
	}
	_, err := conn.Exec(ctx, "SELECT pg_advisory_unlock(hashtext($1))", key)
	conn.Release()
	return err
}
