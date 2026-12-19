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

const (
	testFilePerm              = 0o600
	defaultMaxBodyBytes int64 = 1048576
	yamlMaxBodyBytes    int64 = 2097152
	envMaxBodyBytes     int64 = 524288
	defaultGracefulSec        = 10
	yamlGracefulSec           = 25
	envGracefulSec            = 30
	defaultPGMaxConns   int32 = 10
	yamlPGMaxConns      int32 = 20
	envPGMaxConns       int32 = 15
	defaultPGMinConns   int32 = 0
	yamlPGMinConns      int32 = 4
	envPGMinConns       int32 = 2
	defaultPGLifeSec          = 3600
	yamlPGLifeSec             = 1800
	envPGLifeSec              = 900
	defaultPGIdleSec          = 1800
	yamlPGIdleSec             = 600
	envPGIdleSec              = 300
)

//nolint:paralleltest // Subtests mutate process environment variables and working directory.
func TestNewDefaultsAndYAML(t *testing.T) {
	log := zerolog.Nop()

	t.Run("ignores .env.example and uses defaults when .env and config.yaml are missing", func(t *testing.T) {
		unsetConfigEnv(t)
		dir := t.TempDir()
		writeFile(t, dir, ".env.example", "PG_CONN=postgres://ex@localhost/exdb\nAPP_PORT=8001\nLOG_LEVEL=debug\n")
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.NoError(t, err)
		require.Empty(t, cfg.PGConn)
		require.Equal(t, defaultPGMaxConns, cfg.PGMaxConns)
		require.Equal(t, defaultPGMinConns, cfg.PGMinConns)
		require.Equal(t, defaultPGLifeSec, cfg.PGMaxConnLifetimeSeconds)
		require.Equal(t, defaultPGIdleSec, cfg.PGMaxConnIdleSeconds)
		require.Equal(t, "8080", cfg.AppPort)
		require.Equal(t, "localhost", cfg.AppHost)
		require.Equal(t, "info", cfg.LogLevel)
		require.Equal(t, defaultMaxBodyBytes, cfg.HTTPMaxBodyBytes)
		require.Equal(t, defaultGracefulSec, cfg.HTTPGracefulTimeoutSeconds)
		require.False(t, cfg.SwaggerEnabled)
	})

	t.Run("loads config.yaml when present", func(t *testing.T) {
		unsetConfigEnv(t)
		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", "app_host: 0.0.0.0\napp_port: \"8001\"\nlog_level: debug\nhttp_max_body_bytes: 2097152\nhttp_graceful_timeout_seconds: 25\nswagger_enabled: true\npg_conn: postgres://yaml@localhost/yamldb\npg_max_conns: 20\npg_min_conns: 4\npg_max_conn_lifetime_seconds: 1800\npg_max_conn_idle_seconds: 600\n")
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.NoError(t, err)
		require.Equal(t, "postgres://yaml@localhost/yamldb", cfg.PGConn)
		require.Equal(t, yamlPGMaxConns, cfg.PGMaxConns)
		require.Equal(t, yamlPGMinConns, cfg.PGMinConns)
		require.Equal(t, yamlPGLifeSec, cfg.PGMaxConnLifetimeSeconds)
		require.Equal(t, yamlPGIdleSec, cfg.PGMaxConnIdleSeconds)
		require.Equal(t, "8001", cfg.AppPort)
		require.Equal(t, "0.0.0.0", cfg.AppHost)
		require.Equal(t, "debug", cfg.LogLevel)
		require.Equal(t, yamlMaxBodyBytes, cfg.HTTPMaxBodyBytes)
		require.Equal(t, yamlGracefulSec, cfg.HTTPGracefulTimeoutSeconds)
		require.True(t, cfg.SwaggerEnabled)
	})
}

//nolint:paralleltest // Subtests mutate process environment variables and working directory.
func TestNewPrecedence(t *testing.T) {
	log := zerolog.Nop()

	t.Run(".env overrides config.yaml per key", func(t *testing.T) {
		unsetConfigEnv(t)
		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", "app_host: 0.0.0.0\napp_port: \"8001\"\nlog_level: debug\npg_conn: postgres://yaml@localhost/yamldb\n")
		writeFile(t, dir, ".env", "PG_CONN=postgres://dot@localhost/dotdb\n")
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.NoError(t, err)
		require.Equal(t, "postgres://dot@localhost/dotdb", cfg.PGConn)
		require.Equal(t, "8001", cfg.AppPort)
		require.Equal(t, "0.0.0.0", cfg.AppHost)
		require.Equal(t, "debug", cfg.LogLevel)
	})

	t.Run("environment overrides .env and config.yaml", func(t *testing.T) {
		unsetConfigEnv(t)
		t.Setenv("PG_CONN", "postgres://env@localhost/envdb")
		t.Setenv("PG_MAX_CONNS", "15")
		t.Setenv("PG_MIN_CONNS", "2")
		t.Setenv("PG_MAX_CONN_LIFETIME_SECONDS", "900")
		t.Setenv("PG_MAX_CONN_IDLE_SECONDS", "300")
		t.Setenv("LOG_LEVEL", "warn")
		t.Setenv("HTTP_MAX_BODY_BYTES", "524288")
		t.Setenv("HTTP_GRACEFUL_TIMEOUT_SECONDS", "30")
		t.Setenv("SWAGGER_ENABLED", "true")

		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", "app_port: \"8001\"\nlog_level: debug\npg_conn: postgres://yaml@localhost/yamldb\n")
		writeFile(t, dir, ".env", "PG_CONN=postgres://dot@localhost/dotdb\nAPP_PORT=8002\nLOG_LEVEL=error\n")
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.NoError(t, err)
		require.Equal(t, "postgres://env@localhost/envdb", cfg.PGConn)
		require.Equal(t, envPGMaxConns, cfg.PGMaxConns)
		require.Equal(t, envPGMinConns, cfg.PGMinConns)
		require.Equal(t, envPGLifeSec, cfg.PGMaxConnLifetimeSeconds)
		require.Equal(t, envPGIdleSec, cfg.PGMaxConnIdleSeconds)
		require.Equal(t, "8002", cfg.AppPort)
		require.Equal(t, "warn", cfg.LogLevel)
		require.Equal(t, envMaxBodyBytes, cfg.HTTPMaxBodyBytes)
		require.Equal(t, envGracefulSec, cfg.HTTPGracefulTimeoutSeconds)
		require.True(t, cfg.SwaggerEnabled)
	})
}

//nolint:paralleltest // Subtests mutate process environment variables and working directory.
func TestNewErrors(t *testing.T) {
	log := zerolog.Nop()

	t.Run("fails on malformed .env", func(t *testing.T) {
		unsetConfigEnv(t)
		dir := t.TempDir()
		writeFile(t, dir, ".env", "APP_PORT=\"unterminated\n")
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.Error(t, err)
		assert.Nil(t, cfg)
		assert.ErrorContains(t, err, "load .env")
	})

	t.Run("fails on malformed config.yaml", func(t *testing.T) {
		unsetConfigEnv(t)
		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", "http_max_body_bytes: [invalid\n")
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.Error(t, err)
		assert.Nil(t, cfg)
		assert.ErrorContains(t, err, "load config config.yaml")
	})

	t.Run("fails on invalid env var when config.yaml is missing", func(t *testing.T) {
		unsetConfigEnv(t)
		t.Setenv("HTTP_MAX_BODY_BYTES", "not-a-number")
		dir := t.TempDir()
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.Error(t, err)
		assert.Nil(t, cfg)
		assert.ErrorContains(t, err, "read env config")
	})

	t.Run("fails on invalid env var when config.yaml is valid", func(t *testing.T) {
		unsetConfigEnv(t)
		t.Setenv("SWAGGER_ENABLED", "not-a-bool")
		dir := t.TempDir()
		writeFile(t, dir, "config.yaml", "app_port: \"8001\"\n")
		t.Chdir(dir)

		cfg, err := config.New(&log, "config.yaml")
		require.Error(t, err)
		assert.Nil(t, cfg)
		assert.ErrorContains(t, err, "load config config.yaml")
	})
}

func TestConfigLogOmitsPGConn(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	log := zerolog.New(&buf).Level(zerolog.DebugLevel)
	cfg := config.Config{
		PGConn:                     "postgres://dbuser@localhost:5432/todos",
		AppPort:                    "8080",
		AppHost:                    "localhost",
		LogLevel:                   "debug",
		HTTPMaxBodyBytes:           defaultMaxBodyBytes,
		HTTPGracefulTimeoutSeconds: defaultGracefulSec,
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
	assert.Contains(t, logged, `"http_max_body_bytes":1048576`)
	assert.Contains(t, logged, `"http_graceful_timeout_seconds":10`)
}

func unsetConfigEnv(t *testing.T) {
	t.Helper()

	for _, key := range []string{
		"PG_CONN",
		"PG_MAX_CONNS",
		"PG_MIN_CONNS",
		"PG_MAX_CONN_LIFETIME_SECONDS",
		"PG_MAX_CONN_IDLE_SECONDS",
		"APP_HOST",
		"APP_PORT",
		"LOG_LEVEL",
		"HTTP_MAX_BODY_BYTES",
		"HTTP_GRACEFUL_TIMEOUT_SECONDS",
		"SWAGGER_ENABLED",
	} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), testFilePerm))
}
