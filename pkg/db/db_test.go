package db_test

import (
	"context"
	"testing"

	"github.com/divilla/go-echo-template/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPoolRejectsEmptyConnString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		url  string
	}{
		{name: "empty", url: ""},
		{name: "whitespace", url: "   \t\n "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			pool, err := db.Pool(t.Context(), tc.url)

			require.ErrorIs(t, err, db.ErrEmptyConnString)
			assert.Nil(t, pool)
		})
	}
}

func TestPoolRejectsInvalidConnString(t *testing.T) {
	t.Parallel()

	pool, err := db.Pool(t.Context(), "://invalid")

	require.Error(t, err)
	assert.ErrorContains(t, err, "create database pool")
	assert.Nil(t, pool)
}

func TestPoolFailsPingWhenContextCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	pool, err := db.Pool(ctx, "postgres://user@127.0.0.1:1/todos?sslmode=disable")

	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "ping database")
	assert.Nil(t, pool)
}
