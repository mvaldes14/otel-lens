package otellens

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestReportGolden(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result result
	}{
		{"compact_resources_queue", reportCompactResourcesQueue()},
		{"long_values", reportLongValues()},
		{"mixed_widths", reportMixedWidths()},
		{"long_names", reportLongNames()},
		{"missing_measurements", reportMissingMeasurements()},
		{"insufficient_intervals", result{
			attempted: 3, samples: 2, elapsed: 2,
			hasRSS: true, rss: 120 << 20, hasRSSPeak: true, rssPeak: 150 << 20,
			hasHeap: true, heap: 60 << 20, hasUptime: true, uptime: 7200,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join("testdata", "report", tc.name+".golden")
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got := report(tc.result)
			if strings.Contains(got, "private-label") || strings.Contains(got, "secret") {
				t.Fatal("report exposed private series identity")
			}
			if got != string(want) {
				t.Fatalf("report differs from %s\nwant:\n%s\ngot:\n%s", path, want, got)
			}
			for _, line := range strings.Split(got, "\n") {
				if strings.Contains(line, "\t") || strings.TrimRight(line, " ") != line {
					t.Fatalf("tab or trailing padding in %q", line)
				}
			}
			// Input order and terminal styling must not change column positions.
			reordered := tc.result
			reordered.components = slices.Clone(tc.result.components)
			slices.Reverse(reordered.components)
			if report(reordered) != got {
				t.Fatal("component input order changed report")
			}
			styled := reportWithStyle(tc.result, true)
			plain := strings.NewReplacer("\x1b[2m", "", "\x1b[0m", "").Replace(styled)
			if plain != got {
				t.Fatalf("styling changed layout:\n%s", styled)
			}
		})
	}
}

func reportCompactResourcesQueue() result {
	return result{
		attempted: 4, samples: 4, elapsed: 30, hasValidInterval: true,
		hasQueueEvaluation: true,
		hasCPU:             true, cpuAvg: 0.041, cpuPeak: 0.048,
		hasRSS: true, rss: 197 << 20, hasRSSPeak: true, rssPeak: 205 << 20,
		hasHeap: true, heap: 38 << 20, hasUptime: true, uptime: 86400 + 20*3600 + 51*60,
		components: []measurement{{
			component: "otlp/backend", role: "exporter", signal: "logs",
			hasQueue: true, queueSignals: map[string]bool{"logs": true}, queueCapacity: 1000,
			hasQueuePeak: true,
		}},
	}
}

func reportLongValues() result {
	r := reportCompactResourcesQueue()
	r.cpuAvg, r.cpuPeak = 123456.789, 234567.891
	r.rss, r.rssPeak, r.heap = 12345<<30, 23456<<30, 1234<<30
	r.components[0].queueSize, r.components[0].queueCapacity = 123456789, 1000000000
	r.components[0].queue, r.components[0].queuePeak = 12.3456789, 78
	return r
}

func reportMixedWidths() result {
	r := result{
		attempted: 4, samples: 4, elapsed: 30, hasValidInterval: true,
		hasDiagnosticEvidence: true, hasQueueEvaluation: true,
		collectorName: "collector-0", collectorIdentityKind: "pod",
		hasCPU: true, cpuAvg: 0.057, cpuPeak: 0.1,
		hasRSS: true, rss: 382 << 20, hasRSSPeak: true, rssPeak: 429 << 20,
		hasHeap: true, heap: 170 << 20, hasUptime: true, uptime: 2*86400 + 19*3600,
	}
	for i, signal := range []string{"logs", "metrics", "traces"} {
		receiver := reportRateMeasurement("receiver", "otlp", signal, []float64{0.03, 1234567.8, 0}[i])
		receiver.transport = "grpc"
		processor := reportProcessorMeasurement("batch", signal, []float64{12345.6, 0, 98.7}[i], []float64{0.02, 0, 123456.7}[i])
		exporter := reportRateMeasurement("exporter", "otlp/backend", signal, []float64{999.9, 0.04, 12345678.9}[i])
		exporter.hasQueue, exporter.hasQueuePeak = true, true
		exporter.queueSignals = map[string]bool{signal: true}
		exporter.queueCapacity = 100
		exporter.queueSize = []float64{0, 90, 98}[i]
		exporter.queue, exporter.queuePeak = exporter.queueSize, exporter.queueSize
		exporter.hasQueueGrowth = i > 0
		exporter.queueGrowth = []float64{0, -1.5, 2.5}[i]
		if i > 0 {
			r.issues = append(r.issues, issue{component: exporter.component, signal: signal, kind: "queue", severity: []string{"", "WARN", "CRITICAL"}[i], value: exporter.queuePeak})
		}
		r.components = append(r.components, receiver, processor, exporter)
	}
	return r
}

func reportLongNames() result {
	r := result{attempted: 2, samples: 2, elapsed: 5, hasValidInterval: true}
	for _, signal := range []string{"logs", "metrics", "traces"} {
		receiver := reportRateMeasurement("receiver", "receiver/long-component-name", signal, 1)
		receiver.identity = "private-label=first-secret"
		duplicate := receiver
		duplicate.identity = "private-label=second-secret"
		processor := reportProcessorMeasurement("processor/long-pipeline-component", signal, 123456789012345.6, 12)
		exporter := reportRateMeasurement("exporter", "exporter/long-backend-component", signal, 100)
		exporter.hasQueue, exporter.hasQueuePeak = true, true
		exporter.queueSignals = map[string]bool{signal: true}
		exporter.queueCapacity, exporter.queueSize, exporter.queuePeak = 10000, 20, 97
		exporter.queue = 0.2
		exporter.failures = map[string]failureMeasurement{counterViewKey(signal, "enqueue"): {rate: 0.2, total: 1}}
		r.issues = append(r.issues,
			issue{component: exporter.component, signal: signal, kind: "queue", severity: "CRITICAL", value: 97},
			issue{component: exporter.component, signal: signal, kind: "enqueue", severity: "CRITICAL"},
		)
		r.components = append(r.components, receiver, duplicate, processor, exporter)
	}
	return r
}

func reportMissingMeasurements() result {
	r := result{attempted: 4, samples: 3, elapsed: 30, hasValidInterval: true, hasRSSPeak: true, rssPeak: 256 << 20}
	for i, signal := range []string{"logs", "metrics", "traces"} {
		receiver := measurement{component: "failure-only", role: "receiver", signal: signal,
			failures: map[string]failureMeasurement{counterViewKey(signal, "refused"): {rate: 0.03, total: 1}},
		}
		processor := reportProcessorMeasurement("incoming-only", signal, 0, 99)
		p := processor.processors[signal]
		p.outgoing.available = false
		processor.processors[signal] = p
		pair := reportProcessorMeasurement("paired", signal, 0.02, 1)
		unmatched := reportProcessorMeasurement("unmatched-intervals", signal, 2, 20)
		p = unmatched.processors[signal]
		p.outgoing.intervals = []int{2}
		unmatched.processors[signal] = p
		hidden := reportProcessorMeasurement("outgoing-only-hidden", signal, 0, 500)
		p = hidden.processors[signal]
		p.incoming.available = false
		hidden.processors[signal] = p
		exporter := measurement{component: "queue-only", role: "exporter", signal: signal,
			hasQueue: true, queueSignals: map[string]bool{signal: true}, queueSize: 1, queueCapacity: 10, queue: 10,
		}
		historical := measurement{component: "historical", role: "exporter", signal: signal,
			failures: map[string]failureMeasurement{counterViewKey(signal, "send"): {rate: 1.5, total: 45}},
		}
		r.issues = append(r.issues,
			issue{component: historical.component, signal: signal, kind: "queue", severity: []string{"WARN", "CRITICAL", "WARN"}[i], value: 99},
		)
		r.components = append(r.components, receiver, processor, pair, unmatched, hidden, exporter, historical)
	}
	return r
}

func reportRateMeasurement(role, name, signal string, rate float64) measurement {
	return measurement{component: name, role: role, signal: signal,
		rates: map[string]float64{signal: rate}, available: map[string]bool{signal: true},
	}
}

func reportProcessorMeasurement(name, signal string, incoming, outgoing float64) measurement {
	return measurement{component: name, role: "processor", signal: signal,
		processors: map[string]processorMeasurement{signal: {
			incoming: processorDirection{available: true, rate: incoming, intervals: []int{1}},
			outgoing: processorDirection{available: true, rate: outgoing, intervals: []int{1}},
		}},
	}
}

func TestResourceRowsCompactValues(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result result
		want   []reportRow
	}{
		{"missing", result{}, nil},
		{"cpu_zero", result{hasCPU: true}, []reportRow{{Indent: 2, Label: "CPU", Values: []string{"0 mCPU avg", "0 mCPU peak"}}}},
		{"rss_latest_only", result{hasRSS: true, rss: 197 << 20, rssPeak: 205 << 20}, []reportRow{{Indent: 2, Label: "Memory RSS", Values: []string{"197 MiB"}}}},
		{"rss_peak_only", result{rss: 197 << 20, hasRSSPeak: true, rssPeak: 205 << 20}, []reportRow{{Indent: 2, Label: "Memory RSS", Values: []string{"latest unavailable", "205 MiB peak"}}}},
		{"rss_zero", result{hasRSS: true, hasRSSPeak: true}, []reportRow{{Indent: 2, Label: "Memory RSS", Values: []string{"0 MiB", "0 MiB peak"}}}},
		{"latest_heap_uptime", result{hasHeap: true, heap: 38 << 20, hasUptime: true, uptime: 161460}, []reportRow{
			{Indent: 2, Label: "Heap used", Values: []string{"38 MiB"}},
			{Indent: 2, Label: "Uptime", Values: []string{"1d 20h 51m"}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resourceRows(tc.result); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("resourceRows() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestBytesTextMiBPrecisionAndSeparators(t *testing.T) {
	for _, tc := range []struct {
		bytes float64
		want  string
	}{
		{1270 << 20, "1,270 MiB"},
		{1413 << 20, "1,413 MiB"},
		{203 << 20, "203 MiB"},
		{(1 << 30) + (512 << 20), "1,536 MiB"},
	} {
		if got := bytesText(tc.bytes); got != tc.want {
			t.Errorf("bytesText(%v) = %q, want %q", tc.bytes, got, tc.want)
		}
	}
}

func TestQueueRowsCompactValues(t *testing.T) {
	for _, tc := range []struct {
		name         string
		latest, peak bool
		size, growth float64
		severity     string
		want         []reportRow
	}{
		{"zero", true, true, 0, 0, "", []reportRow{{Indent: 6, Label: "Queue", Values: []string{"0/100 · 0%", "99% peak"}}}},
		{"missing_peak", true, false, 0, 0, "", []reportRow{{Indent: 6, Label: "Queue", Values: []string{"0/100 · 0%"}}}},
		{"ongoing", true, true, 98, 2.5, "CRITICAL", []reportRow{
			{Indent: 6, Label: "CRITICAL Queue", Values: []string{"98/100 · 98%", "99% peak · pressure ongoing"}},
			{Indent: 6, Label: "Growth", Values: []string{"+2.5/s"}},
		}},
		{"recovered", true, true, 10, -1.5, "WARN", []reportRow{
			{Indent: 6, Label: "WARN Queue", Values: []string{"10/100 · 10%", "99% peak · pressure recovered"}},
			{Indent: 6, Label: "Growth", Values: []string{"-1.5/s"}},
		}},
		{"ongoing_without_peak", true, false, 98, 0, "CRITICAL", []reportRow{{Indent: 6, Label: "CRITICAL Queue", Values: []string{"98/100 · 98% · pressure ongoing"}}}},
		{"recovered_without_peak", true, false, 0, 0, "WARN", []reportRow{{Indent: 6, Label: "WARN Queue", Values: []string{"0/100 · 0% · pressure recovered"}}}},
		{"historical", false, false, 98, 2.5, "WARN", []reportRow{{Indent: 6, Label: "WARN Queue", Values: []string{"latest unavailable", "99% peak · historical pressure"}}}},
		{"missing", false, false, 0, 0, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := measurement{component: "backend", role: "exporter", signal: "logs",
				hasQueue: tc.latest, queueSignals: map[string]bool{"logs": true}, queueSize: tc.size, queueCapacity: 100, queue: tc.size,
				hasQueuePeak: tc.peak, queuePeak: 99, hasQueueGrowth: true, queueGrowth: tc.growth,
			}
			findings := map[findingID]issue{}
			if tc.severity != "" {
				findings[findingID{"backend", "logs", "", "queue"}] = issue{severity: tc.severity, value: 99}
			}
			component := makeComponent(m, "logs", "backend", findings, false)
			if !reflect.DeepEqual(component.Details, tc.want) {
				t.Fatalf("queue details = %#v, want %#v", component.Details, tc.want)
			}
		})
	}
}
