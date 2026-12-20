package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/divilla/go-echo-template/internal/models"
	"github.com/divilla/go-echo-template/pkg/config"
	"github.com/divilla/go-echo-template/pkg/db"
	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/divilla/go-echo-template/pkg/httpx"
	"github.com/labstack/echo/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testBodyLimitBytes int64 = 16
	testGracefulSec    int   = 15
	testPGMaxConns     int32 = 12
	testPGMinConns     int32 = 2
	testPGLifeSec      int   = 1800
	testPGIdleSec      int   = 600
	testRequestTimeout       = 20 * time.Millisecond
)

var errUnexpectedBoom = errors.New("unexpected boom")

func TestNewDBPoolConfig(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{
		PGConn:                   "postgres://postgres@localhost:5432/todos",
		PGMaxConns:               testPGMaxConns,
		PGMinConns:               testPGMinConns,
		PGMaxConnLifetimeSeconds: testPGLifeSec,
		PGMaxConnIdleSeconds:     testPGIdleSec,
	}

	got := newDBPoolConfig(cfg)
	assert.Equal(t, db.PoolConfig{
		ConnString:      cfg.PGConn,
		MaxConns:        testPGMaxConns,
		MinConns:        testPGMinConns,
		MaxConnLifetime: time.Duration(testPGLifeSec) * time.Second,
		MaxConnIdleTime: time.Duration(testPGIdleSec) * time.Second,
	}, got)
}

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
		assert.True(t, sc.HideBanner)
		assert.Equal(t, time.Duration(testGracefulSec)*time.Second, sc.GracefulTimeout)
		require.NotNil(t, sc.BeforeServeFunc)

		var srv http.Server
		require.NoError(t, sc.BeforeServeFunc(&srv))
		assert.Equal(t, httpReadHeaderTimeout, srv.ReadHeaderTimeout)
		assert.Equal(t, httpReadTimeout, srv.ReadTimeout)
		assert.Equal(t, httpWriteTimeout, srv.WriteTimeout)
		assert.Equal(t, httpIdleTimeout, srv.IdleTimeout)
	})

	t.Run("rejects non-positive graceful timeout", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			name    string
			seconds int
		}{
			{name: "zero", seconds: 0},
			{name: "negative", seconds: -1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				cfg := &config.Config{
					AppHost:                    "localhost",
					AppPort:                    "8080",
					HTTPGracefulTimeoutSeconds: tc.seconds,
				}

				_, err := newStartConfig(&log, cfg)
				require.ErrorIs(t, err, ErrInvalidGracefulPeriod)
			})
		}
	})
}

func TestNewEchoBodyLimit(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	t.Run("rejects non-positive body limit", func(t *testing.T) {
		t.Parallel()

		_, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: 0})
		require.ErrorIs(t, err, ErrInvalidMaxBodyBytes)
	})

	t.Run("returns 413 when payload exceeds limit", func(t *testing.T) {
		t.Parallel()

		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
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
		assert.JSONEq(t, `{"messages":["Request Entity Too Large"]}`, rec.Body.String())
	})
}

func TestJSONErrorHandler(t *testing.T) {
	t.Parallel()

	t.Run("skips writing when response is already committed", func(t *testing.T) {
		t.Parallel()

		log := zerolog.Nop()
		e := echo.New()
		e.HTTPErrorHandler = jsonErrorHandler(&log)
		e.GET("/committed", func(c *echo.Context) error {
			if err := c.String(http.StatusOK, "already sent"); err != nil {
				return err
			}

			return errUnexpectedBoom
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/committed", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "already sent", rec.Body.String())
	})

	t.Run("sends no body for HEAD requests", func(t *testing.T) {
		t.Parallel()

		log := zerolog.Nop()
		e := echo.New()
		e.HTTPErrorHandler = jsonErrorHandler(&log)
		e.HEAD("/missing", func(_ *echo.Context) error {
			return echo.ErrNotFound
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodHead, "/missing", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.Empty(t, rec.Body.String())
	})

	t.Run("masks 500 error details", func(t *testing.T) {
		t.Parallel()

		log := zerolog.Nop()
		e := echo.New()
		e.HTTPErrorHandler = jsonErrorHandler(&log)
		e.GET("/boom", func(_ *echo.Context) error {
			return errUnexpectedBoom
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/boom", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"messages":["Internal Server Error"]}`, rec.Body.String())
	})
}

func TestResolveHTTPErrorEdgeCases(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{
			name:     "5xx custom message is masked",
			err:      echo.NewHTTPError(http.StatusInternalServerError, "secret db detail"),
			wantCode: http.StatusInternalServerError,
			wantBody: `{"messages":["Internal Server Error"]}`,
		},
		{
			name:     "zero status code falls back to 500",
			err:      &echo.HTTPError{Code: 0, Message: "zero code detail"},
			wantCode: http.StatusInternalServerError,
			wantBody: `{"messages":["Internal Server Error"]}`,
		},
		{
			name:     "unregistered 599 status code falls back to 500",
			err:      &echo.HTTPError{Code: 599, Message: "custom 599"},
			wantCode: http.StatusInternalServerError,
			wantBody: `{"messages":["Internal Server Error"]}`,
		},
		{
			name:     "non-error 200 status code falls back to 500",
			err:      echo.NewHTTPError(http.StatusOK, "not an error"),
			wantCode: http.StatusInternalServerError,
			wantBody: `{"messages":["Internal Server Error"]}`,
		},
		{
			name:     "zero status code on ErrorResponse falls back to 500",
			err:      &errs.ErrorResponse{Messages: []string{"zero code detail"}},
			wantCode: http.StatusInternalServerError,
			wantBody: `{"messages":["Internal Server Error"]}`,
		},
		{
			name:     "4xx custom message is preserved",
			err:      echo.NewHTTPError(http.StatusBadRequest, "custom bad request"),
			wantCode: http.StatusBadRequest,
			wantBody: `{"messages":["custom bad request"]}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			log := zerolog.Nop()
			e := echo.New()
			e.HTTPErrorHandler = jsonErrorHandler(&log)
			e.GET("/err", func(_ *echo.Context) error {
				return tc.err
			})

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/err", http.NoBody)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.wantCode, rec.Code)
			assert.JSONEq(t, tc.wantBody, rec.Body.String())
		})
	}
}

func TestCustomValidator(t *testing.T) {
	t.Parallel()

	v, err := httpx.NewValidator()
	require.NoError(t, err)

	t.Run("accepts valid struct", func(t *testing.T) {
		t.Parallel()

		err := v.Validate(&models.TodoCreateRequest{Title: "Buy milk"})
		require.NoError(t, err)
	})

	t.Run("translates flat validation errors with json field names", func(t *testing.T) {
		t.Parallel()

		err := v.Validate(&models.TodoUpdateRequest{ID: -1})
		require.Error(t, err)

		ve, ok := errors.AsType[*errs.ErrorResponse](err)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, ve.StatusCode())
		assert.Equal(t, "id:id must be 1 or greater; title:title is a required field", ve.Error())
		assert.Equal(t, map[string][]string{
			"id":    {"id must be 1 or greater"},
			"title": {"title is a required field"},
		}, ve.Fields)
	})

	t.Run("returns internal server error for non-struct input", func(t *testing.T) {
		t.Parallel()

		err := v.Validate("not-a-struct")
		require.Error(t, err)
		assert.Equal(t, http.StatusInternalServerError, echo.StatusCode(err))
	})
}

func TestCustomValidatorNestedJSONResponse(t *testing.T) {
	t.Parallel()

	type address struct {
		Street string `json:"street" validate:"required"`
		City   string `json:"city" validate:"required"`
	}

	type payload struct {
		Address address `json:"address" validate:"required"`
	}

	v, err := httpx.NewValidator()
	require.NoError(t, err)

	log := zerolog.Nop()
	e := echo.New()
	e.HTTPErrorHandler = jsonErrorHandler(&log)
	e.Validator = v
	e.POST("/nested", func(c *echo.Context) error {
		return c.Validate(&payload{
			Address: address{Street: "Main St"},
		})
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/nested", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.JSONEq(t, `{
		"fields": {
			"address.city": ["city is a required field"]
		}
	}`, rec.Body.String())
}

func TestEchoLoggingAndRequestID(t *testing.T) {
	t.Parallel()

	t.Run("logs 5xx once at error level with request_id", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		log := zerolog.New(&buf).Level(zerolog.InfoLevel)
		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
		require.NoError(t, err)

		e.GET("/boom", func(_ *echo.Context) error {
			return errUnexpectedBoom
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/boom", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		reqID := rec.Header().Get(echo.HeaderXRequestID)
		require.NotEmpty(t, reqID)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"messages":["Internal Server Error"]}`, rec.Body.String())

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 1)
		assert.Contains(t, lines[0], `"level":"error"`)
		assert.Contains(t, lines[0], `"message":"REQUEST_ERROR"`)
		assert.Contains(t, lines[0], `"request_id":"`+reqID+`"`)
		assert.Contains(t, lines[0], "unexpected boom")
	})

	t.Run("respects zerolog level for echo request logs", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		log := zerolog.New(&buf).Level(zerolog.WarnLevel)
		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
		require.NoError(t, err)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NotEmpty(t, rec.Header().Get(echo.HeaderXRequestID))
		assert.Empty(t, buf.String())
	})
}

func TestEchoRequestLogLevels(t *testing.T) {
	t.Parallel()

	t.Run("logs 4xx client errors once at info level without error field", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		log := zerolog.New(&buf).Level(zerolog.InfoLevel)
		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
		require.NoError(t, err)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/does-not-exist", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		reqID := rec.Header().Get(echo.HeaderXRequestID)
		require.NotEmpty(t, reqID)
		assert.Equal(t, http.StatusNotFound, rec.Code)

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 1)
		assert.Contains(t, lines[0], `"level":"info"`)
		assert.Contains(t, lines[0], `"message":"REQUEST"`)
		assert.Contains(t, lines[0], `"status":404`)
		assert.Contains(t, lines[0], `"request_id":"`+reqID+`"`)
		assert.NotContains(t, lines[0], `"error":`)
	})

	t.Run("logs error when 5xx error occurs after committed response", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		log := zerolog.New(&buf).Level(zerolog.InfoLevel)
		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
		require.NoError(t, err)

		e.GET("/committed-boom", func(c *echo.Context) error {
			if err := c.String(http.StatusOK, "partial"); err != nil {
				return err
			}

			return errUnexpectedBoom
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/committed-boom", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 1)
		assert.Contains(t, lines[0], `"level":"error"`)
		assert.Contains(t, lines[0], `"message":"REQUEST_ERROR"`)
		assert.Contains(t, lines[0], "unexpected boom")
	})
}

func TestEchoRequestLogCause(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		err         error
		wantStatus  int
		wantBody    string
		wantLevel   string
		wantMessage string
		wantCause   string
	}{
		{
			name:        "400 without cause logs info without error field",
			err:         errs.NewBadRequest("bad input"),
			wantStatus:  http.StatusBadRequest,
			wantBody:    `{"messages":["bad input"]}`,
			wantLevel:   `"level":"info"`,
			wantMessage: `"message":"REQUEST"`,
		},
		{
			name:        "400 with cause logs error with cause",
			err:         errs.NewBadRequest("bad input").WithCause(errUnexpectedBoom),
			wantStatus:  http.StatusBadRequest,
			wantBody:    `{"messages":["bad input"]}`,
			wantLevel:   `"level":"error"`,
			wantMessage: `"message":"REQUEST_ERROR"`,
			wantCause:   `"error":"unexpected boom"`,
		},
		{
			name:        "500 without cause logs info without error field",
			err:         errs.NewInternalServerError(),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    `{"messages":["Internal Server Error"]}`,
			wantLevel:   `"level":"info"`,
			wantMessage: `"message":"REQUEST"`,
		},
		{
			name:        "500 with cause logs error with cause",
			err:         errs.NewInternalServerError().WithCause(errUnexpectedBoom),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    `{"messages":["Internal Server Error"]}`,
			wantLevel:   `"level":"error"`,
			wantMessage: `"message":"REQUEST_ERROR"`,
			wantCause:   `"error":"unexpected boom"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertRequestLogCase(t, tc.err, tc.wantStatus, tc.wantBody, tc.wantLevel, tc.wantMessage, tc.wantCause)
		})
	}
}

func assertRequestLogCase(
	t *testing.T,
	handlerErr error,
	wantStatus int,
	wantBody, wantLevel, wantMessage, wantCause string,
) {
	t.Helper()

	var buf bytes.Buffer

	log := zerolog.New(&buf).Level(zerolog.InfoLevel)
	e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
	require.NoError(t, err)

	e.GET("/case", func(_ *echo.Context) error {
		return handlerErr
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/case", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, wantStatus, rec.Code)
	assert.JSONEq(t, wantBody, rec.Body.String())

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 1)
	assert.Contains(t, lines[0], wantLevel)
	assert.Contains(t, lines[0], wantMessage)

	if wantCause != "" {
		assert.Contains(t, lines[0], wantCause)
	} else {
		assert.NotContains(t, lines[0], `"error":`)
	}
}

type fakePinger struct {
	err error
}

func (f fakePinger) Ping(_ context.Context) error {
	return f.err
}

func TestHealthEndpoints(t *testing.T) {
	t.Parallel()

	t.Run("healthz returns ok", func(t *testing.T) {
		t.Parallel()

		log := zerolog.Nop()
		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
		require.NoError(t, err)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"status":"ok"}`, rec.Body.String())
	})

	t.Run("readyz reports ok or 503 based on db ping", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name   string
			pinger dbPinger
			status int
		}{
			{name: "healthy", pinger: fakePinger{}, status: http.StatusOK},
			{name: "nil pinger", pinger: nil, status: http.StatusServiceUnavailable},
			{name: "ping error", pinger: fakePinger{err: errUnexpectedBoom}, status: http.StatusServiceUnavailable},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				log := zerolog.Nop()
				e := echo.New()
				e.HTTPErrorHandler = jsonErrorHandler(&log)
				e.GET("/readyz", readyz(tc.pinger))

				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", http.NoBody)
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)

				assert.Equal(t, tc.status, rec.Code)
			})
		}
	})
}

func TestSwaggerToggle(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()

	disabled, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes, SwaggerEnabled: false})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/swagger", http.NoBody)
	rec := httptest.NewRecorder()
	disabled.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)

	enabled, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes, SwaggerEnabled: true})
	require.NoError(t, err)

	req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/swagger", http.NoBody)
	rec = httptest.NewRecorder()
	enabled.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/swagger/index.html", rec.Header().Get("Location"))
}

func TestRequestTimeout(t *testing.T) {
	t.Parallel()

	t.Run("sets request context deadline and maps wrapped deadline exceeded to 503", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		log := zerolog.New(&buf).Level(zerolog.InfoLevel)
		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
		require.NoError(t, err)

		var hasDeadline bool

		var remaining time.Duration

		e.GET("/slow", func(c *echo.Context) error {
			var deadline time.Time

			deadline, hasDeadline = c.Request().Context().Deadline()
			remaining = time.Until(deadline)

			return httpx.HTTPError(context.DeadlineExceeded)
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slow", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.True(t, hasDeadline)
		assert.Positive(t, remaining)
		assert.LessOrEqual(t, remaining, httpRequestTimeout)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.JSONEq(t, `{"messages":["Service Unavailable"]}`, rec.Body.String())

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 1)
		assert.Contains(t, lines[0], `"level":"error"`)
		assert.Contains(t, lines[0], `"status":503`)
	})

	t.Run("cancels request context when timeout elapses", func(t *testing.T) {
		t.Parallel()

		timeoutMiddleware, err := newRequestTimeout(testRequestTimeout)
		require.NoError(t, err)

		log := zerolog.Nop()
		e := echo.New()
		e.HTTPErrorHandler = jsonErrorHandler(&log)
		e.Use(timeoutMiddleware)
		e.GET("/hang", func(c *echo.Context) error {
			<-c.Request().Context().Done()

			return c.Request().Context().Err()
		})

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hang", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
		assert.JSONEq(t, `{"messages":["Service Unavailable"]}`, rec.Body.String())
	})
}

func TestSecurityHeaders(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "0", rec.Header().Get(echo.HeaderXXSSProtection))
	assert.Equal(t, "nosniff", rec.Header().Get(echo.HeaderXContentTypeOptions))
	assert.Equal(t, "DENY", rec.Header().Get(echo.HeaderXFrameOptions))
	assert.Equal(t, "no-referrer", rec.Header().Get(echo.HeaderReferrerPolicy))
}

func TestRequestIDSanitization(t *testing.T) {
	t.Parallel()

	t.Run("preserves valid client request id", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		log := zerolog.New(&buf).Level(zerolog.InfoLevel)
		e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
		require.NoError(t, err)

		const validID = "req-550e8400_e29b.41d4.A716"

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody)
		req.Header.Set(echo.HeaderXRequestID, validID)

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, validID, rec.Header().Get(echo.HeaderXRequestID))
		assert.Contains(t, buf.String(), `"request_id":"`+validID+`"`)
	})

	invalidCases := []struct {
		name string
		id   string
	}{
		{name: "exceeds max length", id: strings.Repeat("a", maxRequestIDLength+1)},
		{name: "contains whitespace", id: "bad request id"},
		{name: "contains quotes and angle brackets", id: `bad"<script>`},
		{name: "contains non-ascii", id: "req-héllo"},
	}

	for _, tc := range invalidCases {
		t.Run("replaces invalid request id: "+tc.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			log := zerolog.New(&buf).Level(zerolog.InfoLevel)
			e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
			require.NoError(t, err)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody)
			req.Header.Set(echo.HeaderXRequestID, tc.id)

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			gotID := rec.Header().Get(echo.HeaderXRequestID)
			require.NotEmpty(t, gotID)
			assert.NotEqual(t, tc.id, gotID)
			assert.True(t, isValidRequestID(gotID))
			assert.Contains(t, buf.String(), `"request_id":"`+gotID+`"`)
			assert.NotContains(t, buf.String(), tc.id)
		})
	}
}

func TestRequestLoggerOmitsQueryString(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer

	log := zerolog.New(&buf).Level(zerolog.InfoLevel)
	e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz?token=super-secret&api_key=12345", http.NoBody)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	logged := buf.String()
	assert.Contains(t, logged, `"path":"/healthz"`)
	assert.NotContains(t, logged, "super-secret")
	assert.NotContains(t, logged, "api_key")
	assert.NotContains(t, logged, "token=")
}

func TestClientCanceledErrorHandling(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
	}{
		{
			name: "httpx wrapped context.Canceled",
			err:  httpx.HTTPError(fmt.Errorf("db query: %w", context.Canceled)),
		},
		{
			name: "raw wrapped context.Canceled",
			err:  fmt.Errorf("query canceled: %w", context.Canceled),
		},
		{
			name: "499 HTTPError without message",
			err:  &echo.HTTPError{Code: httpx.StatusClientClosedRequest},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			log := zerolog.New(&buf).Level(zerolog.InfoLevel)
			e, err := newEcho(&log, nil, &config.Config{HTTPMaxBodyBytes: testBodyLimitBytes})
			require.NoError(t, err)

			e.GET("/canceled", func(_ *echo.Context) error {
				return tc.err
			})

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/canceled", http.NoBody)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			reqID := rec.Header().Get(echo.HeaderXRequestID)
			require.NotEmpty(t, reqID)
			assert.Equal(t, httpx.StatusClientClosedRequest, rec.Code)
			assert.JSONEq(t, `{"messages":["Client Closed Request"]}`, rec.Body.String())

			lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
			require.Len(t, lines, 1)
			assert.Contains(t, lines[0], `"level":"info"`)
			assert.Contains(t, lines[0], `"message":"REQUEST"`)
			assert.Contains(t, lines[0], `"status":499`)
			assert.Contains(t, lines[0], `"request_id":"`+reqID+`"`)
		})
	}
}
