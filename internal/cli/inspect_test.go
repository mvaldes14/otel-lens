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
		{"no gate", "text", "", "", "Sustained queue pressure [logs]", "7s", "3s", false, false, 0},
		{"critical gate", "text", "critical", "", "Sustained queue pressure [logs]", "7s", "3s", false, false, 0},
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
			if tc.malformedOnce && (!strings.Contains(stdout.String(), `"operational_overview":`) ||
				!strings.Contains(stdout.String(), `"newer_evidence_unavailable"`)) {
				t.Fatal("partial collection was not carried into overview")
			}
		})
	}
}

func TestInspectNonLogQueuePressureGate(t *testing.T) {
	fixture, err := os.ReadFile("../../testdata/runtime/signals/contrib-0.166.0.prom")
	if err != nil {
		t.Fatal(err)
	}
	for _, signal := range []string{"metrics", "traces"} {
		for _, tc := range []struct {
			name, gate, duration, size, outcome string
			code                                int
		}{
			{"warning gate", "warning", "7s", "4", "finding", 1},
			{"info gate", "info", "7s", "4", "finding", 1},
			{"critical gate", "critical", "7s", "4", "finding", 0},
			{"no gate", "", "7s", "4", "finding", 0},
			{"observed zero", "warning", "7s", "0", "pass", 0},
			{"one scrape", "warning", "1s", "4", "unknown", 0},
		} {
			t.Run(signal+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				var rows []string
				for _, line := range strings.Split(string(fixture), "\n") {
					if strings.HasPrefix(line, "# HELP otelcol_exporter_queue_") || strings.HasPrefix(line, "# TYPE otelcol_exporter_queue_") {
						rows = append(rows, line)
					} else if strings.HasPrefix(line, "otelcol_exporter_queue_") && strings.Contains(line, `data_type="`+signal+`"`) {
						line = strings.ReplaceAll(line, "otlphttp/fixture", "otlphttp/exporter-private")
						if strings.HasPrefix(line, "otelcol_exporter_queue_size{") {
							line = strings.TrimSuffix(line, " 0") + " " + tc.size
						}
						rows = append(rows, line)
					}
				}
				body := []byte(strings.Join(rows, "\n") + "\n")
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "text/plain; version=0.0.4")
					w.Write(body)
				}))
				defer srv.Close()
				var stdout, stderr bytes.Buffer
				code := Run([]string{"inspect", "--endpoint", srv.URL + "/private-path?q=private-token",
					"--duration", tc.duration, "--interval=6s", "--timeout=1s", "--format=json", "--fail-on=" + tc.gate}, &stdout, &stderr)
				if code != tc.code || stderr.Len() != 0 || strings.Contains(stdout.String(), "private") {
					t.Fatalf("exit %d, want %d; stdout=%s stderr=%s", code, tc.code, &stdout, &stderr)
				}
				var result struct {
					Rule    struct{ Outcome string }
					Signals []struct {
						Signal string
						Rule   struct{ ID, Outcome string }
					} `json:"queue_pressure_by_signal"`
				}
				if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Rule.Outcome != "unknown" || len(result.Signals) != 1 || result.Signals[0].Signal != signal || result.Signals[0].Rule.ID != "RUN001" || result.Signals[0].Rule.Outcome != tc.outcome {
					t.Fatalf("incorrect scope or outcome: %s", &stdout)
				}
			})
		}
	}
}

func TestInspectMeasuresAlternateAliasesWithoutRuntimeProfile(t *testing.T) {
	t.Parallel()
	var bodies []string
	for _, snapshot := range []string{"failed-1.prom", "failed-2.prom"} {
		b, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.166.0/" + snapshot)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.NewReplacer(
			"otelcol_receiver_accepted_log_records", "otelcol_receiver_accepted_log_records_total",
			"otelcol_process_cpu_seconds", "otelcol_process_cpu_seconds_total",
			"otelcol_process_memory_rss", "otelcol_process_memory_rss_bytes",
			`service_name="otelcol-contrib"`, `service_name="distribution-private"`,
			`service_version="0.166.0"`, `service_version="dev"`,
			`receiver="otlp"`, `receiver="otlp/receiver-private"`,
			`transport="http"`, `transport="grpc"`,
			`exporter="otlphttp/fixture"`, `exporter="otlp/exporter-private"`,
			"fixture-instance", "instance-private",
		).Replace(string(b))
		bodies = append(bodies, body)
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(bodies[min(requests.Add(1)-1, 1)]))
	}))
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	code := Run([]string{"inspect", "--endpoint", srv.URL, "--format=json", "--fail-on=warning",
		"--duration=2s", "--interval=1s", "--collector-version=0.166.0"}, &stdout, &stderr)
	if code != 1 || stderr.Len() != 0 || strings.Contains(stdout.String(), "private") {
		t.Fatalf("exit %d, stdout=%s, stderr=%s", code, &stdout, &stderr)
	}
	var result struct {
		Overview struct {
			Groups []struct {
				Kind   string `json:"kind"`
				Series []struct {
					State   string   `json:"state"`
					Metrics []string `json:"metrics"`
					Rate    *struct {
						Value float64 `json:"value"`
					} `json:"rate"`
				} `json:"series"`
			} `json:"groups"`
		} `json:"operational_overview"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"receiver_accepted": "otelcol_receiver_accepted_log_records_total",
		"exporter_sent":     "otelcol_exporter_sent_log_records",
		"process_cpu":       "otelcol_process_cpu_seconds_total",
		"process_rss":       "otelcol_process_memory_rss_bytes",
	}
	for _, g := range result.Overview.Groups {
		if family, ok := want[g.Kind]; ok {
			if len(g.Series) != 1 || g.Series[0].State != "observed" || len(g.Series[0].Metrics) != 1 || g.Series[0].Metrics[0] != family {
				t.Fatalf("%s: did not measure %q: %+v", g.Kind, family, g.Series)
			}
			if g.Kind == "exporter_sent" && (g.Series[0].Rate == nil || g.Series[0].Rate.Value != 0) {
				t.Fatal("stalled exporter was not reported as an observed zero")
			}
			delete(want, g.Kind)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing measurements: %v", want)
	}
}

func TestInspectComponentNameFlag(t *testing.T) {
	b, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.144.0/healthy-1.prom")
	if err != nil {
		t.Fatal(err)
	}
	const privateName = "otlphttp/Named-Exporter_42"
	body := strings.ReplaceAll(string(b), "otlphttp/fixture", privateName)
	for _, tc := range []struct {
		name     string
		args     []string
		wantExit int
		show     bool
	}{
		{"default text", nil, 0, false},
		{"named text", []string{"--show-component-names"}, 0, true},
		{"redacted JSON", []string{"--format", "json"}, 0, false},
		{"rejected JSON", []string{"--format", "json", "--show-component-names"}, 2, false},
		{"rejected JSON even if false", []string{"--show-component-names=false", "--format=json"}, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var requests atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				w.Write([]byte(body))
			}))
			defer srv.Close()
			var stdout, stderr bytes.Buffer
			args := append([]string{"inspect", "--endpoint", srv.URL, "--duration=1s", "--interval=1s", "--fail-on=warning"}, tc.args...)
			if tc.name == "default text" || tc.name == "named text" {
				args = append(args, "--verbose")
			}
			if code := Run(args, &stdout, &stderr); code != tc.wantExit {
				t.Fatalf("got exit %d, want %d: %s", code, tc.wantExit, &stderr)
			}
			if tc.wantExit == 2 {
				if requests.Load() != 0 || stdout.Len() != 0 || stderr.String() != "otellens: --show-component-names requires text format\n" {
					t.Fatal("invalid output format must fail before network I/O")
				}
				return
			}
			if requests.Load() != 1 || stderr.Len() != 0 || strings.Contains(stdout.String(), privateName) != tc.show {
				t.Fatal("successful inspect unexpectedly exposed/suppressed an ID or failed to collect")
			}
			if tc.name == "redacted JSON" {
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(stdout.Bytes(), &fields); err != nil {
					t.Fatal(err)
				}
				if len(fields["operational_overview"]) == 0 {
					t.Fatal("missing overview in inspect JSON")
				}
			} else if !strings.HasPrefix(stdout.String(), "OTEL LENS / INSPECT") {
				t.Fatal("missing overview in inspect text")
			}
		})
	}
	for _, command := range []string{"audit", "diagnose"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{command, "--show-component-names"}, &stdout, &stderr); code != 2 || stdout.Len() != 0 ||
			stderr.String() != "otellens: invalid arguments (use --help)\n" {
			t.Fatalf("%s unexpectedly accepts inspect-only flag: %s", command, &stderr)
		}
	}
}

func TestInspectLongWindowValidation(t *testing.T) {
	for _, tc := range []struct {
		name, stderr string
		args         []string
	}{
		{"sample budget", "120 sample slots", []string{"inspect", "--endpoint", "http://127.0.0.1:1/metrics", "--duration", "10m", "--interval", "1s"}},
		{"inspect duration", "invalid metrics collection bounds", []string{"inspect", "--endpoint", "http://127.0.0.1:1/metrics", "--duration", "10m1s"}},
		{"diagnose duration", "invalid metrics collection bounds", []string{"diagnose", "--config", "../../testdata/audit.yaml", "--endpoint", "http://127.0.0.1:1/metrics", "--duration", "3m"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.stderr) {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
	for _, args := range [][]string{{"inspect", "--help"}, {"diagnose", "--help"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 0 {
			t.Fatal(stderr.String())
		}
		if args[0] == "inspect" && !strings.Contains(stdout.String(), "1s–10m") || args[0] == "diagnose" && !strings.Contains(stdout.String(), "1s–2m") {
			t.Fatalf("wrong bounds in %s help: %s", args[0], stdout.String())
		}
	}
}
