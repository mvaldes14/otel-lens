package otellens

import (
	"os"
	"strings"
	"testing"
	"time"
)

func sampleAt(sec int, values map[seriesKey]float64) sample {
	return sample{at: time.Unix(int64(sec), 0), values: values}
}
func qsample(sec int, size float64, includeSize, includeCap bool) sample {
	values := map[seriesKey]float64{}
	k := seriesKey{component: "exp", signal: "logs", labels: "exporter=exp"}
	if includeSize {
		k.name = "exporter_queue_size"
		values[k] = size
	}
	if includeCap {
		k.name = "exporter_queue_capacity"
		values[k] = 100
	}
	return sampleAt(sec, values)
}
func TestQueueSustainedSeverityAndRecovery(t *testing.T) {
	tests := []struct {
		name     string
		samples  []sample
		severity string
	}{
		{"96 then 82 is warn", []sample{qsample(1, 96, true, true), qsample(2, 82, true, true)}, "WARN"},
		{"82 then 96 remains warn", []sample{qsample(1, 82, true, true), qsample(2, 96, true, true)}, "WARN"},
		{"96 then 97 critical", []sample{qsample(1, 96, true, true), qsample(2, 97, true, true)}, "CRITICAL"},
		{"warning retained after recovery", []sample{qsample(1, 85, true, true), qsample(2, 90, true, true), qsample(3, 0, true, true)}, "WARN"},
		{"critical retained after recovery", []sample{qsample(1, 96, true, true), qsample(2, 97, true, true), qsample(3, 0, true, true)}, "CRITICAL"},
		{"critical streak reset by failed scrape", []sample{qsample(1, 96, true, true), {at: time.Unix(2, 0), err: "offline"}, qsample(3, 97, true, true)}, ""},
		{"warning persists but critical streak is one", []sample{qsample(1, 96, true, true), qsample(2, 82, true, true), qsample(3, 96, true, true)}, "WARN"},
		{"failed scrape breaks run", []sample{qsample(1, 90, true, true), {at: time.Unix(2, 0), err: "offline"}, qsample(3, 90, true, true)}, ""},
		{"one high then recovery", []sample{qsample(1, 96, true, true), qsample(2, 0, true, true)}, ""},
		{"missing size unavailable", []sample{qsample(1, 0, false, true), qsample(2, 0, false, true)}, ""},
		{"zero capacity unavailable", []sample{sampleAt(1, map[seriesKey]float64{{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp"}: 99, {name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp"}: 0}), sampleAt(2, map[seriesKey]float64{{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp"}: 99, {name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp"}: 0})}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := analyze(tt.samples)
			got := ""
			for _, i := range r.issues {
				if i.kind == "queue" {
					got = i.severity
				}
			}
			if got != tt.severity {
				t.Fatalf("severity=%q want %q; issues=%+v", got, tt.severity, r.issues)
			}
		})
	}
}

func TestQueueSeverityAndPeakAggregateIndependentlyAcrossSeries(t *testing.T) {
	values := func(sec int, a, b float64) sample {
		m := map[seriesKey]float64{}
		for _, x := range []struct {
			label string
			size  float64
		}{{"a", a}, {"b", b}} {
			base := seriesKey{component: "exp", signal: "logs", labels: "exporter=exp,queue=" + x.label}
			size := base
			size.name = "exporter_queue_size"
			capacity := base
			capacity.name = "exporter_queue_capacity"
			m[size] = x.size
			m[capacity] = 100
		}
		return sampleAt(sec, m)
	}
	r := analyze([]sample{values(1, 96, 82), values(2, 97, 82), values(3, 0, 99)})
	want := map[string]struct {
		severity string
		peak     float64
	}{
		"exporter=exp,queue=a": {"CRITICAL", 97},
		"exporter=exp,queue=b": {"WARN", 99},
	}
	for _, finding := range r.issues {
		if finding.kind != "queue" {
			continue
		}
		wantFinding, ok := want[finding.identity]
		if !ok || finding.severity != wantFinding.severity || finding.value != wantFinding.peak {
			t.Errorf("unexpected finding: %+v", finding)
		}
		delete(want, finding.identity)
	}
	if len(want) != 0 {
		t.Fatalf("missing identity-scoped queue findings: %+v", want)
	}
	out := report(r)
	if strings.Count(out, "CRITICAL Queue") != 1 || strings.Count(out, "WARN Queue") != 1 || strings.Contains(out, "ISSUES") || strings.Contains(out, "QUEUES") {
		t.Fatalf("queue findings duplicated or crossed series identities:\n%s", out)
	}
	if !strings.Contains(out, "exp [series 1]") || !strings.Contains(out, "exp [series 2]") {
		t.Fatalf("distinct queue series not preserved in report:\n%s", out)
	}
}

func TestQueuePeakIncludesFirstElevatedSample(t *testing.T) {
	r := analyze([]sample{qsample(1, 96, true, true), qsample(2, 82, true, true)})
	for _, i := range r.issues {
		if i.kind == "queue" {
			if i.severity != "WARN" || i.value != 96 {
				t.Fatalf("finding=%+v", i)
			}
			return
		}
	}
	t.Fatalf("queue issue missing: %+v", r.issues)
}

func TestQueueGrowthUsesMatchingCapacityAndActualTime(t *testing.T) {
	r := analyze([]sample{qsample(1, 20, true, true), qsample(6, 30, true, true)})
	if !r.hasDiagnosticEvidence {
		t.Fatal("two valid queue observations should permit a queue assessment")
	}
	for _, m := range r.components {
		if m.role == "exporter" && m.hasQueueGrowth {
			if m.queueGrowth != 2 {
				t.Fatalf("growth=%v want 2 queue units/s", m.queueGrowth)
			}
			return
		}
	}
	t.Fatalf("queue growth unavailable: %+v", r.components)
}

func TestQueueGrowthStopsAtCapacityChangesAndFailedScrapes(t *testing.T) {
	changed := analyze([]sample{qsample(1, 20, true, true), sampleAt(6, map[seriesKey]float64{{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp"}: 30, {name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp"}: 200})})
	failed := analyze([]sample{qsample(1, 20, true, true), {at: time.Unix(3, 0), err: "offline"}, qsample(6, 30, true, true)})
	for _, r := range []result{changed, failed} {
		for _, m := range r.components {
			if m.hasQueueGrowth {
				t.Fatalf("invalid growth bridged: %+v", m)
			}
		}
	}
}

func TestRatesUseActualValidSeriesIntervals(t *testing.T) {
	k := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	reset := seriesKey{name: "exporter_sent_spans", component: "exp", signal: "traces", labels: "exporter=exp"}
	samples := []sample{sampleAt(1, map[seriesKey]float64{k: 100, reset: 10}), sampleAt(3, map[seriesKey]float64{k: 120, reset: 2}), {at: time.Unix(4, 0), err: "failed"}, sampleAt(9, map[seriesKey]float64{k: 180, reset: 12}), sampleAt(11, map[seriesKey]float64{k: 200, reset: 16})}
	r := analyze(samples)
	var recv, exp float64
	for _, m := range r.components {
		if m.component == "otlp" {
			recv = m.rates["logs"]
		}
		if m.component == "exp" {
			exp = m.rates["traces"]
		}
	}
	if recv != 10 {
		t.Fatalf("receiver rate=%v want 10", recv)
	}
	if exp != 2 {
		t.Fatalf("exporter rate=%v want 2 after reset and gap", exp)
	}
}
func TestCPUAverageAndSampledPeakUseElapsedIntervals(t *testing.T) {
	k := seriesKey{name: "process_cpu_seconds"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{k: 1}), sampleAt(3, map[seriesKey]float64{k: 1.2}), sampleAt(8, map[seriesKey]float64{k: 1.4})})
	if !r.hasCPU || r.cpuAvg < 0.057 || r.cpuAvg > 0.058 || r.cpuPeak < 0.099 || r.cpuPeak > 0.101 {
		t.Fatalf("cpu avg=%v peak=%v available=%v", r.cpuAvg, r.cpuPeak, r.hasCPU)
	}
}

func TestReceiverTransportIdentityIsSafeAndStable(t *testing.T) {
	grpc := seriesKey{name: "receiver_accepted_spans", component: "otlp", signal: "traces", transport: "grpc", labels: `receiver="otlp",transport="grpc"`}
	http := seriesKey{name: "receiver_accepted_spans", component: "otlp", signal: "traces", transport: "http", labels: `receiver="otlp",transport="http"`}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{grpc: 1, http: 2}), sampleAt(2, map[seriesKey]float64{grpc: 2, http: 4})})
	out := report(r)
	if !strings.Contains(out, "otlp/grpc") || !strings.Contains(out, "otlp/http") || strings.Contains(out, "series 1") {
		t.Fatalf("transport labels not rendered safely:\n%s", out)
	}
}

func TestUnknownReceiverTransportKeepsDeterministicOrdinals(t *testing.T) {
	grpc := seriesKey{name: "receiver_accepted_spans", component: "otlp", signal: "traces", transport: "tcp", labels: `receiver="otlp",transport="tcp"`}
	other := seriesKey{name: "receiver_accepted_spans", component: "otlp", signal: "traces", transport: "udp", labels: `receiver="otlp",transport="udp"`}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{grpc: 0, other: 0}), sampleAt(2, map[seriesKey]float64{grpc: 1, other: 2})})
	out := report(r)
	if !strings.Contains(out, "otlp [series 1]") || !strings.Contains(out, "otlp [series 2]") || strings.Contains(out, "otlp/tcp") {
		t.Fatalf("unknown transports lost ordinal fallback:\n%s", out)
	}
}

func TestOnlyOTLPReceiverUsesTransportSuffix(t *testing.T) {
	key := seriesKey{name: "receiver_accepted_metric_points", component: "k8s_cluster", signal: "metrics", transport: "http", labels: `receiver="k8s_cluster",transport="http"`}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{key: 1}), sampleAt(2, map[seriesKey]float64{key: 2})})
	out := report(r)
	if !strings.Contains(out, "k8s_cluster") || strings.Contains(out, "k8s_cluster/http") {
		t.Fatalf("non-OTLP receiver renamed:\n%s", out)
	}
}

func TestProcessorThroughputPairsOnlyMatchingSeriesIntervals(t *testing.T) {
	incoming := seriesKey{name: "processor_incoming_items", component: "filter/drop_stale", signal: "logs", labels: "processor=filter/drop_stale"}
	outgoing := incoming
	outgoing.name = "processor_outgoing_items"
	samples := []sample{
		sampleAt(1, map[seriesKey]float64{incoming: 100, outgoing: 80}),
		sampleAt(6, map[seriesKey]float64{incoming: 750, outgoing: 695}),
	}
	r := analyze(samples)
	var row measurement
	for _, m := range r.components {
		if m.role == "processor" {
			row = m
		}
	}
	processor := row.processors["logs"]
	if !processor.incoming.available || !processor.outgoing.available || processor.incoming.rate != 130 || processor.outgoing.rate != 123 {
		t.Fatalf("processor rates not preserved: %+v", row)
	}
	out := report(r)
	if !strings.Contains(out, "In (records/s)") || !strings.Contains(out, "Out (records/s)") || !strings.Contains(out, "filter/drop_stale") || !strings.Contains(out, "130") || !strings.Contains(out, "123") {
		t.Fatalf("aligned processor rates not rendered:\n%s", out)
	}
	// Inbound and outbound must use same exact valid scrape intervals.
	partial := analyze([]sample{
		sampleAt(1, map[seriesKey]float64{incoming: 100, outgoing: 80}),
		sampleAt(3, map[seriesKey]float64{outgoing: 100}),
		sampleAt(6, map[seriesKey]float64{incoming: 750, outgoing: 695}),
	})
	for _, m := range partial.components {
		if m.role == "processor" && m.processors["logs"].incoming.available && m.processors["logs"].outgoing.available {
			if strings.Contains(report(partial), "In (records/s)") {
				t.Fatalf("partially overlapping intervals paired:\n%s", report(partial))
			}
		}
	}
	other := outgoing
	other.labels = "processor=other"
	r = analyze([]sample{sampleAt(1, map[seriesKey]float64{incoming: 100, other: 80}), sampleAt(6, map[seriesKey]float64{incoming: 750, other: 695})})
	for _, m := range r.components {
		if m.role == "processor" && m.processors["logs"].incoming.available && m.processors["logs"].outgoing.available {
			t.Fatalf("different processor identities paired: %+v", m)
		}
	}
}

func TestProcessorIntervalsRespectResetsAndScrapeFailures(t *testing.T) {
	in := seriesKey{name: "processor_incoming_items", component: "p", signal: "logs", labels: "processor=p"}
	out := in
	out.name = "processor_outgoing_items"
	paired := func(samples []sample) bool {
		for _, m := range analyze(samples).components {
			if m.role == "processor" {
				p := m.processors["logs"]
				return p.incoming.available && p.outgoing.available && sameIntervals(p.incoming.intervals, p.outgoing.intervals)
			}
		}
		return false
	}
	if !paired([]sample{sampleAt(1, map[seriesKey]float64{in: 10, out: 20}), sampleAt(2, map[seriesKey]float64{in: 12, out: 22}), sampleAt(3, map[seriesKey]float64{in: 1, out: 1}), sampleAt(4, map[seriesKey]float64{in: 3, out: 3})}) {
		t.Fatal("matching counter resets should retain matching post-reset intervals")
	}
	if paired([]sample{sampleAt(1, map[seriesKey]float64{in: 10, out: 20}), sampleAt(2, map[seriesKey]float64{in: 12, out: 22}), sampleAt(3, map[seriesKey]float64{in: 1, out: 23}), sampleAt(4, map[seriesKey]float64{in: 3, out: 25})}) {
		t.Fatal("outgoing-only interval across incoming reset must not pair")
	}
	if !paired([]sample{sampleAt(1, map[seriesKey]float64{in: 10, out: 20}), {at: time.Unix(2, 0), err: "offline"}, sampleAt(3, map[seriesKey]float64{in: 1, out: 2}), sampleAt(4, map[seriesKey]float64{in: 3, out: 4})}) {
		t.Fatal("same intervals after a collection failure should pair")
	}
}

func TestProcessorSignalsAndFanoutStaySeparate(t *testing.T) {
	pLogs := seriesKey{name: "processor_incoming_items", component: "attrs", signal: "logs", labels: "processor=attrs"}
	pMetrics := seriesKey{name: "processor_incoming_items", component: "attrs", signal: "metrics", labels: "processor=attrs"}
	e1 := seriesKey{name: "exporter_sent_spans", component: "one", signal: "traces", labels: "exporter=one"}
	e2 := seriesKey{name: "exporter_sent_spans", component: "two", signal: "traces", labels: "exporter=two"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{pLogs: 1, pMetrics: 2, e1: 10, e2: 20}), sampleAt(3, map[seriesKey]float64{pLogs: 5, pMetrics: 8, e1: 14, e2: 28})})
	if len(measurementsForRole(r.components, "processor")) != 1 {
		t.Fatalf("processor signals did not share row: %+v", r.components)
	}
	var processor measurement
	for _, m := range r.components {
		if m.role == "processor" {
			processor = m
		}
	}
	if processor.processors["logs"].incoming.rate != 2 || processor.processors["metrics"].incoming.rate != 3 {
		t.Fatalf("processor rates=%+v", processor.processors)
	}
	if len(measurementsForRole(r.components, "exporter")) != 2 {
		t.Fatalf("exporters combined: %+v", r.components)
	}
}
func TestExporterSignalsShareRowOnlyWhenUnambiguous(t *testing.T) {
	logs := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	metrics := seriesKey{name: "exporter_sent_metric_points", component: "exp", signal: "metrics", labels: "exporter=exp"}
	combined := analyze([]sample{sampleAt(1, map[seriesKey]float64{logs: 0, metrics: 0}), sampleAt(2, map[seriesKey]float64{logs: 1, metrics: 2})})
	rows := measurementsForRole(combined.components, "exporter")
	if len(rows) != 1 || rows[0].rates["logs"] != 1 || rows[0].rates["metrics"] != 2 {
		t.Fatalf("expected one row with both signals: %+v", rows)
	}
	a := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp,stream=a"}
	b := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp,stream=b"}
	ambiguous := analyze([]sample{sampleAt(1, map[seriesKey]float64{a: 0, b: 0}), sampleAt(2, map[seriesKey]float64{a: 1, b: 1})})
	if len(measurementsForRole(ambiguous.components, "exporter")) != 2 {
		t.Fatalf("ambiguous series collapsed: %+v", ambiguous.components)
	}
}

func TestFailureCountersCreateIndependentWarnings(t *testing.T) {
	send := seriesKey{name: "exporter_send_failed_spans", component: "exp", signal: "traces", labels: "exporter=exp"}
	enqueue := seriesKey{name: "exporter_enqueue_failed_metric_points", component: "exp", signal: "metrics", labels: "exporter=exp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{send: 0, enqueue: 0}), sampleAt(3, map[seriesKey]float64{send: 4, enqueue: 6})})
	if len(r.issues) != 2 {
		t.Fatalf("issues=%+v", r.issues)
	}
}

func TestFailureRatesAndWindowTotalsPreserveSignalAndKind(t *testing.T) {
	refusedLogs := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp,transport=http"}
	refusedMetrics := seriesKey{name: "receiver_refused_metric_points", component: "otlp", signal: "metrics", labels: "receiver=otlp,transport=http"}
	send := seriesKey{name: "exporter_send_failed_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	enqueue := seriesKey{name: "exporter_enqueue_failed_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	r := analyze([]sample{
		sampleAt(1, map[seriesKey]float64{refusedLogs: 10, refusedMetrics: 4, send: 5, enqueue: 20}),
		sampleAt(6, map[seriesKey]float64{refusedLogs: 25, refusedMetrics: 24, send: 5, enqueue: 30}),
	})
	var receiver, exporter measurement
	for _, m := range r.components {
		if m.component == "otlp" {
			receiver = m
		}
		if m.component == "exp" {
			exporter = m
		}
	}
	for key, want := range map[string]failureMeasurement{
		counterViewKey("logs", "refused"):    {rate: 3, total: 15},
		counterViewKey("metrics", "refused"): {rate: 4, total: 20},
	} {
		if got := receiver.failures[key]; got != want {
			t.Errorf("receiver failure %q = %+v, want %+v", key, got, want)
		}
	}
	for key, want := range map[string]failureMeasurement{
		counterViewKey("logs", "send"):    {rate: 0, total: 0},
		counterViewKey("logs", "enqueue"): {rate: 2, total: 10},
	} {
		if got := exporter.failures[key]; got != want {
			t.Errorf("exporter failure %q = %+v, want %+v", key, got, want)
		}
	}
	out := report(r)
	for _, want := range []string{"LOGS", "Refused", "3.0/s", "15 total", "METRICS", "4.0/s", "20 total", "Enqueue failures", "2.0/s", "10 total"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in report:\n%s", want, out)
		}
	}
	if strings.Contains(out, "exp       logs     send") || strings.Contains(out, "ISSUES") {
		t.Fatalf("zero send counter or duplicate failure detail printed:\n%s", out)
	}
}

func TestFailureTotalsSkipCounterResetsAndScrapeGaps(t *testing.T) {
	key := seriesKey{name: "receiver_refused_spans", component: "otlp", signal: "traces", labels: "receiver=otlp"}
	r := analyze([]sample{
		sampleAt(1, map[seriesKey]float64{key: 10}),
		sampleAt(3, map[seriesKey]float64{key: 20}),
		sampleAt(4, map[seriesKey]float64{key: 2}),
		sampleAt(6, map[seriesKey]float64{key: 7}),
		{at: time.Unix(7, 0), err: "offline"},
		sampleAt(9, map[seriesKey]float64{key: 15}),
		sampleAt(11, map[seriesKey]float64{key: 19}),
	})
	for _, m := range r.components {
		if m.component == "otlp" {
			got := m.failures[counterViewKey("traces", "refused")]
			if got.total != 19 || got.rate != 19.0/6 {
				t.Fatalf("counter intervals were bridged or reset values included: %+v", got)
			}
			return
		}
	}
	t.Fatalf("receiver failure measurement missing: %+v", r.components)
}

func TestMeasuredZeroAndUnavailableCountersHideFailureRows(t *testing.T) {
	accepted := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	refused := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	sent := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	out := report(analyze([]sample{
		sampleAt(1, map[seriesKey]float64{accepted: 10, refused: 0, sent: 20}),
		sampleAt(2, map[seriesKey]float64{accepted: 20, refused: 0, sent: 30}),
	}))
	if strings.Contains(out, "FAILURES") || strings.Contains(out, "COVERAGE") || strings.Contains(out, "—") || strings.Contains(out, "Refused") {
		t.Fatalf("zero or unavailable failure row printed:\n%s", out)
	}
	if strings.Contains(out, "COVERAGE") || strings.Contains(out, "QUEUES") || strings.Contains(out, "FAILURES") {
		t.Fatalf("partial counter coverage missing:\n%s", out)
	}
	if strings.Contains(out, "receiver refusals") {
		t.Fatalf("measured zero reported as unavailable:\n%s", out)
	}
	for _, want := range []string{"LOGS", "Receivers", "Exporters", "exp"} {
		if !strings.Contains(out, want) {
			t.Fatalf("available measurements or status missing %q:\n%s", want, out)
		}
	}
}

func TestUnavailableFailureCountersShowCompactCoverageOnly(t *testing.T) {
	accepted := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	out := report(analyze([]sample{
		sampleAt(1, map[seriesKey]float64{accepted: 10}),
		sampleAt(3, map[seriesKey]float64{accepted: 12}),
	}))
	if strings.Contains(out, "FAILURES") || strings.Contains(out, "refused") || strings.Contains(out, "send     ") || strings.Contains(out, "enqueue   ") {
		t.Fatalf("unavailable counter rows printed:\n%s", out)
	}
	for _, want := range []string{"LOGS", "Receivers", "otlp"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
}

func TestPositiveFailureUsesCompactTableWithoutIssueDuplication(t *testing.T) {
	key := seriesKey{name: "exporter_send_failed_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	out := report(analyze([]sample{
		sampleAt(1, map[seriesKey]float64{key: 0}),
		sampleAt(3, map[seriesKey]float64{key: 4}),
	}))
	for _, want := range []string{"LOGS", "Exporters", "Send failures", "2.0/s", "4 total"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "FAILURES") || strings.Contains(out, "COVERAGE") || strings.Count(out, "Send failures") != 1 {
		t.Fatalf("failure duplicated or unavailable types printed:\n%s", out)
	}
}

func TestPartialFailureCoverageKeepsOnlyPositiveRowsAndAvailableQueue(t *testing.T) {
	refused := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	send := seriesKey{name: "exporter_send_failed_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	size := seriesKey{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp"}
	capacity := seriesKey{name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp"}
	out := report(analyze([]sample{
		sampleAt(1, map[seriesKey]float64{refused: 0, send: 0, size: 2, capacity: 10}),
		sampleAt(3, map[seriesKey]float64{refused: 0, send: 4, size: 3, capacity: 10}),
	}))
	for _, want := range []string{"3/10 · 30%", "30% peak", "Send failures", "2.0/s", "4 total"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "refused") || strings.Contains(out, "enqueue") || strings.Contains(out, "COVERAGE") || strings.Contains(out, "FAILURES") {
		t.Fatalf("zero/unavailable failure row printed or section duplicated:\n%s", out)
	}
}

func TestQueueDetailsAlwaysAppearBelowComponent(t *testing.T) {
	sent := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	size := seriesKey{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp"}
	capacity := seriesKey{name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp"}
	empty := report(analyze([]sample{sampleAt(1, map[seriesKey]float64{sent: 1, size: 0, capacity: 100}), sampleAt(2, map[seriesKey]float64{sent: 2, size: 0, capacity: 100})}))
	if !strings.Contains(empty, "exp") || !strings.Contains(strings.Join(strings.Fields(empty), " "), "Queue 0/100 · 0%") || strings.Contains(empty, "q 0%") {
		t.Fatalf("empty queue detail missing or inline:\n%s", empty)
	}
	valueColumn := -1
	for _, line := range strings.Split(empty, "\n") {
		if strings.HasPrefix(line, "    exp ") {
			valueColumn = strings.Index(line, "1.0")
		}
		if strings.Contains(line, "Queue") {
			if valueColumn < 0 || strings.Index(line, "0/100") != valueColumn || !strings.HasPrefix(line, "      Queue ") {
				t.Fatalf("queue key/value columns do not match component layout:\n%s", empty)
			}
		}
	}
	occupied := report(analyze([]sample{sampleAt(1, map[seriesKey]float64{sent: 1, size: 10, capacity: 100}), sampleAt(2, map[seriesKey]float64{sent: 2, size: 20, capacity: 100})}))
	if !strings.Contains(occupied, "20/100 · 20%") {
		t.Fatalf("occupied queue detail omitted:\n%s", occupied)
	}
}

func TestOngoingQueuePressureIsDistinguishedFromRecovery(t *testing.T) {
	out := report(analyze([]sample{qsample(1, 85, true, true), qsample(2, 90, true, true)}))
	if !strings.Contains(out, "WARN Queue") || !strings.Contains(out, "90/100 · 90%") || !strings.Contains(out, "90% peak · pressure ongoing") {
		t.Fatalf("ongoing pressure not distinguished:\n%s", out)
	}
}

func TestRecoveredQueueKeepsHistoricalSeverityAndCurrentOccupancy(t *testing.T) {
	out := report(analyze([]sample{qsample(1, 85, true, true), qsample(2, 90, true, true), qsample(3, 0, true, true)}))
	if !strings.Contains(out, "WARN Queue") || !strings.Contains(out, "0/100 · 0%") || !strings.Contains(out, "90% peak · pressure recovered") || !strings.Contains(out, "WARN · 1 queue recovered · 90% peak occupancy") {
		t.Fatalf("recovery lost current occupancy or historical finding:\n%s", out)
	}
}

func TestQueueIsNotJoinedToThroughputWithDifferentSeriesIdentity(t *testing.T) {
	sent := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	queue := []sample{
		sampleAt(1, map[seriesKey]float64{sent: 10, {name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 2, {name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 10}),
		sampleAt(2, map[seriesKey]float64{sent: 20, {name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 3, {name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 10}),
	}
	r := analyze(queue)
	rows := measurementsForRole(r.components, "exporter")
	if len(rows) != 2 {
		t.Fatalf("different queue and throughput identities were joined: %+v", rows)
	}
	for _, m := range rows {
		if m.identity == sent.labels && m.hasQueue || m.identity != sent.labels && m.available["logs"] {
			t.Fatalf("queue was attached across identity boundary: %+v", rows)
		}
	}
}

func TestQueueFindingsRemainIdentityScopedWhenLatestQueueIsMissing(t *testing.T) {
	queueSize := seriesKey{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}
	queueCapacity := seriesKey{name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}
	sent := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}
	r := analyze([]sample{
		sampleAt(1, map[seriesKey]float64{queueSize: 96, queueCapacity: 100}),
		sampleAt(2, map[seriesKey]float64{queueSize: 97, queueCapacity: 100}),
		sampleAt(3, map[seriesKey]float64{sent: 1}),
	})
	out := report(r)
	if !strings.Contains(out, "CRITICAL Queue  latest unavailable  97% peak · historical pressure") {
		t.Fatalf("historical identity-scoped queue finding lost:\n%s\ncomponents=%+v", out, r.components)
	}
	if strings.Contains(out, "Queue 97/100") || strings.Contains(out, "Queue 0/0") {
		t.Fatalf("unavailable current queue invented:\n%s", out)
	}
}

func TestQueueWindowSummaryIncludesSizeCapacityPeakAndAverageGrowth(t *testing.T) {
	r := analyze([]sample{qsample(1, 20, true, true), qsample(6, 30, true, true), qsample(11, 35, true, true)})
	for _, m := range r.components {
		if m.role == "exporter" && m.hasQueue && m.hasQueuePeak && m.hasQueueGrowth {
			if m.queueSize != 35 || m.queueCapacity != 100 || m.queue != 35 || m.queuePeak != 35 || m.queueGrowth != 1.5 {
				t.Fatalf("queue summary=%+v", m)
			}
			if out := report(r); !strings.Contains(out, "35/100 · 35%") || !strings.Contains(out, "35% peak") || !strings.Contains(out, "+1.5/s") {
				t.Fatalf("queue summary not rendered:\n%s", out)
			}
			return
		}
	}
	t.Fatalf("queue summary unavailable: %+v", r.components)
}

func TestContribCapturesReportZeroAndFailureCountersWithQueueUnits(t *testing.T) {
	readCapture := func(path string, sec int) sample {
		t.Helper()
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		result := serveMetrics(t, string(body))
		result.at = time.Unix(int64(sec), 0)
		return result
	}

	healthy := analyze([]sample{
		readCapture("../../testdata/runtime/snapshots/contrib-0.144.0/healthy-1.prom", 1),
		readCapture("../../testdata/runtime/snapshots/contrib-0.144.0/healthy-2.prom", 6),
	})
	healthyText := report(healthy)
	if strings.Contains(healthyText, "FAILURES") || strings.Contains(healthyText, "refused") || strings.Contains(healthyText, "COVERAGE") || strings.Contains(healthyText, "—") {
		t.Fatalf("healthy zeros or unavailable failure rows were printed:\n%s", healthyText)
	}

	failed := analyze([]sample{
		readCapture("../../testdata/runtime/snapshots/contrib-0.166.0/failed-1.prom", 1),
		readCapture("../../testdata/runtime/snapshots/contrib-0.166.0/failed-2.prom", 6),
	})
	var refused, send, enqueue bool
	for _, m := range failed.components {
		refused = refused || m.failures[counterViewKey("logs", "refused")] == (failureMeasurement{rate: 18.4, total: 92})
		send = send || m.failures[counterViewKey("logs", "send")] == (failureMeasurement{rate: 1.4, total: 7})
		enqueue = enqueue || m.failures[counterViewKey("logs", "enqueue")] == (failureMeasurement{rate: 18.4, total: 92})
	}
	if !refused || !send || !enqueue {
		t.Fatalf("controlled fixture counters incorrect: %+v", failed.components)
	}
	failureText := report(failed)
	for _, want := range []string{"Refused", "Send failures", "Enqueue failures", "4/4 · 100%", "100% peak"} {
		if !strings.Contains(failureText, want) {
			t.Errorf("missing %q in controlled failure report:\n%s", want, failureText)
		}
	}
	if strings.Contains(failureText, "send failures") || strings.Contains(failureText, "enqueue failures") {
		t.Fatalf("failure details duplicated in issue section:\n%s", failureText)
	}
}

func TestLastMissingResourceIsNotReportedAsCurrent(t *testing.T) {
	rss := seriesKey{name: "process_memory_rss"}
	heap := seriesKey{name: "process_runtime_heap_alloc_bytes"}
	uptime := seriesKey{name: "process_uptime"}
	other := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{rss: 100 << 20, heap: 40 << 20, uptime: 3600}), sampleAt(2, map[seriesKey]float64{other: 0})})
	if r.hasRSS || !r.hasRSSPeak || r.hasHeap || r.hasUptime {
		t.Fatalf("stale resource flags: %+v", r)
	}
}

func TestSingleSampleReportsInsufficientEvidence(t *testing.T) {
	counter := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	out := report(analyze([]sample{sampleAt(1, map[seriesKey]float64{counter: 0})}))
	if !strings.Contains(out, "ERROR: Insufficient collection intervals: need two consecutive valid scrapes.") || strings.Contains(out, "No issues detected") {
		t.Fatalf("single sample was overstated:\n%s", out)
	}
}

func TestInsufficientEvidenceAfterFailureGapKeepsLatestResources(t *testing.T) {
	counter := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	rss := seriesKey{name: "process_memory_rss"}
	heap := seriesKey{name: "process_runtime_heap_alloc_bytes"}
	uptime := seriesKey{name: "process_uptime"}
	r := analyze([]sample{
		sampleAt(1, map[seriesKey]float64{counter: 0, rss: 100 << 20, heap: 40 << 20, uptime: 3600}),
		{at: time.Unix(2, 0), err: "offline"},
		sampleAt(3, map[seriesKey]float64{counter: 10, rss: 120 << 20, heap: 60 << 20, uptime: 7200}),
	})
	if r.hasDiagnosticEvidence {
		t.Fatal("failed scrape gap bridged for diagnosis")
	}
	out := report(r)
	for _, want := range []string{"Scrapes: 2/3 successful (1 failed)", "ERROR: Insufficient collection intervals: need two consecutive valid scrapes.", "120 MiB", "60 MiB", "Uptime              2h 0m"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in report:\n%s", want, out)
		}
	}
	if strings.Contains(out, "No issues detected in available measurements.") {
		t.Fatalf("misleading no-issues message:\n%s", out)
	}
}

func TestThroughputOnlyKeepsMeasurementsWithoutDiagnosticEvidence(t *testing.T) {
	key := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{key: 10}), sampleAt(3, map[seriesKey]float64{key: 30})})
	if r.hasDiagnosticEvidence || !r.hasValidInterval {
		t.Fatalf("unexpected evidence state: %+v", r)
	}
	out := report(r)
	if !strings.Contains(out, "otlp") || !strings.Contains(out, "10") || strings.Contains(out, "Insufficient diagnostic evidence") {
		t.Fatalf("throughput not shown independently of diagnosis:\n%s", out)
	}
}

func TestResourcesOnlyKeepMeasurementsWithoutDiagnosticEvidence(t *testing.T) {
	cpu := seriesKey{name: "process_cpu_seconds"}
	rss := seriesKey{name: "process_memory_rss"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{cpu: 1, rss: 100 << 20}), sampleAt(3, map[seriesKey]float64{cpu: 1.2, rss: 110 << 20})})
	if r.hasDiagnosticEvidence || !r.hasValidInterval || !r.hasCPU || !r.hasRSS {
		t.Fatalf("unexpected evidence/resources: %+v", r)
	}
	out := report(r)
	if !strings.Contains(out, "CPU") || !strings.Contains(out, "Memory") || strings.Contains(out, "Insufficient diagnostic evidence") {
		t.Fatalf("resources not shown independently of diagnosis:\n%s", out)
	}
}

func TestOperationalSummaryNeedsDiagnosticEvidenceAndCountsPressure(t *testing.T) {
	if got := operationalSummary(result{}); got != "" {
		t.Fatalf("summary without evidence=%q", got)
	}
	queueSize := seriesKey{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp"}
	queueCapacity := seriesKey{name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp"}
	clearQueue := analyze([]sample{sampleAt(1, map[seriesKey]float64{queueSize: 0, queueCapacity: 100}), sampleAt(2, map[seriesKey]float64{queueSize: 0, queueCapacity: 100})})
	if got := operationalSummary(clearQueue); got != "No issues observed · 1 queue · 0% peak occupancy" {
		t.Fatalf("empty queue summary=%q", got)
	}
	refused := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	pressured := analyze([]sample{
		sampleAt(1, map[seriesKey]float64{refused: 0, queueSize: 96, queueCapacity: 100}),
		sampleAt(2, map[seriesKey]float64{refused: 2, queueSize: 97, queueCapacity: 100}),
	})
	got := operationalSummary(pressured)
	if !strings.Contains(got, "CRITICAL") || !strings.Contains(got, "1 receiver refusal observed in window") || !strings.Contains(got, "1 queue under pressure") || !strings.Contains(got, "97% peak occupancy") || strings.Contains(got, "dropped") {
		t.Fatalf("positive-evidence summary=%q", got)
	}
	send := seriesKey{name: "exporter_send_failed_log_records", component: "exp-a", signal: "logs", labels: "exporter=exp-a"}
	enqueue := seriesKey{name: "exporter_enqueue_failed_spans", component: "exp-b", signal: "traces", labels: "exporter=exp-b"}
	failing := analyze([]sample{sampleAt(1, map[seriesKey]float64{send: 0, enqueue: 0}), sampleAt(2, map[seriesKey]float64{send: 1, enqueue: 1})})
	if got := operationalSummary(failing); got != "WARN · 2 exporters with failures observed in window" {
		t.Fatalf("exporter failure summary=%q", got)
	}
}

func TestOperationalSummarySeparatesActiveAndRecoveredQueues(t *testing.T) {
	values := func(sec int, active, recovered float64) sample {
		m := map[seriesKey]float64{}
		for name, size := range map[string]float64{"active": active, "recovered": recovered} {
			base := seriesKey{component: "exp", signal: "logs", labels: "exporter=exp,queue=" + name}
			sizeKey, capacityKey := base, base
			sizeKey.name, capacityKey.name = "exporter_queue_size", "exporter_queue_capacity"
			m[sizeKey], m[capacityKey] = size, 100
		}
		return sampleAt(sec, m)
	}
	r := analyze([]sample{values(1, 85, 85), values(2, 90, 90), values(3, 91, 0)})
	want := "WARN · 1 queue under pressure · 1 queue recovered · 91% peak occupancy"
	if got := operationalSummary(r); got != want {
		t.Fatalf("mixed queue summary=%q want %q", got, want)
	}
}

func TestOperationalSummaryMarksUnavailableLatestQueueAsHistorical(t *testing.T) {
	size := seriesKey{name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp"}
	capacity := seriesKey{name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp"}
	sent := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	r := analyze([]sample{
		sampleAt(1, map[seriesKey]float64{size: 96, capacity: 100}),
		sampleAt(2, map[seriesKey]float64{size: 97, capacity: 100}),
		sampleAt(3, map[seriesKey]float64{sent: 10}),
	})
	want := "CRITICAL · 1 historical queue finding · 97% peak occupancy"
	if got := operationalSummary(r); got != want {
		t.Fatalf("historical queue summary=%q want %q", got, want)
	}
}

func TestReportDimsOnlyIdleRowsAndNotRedirectedOutput(t *testing.T) {
	accepted := seriesKey{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	refused := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{accepted: 1, refused: 0}), sampleAt(2, map[seriesKey]float64{accepted: 1, refused: 1})})
	plain := report(r)
	styled := reportWithStyle(r, true)
	if strings.Contains(plain, "\x1b[") || !strings.Contains(styled, "\x1b[2m") || !strings.Contains(styled, "\x1b[0m") || !strings.Contains(styled, "Refused") {
		t.Fatalf("idle dim or finding visibility incorrect; plain=%q styled=%q", plain, styled)
	}
	var redirected strings.Builder
	if interactiveOutput(&redirected) {
		t.Fatal("redirected writer treated as interactive")
	}
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if interactiveOutput(null) {
		t.Fatal("character-device redirection treated as interactive terminal")
	}
}

func TestCollectorIdentityRequiresUnambiguousTargetInfo(t *testing.T) {
	values := map[seriesKey]float64{{name: "receiver_accepted_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}: 1}
	r := analyze([]sample{sample{at: time.Unix(1, 0), values: values, podName: "collector-0"}, sampleAt(2, values)})
	if r.collectorName != "collector-0" || r.collectorIdentityKind != "pod" || !strings.Contains(report(r), "pod=collector-0") {
		t.Fatalf("stable pod identity omitted: %+v", r)
	}
	r = analyze([]sample{{at: time.Unix(1, 0), values: values, podName: "collector-0"}, {at: time.Unix(2, 0), values: values, podName: "collector-1"}})
	if r.collectorName != "" || strings.Contains(report(r), "collector-0") || strings.Contains(report(r), "collector-1") {
		t.Fatalf("ambiguous pod identity shown: %+v", r)
	}
	r = analyze([]sample{{at: time.Unix(1, 0), values: values, targetName: "/signoz-otel-collector"}, {at: time.Unix(2, 0), values: values, targetName: "/signoz-otel-collector"}})
	if r.collectorName != "/signoz-otel-collector" || r.collectorIdentityKind != "target" || !strings.Contains(report(r), "target=/signoz-otel-collector") {
		t.Fatalf("stable target identity omitted: %+v", r)
	}
}

func TestValidZeroFailureCounterAllowsNoObservedIssues(t *testing.T) {
	key := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{key: 0}), sampleAt(3, map[seriesKey]float64{key: 0})})
	if !r.hasDiagnosticEvidence || len(r.issues) != 0 {
		t.Fatalf("zero counter was not evaluated: %+v", r)
	}
	if out := report(r); strings.Contains(out, "No issues detected") || strings.Contains(out, "STATUS") {
		t.Fatalf("expected evaluated no-issues result:\n%s", out)
	}
}

func TestPositiveFailureCounterIncreaseIsActionable(t *testing.T) {
	key := seriesKey{name: "exporter_send_failed_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{key: 0}), sampleAt(3, map[seriesKey]float64{key: 2})})
	if !r.hasDiagnosticEvidence || len(r.issues) != 1 || r.issues[0].severity != "WARN" || r.issues[0].value != 2 {
		t.Fatalf("counter increase not actionable: %+v", r)
	}
}

func TestRateTextPreservesZeroAndSmallPositive(t *testing.T) {
	for value, want := range map[float64]string{0: "0.0", 0.04: "<0.1", 0.1: "0.1", 135: "135.0", 1234: "1,234.0"} {
		if got := formatRate(value); got != want {
			t.Errorf("%v: got %q want %q", value, got, want)
		}
	}
}

func TestReportAlwaysShowsMeasurementsAndIsStable(t *testing.T) {
	r := result{attempted: 2, samples: 2, hasValidInterval: true, hasDiagnosticEvidence: true, elapsed: 30, components: []measurement{{component: "otlp", role: "receiver", rates: map[string]float64{"logs": 191}, available: map[string]bool{"logs": true}}}, hasRSS: true, rss: 382 << 20, rssPeak: 429 << 20, hasHeap: true, heap: 170 << 20, hasUptime: true, uptime: 2*86400 + 19*3600}
	out := report(r)
	for _, want := range []string{"LOGS", "Receivers", "otlp", "191", "Memory", "Uptime              2d 19h"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in report:\n%s", want, out)
		}
	}
	if out != report(r) {
		t.Fatal("report is not deterministic")
	}
}
func measurementsForRole(all []measurement, role string) []measurement {
	var rows []measurement
	for _, m := range all {
		if m.role == role {
			rows = append(rows, m)
		}
	}
	return rows
}

func TestTemplateReportUnitsLongNamesAndLargeRates(t *testing.T) {
	long := "signozlogspipeline/pipeline_GDSLogParsing_with_a_long_component_name"
	r := result{samples: 3, hasValidInterval: true, elapsed: 30, components: []measurement{
		{component: long, role: "receiver", signal: "logs", rates: map[string]float64{"logs": 818}, available: map[string]bool{"logs": true}},
		{component: "meter", role: "receiver", signal: "metrics", rates: map[string]float64{"metrics": 1520}, available: map[string]bool{"metrics": true}},
	}}
	out := report(r)
	for _, want := range []string{"LOGS", "records/s", "METRICS", "points/s", long, "818", "1,520"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "TRACES") || strings.Contains(out, "—") {
		t.Fatalf("empty signal or placeholder rendered:\n%s", out)
	}
	for _, columns := range []struct{ heading, component, value string }{
		{"records/s", long, "818"}, {"points/s", "meter", "1,520"},
	} {
		heading := strings.Index(out, columns.heading)
		lineStart := strings.Index(out, columns.component)
		if heading < 0 || lineStart < 0 {
			t.Fatalf("missing aligned output for %s:\n%s", columns.heading, out)
		}
		lineStart = strings.LastIndex(out[:lineStart], "\n") + 1
		lineEnd := strings.Index(out[lineStart:], "\n") + lineStart
		value := lineStart + strings.LastIndex(out[lineStart:lineEnd], columns.value)
		headingColumn := heading - strings.LastIndex(out[:heading], "\n") - 1
		if value-lineStart != headingColumn {
			t.Fatalf("heading/value columns not aligned for %s: heading=%d value=%d\n%s", columns.heading, headingColumn, value-lineStart, out)
		}
	}
}

func TestMeasuredZeroThroughputRemainsVisible(t *testing.T) {
	r := result{hasValidInterval: true, samples: 2, components: []measurement{{
		component: "otlp", role: "receiver", signal: "logs", rates: map[string]float64{"logs": 0}, available: map[string]bool{"logs": true},
	}}}
	out := report(r)
	if !strings.Contains(strings.Join(strings.Fields(out), " "), "otlp 0.0") || strings.Contains(out, "—") {
		t.Fatalf("measured zero disappeared or placeholder rendered:\n%s", out)
	}
}

func TestAnalyzeCounterResetStillFindsLaterIncrease(t *testing.T) {
	k := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{k: 8}), sampleAt(3, map[seriesKey]float64{k: 2}), sampleAt(5, map[seriesKey]float64{k: 5})})
	if len(r.issues) != 1 || r.issues[0].value != 3 {
		t.Fatalf("issues=%+v", r.issues)
	}
}
