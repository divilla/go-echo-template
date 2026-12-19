package logger_test

import (
	"bytes"
	"testing"

	"github.com/divilla/go-echo-template/pkg/logger"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
)

func TestNewLevels(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  zerolog.Level
	}{
		{name: "trace", input: "trace", want: zerolog.TraceLevel},
		{name: "debug", input: "debug", want: zerolog.DebugLevel},
		{name: "info", input: "info", want: zerolog.InfoLevel},
		{name: "warn", input: "warn", want: zerolog.WarnLevel},
		{name: "error", input: "error", want: zerolog.ErrorLevel},
		{name: "fatal", input: "fatal", want: zerolog.FatalLevel},
		{name: "panic", input: "panic", want: zerolog.PanicLevel},
		{name: "disabled", input: "disabled", want: zerolog.Disabled},
		{name: "mixed case and whitespace", input: "  DeBuG ", want: zerolog.DebugLevel},
		{name: "empty defaults to info", input: "", want: zerolog.InfoLevel},
		{name: "invalid defaults to info", input: "verbose", want: zerolog.InfoLevel},
		{name: "out of range defaults to info", input: "99", want: zerolog.InfoLevel},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			log := logger.New(tc.input)
			assert.Equal(t, tc.want, log.GetLevel())
		})
	}
}

func TestNewFiltersPerInstance(t *testing.T) {
	t.Parallel()

	var traceBuf, infoBuf bytes.Buffer

	traceLog := logger.New("trace").Output(&traceBuf)
	infoLog := logger.New("info").Output(&infoBuf)

	traceLog.Trace().Msg("trace event")
	infoLog.Debug().Msg("hidden debug event")
	infoLog.Info().Msg("visible info event")

	assert.Contains(t, traceBuf.String(), "trace event")
	assert.NotContains(t, infoBuf.String(), "hidden debug event")
	assert.Contains(t, infoBuf.String(), "visible info event")
}
