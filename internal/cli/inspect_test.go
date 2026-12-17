package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInspectHTTPExitsAndRedaction(t *testing.T) {
	b, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.166.0/failed-2.prom")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.ReplaceAll(string(b), "otlphttp/fixture", "otlphttp/exporter-private")
	body = strings.ReplaceAll(body, "fixture-instance", "instance-private")
	for _, tc := range []struct {
		name, format, gate, claim, want string
		duration, interval              string
		badBody, malformedOnce          bool
		exit                            int
	}{
		{"opt in", "json", "warning", "", `"outcome": "finding"`, "7s", "3s", false, false, 1},
		{"no gate", "text", "", "", "RUN001 finding", "7s", "3s", false, false, 0},
		{"critical gate", "text", "critical", "", "RUN001 finding", "7s", "3s", false, false, 0},
		{"partial with finding", "json", "info", "", `"malformed_metrics": 1`, "10s", "3s", false, true, 1},
		{"claim conflict", "json", "info", "private-claim", `"outcome": "unknown"`, "1s", "1s", false, false, 0},
		{"no usable samples", "json", "info", "", "no usable metrics samples", "1s", "1s", true, false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				if n := requests.Add(1); tc.badBody || (tc.malformedOnce && n == 4) {
					w.Write([]byte("broken private-value\n"))
					return
				}
				w.Write([]byte(body))
			}))
			defer srv.Close()
			var stdout, stderr bytes.Buffer
			code := Run([]string{"inspect", "--endpoint", srv.URL + "/private-endpoint?q=private-token",
				"--duration", tc.duration, "--interval", tc.interval, "--timeout", "1s",
				"--format", tc.format, "--fail-on", tc.gate, "--collector-version", tc.claim}, &stdout, &stderr)
			if code != tc.exit || strings.Contains(stdout.String()+stderr.String(), "private") ||
				!strings.Contains(stdout.String()+stderr.String(), tc.want) {
				t.Fatalf("exit %d, stdout=%s, stderr=%s", code, &stdout, &stderr)
			}
			if (code == 2 && stdout.Len() != 0) || (code != 2 && stderr.Len() != 0) {
				t.Fatalf("wrong output channel: stdout=%s stderr=%s", &stdout, &stderr)
			}
		})
	}
}
