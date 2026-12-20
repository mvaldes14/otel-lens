package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInspectNonLogFailureGates(t *testing.T) {
	for _, tc := range []struct {
		signal, release, phase, action, format, gate, outcome string
		exit                                                  int
		names                                                 bool
	}{
		{"metrics", "0.144.0", "failed", "enqueue", "json", "warning", "finding", 1, false},
		{"metrics", "0.166.0", "failed", "send", "text", "info", "finding", 1, false},
		{"metrics", "0.166.0", "failed", "send", "text", "info", "finding", 1, true},
		{"traces", "0.166.0", "failed", "enqueue", "text", "warning", "finding", 1, false},
		{"traces", "0.166.0", "failed", "send", "json", "warning", "finding", 1, false},
		{"traces", "0.166.0", "failed", "send", "json", "critical", "finding", 0, false},
		{"metrics", "0.166.0", "failed", "enqueue", "json", "", "finding", 0, false},
		{"metrics", "0.144.0", "healthy", "send", "json", "warning", "pass", 0, false},
		{"traces", "0.166.0", "healthy", "send", "json", "warning", "unknown", 0, false},
		{"metrics", "0.144.0", "healthy", "enqueue", "json", "warning", "unknown", 0, false},
	} {
		name := strings.Join([]string{tc.signal, tc.phase, tc.action, tc.gate}, "/")
		if tc.names {
			name += "/opt-in"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			id, verb := "RUN002", "failed to enqueue"
			if tc.action == "send" {
				id, verb = "RUN003", "in failed send attempts"
			}
			unit := "metric_points"
			if tc.signal == "traces" {
				unit = "spans"
			}
			family := "otelcol_exporter_" + tc.action + "_failed_" + unit
			var scrapes []string
			for _, n := range []string{"1", "2"} {
				path := filepath.Join("..", "..", "testdata", "runtime", "exporter-failures", tc.signal, "contrib-"+tc.release, tc.phase+"-"+n+".prom")
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var lines []string
				for _, line := range strings.Split(string(b), "\n") {
					if strings.Contains(line, family) || strings.Contains(line, "target_info") {
						lines = append(lines, line)
					}
				}
				scrapes = append(scrapes, strings.Join(lines, "\n")+"\n")
			}
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				if _, err := io.WriteString(w, scrapes[min(int(requests.Add(1))-1, len(scrapes)-1)]); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			args := []string{"inspect", "--endpoint", server.URL + "?token=private-token", "--duration", "2s",
				"--interval", "1s", "--timeout", "1s", "--format", tc.format}
			if tc.gate != "" {
				args = append(args, "--fail-on", tc.gate)
			}
			if tc.names {
				args = append(args, "--show-component-names")
			}
			if tc.format == "text" {
				args = append(args, "--verbose")
			}
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr); code != tc.exit || stderr.Len() != 0 {
				t.Fatalf("exit %d, want %d; stderr %q; stdout %s", code, tc.exit, &stderr, &stdout)
			}
			for _, private := range []string{"private-token", "fixture-instance", "InvalidArgument", "/v1/" + tc.signal, "127.0.0.1", "server_port"} {
				if strings.Contains(stdout.String(), private) {
					t.Fatalf("report leaked %q", private)
				}
			}
			if strings.Contains(stdout.String(), "otlphttp/fixture") != tc.names {
				t.Fatal("unexpected exporter name visibility")
			}
			if tc.format == "text" {
				target := "exporter#1 series#1"
				if tc.names {
					target += ` ("otlphttp/fixture")`
				}
				for _, expected := range []string{"(" + id + ")", "[" + tc.signal + "]: " + target,
					strings.ReplaceAll(unit, "_", " ") + " " + verb} {
					if !strings.Contains(stdout.String(), expected) {
						t.Fatalf("missing %q: %s", expected, &stdout)
					}
				}
				return
			}

			type projectedRule struct {
				ID, Signal, Outcome, Severity, Scope, Metric, Units string
				Series                                              []struct {
					Component, Label string
					Evidence         *struct{ Delta float64 }
				}
			}
			var report struct {
				CounterRules  []projectedRule `json:"counter_rules"`
				ExporterRules []projectedRule `json:"exporter_failure_rules"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatal(err)
			}
			if len(report.CounterRules) != 3 || len(report.ExporterRules) != 4 {
				t.Fatalf("wrong set of rules: %+v", report)
			}
			found := false
			for _, rule := range report.ExporterRules {
				if rule.ID != id || rule.Signal != tc.signal {
					if rule.Outcome != "unknown" || len(rule.Series) != 0 {
						t.Fatalf("unobserved rule got evidence: %+v", rule)
					}
					continue
				}
				found = true
				if rule.Outcome != tc.outcome || rule.Scope != "exporter" || rule.Metric != family || rule.Units != unit {
					t.Fatalf("wrong rule outcome or scope: %+v", rule)
				}
				if tc.outcome == "unknown" {
					if len(rule.Series) != 0 || rule.Severity != "" {
						t.Fatalf("absent counter produced an observation: %+v", rule)
					}
					continue
				}
				if len(rule.Series) != 1 || rule.Series[0].Component != "exporter#1" || rule.Series[0].Label != "series#1" || rule.Series[0].Evidence == nil {
					t.Fatalf("missing redacted series evidence: %+v", rule)
				}
				if d := rule.Series[0].Evidence.Delta; (tc.outcome == "finding" && (d <= 0 || rule.Severity != "warning")) ||
					(tc.outcome == "pass" && (d != 0 || rule.Severity != "")) {
					t.Fatalf("wrong %s evidence: %+v", tc.outcome, rule)
				}
			}
			if !found {
				t.Fatalf("missing %s [%s]: %+v", id, tc.signal, report)
			}
		})
	}
}
