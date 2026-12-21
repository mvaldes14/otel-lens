package report

import (
	"bytes"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
	"google.golang.org/protobuf/proto"
)

var updateOverview = flag.Bool("update-overview", false, "regenerate operational overview goldens")

func overviewFixtureResult(t *testing.T) metrics.Result {
	t.Helper()
	return overviewFixturePair(t, "0.166.0", "failed")
}

func overviewFixturePair(t *testing.T, version, phase string) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i, number := range []string{"1", "2"} {
		file := filepath.Join("..", "..", "testdata", "runtime", "snapshots", "contrib-"+version, phase+"-"+number+".prom")
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 1, 0, 0, 5*i, 0, time.UTC)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at.Add(time.Millisecond), Families: families})
	}
	return result
}

func TestInspectOverviewGoldenAndAdditiveContract(t *testing.T) {
	result := overviewFixtureResult(t)
	r := NewInspectOverview(result, 5*time.Second, "", false)
	legacy := NewInspect(result, 5*time.Second, "")
	text := r.Text()
	if bytes.HasPrefix(text, legacy.Text()) {
		t.Fatal("legacy runtime report leaked into default inspect text")
	}
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	legacyJSON, err := legacy.JSON()
	if err != nil {
		t.Fatal(err)
	}
	decode := func(b []byte) map[string]json.RawMessage {
		t.Helper()
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal(b, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	fields := decode(data)
	overview, hasOverview := fields["operational_overview"]
	_, hasExporterFailures := fields["exporter_failure_rules"]
	investigations, hasInvestigations := fields["exporter_investigations"]
	_, hasReceiverRefusals := fields["receiver_refusal_rules"]
	context, hasContext := fields["queue_context"]
	delete(fields, "queue_context")
	delete(fields, "operational_overview")
	delete(fields, "exporter_failure_rules")
	delete(fields, "exporter_investigations")
	delete(fields, "receiver_refusal_rules")
	if !hasOverview || !hasExporterFailures || !hasReceiverRefusals || !hasInvestigations || !hasContext || !maps.EqualFunc(fields, decode(legacyJSON), func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
		t.Fatal("expected only additive standalone inspect JSON fields")
	}
	prettyJSON := func(raw json.RawMessage) []byte {
		t.Helper()
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, raw, "", "  "); err != nil {
			t.Fatal(err)
		}
		return append(pretty.Bytes(), '\n')
	}
	for _, out := range []struct {
		name string
		body []byte
	}{
		{"operational-overview.golden.text", text},
		{"operational-overview.golden.json", prettyJSON(overview)},
		{"exporter-investigations.golden.json", prettyJSON(investigations)},
		{"queue-context.golden.json", prettyJSON(context)},
	} {
		for _, private := range []string{"otlphttp/fixture", "fixture-instance", "127.0.0.1", "/v1/logs", "InvalidArgument"} {
			if bytes.Contains(out.body, []byte(private)) {
				t.Fatalf("redacted overview leaks %q", private)
			}
		}
		path := filepath.Join("..", "..", "testdata", "runtime", out.name)
		if *updateOverview {
			if err := os.WriteFile(path, out.body, 0644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(out.body, want) {
			t.Errorf("report differs from %s:\n%s", out.name, out.body)
		}
	}
}

func overviewProcessFixturePair(t *testing.T) metrics.Result {
	t.Helper()
	var result metrics.Result
	for i, capture := range []string{"signoz-0.144.5-1.prom", "signoz-0.144.5-2.prom"} {
		file := filepath.Join("..", "..", "testdata", "runtime", "process-identity", capture)
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		at := time.Date(2026, 1, 1, 0, 0, 5*i, 0, time.UTC)
		result.Samples = append(result.Samples, metrics.Sample{Slot: at, CapturedAt: at, Families: families})
	}
	return result
}

func TestInspectOverviewProjectsRedactedResourceLabeledProcess(t *testing.T) {
	r := NewInspectOverview(overviewProcessFixturePair(t), 5*time.Second, "9.9.9", true)
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	text := r.TerminalText(0, true)
	for _, body := range [][]byte{data, text} {
		for _, private := range []string{
			"fixture-node", "fixture-cluster", "fixture-agent", "fixture-instance", "/signoz-otel-collector",
			"host_name", "k8s_cluster_name", "k8s_node_name", "signoz_component", "service_instance_id", "service_name", "service_version",
		} {
			if bytes.Contains(body, []byte(private)) {
				t.Errorf("process output leaks %q", private)
			}
		}
	}
	terminal := strings.Join(strings.Fields(string(text)), " ")
	if !strings.Contains(terminal, "CPU series#1: 8 mCPU latest") ||
		!strings.Contains(terminal, "+5.395 MiB") ||
		!strings.Contains(terminal, "163.6 MiB") {
		t.Errorf("expected instance CPU and RSS in terminal output:\n%s", text)
	}
	var decoded struct {
		OperationalOverview operationalOverview `json:"operational_overview"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	groups := make(map[metrics.OverviewKind]overviewGroup)
	for _, g := range decoded.OperationalOverview.Groups {
		groups[g.Kind] = g
	}
	for _, kind := range []metrics.OverviewKind{metrics.ProcessCPU, metrics.ProcessRSS} {
		g := groups[kind]
		if g.Scope != "instance" || g.Role != "" || g.Signal != "" || len(g.Series) != 1 ||
			g.Series[0].State != "observed" || g.Series[0].Component != "" {
			t.Fatalf("expected one redacted instance series, got %+v", g)
		}
		s := g.Series[0]
		if kind == metrics.ProcessCPU && (s.Rate == nil || s.CPUAverage == nil || s.CPUPeak == nil || s.Rate.Value < 0.00799 || s.Rate.Value > 0.00801) {
			t.Errorf("expected CPU interval plus contiguous summary: %+v", s)
		}
		if kind == metrics.ProcessRSS && (s.Instant == nil || s.Instant.Value != 171593728 || s.RSSGrowth == nil || s.RSSGrowth.Value != 5656576) {
			t.Errorf("expected RSS observation plus contiguous growth: %+v", s)
		}
	}
	if decoded.OperationalOverview.ResourceLimits != "unknown" {
		t.Fatal("process observations do not establish a resource limit")
	}
}

func TestInspectOverviewProjectsAllSignals(t *testing.T) {
	result := overviewFixtureResult(t)
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "signals", "contrib-0.166.0.prom"))
	if err != nil {
		t.Fatal(err)
	}
	for i, sample := range result.Samples {
		p := expfmt.NewTextParser(model.LegacyValidation)
		families, err := p.TextToMetricFamilies(bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for name, f := range families {
			if name == metrics.QueueSizeFamily || name == metrics.QueueCapacityFamily {
				old := sample.Families[name]
				old.Metric = append(old.Metric, f.Metric...)
			} else {
				f.Metric[0].Counter.Value = proto.Float64(1 + 6*float64(i))
				sample.Families[name] = f
			}
		}
	}
	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := terminalWords(r.TerminalText(0, true))
	for _, want := range []string{
		"metrics accepted (receiver#1 series#1): 1.2 metric points/s", "metrics sent (exporter#1 series#1): 1.2 metric points/s",
		"traces accepted (receiver#1 series#1): 1.2 spans/s", "traces sent (exporter#1 series#1): 1.2 spans/s",
		"exporter#1 series#1 [metrics]: 0% (0/4)", "exporter#1 series#1 [traces]: 0% (0/4)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q from overview text:\n%s", want, text)
		}
	}
	compact := terminalWords(r.Text())
	for _, want := range []string{"RECEIVERS Logs/s Points/s Spans/s", "receiver#1 1.4 1.2 1.2", "EXPORTERS Logs/s Points/s Spans/s", "exporter#1 0 1.2 1.2"} {
		if !strings.Contains(compact, want) {
			t.Errorf("compact table missing %q: %s", want, compact)
		}
	}
	data, err := r.JSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"otlphttp/fixture", "127.0.0.1", "/v1/metrics", "/v1/traces"} {
		if bytes.Contains(data, []byte(private)) || bytes.Contains(r.TerminalText(0, true), []byte(private)) {
			t.Errorf("overview leaked %q", private)
		}
	}
}

func TestOverviewHumanReadableUnits(t *testing.T) {
	for _, tc := range []struct {
		value float64
		unit  string
		want  string
	}{
		{0, "bytes", "0 B"}, {-2048, "bytes", "-2 KiB"}, {3 * 1024 * 1024, "bytes/s", "3 MiB/s"},
		{0.0385, "cores", "38.5 mCPU"}, {1.5, "cores", "1.5 cores"}, {0, "cores", "0 cores"},
		{5.2, "seconds", "5.2 s"}, {93, "seconds", "1m33s"}, {90000, "seconds", "1d 1h0m0s"},
		{42, "log_records/s", "42 log records/s"},
	} {
		if got := formatOverviewValue(tc.value, tc.unit); got != tc.want {
			t.Errorf("%g %s: got %q, want %q", tc.value, tc.unit, got, tc.want)
		}
	}
}

func TestInspectOverviewOptInNameSafety(t *testing.T) {
	for _, name := range []string{
		"otlphttp/Safe-name_01", "otlphttp/private.example.com", "otlphttp/https://token@private",
		"otlphttp/private?token=x", "otlphttp/private/extra", "otlphttp/private\nx",
		"otlphttp/private\x1b[31m", "otlphttp/private\u202e", "otlphttp/" + strings.Repeat("x", 128),
	} {
		t.Run(name, func(t *testing.T) {
			result := overviewFixtureResult(t)
			for _, s := range result.Samples {
				for _, family := range s.Families {
					for _, m := range family.Metric {
						for _, l := range m.Label {
							if l.GetName() == "exporter" {
								l.Value = proto.String(name)
							}
						}
					}
				}
			}
			redacted := NewInspectOverview(result, 5*time.Second, "", false)
			named := NewInspectOverview(result, 5*time.Second, "", true)
			want := name == "otlphttp/Safe-name_01"
			if bytes.Contains(named.TerminalText(0, true), []byte(name)) != want || bytes.Contains(redacted.TerminalText(0, true), []byte(name)) {
				t.Fatal("component ID visibility violates opt-in validation")
			}
			if bytes.Contains(named.TerminalText(0, true), []byte("127.0.0.1")) || bytes.Contains(named.TerminalText(0, true), []byte("/v1/logs")) {
				t.Fatal("opt-in exposed a destination label")
			}
			redactedJSON, err := redacted.JSON()
			if err != nil {
				t.Fatal(err)
			}
			namedJSON, err := named.JSON()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(redactedJSON, namedJSON) || bytes.Contains(namedJSON, []byte(name)) {
				t.Fatal("name leaked into JSON projection")
			}
		})
	}
}

func TestInspectOverviewPreservesUnknowns(t *testing.T) {
	result := overviewFixtureResult(t)
	// Valid latest queue point after a capacity change has no occupancy trend.
	result.Samples[1].Families[metrics.QueueCapacityFamily].Metric[0].Gauge.Value = proto.Float64(8)
	delete(result.Samples[1].Families, "otelcol_exporter_sent_log_records")
	r := NewInspectOverview(result, 5*time.Second, "", false)
	text := string(r.TerminalText(0, true))
	for _, want := range []string{"50% (4/8)", "queue capacity changed", "missing metric family", "insufficient interval"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for i, s := range result.Samples {
		if i == 1 {
			delete(s.Families, "target_info")
			continue
		}
		for _, l := range s.Families["target_info"].Metric[0].Label {
			if l.GetName() == "service_version" {
				l.Value = proto.String("unchecked-private-version")
			}
		}
	}
	r = NewInspectOverview(result, 5*time.Second, "0.166.0", false)
	text = string(r.TerminalText(0, true))
	if !strings.HasPrefix(text, "OTEL LENS / INSPECT") || strings.Contains(text, "unchecked-private-version") {
		t.Fatal("overview missing or leaked metadata")
	}
	for _, want := range []string{
		"1.4", "Source continuity unverified", "Sample a single Collector directly",
		"Other stage latency and request/batch/wire size not measured", "at detailed telemetry with processor and otel_signal labels",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("overview missing %q", want)
		}
	}
	for _, nonMeasurement := range []string{"http_server_request_body_size", "exporter_enqueue_size_bytes", "http_server_request_duration"} {
		if strings.Contains(text, nonMeasurement) {
			t.Errorf("overview promoted unverified family %q", nonMeasurement)
		}
	}
	data, err := json.Marshal(r.OperationalOverview)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("unchecked-private-version")) {
		t.Fatal("overview JSON leaked metadata")
	}
}
