// Package metrics collects local runtime evidence from one user-supplied endpoint.
package metrics

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
)

const (
	MaxResponseBytes = 1 << 20
	// MaxSampleSlots bounds retained samples in one observation window.
	MaxSampleSlots = 120
)

type collectionBounds struct {
	maxDuration time.Duration
	maxSlots    int
}

var (
	defaultCollectionBounds = collectionBounds{maxDuration: 2 * time.Minute, maxSlots: MaxSampleSlots}
	inspectCollectionBounds = collectionBounds{maxDuration: 10 * time.Minute, maxSlots: MaxSampleSlots}
)

// Options must be within the supported collection bounds. Use DefaultOptions
// for the default window, cadence, and per-attempt timeout.
type Options struct {
	Duration time.Duration
	Interval time.Duration
	Timeout  time.Duration
}

func DefaultOptions() Options {
	return Options{Duration: 30 * time.Second, Interval: 5 * time.Second, Timeout: 10 * time.Second}
}

var (
	ErrOptions      = errors.New("invalid metrics collection bounds")
	ErrSampleBudget = errors.New("collection window exceeds 120 sample slots")
	ErrEndpoint     = errors.New("metrics endpoint must be an HTTP(S) URL without userinfo or fragment")
	ErrNoSamples    = errors.New("no usable metrics samples")
)

type Status string

const (
	StatusHTTP      Status = "http_status"
	StatusContent   Status = "unexpected_content"
	StatusMalformed Status = "malformed_metrics"
	StatusEmpty     Status = "empty_metrics"
	StatusOversize  Status = "oversized_response"
	StatusTimeout   Status = "scrape_timeout"
	StatusTransport Status = "transport_error"
	StatusCanceled  Status = "collection_canceled"
	StatusSkipped   Status = "busy_slot"
)

// Diagnostic contains no response text, label values, or endpoint data.
type Diagnostic struct {
	Slot   time.Time
	Status Status
}

// Sample retains source metric families and labels. Slot is the planned scrape
// time. CapturedAt is local completion time, not a source metric timestamp.
type Sample struct {
	Slot       time.Time
	CapturedAt time.Time
	Families   map[string]*dto.MetricFamily
}

type Result struct {
	Samples     []Sample
	Diagnostics []Diagnostic
}

// Collect samples one endpoint using the diagnose bounds. Partial success
// retains observations and diagnostics; caller cancellation returns its error.
func Collect(ctx context.Context, endpoint string, opts Options) (Result, error) {
	return collectWithBounds(ctx, endpoint, opts, parse, defaultCollectionBounds)
}

// CollectInspect preserves classic histogram constituents and permits the
// standalone inspect-only longer window, still bounded to MaxSampleSlots.
func CollectInspect(ctx context.Context, endpoint string, opts Options) (Result, error) {
	return collectWithBounds(ctx, endpoint, opts, ParseInspect, inspectCollectionBounds)
}

type scrapeParser func([]byte) (map[string]*dto.MetricFamily, Status)

func collect(ctx context.Context, endpoint string, opts Options, parser scrapeParser) (Result, error) {
	return collectWithBounds(ctx, endpoint, opts, parser, defaultCollectionBounds)
}

func collectWithBounds(ctx context.Context, endpoint string, opts Options, parser scrapeParser, bounds collectionBounds) (Result, error) {
	if opts.Duration < time.Second || opts.Duration > bounds.maxDuration ||
		opts.Interval < time.Second || opts.Interval > 30*time.Second ||
		opts.Timeout < time.Second || opts.Timeout > 30*time.Second {
		return Result{}, ErrOptions
	}
	slots := opts.Duration / opts.Interval
	if opts.Duration%opts.Interval != 0 {
		slots++
	}
	if slots > time.Duration(bounds.maxSlots) {
		return Result{}, ErrSampleBudget
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || strings.Contains(endpoint, "#") {
		return Result{}, ErrEndpoint
	}

	transport := &http.Transport{
		DisableCompression:     true,
		MaxResponseHeaderBytes: 64 << 10,
	}
	defer transport.CloseIdleConnections()
	return schedule(ctx, opts, func(attempt context.Context) (Sample, Status) {
		return scrape(attempt, transport, u.String(), parser)
	})
}

func schedule(ctx context.Context, opts Options, run func(context.Context) (Sample, Status)) (Result, error) {
	var result Result
	start := time.Now()
	end := start.Add(opts.Duration)
	window, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	for slot := start; slot.Before(end); {
		if now := time.Now(); now.Before(slot) {
			timer := time.NewTimer(slot.Sub(now))
			select {
			case <-timer.C:
			case <-window.Done():
				timer.Stop()
			}
		}
		if window.Err() != nil || !time.Now().Before(end) {
			break
		}
		attempt, cancel := context.WithTimeout(window, opts.Timeout)
		sample, status := run(attempt)
		cancel()
		if status == "" {
			sample.Slot = slot
			result.Samples = append(result.Samples, sample)
		} else {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{slot, status})
		}
		finished := time.Now()
		slot = slot.Add(opts.Interval)
		for slot.Before(end) && slot.Before(finished) && ctx.Err() == nil {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{slot, StatusSkipped})
			slot = slot.Add(opts.Interval)
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if len(result.Samples) == 0 {
		return result, ErrNoSamples
	}
	return result, nil
}

func scrape(ctx context.Context, transport http.RoundTripper, endpoint string, parser scrapeParser) (Sample, Status) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Sample{}, StatusTransport
	}
	req.Header.Set("Accept", "text/plain; version=0.0.4")
	// RoundTrip performs one exchange without interpreting redirect locations.
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return Sample{}, requestStatus(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Sample{}, StatusHTTP
	}
	mediaType, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	encoding := resp.Header.Get("Content-Encoding")
	if err != nil || mediaType != "text/plain" || params["version"] != "0.0.4" ||
		(params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) ||
		(encoding != "" && !strings.EqualFold(encoding, "identity")) {
		return Sample{}, StatusContent
	}
	if resp.ContentLength > MaxResponseBytes {
		return Sample{}, StatusOversize
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return Sample{}, requestStatus(ctx, err)
	}
	if len(body) > MaxResponseBytes {
		return Sample{}, StatusOversize
	}
	families, status := parser(body)
	if err := ctx.Err(); err != nil {
		return Sample{}, requestStatus(ctx, err)
	}
	if status != "" {
		return Sample{}, status
	}
	return Sample{CapturedAt: time.Now(), Families: families}, ""
}

func requestStatus(ctx context.Context, err error) Status {
	switch {
	case ctx.Err() == context.DeadlineExceeded || errors.Is(err, context.DeadlineExceeded):
		return StatusTimeout
	case ctx.Err() == context.Canceled:
		return StatusCanceled
	default:
		return StatusTransport
	}
}
