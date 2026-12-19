package metrics

import (
	dto "github.com/prometheus/client_model/go"
)

const (
	OverviewEnqueueFailures  OverviewKind = "enqueue_failures"
	OverviewSendFailures     OverviewKind = "send_failures"
	OverviewReceiverRefusals OverviewKind = "receiver_refusals"
)

var overviewFailureProfiles = [...]overviewProfile{
	{OverviewEnqueueFailures, "exporter", [2]string{"otelcol_exporter_enqueue_failed_log_records_total", "otelcol_exporter_enqueue_failed_log_records"},
		"Number of log records failed to be added to the sending queue. [Alpha]", dto.MetricType_COUNTER},
	{OverviewSendFailures, "exporter", [2]string{"otelcol_exporter_send_failed_log_records_total", "otelcol_exporter_send_failed_log_records"},
		"Number of log records in failed attempts to send to destination. [Alpha]", dto.MetricType_COUNTER},
	{OverviewReceiverRefusals, "receiver", [2]string{"otelcol_receiver_refused_log_records_total", "otelcol_receiver_refused_log_records"},
		"Number of log records that could not be pushed into the pipeline. [Alpha]", dto.MetricType_COUNTER},
}

func (p overviewProfile) acceptsHelp(profile int, help string) bool {
	if p.kind == OverviewSendFailures && profile == 1 {
		return help == detailedSendFailureHelp
	}
	return help == p.help
}

func findingContextIdentity(f overviewFrame, p overviewProfile, m *dto.Metric) (string, bool) {
	labels := labelMap(m)
	for key, value := range f.targetLabels {
		if observed, ok := labels[key]; ok && observed != value {
			return "", false
		}
	}
	for _, role := range []string{"receiver", "processor", "exporter"} {
		if _, ok := labels[role]; ok && role != p.role {
			return "", false
		}
	}
	if scope, present := labels["otel_scope_name"]; present || f.profileIndex == 0 {
		const collector = "go.opentelemetry.io/collector/"
		if scope != collector+p.role+"/"+p.role+"helper" {
			return "", false
		}
	}
	if f.profileIndex == 1 && (p.kind == ExporterSent || p.kind == OverviewSendFailures) {
		for _, key := range []string{"server_address", "server_port", "url_path"} {
			if labels[key] == "" {
				return "", false
			}
		}
		if p.kind == OverviewSendFailures {
			permanent := labels["error_permanent"]
			if labels["error_type"] == "" || (permanent != "true" && permanent != "false") {
				return "", false
			}
		}
	}
	// Strip only dimensions whose meaning is known. A destination-bearing
	// series cannot match a component-wide series lacking destination labels.
	shared := make([]*dto.LabelPair, 0, len(m.Label))
	for _, label := range m.Label {
		key := label.GetName()
		if (p.kind == ExporterQueue && key == "data_type") ||
			(p.kind == OverviewSendFailures && f.profileIndex == 1 && (key == "error_type" || key == "error_permanent")) {
			continue
		}
		shared = append(shared, label)
	}
	return labelIdentity(shared)
}
