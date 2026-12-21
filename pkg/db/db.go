package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrEmptyConnString    = errors.New("database connection string cannot be empty")
	ErrInvalidMaxConns    = errors.New("database max_conns must be greater than 0")
	ErrInvalidMinConns    = errors.New("database min_conns must be between 0 and max_conns")
	ErrInvalidMaxConnLife = errors.New("database max_conn_lifetime must be greater than 0")
	ErrInvalidMaxConnIdle = errors.New("database max_conn_idle_time must be greater than 0")
)

// PoolConfig configures PostgreSQL connection pool sizing and lifetimes.
type PoolConfig struct {
	ConnString      string
	MaxConns        int32
	MinConns        int32
	MaxConnLifetime time.Duration
	MaxConnIdleTime time.Duration
}

// ParseConfig validates PoolConfig and builds a pgxpool.Config with explicit pool limits.
func ParseConfig(cfg PoolConfig) (*pgxpool.Config, error) {
	if strings.TrimSpace(cfg.ConnString) == "" {
		return nil, ErrEmptyConnString
	}

	if cfg.MaxConns <= 0 {
		return nil, ErrInvalidMaxConns
	}

	if cfg.MinConns < 0 || cfg.MinConns > cfg.MaxConns {
		return nil, ErrInvalidMinConns
	}

	if cfg.MaxConnLifetime <= 0 {
		return nil, ErrInvalidMaxConnLife
	}

	if cfg.MaxConnIdleTime <= 0 {
		return nil, ErrInvalidMaxConnIdle
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.ConnString)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}

	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnLifetime = cfg.MaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdleTime

	return poolCfg, nil
}

// Pool creates a pgxpool.Pool with explicit pool sizing and verifies connectivity with a ping.
func Pool(ctx context.Context, cfg PoolConfig) (*pgxpool.Pool, error) {
	poolCfg, err := ParseConfig(cfg)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()

		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}
