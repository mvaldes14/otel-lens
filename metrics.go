package main

import "strings"

type metricDef struct {
	name, role, signal string
	counter            bool
}

var catalog = []metricDef{
	{"receiver_accepted_log_records", "receiver", "logs", true}, {"receiver_accepted_metric_points", "receiver", "metrics", true}, {"receiver_accepted_spans", "receiver", "traces", true},
	{"receiver_refused_log_records", "receiver", "logs", true}, {"receiver_refused_metric_points", "receiver", "metrics", true}, {"receiver_refused_spans", "receiver", "traces", true},
	{"exporter_sent_log_records", "exporter", "logs", true}, {"exporter_sent_metric_points", "exporter", "metrics", true}, {"exporter_sent_spans", "exporter", "traces", true},
	{"exporter_send_failed_log_records", "exporter", "logs", true}, {"exporter_send_failed_metric_points", "exporter", "metrics", true}, {"exporter_send_failed_spans", "exporter", "traces", true},
	{"exporter_enqueue_failed_log_records", "exporter", "logs", true}, {"exporter_enqueue_failed_metric_points", "exporter", "metrics", true}, {"exporter_enqueue_failed_spans", "exporter", "traces", true},
	{"exporter_queue_size", "exporter", "", false}, {"exporter_queue_capacity", "exporter", "", false},
	{"processor_incoming_items", "processor", "", true}, {"processor_outgoing_items", "processor", "", true},
	{"process_cpu_seconds", "process", "", true}, {"process_memory_rss", "process", "", false}, {"process_runtime_heap_alloc_bytes", "process", "", false}, {"process_uptime", "process", "", true},
}

func supported(name string) bool {
	name = strings.TrimPrefix(name, "otelcol_")
	name = strings.TrimSuffix(name, "_total")
	for _, d := range catalog {
		if name == d.name {
			return true
		}
	}
	return false
}
func componentLabel(name string) string {
	name = strings.TrimPrefix(name, "otelcol_")
	if strings.HasPrefix(name, "receiver_") {
		return "receiver"
	}
	if strings.HasPrefix(name, "exporter_") {
		return "exporter"
	}
	if strings.HasPrefix(name, "processor_") {
		return "processor"
	}
	return ""
}
func definition(name string) metricDef {
	name = strings.TrimPrefix(name, "otelcol_")
	name = strings.TrimSuffix(name, "_total")
	for _, d := range catalog {
		if name == d.name {
			return d
		}
	}
	return metricDef{}
}

type measurement struct {
	component, role, signal string
	rates                   map[string]float64
	values                  map[string]float64
	queue                   float64
	hasQueue                bool
}
type issue struct{ severity, component, signal, text, value string }
type result struct {
	samples                                     int
	elapsed                                     float64
	components                                  []measurement
	issues                                      []issue
	cpuAvg, cpuPeak, rss, rssPeak, heap, uptime float64
	hasCPU, hasRSS, hasHeap, hasUptime          bool
}
