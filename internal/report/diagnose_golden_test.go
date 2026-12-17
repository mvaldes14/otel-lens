package report

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/config"
	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

var updateDiagnose = flag.Bool("update-diagnose", false, "regenerate diagnose golden reports")

func TestDiagnoseFixtureGoldens(t *testing.T) {
	for _, scenario := range []string{"healthy", "failed", "partial"} {
		t.Run(scenario, func(t *testing.T) {
			binding := Binding{Status: "unverified", Reason: unverifiedBindingReason}
			if scenario == "failed" {
				// Exercise verified-status rendering only; no production binding is
				// claimed because diagnose has no attested binding source yet.
				binding = Binding{Status: "verified", Reason: "test-only verified binding projection"}
			}
			report := diagnoseFromFixture(t, scenario, binding)
			for _, output := range []struct {
				format string
				body   []byte
			}{{"json", diagnoseJSON(t, report)}, {"text", report.Text()}} {
				for _, private := range []string{"otlphttp/fixture", "fixture-instance", "synthetic-pipeline-secret", "synthetic-setting-secret", "127.0.0.1", "/v1/logs"} {
					if strings.Contains(string(output.body), private) {
						t.Fatalf("%s report leaks %q", output.format, private)
					}
				}
				path := filepath.Join("../../testdata", "diagnose-"+scenario+".golden."+output.format)
				if *updateDiagnose {
					if err := os.WriteFile(path, output.body, 0644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(want, output.body) {
					t.Errorf("%s differs from golden:\n%s", output.format, output.body)
				}
			}
		})
	}
}

func diagnoseFromFixture(t *testing.T, scenario string, binding Binding) Diagnose {
	t.Helper()
	const release = "0.166.0"
	interval := 5 * time.Second
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var result metrics.Result
	files := []string{scenario + "-1.prom", scenario + "-2.prom"}
	if scenario == "partial" {
		interval = 2 * time.Second
		files = []string{"failed-1.prom", "failed-2.prom"}
		result.Diagnostics = []metrics.Diagnostic{{Slot: start.Add(interval), Status: metrics.StatusMalformed}}
	}
	for i, file := range files {
		path := filepath.Join("../../testdata/runtime/snapshots", "contrib-"+release, file)
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		parser := expfmt.NewTextParser(model.LegacyValidation)
		families, err := parser.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		slot := i
		if scenario == "partial" && i == 1 {
			slot = 2
		}
		at := start.Add(time.Duration(slot*int(interval.Seconds())) * time.Second)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at.Add(time.Millisecond), Families: families})
	}
	configDoc, err := config.ReadFile("../../testdata/audit.yaml")
	if err != nil {
		t.Fatal(err)
	}
	queues := rules.EvaluateQueuePressure(metrics.NormalizeQueues(result.Samples, ""), interval)
	var enqueue rules.CounterReport
	for _, counter := range metrics.NormalizeCounters(result.Samples, "") {
		if counter.Kind == metrics.EnqueueFailures {
			enqueue = rules.EvaluateCounterChange(counter, interval)
		}
	}
	mixed := rules.EvaluateMixedQueueEnqueue(queues, enqueue)
	diagnose := NewDiagnose(NewAudit(rules.StaticAudit(configDoc.ActiveGraph())), NewInspect(result, interval, ""), mixed)
	diagnose.Binding = binding
	want := rules.Unknown
	if scenario == "failed" {
		want = rules.Finding
	}
	if len(diagnose.MixedRules) != 1 || diagnose.MixedRules[0].Outcome != want {
		t.Fatalf("MIX001 = %+v, want %s", diagnose.MixedRules, want)
	}
	if len(diagnose.Audit.Shared) == 0 {
		t.Fatal("audit shared evidence missing from combined report")
	}
	if scenario == "partial" && diagnose.Inspect.Coverage.CollectionGaps[metrics.StatusMalformed] != 1 {
		t.Fatalf("partial scrape gap missing from combined report: %+v", diagnose.Inspect.Coverage)
	}
	return diagnose
}

func diagnoseJSON(t *testing.T, report Diagnose) []byte {
	t.Helper()
	data, err := report.JSON()
	if err != nil {
		t.Fatal(err)
	}
	return data
}
