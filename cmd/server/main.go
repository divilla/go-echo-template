package main

import (
	_ "time/tzdata" // Embed IANA timezone database for scratch container images.

	"github.com/divilla/go-echo-template/internal/app"
)

func main() {
	app.Init()
}
