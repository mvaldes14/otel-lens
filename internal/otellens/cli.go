package otellens

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"
)

func interactiveOutput(w io.Writer) bool {
	if _, disabled := os.LookupEnv("NO_COLOR"); disabled {
		return false
	}
	if term, exists := os.LookupEnv("TERM"); exists && term == "dumb" {
		return false
	}
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	return fileIsTerminal(file)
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
