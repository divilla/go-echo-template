package logger

import (
	"os"
	"strings"

	"github.com/rs/zerolog"
)

func New(level string) *zerolog.Logger {
	l := parseLevel(level)
	if l < zerolog.GlobalLevel() {
		zerolog.SetGlobalLevel(l)
	}

	logger := zerolog.
		New(os.Stdout).
		Level(l).
		With().
		Timestamp().
		Logger()

	return &logger
}

func parseLevel(level string) zerolog.Level {
	trimmed := strings.TrimSpace(level)
	if trimmed == "" {
		return zerolog.InfoLevel
	}

	l, err := zerolog.ParseLevel(trimmed)
	if err != nil || l == zerolog.NoLevel || l < zerolog.TraceLevel || l > zerolog.Disabled {
		return zerolog.InfoLevel
	}

	return l
}
