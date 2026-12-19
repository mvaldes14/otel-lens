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
		unsupportedProfile              bool
		exit                            int
	}{
		{"opt in", "json", "warning", "", `"finding_state": "issue_observed"`, "7s", "3s", false, false, false, 1},
		{"no gate", "text", "", "", "Operational findings — issue observed", "7s", "3s", false, false, false, 0},
		{"critical gate", "text", "critical", "", "RUN001 warning: Sustained exporter queue pressure", "7s", "3s", false, false, false, 0},
		{"partial with finding", "json", "info", "", `"malformed_metrics": 1`, "10s", "3s", false, true, false, 1},
		{"claim conflict", "json", "info", "private-claim", `"finding_state": "insufficient_evidence"`, "1s", "1s", false, false, false, 0},
		{"no usable samples", "json", "info", "", "no usable metrics samples", "1s", "1s", true, false, false, 2},
		{"unsupported profile preserves legacy gate", "json", "warning", "0.166.0", `"findings": []`, "7s", "3s", false, false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var requests atomic.Int32
			fixture := body
			if tc.unsupportedProfile {
				fixture = strings.ReplaceAll(fixture, `service_name="otelcol-contrib"`, `service_name="other-collector"`)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				if n := requests.Add(1); tc.badBody || (tc.malformedOnce && n == 4) {
					w.Write([]byte("broken private-value\n"))
					return
				}
				w.Write([]byte(fixture))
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
				!strings.Contains(stdout.String(), `"newer_evidence_unavailable"`) ||
				!strings.Contains(stdout.String(), `"incomplete_collection"`)) {
				t.Fatal("partial collection was not carried into overview")
			}
			if tc.unsupportedProfile && (!strings.Contains(stdout.String(), `"outcome": "finding"`) ||
				!strings.Contains(stdout.String(), `"unsupported_source_profile"`)) {
				t.Fatal("strict findings changed legacy rule outcome or trusted release claim")
			}
		})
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
			} else if !strings.Contains(stdout.String(), "Operational overview") {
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
