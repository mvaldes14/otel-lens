package main

import (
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
		{"96 then 97 critical", []sample{qsample(1, 96, true, true), qsample(2, 97, true, true)}, "CRITICAL"},
		{"warning retained after recovery", []sample{qsample(1, 85, true, true), qsample(2, 90, true, true), qsample(3, 0, true, true)}, "WARN"},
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
				if i.text == "queue reached" {
					got = i.severity
				}
			}
			if got != tt.severity {
				t.Fatalf("severity=%q want %q; issues=%+v", got, tt.severity, r.issues)
			}
		})
	}
}

func TestQueueGrowthUsesMatchingCapacityAndActualTime(t *testing.T) {
	r := analyze([]sample{qsample(1, 20, true, true), qsample(6, 30, true, true)})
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
	pOut := seriesKey{name: "processor_outgoing_items", component: "attrs", signal: "logs", labels: "processor=attrs"}
	e1 := seriesKey{name: "exporter_sent_spans", component: "one", signal: "traces", labels: "exporter=one"}
	e2 := seriesKey{name: "exporter_sent_spans", component: "two", signal: "traces", labels: "exporter=two"}
	r := analyze([]sample{sampleAt(1, map[seriesKey]float64{pLogs: 1, pMetrics: 2, pOut: 3, e1: 10, e2: 20}), sampleAt(3, map[seriesKey]float64{pLogs: 5, pMetrics: 8, pOut: 7, e1: 14, e2: 28})})
	if len(rowsForRole(r.components, "processor")) != 1 {
		t.Fatalf("processor signals did not share row: %+v", r.components)
	}
	var processor measurement
	for _, m := range r.components {
		if m.role == "processor" {
			processor = m
		}
	}
	if processor.rates["logs"] != 2 || processor.rates["metrics"] != 3 || processor.outgoingRates["logs"] != 2 {
		t.Fatalf("processor rates=%v outgoing=%v", processor.rates, processor.outgoingRates)
	}
	if len(rowsForRole(r.components, "exporter")) != 2 {
		t.Fatalf("exporters combined: %+v", r.components)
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

func TestReportAlwaysShowsMeasurementsAndIsStable(t *testing.T) {
	r := result{attempted: 2, samples: 2, elapsed: 30, components: []measurement{{component: "otlp", role: "receiver", rates: map[string]float64{"logs": 191}, available: map[string]bool{"logs": true}}}, hasRSS: true, rss: 382 << 20, rssPeak: 429 << 20, hasHeap: true, heap: 170 << 20, hasUptime: true, uptime: 2*86400 + 19*3600}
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
