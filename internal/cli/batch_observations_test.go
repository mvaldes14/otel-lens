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

func TestInspectBatchObservationsFromPinnedReplay(t *testing.T) {
	t.Parallel()
	var snapshots [][]byte
	for _, file := range []string{"3.prom", "4.prom"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "batch-observations", "contrib-0.166.0", file))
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
		"--format", "json", "--fail-on", "info"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || bytes.Contains(stdout.Bytes(), []byte("batch/")) {
		t.Fatalf("exit %d; stdout=%s stderr=%s", code, &stdout, &stderr)
	}
	var result struct {
		Overview struct {
			Batch []struct {
				Kind   string
				Series []struct {
					Delta   *struct{ Value float64 }
					Instant *struct{ Value float64 }
				}
			} `json:"batch_observations"`
		} `json:"operational_overview"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	g := result.Overview.Batch
	if len(g) != 3 || g[0].Kind != "batch_timeout_trigger" || g[1].Kind != "batch_size_trigger" || g[2].Kind != "batch_metadata_cardinality" ||
		len(g[0].Series) != 1 || g[0].Series[0].Delta == nil || g[0].Series[0].Delta.Value != 1 ||
		len(g[1].Series) != 2 || g[1].Series[1].Delta == nil || g[1].Series[1].Delta.Value != 0 ||
		len(g[2].Series) != 2 || g[2].Series[0].Instant == nil || g[2].Series[0].Instant.Value != 2 {
		t.Fatalf("unexpected batch observations: %s", stdout.Bytes())
	}
}
