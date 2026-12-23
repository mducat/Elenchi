// Package store wires the pgx pool to the sqlc-generated queries and provides
// transactional helpers plus read models (snapshots) assembled from several queries.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"elenchi/internal/db"
)

type Store struct {
	Pool *pgxpool.Pool
	Q    *db.Queries
}

// Open connects to PostgreSQL. When age is true, each connection loads Apache AGE.
func Open(ctx context.Context, url string, age bool) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	if age {
		cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
			// A non-superuser role may only load libraries from $libdir/plugins (the
			// production setup: see docs/GRAPH_BENCHMARK.md); superusers load it directly.
			if _, err := c.Exec(ctx, `LOAD 'age'`); err != nil {
				if _, err := c.Exec(ctx, `LOAD '$libdir/plugins/age'`); err != nil {
					return fmt.Errorf("load Apache AGE: %w", err)
				}
			}
			_, err := c.Exec(ctx, `SET search_path = ag_catalog, "$user", public`)
			return err
		}
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{Pool: pool, Q: db.New(pool)}, nil
}

func (s *Store) Close() { s.Pool.Close() }

// InTx runs fn in a transaction (strong consistency for primary aggregates, §2.2).
func (s *Store) InTx(ctx context.Context, fn func(q *db.Queries) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		return fn(s.Q.WithTx(tx))
	})
}
