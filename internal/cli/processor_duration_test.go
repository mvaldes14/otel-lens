package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestInspectProcessorDurationFromPinnedReplay(t *testing.T) {
	t.Parallel()
	var captures [][]byte
	for _, file := range []string{"1.prom", "2.prom"} {
		body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "processor-duration", "contrib-0.166.0", file))
		if err != nil {
			t.Fatal(err)
		}
		captures = append(captures, body)
	}
	var requests atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if _, err := w.Write(captures[min(requests.Add(1)-1, 1)]); err != nil {
			t.Errorf("write replay: %v", err)
		}
	}))
	defer endpoint.Close()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"inspect", "--endpoint", endpoint.URL, "--duration", "2s", "--interval", "1s", "--format", "json", "--fail-on", "info"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || bytes.Contains(stdout.Bytes(), []byte("resource/fixture")) {
		t.Fatalf("exit %d; stdout=%s stderr=%s", code, &stdout, &stderr)
	}
	var result struct {
		Overview struct {
			Duration []struct {
				Signal, Unit string
				Series       []struct {
					Component string
					Interval  *struct {
						From, Through time.Time
						Operations    uint64
						P50           float64 `json:"estimated_p50"`
						P95           float64 `json:"estimated_p95"`
					}
				}
			} `json:"processor_duration"`
		} `json:"operational_overview"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Overview.Duration) != 3 {
		t.Fatalf("expected evidence for three signals, got %+v", result.Overview.Duration)
	}
	for i, g := range result.Overview.Duration {
		if g.Signal != []string{"logs", "metrics", "traces"}[i] || g.Unit != "seconds" || len(g.Series) != 1 || g.Series[0].Component != "processor#1" {
			t.Fatalf("unexpected processor duration group: %+v", g)
		}
		w := g.Series[0].Interval
		if w == nil || w.Operations != 1 || w.P50 != 2.5 || w.P95 != 4.75 || !w.Through.After(w.From) {
			t.Fatalf("missing or wrong CLI interval: %+v", w)
		}
	}
}
