package config

import (
	"errors"
	"os"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
)

type Config struct {
	PGConn   string `json:"-" yaml:"pg_conn" env:"PG_CONN" env-description:"PostgreSQL connection string"`
	AppPort  string `json:"app_port" yaml:"app_port" env:"APP_PORT" env-default:"8080" env-description:"Server port"`
	AppHost  string `json:"app_host" yaml:"app_host" env:"APP_HOST" env-default:"localhost" env-description:"Server hostname"`
	LogLevel string `json:"log_level" yaml:"log_level" env:"LOG_LEVEL" env-default:"info" env-description:"Log level"`
}

func New(log *zerolog.Logger, filename string) *Config {
	var cfg Config

	loadEnvFile(log, ".env")

	if err := cleanenv.ReadConfig(filename, &cfg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Warn().Err(err).Msgf("%s missing", filename)
		} else {
			log.Warn().Err(err).Msgf("failed to load %s", filename)
		}

		if envErr := cleanenv.ReadEnv(&cfg); envErr != nil {
			log.Warn().Err(envErr).Msg("env config error")
		}
	}

	return &cfg
}

func loadEnvFile(log *zerolog.Logger, path string) {
	if err := godotenv.Load(path); err != nil {
		log.Warn().Err(err).Msgf("%s config missing", path)
	}
}
