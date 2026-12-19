package config_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/divilla/go-echo-template/pkg/config"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testFilePerm = 0o600

//nolint:paralleltest // Subtests mutate process environment variables and working directory.
func TestNewPrecedence(t *testing.T) {
	log := zerolog.Nop()

	t.Run("falls back to .env.example when .env is missing", func(t *testing.T) {
		unsetEnv(t, "PG_CONN", "APP_HOST", "APP_PORT", "LOG_LEVEL")
		dir := t.TempDir()
		writeFile(t, dir, ".env.example", "PG_CONN=postgres://ex@localhost/exdb\nAPP_PORT=8001\n")
		t.Chdir(dir)

		cfg := config.New(&log, "config/missing.yaml")
		require.Equal(t, "postgres://ex@localhost/exdb", cfg.PGConn)
		require.Equal(t, "8001", cfg.AppPort)
		require.Equal(t, "localhost", cfg.AppHost)
		require.Equal(t, "info", cfg.LogLevel)
	})

	t.Run(".env overrides .env.example per key", func(t *testing.T) {
		unsetEnv(t, "PG_CONN", "APP_HOST", "APP_PORT", "LOG_LEVEL")
		dir := t.TempDir()
		writeFile(t, dir, ".env.example", "PG_CONN=postgres://ex@localhost/exdb\nAPP_PORT=8001\nLOG_LEVEL=debug\n")
		writeFile(t, dir, ".env", "PG_CONN=postgres://dot@localhost/dotdb\n")
		t.Chdir(dir)

		cfg := config.New(&log, "config/missing.yaml")
		require.Equal(t, "postgres://dot@localhost/dotdb", cfg.PGConn)
		require.Equal(t, "8001", cfg.AppPort)
		require.Equal(t, "debug", cfg.LogLevel)
	})

	t.Run("environment overrides .env and .env.example", func(t *testing.T) {
		unsetEnv(t, "PG_CONN", "APP_HOST", "APP_PORT", "LOG_LEVEL")
		t.Setenv("PG_CONN", "postgres://env@localhost/envdb")
		t.Setenv("LOG_LEVEL", "warn")

		dir := t.TempDir()
		writeFile(t, dir, ".env.example", "PG_CONN=postgres://ex@localhost/exdb\nAPP_PORT=8001\nLOG_LEVEL=debug\n")
		writeFile(t, dir, ".env", "PG_CONN=postgres://dot@localhost/dotdb\nAPP_PORT=8002\nLOG_LEVEL=error\n")
		t.Chdir(dir)

		cfg := config.New(&log, "config/missing.yaml")
		require.Equal(t, "postgres://env@localhost/envdb", cfg.PGConn)
		require.Equal(t, "8002", cfg.AppPort)
		require.Equal(t, "warn", cfg.LogLevel)
	})
}

func TestConfigLogOmitsPGConn(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	log := zerolog.New(&buf).Level(zerolog.DebugLevel)
	cfg := config.Config{
		PGConn:   "postgres://dbuser@localhost:5432/todos",
		AppPort:  "8080",
		AppHost:  "localhost",
		LogLevel: "debug",
	}

	log.Debug().Interface("config", cfg).Msg("loaded config")

	logged := buf.String()
	assert.NotContains(t, logged, "dbuser")
	assert.NotContains(t, logged, "5432")
	assert.NotContains(t, logged, "PGConn")
	assert.NotContains(t, logged, "pg_conn")
	assert.Contains(t, logged, `"app_port":"8080"`)
	assert.Contains(t, logged, `"app_host":"localhost"`)
	assert.Contains(t, logged, `"log_level":"debug"`)
}

func unsetEnv(t *testing.T, keys ...string) {
	t.Helper()

	for _, key := range keys {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), testFilePerm))
}
