// Package cli handles the command-line contract and never emits a success
// report for an unevaluated input.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/mvaldes14/otel-lens/internal/config"
	"github.com/mvaldes14/otel-lens/internal/report"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

const (
	exitOK      = 0
	exitFinding = 1
	exitError   = 2
)

// Run writes help to stdout, sanitized fatal errors to stderr, and returns an
// exit code. In particular, a fatal error in JSON mode never writes to stdout.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		printRootHelp(stdout)
		return exitOK
	}
	if len(args) == 0 {
		return fail(stderr, "missing command")
	}

	command := args[0]
	if command != "audit" && command != "inspect" && command != "diagnose" {
		return fail(stderr, "unknown command (use --help)")
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard) // flag errors can contain secrets supplied as values.

	format := flags.String("format", "text", "report format: text or json")
	failOn := flags.String("fail-on", "", "optional finding severity gate: info, warning, or critical")
	var configPath, endpoint, collectorVersion *string
	var duration, interval, timeout *time.Duration
	if command != "inspect" {
		configPath = flags.String("config", "", "local Collector YAML file")
	}
	if command != "audit" {
		endpoint = flags.String("endpoint", "", "Collector Prometheus metrics URL")
		duration = flags.Duration("duration", 30*time.Second, "metrics collection window")
		interval = flags.Duration("interval", 5*time.Second, "desired scrape cadence")
		timeout = flags.Duration("timeout", 10*time.Second, "timeout per scrape")
		collectorVersion = flags.String("collector-version", "", "claimed Collector release (not verified)")
	}
	flags.Usage = func() {} // avoid printing user input in parser diagnostics.
	if err := flags.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		printCommandHelp(stdout, command, flags)
		return exitOK
	} else if err != nil {
		return fail(stderr, "invalid arguments (use --help)")
	}
	if flags.NArg() != 0 || (*format != "text" && *format != "json") || !validSeverity(*failOn) {
		return fail(stderr, "invalid arguments (use --help)")
	}
	if configPath != nil && strings.TrimSpace(*configPath) == "" {
		return fail(stderr, "--config is required")
	}
	if endpoint != nil {
		if !validEndpoint(*endpoint) {
			return fail(stderr, "--endpoint must be an HTTP(S) URL without userinfo")
		}
		if *duration <= 0 || *interval <= 0 || *timeout <= 0 {
			return fail(stderr, "duration, interval, and timeout must be positive")
		}
	}
	_ = collectorVersion // accepted as a claim; not interpreted until runtime support exists.

	if command == "audit" {
		return audit(*configPath, *format, *failOn, stdout, stderr)
	}
	return fail(stderr, command+" is not implemented yet")
}

func audit(path, format, threshold string, stdout, stderr io.Writer) int {
	doc, err := config.ReadFile(path)
	if err != nil {
		return fail(stderr, err.Error())
	}
	r := report.NewAudit(rules.MemoryLimiter(doc.ActiveGraph()))
	var data []byte
	if format == "json" {
		data, err = r.JSON()
		if err != nil {
			return fail(stderr, "cannot render audit report")
		}
	} else {
		data = r.Text()
	}
	if n, err := stdout.Write(data); err != nil || n != len(data) {
		return fail(stderr, "cannot write audit report")
	}
	if r.MeetsThreshold(threshold) {
		return exitFinding
	}
	return exitOK
}

func validSeverity(s string) bool {
	return s == "" || s == "info" || s == "warning" || s == "critical"
}

func validEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}

func fail(stderr io.Writer, message string) int {
	fmt.Fprintln(stderr, "otellens: "+message)
	return exitError
}

func printRootHelp(out io.Writer) {
	fmt.Fprint(out, `OtelLens — read-only Collector diagnostics

Usage: otellens <command> [flags]

Commands:
  audit     review a local Collector configuration
  inspect   sample one Collector metrics endpoint (not implemented)
  diagnose  combine local config and endpoint evidence (not implemented)

Run otellens <command> --help for flags.
`)
}

func printCommandHelp(out io.Writer, command string, flags *flag.FlagSet) {
	fmt.Fprintf(out, "Usage: otellens %s [flags]\n\n", command)
	flags.SetOutput(out)
	flags.PrintDefaults()
}
