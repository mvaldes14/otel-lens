package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	endpoint := flag.String("endpoint", "http://localhost:8888/metrics", "Prometheus metrics endpoint")
	duration := flag.Duration("duration", 30*time.Second, "collection window")
	interval := flag.Duration("interval", 5*time.Second, "scrape interval")
	timeout := flag.Duration("timeout", 10*time.Second, "scrape timeout")
	flag.Parse()
	if *duration < 0 || *interval <= 0 || *timeout <= 0 {
		fmt.Fprintln(os.Stderr, "duration must be non-negative; interval and timeout must be positive")
		os.Exit(2)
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
		fmt.Fprintln(os.Stderr, lastError)
		os.Exit(2)
	}
	fmt.Print(report(result))
}
