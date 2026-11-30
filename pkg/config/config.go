package config

import (
	"github.com/ilyakaznacheev/cleanenv"
	"github.com/rs/zerolog"
)

type Config struct {
	DBConn string `yaml:"db_conn" env:"DB_CONN" env-description:"DB connection string"`
	Port   string `yaml:"port" env:"PORT" env-default:"7080" env-description:"Server port"`
	Host   string `yaml:"host" env:"HOST" env-default:"localhost" env-description:"Server hostname"`
}

func New(log *zerolog.Logger, filename string) *Config {
	var cfg Config

	if err := cleanenv.ReadConfig(filename, &cfg); err != nil {
		log.Warn().Err(err).Msgf("%s missing", filename)
	}

	if err := cleanenv.ReadConfig(".env", &cfg); err != nil {
		log.Warn().Err(err).Msg(".env config missing")
	}

	if err := cleanenv.ReadEnv(&cfg); err != nil {
		log.Warn().Err(err).Msg("env config error")
	}

	log.Debug().Interface("config", cfg).Msg("loaded config")

	return &cfg
}
