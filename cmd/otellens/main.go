package main

import (
	"os"

	"github.com/mvaldes14/otel-lens/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
