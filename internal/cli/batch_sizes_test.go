package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInspectBatchSizeDistributions(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		t.Run(format, func(t *testing.T) {
			var request atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				n := int(request.Add(1)) + 1
				if n > 4 {
					n = 4
				}
				body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "batch-sizes", "contrib-0.166.0", strconv.Itoa(n)+".prom"))
				if err != nil {
					t.Error(err)
					return
				}
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				_, _ = w.Write(body)
			}))
			defer srv.Close()
			var stdout, stderr bytes.Buffer
			code := Run([]string{"inspect", "--endpoint", srv.URL + "/metrics", "--duration", "2s", "--interval", "1s", "--timeout", "1s", "--format", format}, &stdout, &stderr)
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("exit=%d stderr=%s", code, stderr.String())
			}
			out := stdout.String()
			if format == "text" {
				for _, want := range []string{"Batch size distributions", "P50"} {
					if !strings.Contains(out, want) {
						t.Fatalf("missing %q:\n%s", want, out)
					}
				}
			}
			for _, private := range []string{"batch/fixture", "batch/immediate", "fixture-instance", "service_instance_id", "otel_scope_name"} {
				if strings.Contains(out, private) {
					t.Fatalf("%s leaked %q", format, private)
				}
			}
			if format == "json" && !strings.Contains(out, `"batch_size_distributions"`) {
				t.Fatalf("JSON missing distributions: %s", out)
			}
		})
	}
}
