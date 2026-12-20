package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDiagnoseJSONKeepsUnverifiedEvidenceSeparate(t *testing.T) {
	body, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.166.0/failed-2.prom")
	if err != nil {
		t.Fatal(err)
	}
	body = []byte(strings.ReplaceAll(string(body), "otlphttp/fixture", "otlphttp/private-exporter"))
	body = []byte(strings.ReplaceAll(string(body), "fixture-instance", "private-instance"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"diagnose", "--config", "../../testdata/audit.yaml", "--endpoint", srv.URL + "/private-path?token=private-token",
		"--duration", "1s", "--interval", "1s", "--timeout", "1s", "--format", "json", "--fail-on", "info"}, &stdout, &stderr)
	if code != 1 || stderr.Len() != 0 {
		t.Fatalf("exit=%d, stderr=%q", code, stderr.String())
	}
	var report struct {
		SchemaVersion int    `json:"schema_version"`
		Command       string `json:"command"`
		Binding       struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"binding"`
		Audit struct {
			Command   string `json:"command"`
			Pipelines []struct {
				Label string `json:"label"`
			} `json:"pipelines"`
		} `json:"audit"`
		Inspect struct {
			Command   string            `json:"command"`
			Pipelines []json.RawMessage `json:"pipelines"`
			Exporters []struct {
				Label string `json:"label"`
				Scope string `json:"scope"`
			} `json:"exporters"`
			CounterRules []struct {
				Scope string `json:"scope"`
			} `json:"counter_rules"`
		} `json:"inspect"`
		MixedRules []struct {
			ID      string `json:"id"`
			Outcome string `json:"outcome"`
		} `json:"mixed_rules"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("cannot decode diagnose report: %v\n%s", err, stdout.String())
	}
	if report.SchemaVersion != 1 || report.Command != "diagnose" || report.Binding.Status != "unverified" || report.Binding.Reason == "" {
		t.Fatalf("unexpected diagnose binding: %+v", report)
	}
	if report.Audit.Command != "audit" || len(report.Audit.Pipelines) == 0 || report.Inspect.Command != "inspect" || len(report.Inspect.Exporters) == 0 {
		t.Fatalf("source reports missing: %+v", report)
	}
	if len(report.Inspect.Pipelines) != 0 {
		t.Fatalf("unverified runtime evidence attributed to config pipelines: %+v", report.Inspect.Pipelines)
	}
	for _, exporter := range report.Inspect.Exporters {
		if exporter.Scope != "exporter" {
			t.Errorf("runtime evidence scope changed: %+v", exporter)
		}
	}
	if len(report.Inspect.CounterRules) == 0 {
		t.Fatal("runtime counter scopes missing")
	}
	if len(report.MixedRules) != 1 || report.MixedRules[0].ID != "MIX001" || report.MixedRules[0].Outcome != "unknown" {
		t.Fatalf("short queue window should leave MIX001 unknown: %+v", report.MixedRules)
	}
	for _, counter := range report.Inspect.CounterRules {
		if counter.Scope != "exporter" && counter.Scope != "receiver" {
			t.Errorf("runtime counter scope changed: %+v", counter)
		}
	}
	for _, private := range []string{"private-exporter", "private-instance", "private-path", "private-token", "synthetic-pipeline-secret", "synthetic-setting-secret"} {
		if strings.Contains(stdout.String()+stderr.String(), private) {
			t.Errorf("diagnose output leaked %q", private)
		}
	}
}

func TestDiagnosePinnedCollectorScenarios(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		for _, scenario := range []string{"healthy", "failed"} {
			t.Run(release+"/"+scenario, func(t *testing.T) {
				t.Parallel()
				first, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-" + release + "/" + scenario + "-1.prom")
				if err != nil {
					t.Fatal(err)
				}
				second, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-" + release + "/" + scenario + "-2.prom")
				if err != nil {
					t.Fatal(err)
				}
				var requests atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/plain; version=0.0.4")
					body := first
					if requests.Add(1) > 2 {
						body = second
					}
					_, _ = w.Write(body)
				}))
				defer srv.Close()

				var stdout, stderr bytes.Buffer
				code := Run([]string{"diagnose", "--config", "../../testdata/audit.yaml", "--endpoint", srv.URL,
					"--duration", "7s", "--interval", "2s", "--timeout", "1s", "--format", "json", "--fail-on", "warning"}, &stdout, &stderr)
				wantExit, wantMix, wantQueue := 0, "unknown", "pass"
				if scenario == "failed" {
					wantExit, wantMix, wantQueue = 1, "finding", "finding"
				}
				if code != wantExit || stderr.Len() != 0 {
					t.Fatalf("exit=%d, want %d; stderr=%q", code, wantExit, stderr.String())
				}
				var report struct {
					Binding struct {
						Status string `json:"status"`
					} `json:"binding"`
					Audit struct {
						Shared []json.RawMessage `json:"shared"`
					} `json:"audit"`
					Inspect struct {
						Coverage struct {
							UsableSamples int `json:"usable_samples"`
						} `json:"coverage"`
						Rule struct {
							Outcome string `json:"outcome"`
						} `json:"rule"`
						Pipelines []json.RawMessage `json:"pipelines"`
						Exporters []struct {
							Scope string `json:"scope"`
						} `json:"exporters"`
						CounterRules []struct {
							Scope string `json:"scope"`
						} `json:"counter_rules"`
					} `json:"inspect"`
					MixedRules []struct {
						ID      string `json:"id"`
						Outcome string `json:"outcome"`
						Targets []struct {
							Exporter string   `json:"exporter"`
							Outcome  string   `json:"outcome"`
							Queue    any      `json:"queue_pressure_window"`
							Enqueue  any      `json:"enqueue_failure_interval"`
							Gaps     []string `json:"gaps"`
						} `json:"targets"`
					} `json:"mixed_rules"`
				}
				if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
					t.Fatalf("cannot decode diagnose report: %v\n%s", err, stdout.String())
				}
				for _, field := range []string{`"exporter_investigations"`, `"queue_context"`} {
					if bytes.Contains(stdout.Bytes(), []byte(field)) {
						t.Fatalf("standalone %s leaked into diagnose JSON", field)
					}
				}
				if report.Binding.Status != "unverified" || len(report.Audit.Shared) == 0 || report.Inspect.Coverage.UsableSamples < 3 {
					t.Fatalf("combined sources/coverage missing: %+v", report)
				}
				if report.Inspect.Rule.Outcome != wantQueue || len(report.Inspect.Pipelines) != 0 {
					t.Fatalf("unexpected queue outcome or pipeline attribution: %+v", report.Inspect)
				}
				for _, exporter := range report.Inspect.Exporters {
					if exporter.Scope != "exporter" {
						t.Errorf("runtime exporter scope changed: %+v", exporter)
					}
				}
				for _, counter := range report.Inspect.CounterRules {
					if counter.Scope != "exporter" && counter.Scope != "receiver" {
						t.Errorf("runtime counter scope changed: %+v", counter)
					}
				}
				if len(report.MixedRules) != 1 || report.MixedRules[0].ID != "MIX001" || report.MixedRules[0].Outcome != wantMix {
					t.Fatalf("MIX001 = %+v, want %s", report.MixedRules, wantMix)
				}
				if scenario == "failed" {
					if len(report.MixedRules[0].Targets) != 1 {
						t.Fatalf("expected one correlated target: %+v", report.MixedRules[0])
					}
					target := report.MixedRules[0].Targets[0]
					if target.Exporter != "exporter#1" || target.Outcome != "finding" || target.Queue == nil || target.Enqueue == nil {
						t.Fatalf("missing redacted overlapping evidence: %+v", target)
					}
				}
				for _, private := range []string{"otlphttp/fixture", "fixture-instance", "InvalidArgument", "synthetic-pipeline-secret", "synthetic-setting-secret"} {
					if strings.Contains(stdout.String(), private) {
						t.Errorf("diagnose output leaked %q", private)
					}
				}
			})
		}
	}
}

func TestDiagnosePartialRuntimeEvidence(t *testing.T) {
	body, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.166.0/failed-2.prom")
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		if requests.Add(1) == 1 {
			_, _ = w.Write([]byte("malformed private response"))
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	var stdout, stderr bytes.Buffer
	code := Run([]string{"diagnose", "--config", "../../testdata/audit.yaml", "--endpoint", srv.URL,
		"--duration", "3s", "--interval", "1s", "--timeout", "1s", "--format", "json"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), `"malformed_metrics": 1`) {
		t.Fatalf("exit=%d, stdout=%s, stderr=%s", code, stdout.String(), stderr.String())
	}
	var report struct {
		MixedRules []struct {
			ID      string `json:"id"`
			Outcome string `json:"outcome"`
		} `json:"mixed_rules"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.MixedRules) != 1 || report.MixedRules[0].ID != "MIX001" || report.MixedRules[0].Outcome != "unknown" {
		t.Fatalf("partial scrapes must not create a MIX001 pass/finding: %+v", report.MixedRules)
	}
}

func TestDiagnoseInvalidOrMissingInputsAreSanitized(t *testing.T) {
	const secret = "diagnose-private-secret"
	configPath := filepath.Join(t.TempDir(), "invalid.yaml")
	if err := os.WriteFile(configPath, []byte("unknown: *"+secret), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"missing config", []string{"diagnose", "--endpoint", "http://localhost:8888/metrics", "--format", "json"}},
		{"missing endpoint", []string{"diagnose", "--config", "../../testdata/audit.yaml", "--format", "json"}},
		{"invalid endpoint", []string{"diagnose", "--config", "../../testdata/audit.yaml", "--endpoint", "https://" + secret + "@localhost/metrics", "--format", "json"}},
		{"invalid config", []string{"diagnose", "--config", configPath, "--endpoint", "http://localhost:8888/metrics", "--format", "json"}},
		{"no usable metrics", []string{"diagnose", "--config", "../../testdata/audit.yaml", "--endpoint", "http://127.0.0.1:1/metrics", "--duration", "1s", "--interval", "1s", "--timeout", "1s", "--format", "json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr); code != 2 {
				t.Fatalf("exit=%d, want 2; stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if stdout.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), secret) {
				t.Fatalf("unexpected error output: stdout=%q stderr=%q", stdout.String(), stderr.String())
			}
		})
	}
}
