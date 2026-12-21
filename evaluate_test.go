package main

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
				if strings.HasPrefix(i.text, "queue ") {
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
	for _, i := range r.issues {
		if strings.HasPrefix(i.text, "queue ") {
			if i.severity != "CRITICAL" || i.value != "peak 99%" {
				t.Fatalf("finding=%+v", i)
			}
			return
		}
	}
	t.Fatalf("queue finding missing: %+v", r.issues)
}

func TestQueuePeakIncludesFirstElevatedSample(t *testing.T) {
	r := analyze([]sample{qsample(1, 96, true, true), qsample(2, 82, true, true)})
	for _, i := range r.issues {
		if strings.HasPrefix(i.text, "queue ") {
			if i.severity != "WARN" || i.value != "peak 96%" {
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

func TestProcessorSignalsAndFanoutStaySeparate(t *testing.T) {
	pLogs := seriesKey{name: "processor_incoming_items", component: "attrs", signal: "logs", labels: "processor=attrs"}
	pMetrics := seriesKey{name: "processor_incoming_items", component: "attrs", signal: "metrics", labels: "processor=attrs"}
	e1 := seriesKey{name: "exporter_sent_spans", component: "one", signal: "traces", labels: "exporter=one"}
	e2 := seriesKey{name: "exporter_sent_spans", component: "two", signal: "traces", labels: "exporter=two"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{pLogs: 1, pMetrics: 2, e1: 10, e2: 20}), sampleAt(3, map[seriesKey]float64{pLogs: 5, pMetrics: 8, e1: 14, e2: 28})})
	if len(rowsForRole(r.components, "processor")) != 1 {
		t.Fatalf("processor signals did not share row: %+v", r.components)
	}
	var processor measurement
	for _, m := range r.components {
		if m.role == "processor" {
			processor = m
		}
	}
	if processor.rates["logs"] != 2 || processor.rates["metrics"] != 3 {
		t.Fatalf("processor rates=%v", processor.rates)
	}
	if len(rowsForRole(r.components, "exporter")) != 2 {
		t.Fatalf("exporters combined: %+v", r.components)
	}
}
func TestExporterSignalsShareRowOnlyWhenUnambiguous(t *testing.T) {
	logs := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	metrics := seriesKey{name: "exporter_sent_metric_points", component: "exp", signal: "metrics", labels: "exporter=exp"}
	combined := analyze([]sample{sampleAt(1, map[seriesKey]float64{logs: 0, metrics: 0}), sampleAt(2, map[seriesKey]float64{logs: 1, metrics: 2})})
	rows := rowsForRole(combined.components, "exporter")
	if len(rows) != 1 || rows[0].rates["logs"] != 1 || rows[0].rates["metrics"] != 2 {
		t.Fatalf("expected one row with both signals: %+v", rows)
	}
	a := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp,stream=a"}
	b := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp,stream=b"}
	ambiguous := analyze([]sample{sampleAt(1, map[seriesKey]float64{a: 0, b: 0}), sampleAt(2, map[seriesKey]float64{a: 1, b: 1})})
	if len(rowsForRole(ambiguous.components, "exporter")) != 2 {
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
	for _, want := range []string{"otlp      logs     refused", "otlp      metrics  refused", "exp       logs     enqueue", "3 issues detected; details below."} {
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
	if strings.Contains(out, "FAILURES") || strings.Contains(out, "otlp      logs     refused") || strings.Contains(out, "— ·") {
		t.Fatalf("zero or unavailable failure row printed:\n%s", out)
	}
	if !strings.Contains(out, "COVERAGE: unavailable — exporter send failures; exporter enqueue failures; queue evaluation.") {
		t.Fatalf("partial counter coverage missing:\n%s", out)
	}
	if strings.Contains(out, "receiver refusals") {
		t.Fatalf("measured zero reported as unavailable:\n%s", out)
	}
	for _, want := range []string{"STATUS:", "RESOURCES", "RECEIVERS", "EXPORTERS", "exp"} {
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
	for _, want := range []string{"STATUS: Insufficient diagnostic evidence:", "RECEIVERS", "otlp", "RESOURCES", "COVERAGE: unavailable — receiver refusals; exporter send failures; exporter enqueue failures; queue evaluation."} {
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
	for _, want := range []string{"STATUS: 1 issue detected; details below.", "FAILURES", "COMPONENT", "SIGNAL", "TYPE", "RATE/S", "WINDOW TOTAL", "exp       logs     send", "2.0            4"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "ISSUES") || strings.Contains(out, "send failures") || strings.Contains(out, "logs     enqueue") || strings.Contains(out, "logs     refused") {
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
	for _, want := range []string{"FAILURES", "exp       logs     send", "2.0            4", "exp logs 3/10 · 30% · 30% · +0.5", "COVERAGE: unavailable — exporter enqueue failures."} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "refused") || strings.Contains(out, "enqueue") && !strings.Contains(out, "COVERAGE:") || strings.Count(out, "FAILURES") != 1 {
		t.Fatalf("zero/unavailable failure row printed or section duplicated:\n%s", out)
	}
}

func TestQueueIsNotJoinedToThroughputWithDifferentSeriesIdentity(t *testing.T) {
	sent := seriesKey{name: "exporter_sent_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	queue := []sample{
		sampleAt(1, map[seriesKey]float64{sent: 10, {name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 2, {name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 10}),
		sampleAt(2, map[seriesKey]float64{sent: 20, {name: "exporter_queue_size", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 3, {name: "exporter_queue_capacity", component: "exp", signal: "logs", labels: "exporter=exp,queue=a"}: 10}),
	}
	r := analyze(queue)
	rows := rowsForRole(r.components, "exporter")
	if len(rows) != 2 {
		t.Fatalf("different queue and throughput identities were joined: %+v", rows)
	}
	for _, m := range rows {
		if m.identity == sent.labels && m.hasQueue || m.identity != sent.labels && m.available["logs"] {
			t.Fatalf("queue was attached across identity boundary: %+v", rows)
		}
	}
}

func TestQueueWindowSummaryIncludesSizeCapacityPeakAndAverageGrowth(t *testing.T) {
	r := analyze([]sample{qsample(1, 20, true, true), qsample(6, 30, true, true), qsample(11, 35, true, true)})
	for _, m := range r.components {
		if m.role == "exporter" && m.hasQueue && m.hasQueuePeak && m.hasQueueGrowth {
			if m.queueSize != 35 || m.queueCapacity != 100 || m.queue != 35 || m.queuePeak != 35 || m.queueGrowth != 1.5 {
				t.Fatalf("queue summary=%+v", m)
			}
			if out := report(r); !strings.Contains(out, "exp logs 35/100 · 35% · 35% · +1.5") {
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
		readCapture("testdata/runtime/snapshots/contrib-0.144.0/healthy-1.prom", 1),
		readCapture("testdata/runtime/snapshots/contrib-0.144.0/healthy-2.prom", 6),
	})
	healthyText := report(healthy)
	if strings.Contains(healthyText, "FAILURES") || strings.Contains(healthyText, "refused") || strings.Contains(healthyText, "send     ") || !strings.Contains(healthyText, "COVERAGE: unavailable — exporter enqueue failures.") {
		t.Fatalf("healthy zeros or unavailable failure rows were printed:\n%s", healthyText)
	}

	failed := analyze([]sample{
		readCapture("testdata/runtime/snapshots/contrib-0.166.0/failed-1.prom", 1),
		readCapture("testdata/runtime/snapshots/contrib-0.166.0/failed-2.prom", 6),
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
	for _, want := range []string{"FAILURES", "logs     refused", "[logs #1] logs     send", "[logs #2] logs     enqueue", "4/4 · 100% · 100% · +0.0"} {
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
	if !strings.Contains(out, "Insufficient collection intervals: need two consecutive valid scrapes.") || strings.Contains(out, "No issues detected in available measurements.") {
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
	for _, want := range []string{"Scrapes: 2/3 successful (1 failed)", "Insufficient collection intervals: need two consecutive valid scrapes.", "Memory    120 MiB", "Heap      60 MiB", "Uptime    2h 0m"} {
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
	if !strings.Contains(out, "Insufficient diagnostic evidence:") || !strings.Contains(out, "otlp") || !strings.Contains(out, "10") {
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
	if !strings.Contains(out, "Insufficient diagnostic evidence:") || !strings.Contains(out, "CPU") || !strings.Contains(out, "Memory") {
		t.Fatalf("resources not shown independently of diagnosis:\n%s", out)
	}
}

func TestValidZeroFailureCounterAllowsNoObservedIssues(t *testing.T) {
	key := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{key: 0}), sampleAt(3, map[seriesKey]float64{key: 0})})
	if !r.hasDiagnosticEvidence || len(r.issues) != 0 {
		t.Fatalf("zero counter was not evaluated: %+v", r)
	}
	if out := report(r); !strings.Contains(out, "No issues detected in available measurements.") {
		t.Fatalf("expected evaluated no-issues result:\n%s", out)
	}
}

func TestPositiveFailureCounterIncreaseIsActionable(t *testing.T) {
	key := seriesKey{name: "exporter_send_failed_log_records", component: "exp", signal: "logs", labels: "exporter=exp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{key: 0}), sampleAt(3, map[seriesKey]float64{key: 2})})
	if !r.hasDiagnosticEvidence || len(r.issues) != 1 || r.issues[0].severity != "WARN" || r.issues[0].value != "2" {
		t.Fatalf("counter increase not actionable: %+v", r)
	}
}

func TestRateCellPreservesZeroSmallPositiveAndUnavailable(t *testing.T) {
	m := measurement{rates: map[string]float64{"zero": 0, "small": 0.04, "boundary": 0.1}, available: map[string]bool{"zero": true, "small": true, "boundary": true}}
	for signal, want := range map[string]string{"zero": "0.0", "small": "<0.1", "boundary": "0.1", "missing": "-"} {
		if got := rateCell(m, signal); got != want {
			t.Errorf("%s: got %q want %q", signal, got, want)
		}
	}
}

func TestReportAlwaysShowsMeasurementsAndIsStable(t *testing.T) {
	r := result{attempted: 2, samples: 2, hasDiagnosticEvidence: true, elapsed: 30, components: []measurement{{component: "otlp", role: "receiver", rates: map[string]float64{"logs": 191}, available: map[string]bool{"logs": true}}}, hasRSS: true, rss: 382 << 20, rssPeak: 429 << 20, hasHeap: true, heap: 170 << 20, hasUptime: true, uptime: 2*86400 + 19*3600}
	out := report(r)
	for _, want := range []string{"No issues detected in available measurements.", "RECEIVERS", "otlp", "191", "Memory", "Uptime    2d 19h"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in report:\n%s", want, out)
		}
	}
	if out != report(r) {
		t.Fatal("report is not deterministic")
	}
}
func TestAnalyzeCounterResetStillFindsLaterIncrease(t *testing.T) {
	k := seriesKey{name: "receiver_refused_log_records", component: "otlp", signal: "logs", labels: "receiver=otlp"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{k: 8}), sampleAt(3, map[seriesKey]float64{k: 2}), sampleAt(5, map[seriesKey]float64{k: 5})})
	if len(r.issues) != 1 || r.issues[0].value != "3" {
		t.Fatalf("issues=%+v", r.issues)
	}
}
