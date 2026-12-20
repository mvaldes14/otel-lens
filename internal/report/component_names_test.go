package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"google.golang.org/protobuf/proto"
)

func TestInspectComponentNameGoldens(t *testing.T) {
	for _, scenario := range []string{"matched", "ambiguous"} {
		t.Run(scenario, func(t *testing.T) {
			// Start with pinned contrib 0.166.0 failed captures. Only queue/RSS
			// values and the added series below are synthetic.
			result := overviewFixtureResult(t)
			const sent = "otelcol_exporter_sent_log_records"
			for i, s := range result.Samples {
				// Same exporter, separate sent rates. Neither destination is inferred or displayed.
				f := s.Families[sent]
				other := proto.CloneOf(f.Metric[0])
				setInvestigationLabel(other, "server_address", "internal-destination.example")
				other.Counter.Value = proto.Float64(float64(10 * i))
				f.Metric = append(f.Metric, other)
				s.Families[metrics.QueueSizeFamily].Metric[0].Gauge.Value = proto.Float64(3.5 + 0.5*float64(i))
				s.Families[processRSS].Metric[0].Gauge.Value = proto.Float64(float64(1024 * (i + 1)))
				if scenario == "ambiguous" {
					// Two queues for the same exporter and signal remain valid independently,
					// but neither can be picked to explain the counter or the RSS change.
					for _, family := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
						q := s.Families[family]
						extra := proto.CloneOf(q.Metric[0])
						setInvestigationLabel(extra, "pipeline", "private-pipeline")
						q.Metric = append(q.Metric, extra)
					}
				}
			}
			plain := NewInspectOverview(result, failureCadence, "", false)
			named := NewInspectOverview(result, failureCadence, "", true)
			plainJSON, namedJSON := inspectOverviewJSON(t, plain), inspectOverviewJSON(t, named)
			if !bytes.Equal(plainJSON, namedJSON) || plain.MeetsThreshold("warning") != named.MeetsThreshold("warning") {
				t.Fatal("text opt-in changed JSON bytes or severity gate")
			}
			text := string(named.TerminalText(0, true))
			for _, hidden := range []string{"otlphttp/fixture", `"otlp"`} {
				if bytes.Contains(plain.TerminalText(0, true), []byte(hidden)) || bytes.Contains(namedJSON, []byte(hidden)) || !strings.Contains(text, hidden) {
					t.Errorf("incorrect opt-in boundary for %q", hidden)
				}
			}
			for _, hidden := range []string{"internal-destination.example", "private-pipeline", "fixture-instance", "127.0.0.1", "14318", "/v1/logs", "InvalidArgument"} {
				if strings.Contains(text, hidden) || bytes.Contains(namedJSON, []byte(hidden)) || bytes.Contains(plain.TerminalText(0, true), []byte(hidden)) {
					t.Errorf("leaked unapproved evidence %q", hidden)
				}
			}
			if scenario == "matched" {
				oneInvestigation(t, named)
				assertQueueContextCounts(t, named, 1, 1)
			} else {
				assertNoInvestigation(t, named)
				assertQueueContextCounts(t, named, 0, 0)
			}
			// Pin name placement on rows, not unrelated terminal layout or spacing.
			var lines []string
			for line := range strings.SplitSeq(text, "\n") {
				if strings.Contains(line, `("otlphttp/fixture")`) || strings.Contains(line, `("otlp")`) {
					lines = append(lines, strings.Join(strings.Fields(line), " "))
				}
			}
			path := filepath.Join("..", "..", "testdata", "runtime", "inspect-component-names-"+scenario+".golden.text")
			got := []byte(strings.Join(lines, "\n") + "\n")
			if *updateOverview {
				if err := os.WriteFile(path, got, 0644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("named evidence differs from %s:\n%s", path, got)
			}
		})
	}
}

func TestInspectComponentNamesRequireProvenIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		edit     func(metrics.Result)
	}{
		{"long allowlist-shaped ID", "otlphttp/oversized-" + strings.Repeat("a", 120), nil},
		{"URL-like ID", "otlphttp/user:secret@internal.example", nil},
		{"control character ID", "otlphttp/line\nbreak", nil},
		{"missing role ID", "", nil},
		{"conflicting role", "otlphttp/conflicting-role", func(result metrics.Result) {
			for _, s := range result.Samples {
				setInvestigationLabel(s.Families[sendFamily].Metric[0], "receiver", "otlp/not-the-exporter")
			}
		}},
		{"conflicting source", "otlphttp/conflicting-source", func(result metrics.Result) {
			for _, s := range result.Samples {
				setInvestigationLabel(s.Families[sendFamily].Metric[0], "service_instance_id", "other-private-instance")
			}
		}},
		{"ambiguous counter aliases", "otlphttp/ambiguous-alias", func(result metrics.Result) {
			s := result.Samples[1]
			alias := proto.CloneOf(s.Families[sendFamily])
			alias.Name = proto.String(sendFamily + "_total")
			s.Families[alias.GetName()] = alias
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := overviewFixtureResult(t)
			for _, s := range result.Samples {
				setInvestigationLabel(s.Families[sendFamily].Metric[0], "exporter", tc.id)
			}
			if tc.edit != nil {
				tc.edit(result)
			}
			r := NewInspectOverview(result, failureCadence, "", true)
			text, json := r.TerminalText(0, true), inspectOverviewJSON(t, r)
			if tc.id != "" && (bytes.Contains(text, []byte(tc.id)) || bytes.Contains(json, []byte(tc.id))) {
				t.Fatal("unverified exporter ID appeared in output")
			}
			for _, private := range []string{"oversized-", "user:secret", "line\\nbreak", "other-private-instance", "not-the-exporter"} {
				if bytes.Contains(text, []byte(private)) || bytes.Contains(json, []byte(private)) {
					t.Fatalf("unapproved content leaked: %q", private)
				}
			}
			if strings.Contains(tc.name, "conflicting") && !strings.Contains(strings.Join(strings.Fields(string(text)), " "), "Exporter send failures [logs]: exporter series#1 (rule-local) (RUN003)") {
				t.Fatalf("legacy measured finding must stay visible without a name:\n%s", text)
			}
		})
	}
}
