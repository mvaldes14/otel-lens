package report

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

const batchReportCadence = 2 * time.Second

func batchReportFixture(t *testing.T) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i := range 4 {
		path := filepath.Join("..", "..", "testdata", "runtime", "batch-observations", "contrib-0.166.0", strconv.Itoa(i+1)+".prom")
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 1, 0, 0, i*2, 0, time.UTC)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at, Families: families})
	}
	return result
}

func TestBatchObservationsProjection(t *testing.T) {
	r := batchReportFixture(t)
	const gauge = "otelcol_processor_batch_metadata_cardinality"
	for _, sample := range r.Samples {
		f := sample.Families[gauge]
		for _, label := range f.Metric[1].Label {
			if label.GetName() == "processor" {
				label.Value = proto.String("batch/unshareable.private")
			}
		}
		f.Metric[0].Label = append(f.Metric[0].Label,
			&dto.LabelPair{Name: proto.String("metadata"), Value: proto.String("private-value")},
			&dto.LabelPair{Name: proto.String("pipeline"), Value: proto.String("private-pipeline")})
	}
	plain := NewInspectOverview(r, batchReportCadence, "", false)
	opt := NewInspectOverview(r, batchReportCadence, "", true)
	verbose := plain.TerminalText(80, true)
	for _, want := range []string{
		"Batch processors", "Timeout-path sends (processor#1 series#1): 1 recorded sends",
		"Size-path sends (processor#1 series#1): 1 recorded sends", "Size-path sends (processor#2 series#2): 0 recorded sends",
		"Metadata cardinality (processor#1 series#1): 2 metadata combinations", "· at 2026-01-01T00:00:06Z",
		"2026-01-01T00:00:04Z to 2026-01-01T00:00:06Z", "flush share is unverified", "Cardinality is not a memory measurement.",
	} {
		if !strings.Contains(terminalWords(verbose), want) {
			t.Errorf("missing %q in verbose text:\n%s", want, verbose)
		}
	}
	plainJSON, err := plain.JSON()
	if err != nil {
		t.Fatal(err)
	}
	optJSON, err := opt.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plainJSON, optJSON) || opt.MeetsThreshold("info") || len(opt.terminalFindings()) != 0 {
		t.Fatal("batch observations changed a finding or threshold, or opt-in altered JSON")
	}
	for _, output := range [][]byte{plain.Text(), verbose, plainJSON} {
		for _, secret := range []string{"batch/fixture", "batch/immediate", "unshareable.private", "private-value", "private-pipeline", "fixture-instance"} {
			if bytes.Contains(output, []byte(secret)) {
				t.Fatalf("raw label %q disclosed: %s", secret, output)
			}
		}
	}
	if text := terminalWords(opt.TerminalText(80, true)); !strings.Contains(text, `Timeout-path sends (processor#1 series#1 ("batch/fixture"))`) ||
		!strings.Contains(text, `Metadata cardinality (processor#1 series#1 ("batch/fixture"))`) ||
		strings.Contains(text, "private") || strings.Contains(text, "fixture-instance") {
		t.Fatalf("unexpected text opt-in: %s", text)
	}
	var decoded struct {
		SchemaVersion int                 `json:"schema_version"`
		Overview      operationalOverview `json:"operational_overview"`
	}
	if err := json.Unmarshal(plainJSON, &decoded); err != nil {
		t.Fatal(err)
	}
	g := decoded.Overview.BatchObservations
	if decoded.SchemaVersion != 1 || decoded.Overview.ProcessorOperation != "unknown" || len(g) != 3 {
		t.Fatalf("changed legacy contract or missing batch section: %s", plainJSON)
	}
	for _, group := range g {
		if group.Scope != "component" || group.Role != "processor" || group.Signal != "" {
			t.Fatalf("unsupported attribution: %+v", group)
		}
	}
	if g[0].Unit != "recorded_sends" || g[0].Series[0].Delta == nil || g[0].Series[0].Delta.Value != 1 ||
		g[1].Series[1].Delta == nil || g[1].Series[1].Delta.Value != 0 ||
		g[2].Unit != "metadata_combinations" || g[2].Series[0].Instant == nil || g[2].Series[0].Instant.Value != 2 ||
		!g[2].Series[0].Instant.At.Equal(r.Samples[3].CapturedAt) || g[2].Series[0].Delta != nil ||
		bytes.Contains(plainJSON, []byte(`"flush_share"`)) {
		t.Fatalf("unexpected counts/gauge or an unsupported share: %s", plainJSON)
	}
	legacy := NewRuntimeDiagnose(Audit{}, r, batchReportCadence, "")
	withoutBatch := batchReportFixture(t)
	for _, s := range withoutBatch.Samples {
		for name := range s.Families {
			if strings.HasPrefix(name, "otelcol_processor_batch_") {
				delete(s.Families, name)
			}
		}
	}
	legacyWithout := NewRuntimeDiagnose(Audit{}, withoutBatch, batchReportCadence, "")
	legacyJSON, err := legacy.JSON()
	if err != nil {
		t.Fatal(err)
	}
	legacyWithoutJSON, err := legacyWithout.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(legacyJSON, legacyWithoutJSON) || !bytes.Equal(legacy.Text(), legacyWithout.Text()) {
		t.Fatal("standalone batch evidence altered legacy diagnose or MIX001")
	}
	if g := NewInspectOverview(withoutBatch, batchReportCadence, "", false).OperationalOverview.BatchObservations; len(g) != 0 {
		t.Fatal("no batch families must not fabricate batch measurements")
	}
}

func TestBatchObservationsProjectionKeepsIndependentWindows(t *testing.T) {
	r := batchReportFixture(t)
	// Before the timeout series has a second observation, size has a measured
	// zero and cardinality still reports its point.
	partial := NewInspectOverview(metrics.Result{Samples: r.Samples[:3]}, batchReportCadence, "", false)
	g := partial.OperationalOverview.BatchObservations
	if g[0].Series[0].State != "unknown" || g[0].Series[0].Delta != nil ||
		g[1].Series[0].State != "observed" || g[1].Series[0].Delta == nil || g[1].Series[0].Delta.Value != 0 ||
		g[2].Series[0].Instant == nil || g[2].Series[0].Instant.Value != 2 {
		t.Fatalf("missing counterpart, observed zero, and gauge not kept distinct: %+v", g)
	}
	const size = "otelcol_processor_batch_batch_size_trigger_send"
	const gauge = "otelcol_processor_batch_metadata_cardinality"
	r.Samples[3].Families[size].Metric[0].Counter.Value = proto.Float64(0)
	delete(r.Samples[3].Families, gauge)
	g = NewInspectOverview(r, batchReportCadence, "", false).OperationalOverview.BatchObservations
	timeout, sizeSeries, gaugeSeries := g[0].Series[0], g[1].Series[0], g[2].Series[0]
	if timeout.Delta == nil || !timeout.Delta.Through.Equal(r.Samples[3].CapturedAt) || timeout.stale() ||
		sizeSeries.Delta == nil || !sizeSeries.Delta.Through.Equal(r.Samples[2].CapturedAt) || sizeSeries.Delta.Value != 0 ||
		!sizeSeries.stale() || !slices.Contains(sizeSeries.Gaps, "counter_reset") ||
		gaugeSeries.Instant == nil || !gaugeSeries.Instant.At.Equal(r.Samples[2].CapturedAt) || !gaugeSeries.stale() {
		t.Fatalf("evidence moved, disappeared, or lost its gap: %+v", g)
	}
}
