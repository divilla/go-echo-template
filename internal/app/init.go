package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/divilla/go-echo-template/docs" // Register generated Swagger docs.
	"github.com/divilla/go-echo-template/internal/todos"
	"github.com/divilla/go-echo-template/pkg/config"
	"github.com/divilla/go-echo-template/pkg/db"
	"github.com/divilla/go-echo-template/pkg/errs"
	"github.com/divilla/go-echo-template/pkg/httpx"
	"github.com/divilla/go-echo-template/pkg/logger"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/rs/zerolog"
	echoSwagger "github.com/swaggo/echo-swagger/v2"
)

const (
	dbConnectTimeout      = 10 * time.Second
	dbReadyPingTimeout    = 2 * time.Second
	httpReadHeaderTimeout = 5 * time.Second
	httpReadTimeout       = 15 * time.Second
	httpRequestTimeout    = 25 * time.Second
	httpWriteTimeout      = 30 * time.Second
	httpIdleTimeout       = 60 * time.Second
	maxRequestIDLength    = 128
)

type dbPinger interface {
	Ping(ctx context.Context) error
}

var (
	ErrInvalidMaxBodyBytes   = errors.New("http_max_body_bytes must be greater than 0")
	ErrInvalidGracefulPeriod = errors.New("http_graceful_timeout_seconds must be greater than 0")
)

// Init initializes dependencies, registers routes, and starts the HTTP server.
//
// @title           Go Echo Template API
// @version         1.0
// @description     RPC-style HTTP API template built with Echo v5.
// @license.name    MIT
// @BasePath        /api/v1
// @tag.name        todos
// @tag.description Todo management endpoints.
func Init() {
	bootstrapLog := logger.New("info")

	cfg, err := config.New(bootstrapLog, "config.yaml")
	if err != nil {
		bootstrapLog.Fatal().Err(err).Msg("Failed to load config")
	}

	log := logger.New(cfg.LogLevel)
	log.Debug().Interface("config", cfg).Msg("loaded config")

	if err := run(log, cfg); err != nil {
		log.Fatal().Err(err).Msg("Server exited with error")
	}
}

func run(log *zerolog.Logger, cfg *config.Config) error {
	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbCtx, cancel := context.WithTimeout(shutdownCtx, dbConnectTimeout)
	defer cancel()

	pool, err := db.Pool(dbCtx, newDBPoolConfig(cfg))
	if err != nil {
		return err
	}
	defer pool.Close()

	e, err := newEcho(log, pool, cfg)
	if err != nil {
		return err
	}

	sc, err := newStartConfig(log, cfg)
	if err != nil {
		return err
	}

	if err := sc.Start(shutdownCtx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

func newDBPoolConfig(cfg *config.Config) db.PoolConfig {
	return db.PoolConfig{
		ConnString:      cfg.PGConn,
		MaxConns:        cfg.PGMaxConns,
		MinConns:        cfg.PGMinConns,
		MaxConnLifetime: time.Duration(cfg.PGMaxConnLifetimeSeconds) * time.Second,
		MaxConnIdleTime: time.Duration(cfg.PGMaxConnIdleSeconds) * time.Second,
	}
}

func newEcho(log *zerolog.Logger, pool *pgxpool.Pool, cfg *config.Config) (*echo.Echo, error) {
	v, err := httpx.NewValidator()
	if err != nil {
		return nil, err
	}

	e := echo.New()
	e.Logger = slog.New(zerolog.NewSlogHandler(*log))
	e.HTTPErrorHandler = jsonErrorHandler(log)
	e.Validator = v

	if err := registerMiddleware(e, cfg.HTTPMaxBodyBytes); err != nil {
		return nil, err
	}

	var pinger dbPinger
	if pool != nil {
		pinger = pool
	}

	e.GET("/", hello)
	e.GET("/healthz", healthz)
	e.GET("/readyz", readyz(pinger))

	if cfg.SwaggerEnabled {
		e.GET("/swagger", redirectSwagger)
		e.GET("/swagger/", redirectSwagger)
		e.GET("/swagger/*", echoSwagger.WrapHandler)
	}

	todoRepo := todos.NewRepo(pool)
	todoService := todos.NewService(todoRepo)
	todos.NewAPI(e, todoService)

	return e, nil
}

func registerMiddleware(e *echo.Echo, maxBodyBytes int64) error {
	if maxBodyBytes <= 0 {
		return ErrInvalidMaxBodyBytes
	}

	bodyLimit, err := middleware.BodyLimitConfig{LimitBytes: maxBodyBytes}.ToMiddleware()
	if err != nil {
		return err
	}

	requestLogger, err := newRequestLogger()
	if err != nil {
		return err
	}

	secure, err := newSecureMiddleware()
	if err != nil {
		return err
	}

	requestTimeout, err := newRequestTimeout(httpRequestTimeout)
	if err != nil {
		return err
	}

	e.Use(newRequestID())
	e.Use(requestLogger)
	e.Use(middleware.Recover())
	e.Use(secure)
	e.Use(bodyLimit)
	e.Use(requestTimeout)

	return nil
}

func newStartConfig(log *zerolog.Logger, cfg *config.Config) (echo.StartConfig, error) {
	if cfg.HTTPGracefulTimeoutSeconds <= 0 {
		return echo.StartConfig{}, ErrInvalidGracefulPeriod
	}

	return echo.StartConfig{
		Address:         net.JoinHostPort(cfg.AppHost, cfg.AppPort),
		HideBanner:      true,
		GracefulTimeout: time.Duration(cfg.HTTPGracefulTimeoutSeconds) * time.Second,
		OnShutdownError: func(err error) {
			log.Error().Err(err).Msg("failed to shut down server gracefully")
		},
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = httpReadHeaderTimeout
			s.ReadTimeout = httpReadTimeout
			s.WriteTimeout = httpWriteTimeout
			s.IdleTimeout = httpIdleTimeout

			return nil
		},
	}, nil
}

func hello(c *echo.Context) error {
	return c.String(http.StatusOK, "Hello, World!")
}

func healthz(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func readyz(pinger dbPinger) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if pinger == nil {
			return errs.NewError(http.StatusServiceUnavailable)
		}

		ctx, cancel := context.WithTimeout(c.Request().Context(), dbReadyPingTimeout)
		defer cancel()

		if err := pinger.Ping(ctx); err != nil {
			return errs.NewError(http.StatusServiceUnavailable).WithCause(err)
		}

		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	}
}

func redirectSwagger(c *echo.Context) error {
	return c.Redirect(http.StatusFound, "/swagger/index.html")
}

func newRequestTimeout(timeout time.Duration) (echo.MiddlewareFunc, error) {
	return middleware.ContextTimeoutConfig{Timeout: timeout}.ToMiddleware()
}

func newSecureMiddleware() (echo.MiddlewareFunc, error) {
	return middleware.SecureConfig{
		XSSProtection:      "0",
		ContentTypeNosniff: "nosniff",
		XFrameOptions:      "DENY",
		ReferrerPolicy:     "no-referrer",
	}.ToMiddleware()
}

func newRequestID() echo.MiddlewareFunc {
	base := middleware.RequestID()

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		wrapped := base(next)

		return func(c *echo.Context) error {
			reqHeader := c.Request().Header
			if rid := reqHeader.Get(echo.HeaderXRequestID); rid != "" && !isValidRequestID(rid) {
				reqHeader.Del(echo.HeaderXRequestID)
			}

			return wrapped(c)
		}
	}
}

func isValidRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLength {
		return false
	}

	return strings.IndexFunc(id, func(r rune) bool {
		return !isRequestIDRune(r)
	}) == -1
}

func isRequestIDRune(r rune) bool {
	if r >= 'a' && r <= 'z' {
		return true
	}

	if r >= 'A' && r <= 'Z' {
		return true
	}

	if r >= '0' && r <= '9' {
		return true
	}

	return strings.ContainsRune("-_.", r)
}

func newRequestLogger() (echo.MiddlewareFunc, error) {
	return middleware.RequestLoggerConfig{
		LogLatency:       true,
		LogRemoteIP:      true,
		LogHost:          true,
		LogMethod:        true,
		LogURIPath:       true,
		LogRequestID:     true,
		LogUserAgent:     true,
		LogStatus:        true,
		LogContentLength: true,
		LogResponseSize:  true,
		HandleError:      true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			cause := logCause(v.Error)

			level := slog.LevelInfo
			msg := "REQUEST"

			if cause != nil {
				level = slog.LevelError
				msg = "REQUEST_ERROR"
			}

			attrs := []slog.Attr{
				slog.String("method", v.Method),
				slog.String("path", v.URIPath),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
				slog.String("host", v.Host),
				slog.String("bytes_in", v.ContentLength),
				slog.Int64("bytes_out", v.ResponseSize),
				slog.String("user_agent", v.UserAgent),
				slog.String("remote_ip", v.RemoteIP),
				slog.String("request_id", v.RequestID),
			}

			if cause != nil {
				attrs = append(attrs, slog.String("error", cause.Error()))
			}

			c.Logger().LogAttrs(c.Request().Context(), level, msg, attrs...)

			return nil
		},
	}.ToMiddleware()
}

// logCause extracts the underlying error that should be logged at ERROR level.
// For errs.ErrorResponse, logging is strictly controlled by whether a cause was
// attached via WithCause, regardless of the HTTP status code.
func logCause(err error) error {
	if err == nil {
		return nil
	}

	if er, ok := errors.AsType[*errs.ErrorResponse](err); ok {
		return er.Cause()
	}

	if errors.Is(err, context.Canceled) {
		return nil
	}

	if status := echo.StatusCode(err); isValidHTTPErrorStatus(status) {
		if status >= http.StatusInternalServerError {
			if cause := errors.Unwrap(err); cause != nil {
				return cause
			}

			return err
		}

		return nil
	}

	return err
}

func jsonErrorHandler(log *zerolog.Logger) echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if r, unwrapErr := echo.UnwrapResponse(c.Response()); unwrapErr == nil && r != nil && r.Committed {
			return
		}

		reqID := c.Response().Header().Get(echo.HeaderXRequestID)
		code, resp := resolveHTTPError(err)

		var writeErr error
		if c.Request().Method == http.MethodHead {
			writeErr = c.NoContent(code)
		} else {
			writeErr = c.JSON(code, resp)
		}

		if writeErr != nil && !errors.Is(c.Request().Context().Err(), context.Canceled) {
			log.Error().Err(writeErr).Str("request_id", reqID).Msg("failed to write error response")
		}
	}
}

func isValidHTTPErrorStatus(code int) bool {
	return code == httpx.StatusClientClosedRequest ||
		(code >= http.StatusBadRequest && http.StatusText(code) != "")
}

func statusMessage(code int) string {
	if code == httpx.StatusClientClosedRequest {
		return httpx.StatusClientClosedRequestText
	}

	return http.StatusText(code)
}

func resolveHTTPError(err error) (code int, resp errs.ErrorResponse) {
	status := echo.StatusCode(err)

	if ve, ok := errors.AsType[*errs.ErrorResponse](err); ok &&
		status == ve.StatusCode() &&
		isValidHTTPErrorStatus(status) {
		if status >= http.StatusInternalServerError {
			return status, errs.ErrorResponse{Messages: []string{statusMessage(status)}}
		}

		return status, *ve
	}

	code = http.StatusInternalServerError
	if isValidHTTPErrorStatus(status) {
		code = status
	} else if errors.Is(err, context.Canceled) {
		code = httpx.StatusClientClosedRequest
	}

	message := statusMessage(code)
	if he, ok := errors.AsType[*echo.HTTPError](err); ok && code < http.StatusInternalServerError && he.Message != "" {
		message = he.Message
	}

	return code, errs.ErrorResponse{Messages: []string{message}}
}
