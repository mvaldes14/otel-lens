package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func TestInspectTerminalHealthyAndPartialGoldens(t *testing.T) {
	for _, scenario := range []string{"healthy", "partial"} {
		t.Run(scenario, func(t *testing.T) {
			result := overviewFixturePair(t, "0.144.0", "healthy")
			if scenario == "partial" {
				result = overviewFixtureResult(t)
				// Retain a sustained queue finding and an observed zero enqueue
				// delta. The send delta is unknown, not another zero.
				result.Samples[1].Families[enqueueFamily].Metric[0].Counter.Value = result.Samples[0].Families[enqueueFamily].Metric[0].Counter.Value
				for _, s := range result.Samples {
					delete(s.Families, sendFamily)
					delete(s.Families, "otelcol_receiver_refused_log_records")
				}
				result.Diagnostics = append(result.Diagnostics, metrics.Diagnostic{
					Slot: result.Samples[1].Slot.Add(5 * time.Second), Status: metrics.StatusMalformed,
				})
			}
			r := NewInspectOverview(result, 5*time.Second, "", false)
			text := r.Text()
			if scenario == "healthy" && (strings.Contains(string(text), "\nFINDINGS\n") || r.MeetsThreshold("warning")) {
				t.Fatal("no-finding report rendered a finding")
			}
			if scenario == "partial" && (!r.MeetsThreshold("warning") || !strings.Contains(string(text), "1 finding requires attention")) {
				t.Fatal("partial report hid a real finding")
			}
			path := filepath.Join("..", "..", "testdata", "runtime", "inspect-terminal-"+scenario+".golden.text")
			if *updateOverview {
				if err := os.WriteFile(path, text, 0644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(text, want) {
				t.Errorf("terminal output differs from %s:\n%s", path, text)
			}
		})
	}
}

func TestInspectTerminalLinksQueueFindingByEvidenceNotOrdinal(t *testing.T) {
	result := overviewFixtureResult(t)
	for _, sample := range result.Samples {
		// A metrics exporter comes before the logs exporter in the overview.
		// Both have RUN001 target exporter#1 in their own signal.
		for _, family := range []string{metrics.QueueSizeFamily, metrics.QueueCapacityFamily} {
			f := sample.Families[family]
			row := proto.CloneOf(f.Metric[0])
			for _, label := range row.Label {
				switch label.GetName() {
				case "exporter":
					label.Value = proto.String("aaa/private")
				case "data_type":
					label.Value = proto.String("metrics")
				}
			}
			f.Metric = append(f.Metric, row)
		}
	}
	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := string(r.Text())
	if !strings.Contains(text, "RUN001  exporter#2 series#1 [logs]: sustained queue pressure") ||
		!strings.Contains(text, "RUN001  exporter#1 series#1 [metrics]: sustained queue pressure") ||
		len(r.Exporters) != 1 || r.Exporters[0].Label != "exporter#1" {
		t.Fatalf("queue finding used the wrong ordinal:\n%s", text)
	}
	if strings.Contains(text, "aaa/private") {
		t.Fatal("queue attribution leaked a component name")
	}
	named := string(NewInspectOverview(result, 5*time.Second, "", true).Text())
	if !strings.Contains(named, `RUN001  exporter#2 series#1 ("otlphttp/fixture") [logs]: sustained queue pressure`) ||
		!strings.Contains(named, `RUN001  exporter#1 series#1 ("aaa/private") [metrics]: sustained queue pressure`) {
		t.Fatalf("opt-in names followed ordinals rather than matched queue evidence:\n%s", named)
	}
}

func TestInspectTerminalDoesNotAggregateThroughput(t *testing.T) {
	result := overviewFixtureResult(t)
	const sent = "otelcol_exporter_sent_log_records"
	for i, s := range result.Samples {
		f := s.Families[sent]
		extra := proto.CloneOf(f.Metric[0])
		extra.Label = append(extra.Label, &dto.LabelPair{Name: proto.String("route"), Value: proto.String("private")})
		extra.Counter.Value = proto.Float64(float64(10 * i))
		f.Metric = append(f.Metric, extra)
	}
	text := string(NewInspectOverview(result, 5*time.Second, "", false).Text())
	for _, want := range []string{"2 series", ": 0 log records/s", ": 2 log records/s", "accepted and sent are not paired"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q from terminal throughput:\n%s", want, text)
		}
	}
	if strings.Contains(text, "private") {
		t.Fatal("throughput table exposed a private label")
	}
}
