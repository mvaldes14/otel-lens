package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInspectCounterRulesHTTP(t *testing.T) {
	const fixture = "../../testdata/runtime/snapshots/contrib-0.166.0/failed-"
	a, err := os.ReadFile(fixture + "1.prom")
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(fixture + "2.prom")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id, family, duration string
		gap                  bool
	}{
		{"RUN002", "otelcol_exporter_enqueue_failed_log_records", "2s", false},
		{"RUN003", "otelcol_exporter_send_failed_log_records", "2s", false},
		{"RUN004", "otelcol_receiver_refused_log_records", "2s", false},
		{"RUN003", "otelcol_exporter_send_failed_log_records", "3s", true},
	} {
		t.Run(c.id+"/"+c.duration, func(t *testing.T) {
			t.Parallel()
			retain := func(data []byte) string {
				var lines []string
				for _, line := range strings.Split(string(data), "\n") {
					if strings.Contains(line, c.family) || strings.Contains(line, "target_info") {
						lines = append(lines, line)
					}
				}
				return strings.Join(lines, "\n") + "\n"
			}
			first, second := retain(a), retain(b)
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				switch i := requests.Add(1); {
				case i == 1:
					w.Write([]byte(first))
				case i == 2 && c.gap:
					w.Write([]byte("broken endpoint-private\n"))
				default:
					w.Write([]byte(second))
				}
			}))
			defer server.Close()
			var stdout, stderr bytes.Buffer
			code := Run([]string{"inspect", "--endpoint", server.URL + "?token=endpoint-private", "--duration", c.duration,
				"--interval", "1s", "--timeout", "1s", "--format", "json", "--fail-on", "warning"}, &stdout, &stderr)
			var result struct {
				Rule         struct{ Outcome string }
				CounterRules []struct{ ID, Outcome string } `json:"counter_rules"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
				t.Fatalf("inspect did not produce JSON; exit %d: %s", code, &stderr)
			}
			if result.Rule.Outcome != "unknown" || len(result.CounterRules) != 3 || stderr.Len() != 0 {
				t.Fatalf("unexpected report: %s; stderr %s", &stdout, &stderr)
			}
			wantCode := 1
			if c.gap {
				wantCode = 0
				if !strings.Contains(stdout.String(), "discontinuous_counter_samples") || !strings.Contains(stdout.String(), "malformed_metrics") {
					t.Fatalf("partial collection gaps missing: %s", &stdout)
				}
			}
			for _, rule := range result.CounterRules {
				want := "unknown"
				if rule.ID == c.id && !c.gap {
					want = "finding"
				}
				if rule.Outcome != want || code != wantCode {
					t.Fatalf("unexpected %s outcome or exit %d: %s", rule.ID, code, &stdout)
				}
			}
			for _, private := range []string{"endpoint-private", "fixture-instance", "otlphttp/fixture", "InvalidArgument", "/v1/logs", "127.0.0.1"} {
				if strings.Contains(stdout.String()+stderr.String(), private) {
					t.Fatalf("report leaked %q", private)
				}
			}
		})
	}
}
