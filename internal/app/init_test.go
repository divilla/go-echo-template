package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/divilla/go-echo-template/pkg/config"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testBodyLimitBytes int64 = 16
	testGracefulSec    int   = 15
)

func TestNewStartConfig(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	t.Run("uses configured host, port, graceful timeout, and server timeouts", func(t *testing.T) {
		t.Parallel()

		cfg := &config.Config{
			AppHost:                    "127.0.0.1",
			AppPort:                    "9090",
			HTTPGracefulTimeoutSeconds: testGracefulSec,
		}

		sc, err := newStartConfig(&log, cfg)
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1:9090", sc.Address)
		assert.Equal(t, time.Duration(testGracefulSec)*time.Second, sc.GracefulTimeout)
		require.NotNil(t, sc.BeforeServeFunc)

		var srv http.Server
		require.NoError(t, sc.BeforeServeFunc(&srv))
		assert.Equal(t, httpReadHeaderTimeout, srv.ReadHeaderTimeout)
		assert.Equal(t, httpReadTimeout, srv.ReadTimeout)
		assert.Equal(t, httpWriteTimeout, srv.WriteTimeout)
		assert.Equal(t, httpIdleTimeout, srv.IdleTimeout)
	})

	t.Run("rejects negative graceful timeout", func(t *testing.T) {
		t.Parallel()

		cfg := &config.Config{
			AppHost:                    "localhost",
			AppPort:                    "8080",
			HTTPGracefulTimeoutSeconds: -1,
		}

		_, err := newStartConfig(&log, cfg)
		require.ErrorIs(t, err, ErrInvalidGracefulPeriod)
	})
}

func TestNewEchoBodyLimit(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	t.Run("rejects non-positive body limit", func(t *testing.T) {
		t.Parallel()

		_, err := newEcho(&log, nil, 0)
		require.ErrorIs(t, err, ErrInvalidMaxBodyBytes)
	})

	t.Run("returns 413 when payload exceeds limit", func(t *testing.T) {
		t.Parallel()

		e, err := newEcho(&log, nil, testBodyLimitBytes)
		require.NoError(t, err)

		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/api/v1/todos/create",
			strings.NewReader(`{"title":"this payload exceeds sixteen bytes"}`),
		)
		req.Header.Set("Content-Type", "application/json")

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	})
}
