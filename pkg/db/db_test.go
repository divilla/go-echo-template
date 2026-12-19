package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/divilla/go-echo-template/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testConnString      = "postgres://user@127.0.0.1:1/todos?sslmode=disable"
	testMaxConns        = int32(10)
	testMinConns        = int32(2)
	testMaxConnLifetime = time.Hour
	testMaxConnIdleTime = 30 * time.Minute
)

func validPoolConfig() db.PoolConfig {
	return db.PoolConfig{
		ConnString:      testConnString,
		MaxConns:        testMaxConns,
		MinConns:        testMinConns,
		MaxConnLifetime: testMaxConnLifetime,
		MaxConnIdleTime: testMaxConnIdleTime,
	}
}

func TestParseConfigAppliesPoolLimits(t *testing.T) {
	t.Parallel()

	cfg := validPoolConfig()
	cfg.ConnString = testConnString + "&pool_max_conns=99"

	poolCfg, err := db.ParseConfig(cfg)
	require.NoError(t, err)
	assert.Equal(t, testMaxConns, poolCfg.MaxConns)
	assert.Equal(t, testMinConns, poolCfg.MinConns)
	assert.Equal(t, testMaxConnLifetime, poolCfg.MaxConnLifetime)
	assert.Equal(t, testMaxConnIdleTime, poolCfg.MaxConnIdleTime)
}

func TestParseConfigRejectsInvalidSettings(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		mutate  func(*db.PoolConfig)
		wantErr error
	}{
		{
			name:    "empty conn string",
			mutate:  func(c *db.PoolConfig) { c.ConnString = "" },
			wantErr: db.ErrEmptyConnString,
		},
		{
			name:    "whitespace conn string",
			mutate:  func(c *db.PoolConfig) { c.ConnString = "   \t\n " },
			wantErr: db.ErrEmptyConnString,
		},
		{
			name:    "zero max_conns",
			mutate:  func(c *db.PoolConfig) { c.MaxConns = 0 },
			wantErr: db.ErrInvalidMaxConns,
		},
		{
			name:    "negative max_conns",
			mutate:  func(c *db.PoolConfig) { c.MaxConns = -1 },
			wantErr: db.ErrInvalidMaxConns,
		},
		{
			name:    "negative min_conns",
			mutate:  func(c *db.PoolConfig) { c.MinConns = -1 },
			wantErr: db.ErrInvalidMinConns,
		},
		{
			name:    "min_conns exceeds max_conns",
			mutate:  func(c *db.PoolConfig) { c.MinConns = c.MaxConns + 1 },
			wantErr: db.ErrInvalidMinConns,
		},
		{
			name:    "non-positive max_conn_lifetime",
			mutate:  func(c *db.PoolConfig) { c.MaxConnLifetime = 0 },
			wantErr: db.ErrInvalidMaxConnLife,
		},
		{
			name:    "non-positive max_conn_idle_time",
			mutate:  func(c *db.PoolConfig) { c.MaxConnIdleTime = 0 },
			wantErr: db.ErrInvalidMaxConnIdle,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cfg := validPoolConfig()
			tc.mutate(&cfg)

			poolCfg, err := db.ParseConfig(cfg)
			require.ErrorIs(t, err, tc.wantErr)
			assert.Nil(t, poolCfg)
		})
	}
}

func TestPoolRejectsInvalidConnString(t *testing.T) {
	t.Parallel()

	cfg := validPoolConfig()
	cfg.ConnString = "://invalid"

	pool, err := db.Pool(t.Context(), cfg)

	require.Error(t, err)
	assert.ErrorContains(t, err, "parse database config")
	assert.Nil(t, pool)
}

func TestPoolFailsPingWhenContextCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	pool, err := db.Pool(ctx, validPoolConfig())

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "ping database")
	assert.Nil(t, pool)
}
