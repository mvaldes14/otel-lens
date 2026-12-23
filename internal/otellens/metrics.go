package otellens

import (
	"strings"
	"time"
)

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

func normalizeMetric(name string) string {
	name = strings.TrimPrefix(name, "otelcol_")
	name = strings.TrimSuffix(name, "_total")
	if name == "process_memory_rss_bytes" {
		return "process_memory_rss"
	}
	if name == "process_uptime_seconds" {
		return "process_uptime"
	}
	return name
}

var metricByName = func() map[string]metricDef {
	byName := make(map[string]metricDef, len(catalog))
	for _, def := range catalog {
		byName[def.name] = def
	}
	return byName
}()

func lookupMetric(name string) (metricDef, bool) {
	if def, ok := metricByName[name]; ok {
		return def, true
	}
	def, ok := metricByName[normalizeMetric(name)]
	return def, ok
}

type seriesKey struct{ name, component, signal, transport, labels string }
type sample struct {
	at                  time.Time
	values              map[seriesKey]float64
	podName             string
	podNameAmbiguous    bool
	targetName          string
	targetNameAmbiguous bool
	err                 string
}
type failureMeasurement struct{ rate, total float64 }

type processorDirection struct {
	rate      float64
	intervals []int
	available bool
}
type processorMeasurement struct {
	incoming, outgoing processorDirection
}
type measurement struct {
	component, role, signal, identity, transport            string
	rates                                                   map[string]float64
	processors                                              map[string]processorMeasurement
	available                                               map[string]bool
	queueSignals                                            map[string]bool
	failures                                                map[string]failureMeasurement
	queue, queueSize, queueCapacity, queuePeak, queueGrowth float64
	queueSeriesCount                                        int
	hasQueue, hasQueuePeak, hasQueueGrowth, queueObserved   bool
	throughputObserved                                      bool
}
type issue struct {
	severity, component, signal, identity, kind string
	value                                       float64
}
type result struct {
	attempted, samples                             int
	hasValidInterval, hasDiagnosticEvidence        bool
	hasReceiverRefusalEvaluation                   bool
	hasExporterSendFailureEvaluation               bool
	hasExporterEnqueueFailureEvaluation            bool
	hasQueueEvaluation                             bool
	elapsed                                        float64
	components                                     []measurement
	issues                                         []issue
	collectorName, collectorIdentityKind           string
	cpuAvg, cpuPeak, rss, rssPeak, heap, uptime    float64
	hasCPU, hasRSS, hasRSSPeak, hasHeap, hasUptime bool
}
