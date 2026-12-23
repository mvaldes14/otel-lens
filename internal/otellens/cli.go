package otellens

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

func interactiveOutput(w io.Writer) bool {
	_, noColor := os.LookupEnv("NO_COLOR")
	term, termSet := os.LookupEnv("TERM")
	file, ok := w.(*os.File)
	return ok && styleEnabled(fileIsTerminal(file), noColor, termSet && term == "dumb")
}

func styleEnabled(isTerminal, noColor, dumbTerminal bool) bool {
	return isTerminal && !noColor && !dumbTerminal
}

// Run executes the OtelLens CLI and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("otellens", flag.ContinueOnError)
	flags.SetOutput(stderr)
	endpoint := flags.String("endpoint", "http://localhost:8888/metrics", "Prometheus metrics endpoint")
	duration := flags.Duration("duration", 30*time.Second, "collection window")
	interval := flags.Duration("interval", 5*time.Second, "scrape interval")
	timeout := flags.Duration("timeout", 10*time.Second, "scrape timeout")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *duration < 0 || *interval <= 0 || *timeout <= 0 {
		fmt.Fprintln(stderr, "duration must be non-negative; interval and timeout must be positive")
		return 2
	}

	samples := collect(*endpoint, *duration, *interval, *timeout)
	result := analyze(samples)
	if result.samples == 0 {
		lastError := "no supported Collector metrics were collected"
		for i := len(samples) - 1; i >= 0; i-- {
			if samples[i].err != "" {
				lastError = samples[i].err
				break
			}
		}
		fmt.Fprintln(stderr, lastError)
		return 2
	}
	fmt.Fprint(stdout, reportWithStyle(result, interactiveOutput(stdout)))
	return 0
}
