// Package cli handles the command-line contract and never emits a success
// report for an unevaluated input.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/mvaldes14/otel-lens/internal/config"
	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/report"
	"github.com/mvaldes14/otel-lens/internal/rules"
	"golang.org/x/term"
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
	if command == "code-task" {
		return runCodeTask(args[1:], stdout, stderr)
	}
	if command == "code" {
		if len(args) > 1 && args[1] == "task" {
			return runCodeTask(args[2:], stdout, stderr)
		}
		return fail(stderr, "unknown command (use --help)")
	}
	if command != "audit" && command != "inspect" && command != "diagnose" {
		return fail(stderr, "unknown command (use --help)")
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard) // flag errors can contain secrets supplied as values.

	format := flags.String("format", "text", "report format: text or json")
	failOn := flags.String("fail-on", "", "optional finding severity gate: info, warning, or critical")
	var configPath, endpoint, collectorVersion *string
	var duration, interval, timeout *time.Duration
	var showComponentNames, verbose, watch bool
	var budgets report.ProcessBudgets
	if command == "inspect" {
		flags.BoolVar(&watch, "watch", false, "continuously refresh runtime evidence in text")
		flags.BoolVar(&verbose, "verbose", false, "show exact windows, coverage gaps, and per-series detail in text only")
		flags.BoolVar(&showComponentNames, "show-component-names", false, "show validated component IDs in text only; review before sharing")
		registerProcessBudgetFlags(flags, &budgets)
	} else {
		configPath = flags.String("config", "", "local Collector YAML file")
	}
	if command != "audit" {
		endpoint = flags.String("endpoint", "", "Collector Prometheus metrics URL")
		defaults := metrics.DefaultOptions()
		windowHelp := "metrics collection window (1s–2m)"
		if command == "inspect" {
			windowHelp = "observation window; with --watch, rolling history (1s–10m, at most 120 samples)"
		}
		duration = flags.Duration("duration", defaults.Duration, windowHelp)
		interval = flags.Duration("interval", defaults.Interval, "desired scrape cadence (1s–30s)")
		timeout = flags.Duration("timeout", defaults.Timeout, "timeout per scrape (1s–30s)")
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
	if *format == "json" {
		var textOnlyFlag string
		flags.Visit(func(f *flag.Flag) {
			if textOnlyFlag == "" && (f.Name == "show-component-names" || f.Name == "verbose" || f.Name == "watch") {
				textOnlyFlag = f.Name
			}
		})
		if textOnlyFlag != "" {
			return fail(stderr, "--"+textOnlyFlag+" requires text format")
		}
	}
	if configPath != nil && strings.TrimSpace(*configPath) == "" {
		return fail(stderr, "--config is required")
	}
	if command == "diagnose" && strings.TrimSpace(*endpoint) == "" {
		return fail(stderr, "--endpoint is required")
	}
	if endpoint != nil {
		if !validEndpoint(*endpoint) {
			return fail(stderr, "--endpoint must be an HTTP(S) URL without userinfo")
		}
		if *duration <= 0 || *interval <= 0 || *timeout <= 0 {
			return fail(stderr, "duration, interval, and timeout must be positive")
		}
	}
	switch command {
	case "audit":
		return audit(*configPath, *format, *failOn, stdout, stderr)
	case "inspect":
		opts := metrics.Options{Duration: *duration, Interval: *interval, Timeout: *timeout}
		if watch {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			return inspectWatch(ctx, *endpoint, *collectorVersion, opts, *failOn, showComponentNames, verbose, budgets, stdout, stderr, metrics.Watch)
		}
		return inspect(*endpoint, *collectorVersion, opts, *format, *failOn, showComponentNames, verbose, budgets, stdout, stderr)
	case "diagnose":
		opts := metrics.Options{Duration: *duration, Interval: *interval, Timeout: *timeout}
		return diagnose(*configPath, *endpoint, *collectorVersion, opts, *format, *failOn, stdout, stderr)
	default:
		return fail(stderr, command+" is not implemented yet")
	}
}

func inspect(endpoint, claim string, opts metrics.Options, format, threshold string, showComponentNames, verbose bool, budgets report.ProcessBudgets, stdout, stderr io.Writer) int {
	result, err := metrics.CollectInspect(context.Background(), endpoint, opts)
	if err != nil {
		switch err {
		case metrics.ErrOptions, metrics.ErrSampleBudget, metrics.ErrEndpoint, metrics.ErrNoSamples:
			return fail(stderr, err.Error())
		default:
			return fail(stderr, "cannot collect metrics")
		}
	}
	r := report.NewInspectOverviewWithBudgets(result, opts.Interval, claim, showComponentNames, budgets)
	var data []byte
	if format == "json" {
		data, err = r.JSON()
		if err != nil {
			return fail(stderr, "cannot render inspect report")
		}
	} else {
		data = r.TerminalText(inspectTerminalWidth(stdout), verbose)
	}
	if n, err := stdout.Write(data); err != nil || n != len(data) {
		return fail(stderr, "cannot write inspect report")
	}
	if r.MeetsThreshold(threshold) {
		return exitFinding
	}
	return exitOK
}

type inspectWatchFunc func(context.Context, string, metrics.Options, func(metrics.Result) bool) error

// inspectWatch renders each rolling snapshot as a complete standalone report.
// Non-TTY output appends snapshots; a terminal refreshes in place.
func inspectWatch(ctx context.Context, endpoint, claim string, opts metrics.Options, threshold string, showComponentNames, verbose bool, budgets report.ProcessBudgets, stdout, stderr io.Writer, watchFn inspectWatchFunc) int {
	tty := watchTerminal(stdout)
	first := true
	sawSample := false
	writeFailed := false
	exitCode := exitOK
	emit := func(result metrics.Result) bool {
		if len(result.Samples) == 0 {
			return false
		}
		sawSample = true
		r := report.NewInspectOverviewWithBudgets(result, opts.Interval, claim, showComponentNames, budgets)
		data := r.TerminalText(inspectTerminalWidth(stdout), verbose)
		if err := writeWatchFrame(stdout, data, tty, first); err != nil {
			writeFailed = true
			return true
		}
		first = false
		if r.MeetsThreshold(threshold) {
			exitCode = exitFinding
			return true
		}
		return false
	}
	err := watchFn(ctx, endpoint, opts, emit)
	if writeFailed {
		return fail(stderr, "cannot write inspect report")
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		switch err {
		case metrics.ErrOptions, metrics.ErrSampleBudget, metrics.ErrEndpoint:
			return fail(stderr, err.Error())
		default:
			return fail(stderr, "cannot collect metrics")
		}
	}
	if !sawSample {
		return fail(stderr, metrics.ErrNoSamples.Error())
	}
	return exitCode
}

func watchTerminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func writeWatchFrame(out io.Writer, data []byte, tty, first bool) error {
	if tty {
		if _, err := io.WriteString(out, "\x1b[H\x1b[2J"); err != nil {
			return err
		}
	} else if !first {
		if _, err := io.WriteString(out, "\n"); err != nil {
			return err
		}
	}
	_, err := out.Write(data)
	return err
}

// Files redirected to pipes or regular files fall back to the report's fixed width.
func inspectTerminalWidth(out io.Writer) int {
	if f, ok := out.(*os.File); ok {
		if width, _, err := term.GetSize(int(f.Fd())); err == nil {
			return width
		}
	}
	return 0
}

func diagnose(path, endpoint, claim string, opts metrics.Options, format, threshold string, stdout, stderr io.Writer) int {
	doc, err := config.ReadFile(path)
	if err != nil {
		return fail(stderr, err.Error())
	}
	result, err := metrics.Collect(context.Background(), endpoint, opts)
	if err != nil {
		switch err {
		case metrics.ErrOptions, metrics.ErrEndpoint, metrics.ErrNoSamples:
			return fail(stderr, err.Error())
		default:
			return fail(stderr, "cannot collect metrics")
		}
	}
	r := report.NewRuntimeDiagnose(report.NewAudit(rules.StaticAudit(doc.ActiveGraph())), result, opts.Interval, claim)
	var data []byte
	if format == "json" {
		data, err = r.JSON()
		if err != nil {
			return fail(stderr, "cannot render diagnose report")
		}
	} else {
		data = r.Text()
	}
	if n, err := stdout.Write(data); err != nil || n != len(data) {
		return fail(stderr, "cannot write diagnose report")
	}
	if r.MeetsThreshold(threshold) {
		return exitFinding
	}
	return exitOK
}

func audit(path, format, threshold string, stdout, stderr io.Writer) int {
	doc, err := config.ReadFile(path)
	if err != nil {
		return fail(stderr, err.Error())
	}
	r := report.NewAudit(rules.StaticAudit(doc.ActiveGraph()))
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
  audit      review a local Collector configuration
  inspect    sample one Collector metrics endpoint and check runtime evidence
  diagnose   combine local config and endpoint evidence without unverified attribution
  code-task  prepare and invoke a local code task workflow

Run otellens <command> --help for flags.
`)
}

func printCommandHelp(out io.Writer, command string, flags *flag.FlagSet) {
	fmt.Fprintf(out, "Usage: otellens %s [flags]\n\n", command)
	flags.SetOutput(out)
	flags.PrintDefaults()
}
