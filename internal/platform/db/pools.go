// Package db provides capped pgxpool constructors targeting external shared PostgreSQL 16
// (SSH host postgress 192.168.1.27) while respecting shared-instance role CONNECTION LIMITs.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NewAppPool creates a bounded pgxpool for Control-Plane API, Bulk, or Analytics services
// using smshub_*_app credentials.
func NewAppPool(ctx context.Context, dsn, appName string, maxConns int32) (*pgxpool.Pool, error) {
	return newBoundedPool(ctx, dsn, appName, maxConns)
}

// NewOTPPool creates a dedicated high-priority bounded pgxpool for OTP dispatch workers.
func NewOTPPool(ctx context.Context, dsn, appName string, maxConns int32) (*pgxpool.Pool, error) {
	return newBoundedPool(ctx, dsn, appName, maxConns)
}

// NewEdgeReadOnlyPool creates a least-privilege bounded pgxpool for the Edge DMZ redirector
// using smshub_*_edge_ro credentials (access restricted to public.v_edge_short_links).
func NewEdgeReadOnlyPool(ctx context.Context, dsn, appName string, maxConns int32) (*pgxpool.Pool, error) {
	return newBoundedPool(ctx, dsn, appName, maxConns)
}

func newBoundedPool(ctx context.Context, dsn, appName string, maxConns int32) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, fmt.Errorf("database DSN for %s is empty", appName)
	}
	if maxConns <= 0 {
		maxConns = 16
	}

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse pgxpool config for %s: %w", appName, err)
	}

	cfg.MaxConns = maxConns
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = appName

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect pgxpool for %s: %w", appName, err)
	}
	return pool, nil
}
