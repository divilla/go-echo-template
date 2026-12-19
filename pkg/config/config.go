package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
)

type Config struct {
	PGConn                     string `json:"-" yaml:"pg_conn" env:"PG_CONN" env-description:"PostgreSQL connection string"`
	PGMaxConns                 int32  `json:"pg_max_conns" yaml:"pg_max_conns" env:"PG_MAX_CONNS" env-default:"10" env-description:"Maximum PostgreSQL pool connections"`
	PGMinConns                 int32  `json:"pg_min_conns" yaml:"pg_min_conns" env:"PG_MIN_CONNS" env-default:"0" env-description:"Minimum PostgreSQL pool connections"`
	PGMaxConnLifetimeSeconds   int    `json:"pg_max_conn_lifetime_seconds" yaml:"pg_max_conn_lifetime_seconds" env:"PG_MAX_CONN_LIFETIME_SECONDS" env-default:"3600" env-description:"Maximum PostgreSQL connection lifetime in seconds"`
	PGMaxConnIdleSeconds       int    `json:"pg_max_conn_idle_seconds" yaml:"pg_max_conn_idle_seconds" env:"PG_MAX_CONN_IDLE_SECONDS" env-default:"1800" env-description:"Maximum PostgreSQL connection idle time in seconds"`
	AppPort                    string `json:"app_port" yaml:"app_port" env:"APP_PORT" env-default:"8080" env-description:"Server port"`
	AppHost                    string `json:"app_host" yaml:"app_host" env:"APP_HOST" env-default:"localhost" env-description:"Server hostname"`
	LogLevel                   string `json:"log_level" yaml:"log_level" env:"LOG_LEVEL" env-default:"info" env-description:"Log level"`
	HTTPMaxBodyBytes           int64  `json:"http_max_body_bytes" yaml:"http_max_body_bytes" env:"HTTP_MAX_BODY_BYTES" env-default:"1048576" env-description:"Maximum HTTP request body size in bytes"`
	HTTPGracefulTimeoutSeconds int    `json:"http_graceful_timeout_seconds" yaml:"http_graceful_timeout_seconds" env:"HTTP_GRACEFUL_TIMEOUT_SECONDS" env-default:"10" env-description:"Graceful HTTP shutdown timeout in seconds"`
	SwaggerEnabled             bool   `json:"swagger_enabled" yaml:"swagger_enabled" env:"SWAGGER_ENABLED" env-default:"false" env-description:"Enable Swagger UI endpoints"`
}

func New(log *zerolog.Logger, filename string) (*Config, error) {
	var cfg Config

	if err := loadEnvFile(log, ".env"); err != nil {
		return nil, err
	}

	if err := cleanenv.ReadConfig(filename, &cfg); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load config %s: %w", filename, err)
		}

		log.Warn().Err(err).Msgf("%s missing", filename)

		if envErr := cleanenv.ReadEnv(&cfg); envErr != nil {
			return nil, fmt.Errorf("read env config: %w", envErr)
		}
	}

	return &cfg, nil
}

func loadEnvFile(log *zerolog.Logger, path string) error {
	if err := godotenv.Load(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Warn().Err(err).Msgf("%s missing", path)

			return nil
		}

		return fmt.Errorf("load %s: %w", path, err)
	}

	return nil
}
