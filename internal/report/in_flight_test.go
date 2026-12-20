package report

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

func TestInspectOverviewProjectsNonLogInFlightWithoutJoiningSeries(t *testing.T) {
	result := overviewFixtureResult(t)
	const cadence = 5 * time.Second
	before := NewInspectOverview(result, cadence, "", false)

	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "in-flight", "contrib-0.166.0-backoff.prom"))
	if err != nil {
		t.Fatal(err)
	}
	const privateExporter = "aaa/Private-Flight"
	const privateRoute = "/sensitive/target"
	for _, sample := range result.Samples {
		parser := expfmt.NewTextParser(model.LegacyValidation)
		families, err := parser.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		nonLog := families[metrics.ExporterInFlightFamily]
		for _, m := range nonLog.Metric {
			for _, label := range m.Label {
				if label.GetName() == "exporter" {
					label.Value = proto.String(privateExporter)
				}
			}
		}
		// A distinct complete label set is a separate series even when
		// both series share one signal and exporter.
		extra := proto.CloneOf(nonLog.Metric[0])
		extra.Label = append(extra.Label, &dto.LabelPair{Name: proto.String("url_path"), Value: proto.String(privateRoute)})
		extra.Gauge.Value = proto.Float64(0)
		family := sample.Families[metrics.ExporterInFlightFamily]
		family.Metric = append(family.Metric, nonLog.Metric...)
		family.Metric = append(family.Metric, extra)
	}
	redacted := NewInspectOverview(result, cadence, "", false)
	named := NewInspectOverview(result, cadence, "", true)
	text := string(redacted.TerminalText(0, true))
	for _, line := range []string{
		"Separate gauge; includes retry backoff.",
		"exporter#1 series#1 [logs]: 1 request",
		"exporter#2 series#1 [metrics]: 1 request",
		"exporter#2 series#2 [metrics]: 0 requests",
		"exporter#2 series#1 [traces]: 1 request",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("missing %q in:\n%s", line, text)
		}
	}
	if strings.Contains(text, privateExporter) || strings.Contains(text, privateRoute) ||
		!strings.Contains(string(named.TerminalText(0, true)), privateExporter) || strings.Contains(string(named.TerminalText(0, true)), privateRoute) {
		t.Fatal("non-log in-flight output violates name opt-in or label redaction")
	}
	jsonFor := func(r InspectOverview) []byte {
		t.Helper()
		data, err := r.JSON()
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	data := jsonFor(redacted)
	if !bytes.Equal(data, jsonFor(named)) || bytes.Contains(data, []byte(privateExporter)) || bytes.Contains(data, []byte(privateRoute)) {
		t.Fatal("non-log in-flight identity leaked into JSON")
	}
	for i, want := range []struct {
		kind   metrics.OverviewKind
		signal string
		values []float64
	}{
		{metrics.ExporterMetricsInFlight, "metrics", []float64{1, 0}},
		{metrics.ExporterTracesInFlight, "traces", []float64{1}},
	} {
		groups := redacted.OperationalOverview.Groups
		g := groups[len(groups)-2+i]
		if g.Kind != want.kind || g.Signal != want.signal || g.Unit != "requests" || g.Role != "exporter" || g.Scope != "component" || len(g.Series) != len(want.values) {
			t.Fatalf("unexpected projected group: %+v", g)
		}
		for j, s := range g.Series {
			if s.State != "observed" || s.Instant == nil || s.Instant.Value != want.values[j] || s.Rate != nil || s.Queue != nil {
				t.Fatalf("unexpected in-flight projection: %+v", s)
			}
		}
	}
	withoutNewGroups := func(r InspectOverview) InspectOverview {
		r.OperationalOverview.Groups = slices.DeleteFunc(slices.Clone(r.OperationalOverview.Groups), func(g overviewGroup) bool {
			return g.Kind == metrics.ExporterMetricsInFlight || g.Kind == metrics.ExporterTracesInFlight
		})
		return r
	}
	if !bytes.Equal(jsonFor(withoutNewGroups(before)), jsonFor(withoutNewGroups(redacted))) {
		t.Fatal("new in-flight evidence changed preexisting inspect JSON")
	}
}
