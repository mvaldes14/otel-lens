package report

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/rules"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

var updateInspect = flag.Bool("update-inspect", false, "regenerate inspect golden reports")

func TestInspectFixtureReports(t *testing.T) {
	const root = "../../testdata/runtime"
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const cadence = 5 * time.Second
	for _, release := range []string{"0.144.0", "0.166.0"} {
		for _, scenario := range []string{"healthy", "failed"} {
			t.Run(release+"/"+scenario, func(t *testing.T) {
				var result metrics.Result
				for i, suffix := range []string{"-1.prom", "-2.prom"} {
					body, err := os.ReadFile(filepath.Join(root, "snapshots", "contrib-"+release, scenario+suffix))
					if err != nil {
						t.Fatal(err)
					}
					p := expfmt.NewTextParser(model.LegacyValidation)
					families, err := p.TextToMetricFamilies(bytes.NewReader(body))
					if err != nil {
						t.Fatal(err)
					}
					at := start.Add(time.Duration(i) * cadence)
					result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at.Add(time.Millisecond), Families: families})
				}
				r := NewInspect(result, cadence, "")
				wantOutcome := rules.Pass
				if scenario == "failed" {
					wantOutcome = rules.Finding
				}
				if r.Rule.Outcome != wantOutcome || len(r.Exporters) != 1 || r.Source.Release != release || r.Exporters[0].Window.Observations != 2 {
					t.Fatalf("expected %s with two observations: %+v", wantOutcome, r)
				}
				wantCounters := []rules.Outcome{rules.Finding, rules.Finding, rules.Finding}
				if scenario == "healthy" {
					wantCounters = []rules.Outcome{rules.Unknown, rules.Unknown, rules.Pass}
					if release == "0.144.0" {
						wantCounters[1] = rules.Pass
						wantCounters[2] = rules.Pass
					}
				}
				wantDeltas := []float64{92, 7, 92}
				if len(r.CounterRules) != len(wantCounters) {
					t.Fatalf("missing counter rules: %+v", r.CounterRules)
				}
				for i, c := range r.CounterRules {
					if c.Outcome != wantCounters[i] {
						t.Fatalf("%s: want %s, got %+v", c.ID, wantCounters[i], c)
					}
					if c.Outcome == rules.Unknown && len(c.Series) != 0 {
						t.Fatalf("missing series turned into evidence: %+v", c)
					}
					if c.Outcome != rules.Unknown {
						want := wantDeltas[i]
						if c.Outcome == rules.Pass {
							want = 0
						}
						if len(c.Series) != 1 || c.Series[0].Evidence == nil || c.Series[0].Evidence.Delta != want {
							t.Fatalf("%s: expected delta %g, got %+v", c.ID, want, c)
						}
					}
				}
				if scenario == "healthy" {
					return
				}
				jsonReport, err := r.JSON()
				if err != nil {
					t.Fatal(err)
				}
				for _, output := range []struct {
					format string
					body   []byte
				}{{"text", r.Text()}, {"json", jsonReport}} {
					for _, private := range []string{"otlphttp/fixture", "fixture-instance", "InvalidArgument", "127.0.0.1", "/v1/logs"} {
						if strings.Contains(string(output.body), private) {
							t.Fatal("report leaks raw identity")
						}
					}
					path := filepath.Join(root, "inspect-"+release+".golden."+output.format)
					if *updateInspect {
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
}
