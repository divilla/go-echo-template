package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	_ "github.com/divilla/go-echo-template/docs" // Register generated Swagger docs.
	"github.com/divilla/go-echo-template/internal/models"
	"github.com/divilla/go-echo-template/internal/todos"
	"github.com/divilla/go-echo-template/pkg/config"
	"github.com/divilla/go-echo-template/pkg/db"
	"github.com/divilla/go-echo-template/pkg/logger"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/rs/zerolog"
	echoSwagger "github.com/swaggo/echo-swagger/v2"
)

const dbConnectTimeout = 10 * time.Second

// Init initializes dependencies, registers routes, and starts the HTTP server.
//
// @title       Go Echo Template API
// @version     1.0
// @description Todo RPC API built with Echo v5.
// @host        localhost:8080
// @BasePath    /api/v1
func Init() {
	log := logger.New("debug")
	cfg := config.New(log, "config/dev.yaml")

	runMigrations(log, cfg.DBConn)

	if err := run(log, cfg); err != nil {
		log.Fatal().Err(err).Msg("Failed to start server")
	}
}

func run(log *zerolog.Logger, cfg *config.Config) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbConnectTimeout)
	defer cancel()

	pool := db.Pool(ctx, log, cfg.DBConn)
	defer pool.Close()

	e := echo.New()
	e.HTTPErrorHandler = jsonErrorHandler(log)

	e.Use(middleware.RequestLogger()) // log requests with log/slog
	e.Use(middleware.Recover())       // recover from panics and return an error

	e.GET("/", hello)
	e.GET("/swagger/*", echoSwagger.WrapHandler)

	todoRepo := todos.NewRepo(pool)
	todoService := todos.NewService(todoRepo)
	todos.NewAPI(e, todoService)

	if err := e.Start(":" + cfg.Port); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}

	return nil
}

func hello(c *echo.Context) error {
	return c.String(http.StatusOK, "Hello, World!")
}

func jsonErrorHandler(log *zerolog.Logger) echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		message := http.StatusText(code)

		if status := echo.StatusCode(err); status != 0 {
			code = status
			message = http.StatusText(code)
		}

		if he, ok := errors.AsType[*echo.HTTPError](err); ok {
			code = he.Code
			if he.Message != "" {
				message = he.Message
			}
		}

		if code >= http.StatusInternalServerError {
			log.Error().Err(err).Msg("request failed")
		}

		if writeErr := c.JSON(code, models.ErrorResponse{Message: message}); writeErr != nil {
			log.Error().Err(writeErr).Msg("failed to write error response")
		}
	}
}
