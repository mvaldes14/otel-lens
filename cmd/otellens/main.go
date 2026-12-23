package main

import (
	"os"

	"github.com/mvaldes14/otel-lens/internal/otellens"
)

func main() {
	os.Exit(otellens.Run(os.Args[1:], os.Stdout, os.Stderr))
}
