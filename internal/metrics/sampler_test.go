package metrics

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const exposition = "# TYPE fixture gauge\nfixture 1\n"
const promText = "text/plain; version=0.0.4; charset=utf-8"

func TestScrapeHTTP(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, body string
		code                    int
		stream                  bool
		want                    Status
	}{
		{"valid", promText, exposition, 200, false, ""},
		{"status", promText, "secret", 500, false, StatusHTTP},
		{"wrong format", "application/openmetrics-text; version=1.0.0", exposition, 200, false, StatusContent},
		{"missing version", "text/plain", exposition, 200, false, StatusContent},
		{"empty", promText, "# HELP fixture no series\n", 200, false, StatusEmpty},
		{"malformed", promText, exposition + "fixture secret\n", 200, false, StatusMalformed},
		{"duplicate counter label discards scrape", promText, exposition + "# TYPE failures counter\nfailures{exporter=\"one\",exporter=\"two\"} 1\n", 200, false, StatusMalformed},
		{"empty counter label discards scrape", promText, exposition + "# TYPE failures counter\nfailures{=\"private\"} 1\n", 200, false, StatusMalformed},
		{"exact byte limit", promText, exposition + "#" + strings.Repeat("x", MaxResponseBytes-len(exposition)-2) + "\n", 200, true, ""},
		{"oversize chunked", promText, strings.Repeat("x", MaxResponseBytes+1), 200, true, StatusOversize},
		{"oversize declared", promText, "", 200, false, StatusOversize},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.Header.Get("Accept") != "text/plain; version=0.0.4" {
					t.Error("unexpected metrics request")
				}
				w.Header().Set("Content-Type", tc.contentType)
				if tc.name == "oversize declared" {
					w.Header().Set("Content-Length", fmt.Sprint(MaxResponseBytes+1))
				}
				w.WriteHeader(tc.code)
				if tc.stream {
					w.(http.Flusher).Flush()
				}
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			sample, status := scrape(t.Context(), server.Client().Transport, server.URL+"?private=secret", parse)
			if status != tc.want || (status != "" && sample.Families != nil) {
				t.Fatalf("got %q, want %q", status, tc.want)
			}
			if status == "" && (sample.Families["fixture"].Metric[0].GetGauge().GetValue() != 1 || sample.CapturedAt.IsZero()) {
				t.Fatal("missing value or capture timestamp")
			}
		})
	}
}

func TestCollectTransport(t *testing.T) {
	opts := Options{time.Second, time.Second, time.Second}
	var requests atomic.Int32
	tls := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", promText)
		fmt.Fprint(w, exposition)
	}))
	defer tls.Close()
	if _, status := scrape(t.Context(), tls.Client().Transport, tls.URL, parse); status != "" {
		t.Fatalf("trusted TLS: %s", status)
	}
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, tls.URL+"?secret=hidden", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	for url, want := range map[string]Status{tls.URL: StatusTransport, redirect.URL: StatusHTTP} {
		res, err := Collect(t.Context(), url, opts)
		if !errors.Is(err, ErrNoSamples) || len(res.Samples) != 0 || len(res.Diagnostics) != 1 || res.Diagnostics[0].Status != want {
			t.Fatalf("failed collection: %+v, %v; want %s", res, err, want)
		}
	}
	if requests.Load() != 1 {
		t.Fatal("sampler bypassed TLS verification")
	}
	var followed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/first" {
			http.Redirect(w, r, "/second", http.StatusFound)
			return
		}
		followed.Store(true)
	}))
	defer server.Close()
	if _, err := Collect(t.Context(), server.URL+"/first", opts); !errors.Is(err, ErrNoSamples) || followed.Load() {
		t.Fatal("sampler followed a same-origin redirect")
	}
}

func TestScrapeTimeoutAndCancellationDuringBody(t *testing.T) {
	for _, cancelRequest := range []bool{false, true} {
		name := "deadline"
		if cancelRequest {
			name = "cancel"
		}
		t.Run(name, func(t *testing.T) {
			started := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", promText)
				w.(http.Flusher).Flush()
				close(started)
				<-r.Context().Done()
			}))
			defer server.Close()
			limit := 250 * time.Millisecond
			if cancelRequest {
				limit = 5 * time.Second
			}
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			want := StatusTimeout
			if cancelRequest {
				want = StatusCanceled
				go func() {
					select {
					case <-started:
						cancel()
					case <-ctx.Done():
					}
				}()
			}
			if _, got := scrape(ctx, server.Client().Transport, server.URL, parse); got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestCollectHTTPPartialSuccess(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", promText)
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, exposition)
		case 2:
			fmt.Fprint(w, `fixture{private="secret"} not_a_number`, "\n")
		default:
			fmt.Fprint(w, "# TYPE fixture gauge\nfixture 3\n")
		}
	}))
	defer server.Close()
	res, err := Collect(t.Context(), server.URL+"?token=secret", Options{3 * time.Second, time.Second, time.Second})
	if err != nil || len(res.Samples) != 2 || len(res.Diagnostics) != 1 || res.Diagnostics[0].Status != StatusMalformed {
		t.Fatalf("got %d samples, diagnostics %+v, error %v", len(res.Samples), res.Diagnostics, err)
	}
	first, last := res.Samples[0], res.Samples[1]
	if first.Families["fixture"].Metric[0].GetGauge().GetValue() != 1 ||
		last.Families["fixture"].Metric[0].GetGauge().GetValue() != 3 || !last.CapturedAt.After(first.CapturedAt) {
		t.Fatal("valid observations lost or reordered")
	}
	if strings.Contains(fmt.Sprint(res.Diagnostics), "secret") {
		t.Fatal("diagnostics leaked raw input")
	}
}

func TestScheduleSkipsBusySlotsAndKeepsPartialSamples(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var attempts []time.Duration
		r, err := schedule(t.Context(), DefaultOptions(), func(ctx context.Context) (Sample, Status) {
			now := time.Since(start)
			attempts = append(attempts, now)
			switch now {
			case 0:
				time.Sleep(6 * time.Second)
				return Sample{CapturedAt: time.Now()}, ""
			case 10 * time.Second:
				return Sample{}, StatusMalformed
			case 25 * time.Second:
				<-ctx.Done()
				return Sample{}, requestStatus(ctx, ctx.Err())
			default:
				return Sample{CapturedAt: time.Now()}, ""
			}
		})
		if err != nil || fmt.Sprint(attempts) != "[0s 10s 15s 20s 25s]" || time.Since(start) != 30*time.Second || len(r.Samples) != 3 {
			t.Fatalf("attempts %v; result %+v; error %v", attempts, r, err)
		}
		if len(r.Diagnostics) != 3 || r.Diagnostics[0].Status != StatusSkipped ||
			!r.Diagnostics[0].Slot.Equal(start.Add(5*time.Second)) || r.Diagnostics[1].Status != StatusMalformed || r.Diagnostics[2].Status != StatusTimeout {
			t.Fatalf("unexpected diagnostics: %+v", r.Diagnostics)
		}
	})
}

func TestScheduleCallerCancellationRetainsSamples(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		result, err := schedule(ctx, DefaultOptions(), func(ctx context.Context) (Sample, Status) {
			calls++
			if calls == 1 {
				return Sample{CapturedAt: time.Now()}, ""
			}
			cancel()
			return Sample{}, requestStatus(ctx, ctx.Err())
		})
		if !errors.Is(err, context.Canceled) || calls != 2 || len(result.Samples) != 1 || len(result.Diagnostics) != 1 || result.Diagnostics[0].Status != StatusCanceled {
			t.Fatalf("result %+v, error %v", result, err)
		}
	})
}

func TestInvalidInputs(t *testing.T) {
	for _, endpoint := range []string{"file:///etc/passwd", "https://user:secret@localhost", "https://localhost/#secret", "https://", "https://%zz"} {
		if _, err := Collect(t.Context(), endpoint, DefaultOptions()); err != ErrEndpoint {
			t.Fatal("expected safe endpoint validation error")
		}
	}
	for _, opts := range []Options{
		{time.Second - 1, time.Second, time.Second}, {2*time.Minute + 1, time.Second, time.Second},
		{time.Second, time.Second - 1, time.Second}, {time.Second, 30*time.Second + 1, time.Second},
		{time.Second, time.Second, time.Second - 1}, {time.Second, time.Second, 30*time.Second + 1},
	} {
		if _, err := Collect(t.Context(), "http://unused.invalid", opts); err != ErrOptions {
			t.Fatal("expected bounds validation error")
		}
	}
}

func TestLongWindowBounds(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts Options
		want error
	}{
		{"inspect ten minutes at default cadence", Options{10 * time.Minute, 5 * time.Second, 10 * time.Second}, ErrEndpoint},
		{"inspect two minutes at one second", Options{2 * time.Minute, time.Second, time.Second}, ErrEndpoint},
		{"inspect over sample budget", Options{10 * time.Minute, time.Second, time.Second}, ErrSampleBudget},
		{"inspect over duration", Options{10*time.Minute + time.Second, 5 * time.Second, time.Second}, ErrOptions},
		{"inspect interval too long", Options{10 * time.Minute, 31 * time.Second, time.Second}, ErrOptions},
		{"diagnose keeps shorter cap", Options{3 * time.Minute, 5 * time.Second, time.Second}, ErrOptions},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			if tc.name == "diagnose keeps shorter cap" {
				_, err = Collect(t.Context(), "://invalid", tc.opts)
			} else {
				_, err = CollectInspect(t.Context(), "://invalid", tc.opts)
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestInspectLongWindowStarts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", promText)
		_, _ = w.Write([]byte(exposition))
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	result, err := CollectInspect(ctx, srv.URL, Options{10 * time.Minute, 5 * time.Second, time.Second})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("long inspect did not start with bounded context: %v", err)
	}
	if len(result.Samples) != 1 {
		t.Fatalf("expected the immediate sample before cancellation: %+v", result)
	}
}

func TestScheduleLongWindowHonorsSlotBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var attempts int
		result, err := schedule(t.Context(), Options{10 * time.Minute, 5 * time.Second, time.Second}, func(context.Context) (Sample, Status) {
			attempts++
			return Sample{CapturedAt: time.Now()}, ""
		})
		if err != nil || attempts != MaxSampleSlots || len(result.Samples) != MaxSampleSlots {
			t.Fatalf("attempts=%d samples=%d error=%v", attempts, len(result.Samples), err)
		}
		last := result.Samples[len(result.Samples)-1]
		if !last.Slot.Equal(start.Add(595*time.Second)) || time.Since(start) != 595*time.Second {
			t.Fatalf("unexpected long-window slots: last=%v elapsed=%v", last.Slot, time.Since(start))
		}
	})
}
