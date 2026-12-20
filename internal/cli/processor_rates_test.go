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
)

func TestInspectProcessorRateFromPinnedReplay(t *testing.T) {
	t.Parallel()
	var snapshots [][]byte
	for _, file := range []string{"1.prom", "2.prom"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "processor-items", "contrib-0.166.0-helper", file))
		if err != nil {
			t.Fatal(err)
		}
		snapshots = append(snapshots, data)
	}
	var requests atomic.Int32
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if _, err := w.Write(snapshots[min(requests.Add(1)-1, 1)]); err != nil {
			t.Errorf("write replay: %v", err)
		}
	}))
	defer endpoint.Close()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"inspect", "--endpoint", endpoint.URL, "--duration", "2s", "--interval", "1s",
		"--format", "json", "--fail-on", "warning"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || bytes.Contains(stdout.Bytes(), []byte("resource/fixture")) {
		t.Fatalf("exit %d; stdout=%s stderr=%s", code, &stdout, &stderr)
	}
	var result struct {
		Overview struct {
			Rates []struct {
				Kind, Role, Signal, Unit string
				Series                   []struct {
					State string
					Rate  *struct{ Value float64 }
				}
			} `json:"processor_item_rates"`
		} `json:"operational_overview"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Overview.Rates) != 6 {
		t.Fatalf("expected both directions for three signals: %+v", result.Overview.Rates)
	}
	for _, g := range result.Overview.Rates {
		unit := map[string]string{"logs": "log_records/s", "metrics": "metric_points/s", "traces": "spans/s"}[g.Signal]
		if g.Role != "processor" || unit == "" || g.Unit != unit || len(g.Series) != 1 ||
			g.Series[0].State != "observed" || g.Series[0].Rate == nil || g.Series[0].Rate.Value <= 0 {
			t.Fatalf("unexpected processor rate group: %+v", g)
		}
	}
}
