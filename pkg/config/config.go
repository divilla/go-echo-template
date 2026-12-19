package config

import (
	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
	"github.com/rs/zerolog"
)

type Config struct {
	PGConn  string `json:"-" yaml:"pg_conn" env:"PG_CONN" env-description:"PostgreSQL connection string"`
	AppPort string `json:"app_port" yaml:"app_port" env:"APP_PORT" env-default:"8080" env-description:"Server port"`
	AppHost string `json:"app_host" yaml:"app_host" env:"APP_HOST" env-default:"localhost" env-description:"Server hostname"`
}

func New(log *zerolog.Logger, filename string) *Config {
	var cfg Config

	loadEnvFile(log, ".env")
	loadEnvFile(log, ".env.example")

	if err := cleanenv.ReadConfig(filename, &cfg); err != nil {
		log.Warn().Err(err).Msgf("%s missing", filename)
	}

	if err := cleanenv.ReadEnv(&cfg); err != nil {
		log.Warn().Err(err).Msg("env config error")
	}

	log.Debug().Interface("config", cfg).Msg("loaded config")

	return &cfg
}

func loadEnvFile(log *zerolog.Logger, path string) {
	if err := godotenv.Load(path); err != nil {
		log.Warn().Err(err).Msgf("%s config missing", path)
	}
}
