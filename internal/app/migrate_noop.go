//go:build !migrate

package app

import "github.com/rs/zerolog"

func runMigrations(_ *zerolog.Logger, _ string) {}
