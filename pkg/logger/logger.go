package logger

import (
	"os"
	"strings"

	"github.com/rs/zerolog"
)

func New(level string) *zerolog.Logger {
	var l zerolog.Level

	switch strings.ToLower(level) {
	case "error":
		l = zerolog.ErrorLevel
	case "warn":
		l = zerolog.WarnLevel
	case "info":
		l = zerolog.InfoLevel
	case "debug":
		l = zerolog.DebugLevel
	default:
		l = zerolog.InfoLevel
	}

	zerolog.SetGlobalLevel(l)

	logger := zerolog.
		New(os.Stdout).
		With().
		Timestamp().
		Logger()

	return &logger
}
