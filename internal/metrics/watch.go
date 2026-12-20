package metrics

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const watchHistorySlots = MaxSampleSlots

// Watch repeatedly samples one endpoint until ctx ends or emit returns true.
// Only the most recent bounded history is passed to emit. There is no catch-up
// burst after a slow scrape: elapsed slots become explicit diagnostics.
func Watch(ctx context.Context, endpoint string, opts Options, emit func(Result) bool) error {
	return watch(ctx, endpoint, opts, emit, nil)
}

func watch(ctx context.Context, endpoint string, opts Options, emit func(Result) bool, scrapeFn func(context.Context) (Sample, Status)) error {
	if opts.Duration < time.Second || opts.Duration > 10*time.Minute ||
		opts.Interval < time.Second || opts.Interval > 30*time.Second ||
		opts.Timeout < time.Second || opts.Timeout > 30*time.Second {
		return ErrOptions
	}
	slots := opts.Duration / opts.Interval
	if opts.Duration%opts.Interval != 0 {
		slots++
	}
	if slots > MaxSampleSlots {
		return ErrSampleBudget
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || strings.Contains(endpoint, "#") {
		return ErrEndpoint
	}
	if scrapeFn == nil {
		transport := &http.Transport{DisableCompression: true, MaxResponseHeaderBytes: 64 << 10}
		defer transport.CloseIdleConnections()
		scrapeFn = func(attempt context.Context) (Sample, Status) {
			return scrape(attempt, transport, u.String(), ParseInspect)
		}
	}

	var result Result
	next := time.Now()
	for {
		if err := waitWatchSlot(ctx, next); err != nil {
			return err
		}
		attempt, cancel := context.WithTimeout(ctx, opts.Timeout)
		sample, status := scrapeFn(attempt)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if status == "" {
			sample.Slot = next
			result.Samples = appendWatchSample(result.Samples, sample, opts.Duration)
		} else {
			result.Diagnostics = appendWatchDiagnostic(result.Diagnostics, Diagnostic{Slot: next, Status: status})
		}
		next = next.Add(opts.Interval)
		if missed := elapsedWatchSlots(next, time.Now(), opts.Interval); missed > 0 {
			first := max(0, missed-watchHistorySlots)
			for i := first; i < missed; i++ {
				result.Diagnostics = appendWatchDiagnostic(result.Diagnostics, Diagnostic{
					Slot: next.Add(time.Duration(i) * opts.Interval), Status: StatusSkipped,
				})
			}
			next = next.Add(time.Duration(missed) * opts.Interval)
		}
		if emit(cloneWatchResult(result)) {
			return nil
		}
	}
}

func waitWatchSlot(ctx context.Context, next time.Time) error {
	if delay := time.Until(next); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return ctx.Err()
}

func elapsedWatchSlots(next, now time.Time, interval time.Duration) int {
	if !next.Before(now) {
		return 0
	}
	return int(now.Sub(next)/interval) + 1
}

func appendWatchSample(samples []Sample, sample Sample, history time.Duration) []Sample {
	samples = append(samples, sample)
	if len(samples) > watchHistorySlots {
		copy(samples, samples[len(samples)-watchHistorySlots:])
		samples = samples[:watchHistorySlots]
	}
	if len(samples) > 1 {
		cutoff := sample.Slot.Add(-history)
		drop := 0
		for drop < len(samples)-1 && samples[drop+1].Slot.Before(cutoff) {
			drop++
		}
		if drop > 0 {
			copy(samples, samples[drop:])
			samples = samples[:len(samples)-drop]
		}
	}
	return samples
}

func appendWatchDiagnostic(diagnostics []Diagnostic, diagnostic Diagnostic) []Diagnostic {
	diagnostics = append(diagnostics, diagnostic)
	if len(diagnostics) > watchHistorySlots {
		copy(diagnostics, diagnostics[len(diagnostics)-watchHistorySlots:])
		diagnostics = diagnostics[:watchHistorySlots]
	}
	return diagnostics
}

func cloneWatchResult(result Result) Result {
	return Result{
		Samples:     append([]Sample(nil), result.Samples...),
		Diagnostics: append([]Diagnostic(nil), result.Diagnostics...),
	}
}
