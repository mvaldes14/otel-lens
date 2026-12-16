package rules

import (
	"strings"
	"testing"
)

func TestSendingQueueLiteralScope(t *testing.T) {
	for _, tt := range []struct {
		name, exporter, signal, settings string
		want                             Outcome
		reason                           string
	}{
		{"disabled gRPC", "otlp/named", "logs", `sending_queue: {enabled: false}`, Finding, "explicitly false"},
		{"disabled HTTP", "otlphttp", "metrics", `sending_queue: {enabled: false}`, Finding, "explicitly false"},
		{"enabled", "otlphttp", "traces", `sending_queue: {enabled: true}`, Pass, "explicitly true"},
		{"omitted block", "otlp", "traces", `endpoint: localhost:4317`, Unknown, "omitted; default not evaluated"},
		{"omitted flag", "otlp", "traces", `sending_queue: {queue_size: 100}`, Unknown, "omitted; default not evaluated"},
		{"quoted bool", "otlp", "traces", `sending_queue: {enabled: 'false'}`, Unknown, "literal boolean"},
		{"integer", "otlp", "traces", `sending_queue: {enabled: 0}`, Unknown, "literal boolean"},
		{"null flag", "otlp", "traces", `sending_queue: {enabled: null}`, Unknown, "literal boolean"},
		{"null block", "otlp", "traces", `sending_queue: null`, Unknown, "expected a sending_queue mapping"},
		{"provider flag", "otlp", "traces", `sending_queue: {enabled: '${env:QUEUE}'}`, Unknown, "configuration is unresolved"},
		{"provider block", "otlp", "traces", `sending_queue: '${file:private}'`, Unknown, "configuration is unresolved"},
		{"indeterminate override", "otlp", "traces", `sending_queue: {enabled: false, include: queue.yaml}`, Unknown, "configuration is unresolved"},
		{"other unresolved settings", "otlp", "traces", `sending_queue: {enabled: false}, headers: {Authorization: '${env:TOKEN}'}`, Finding, "explicitly false"},
		{"other signal", "otlp", "profiles", `sending_queue: {enabled: false}`, Unknown, "signal is outside"},
		{"other exporter", "debug", "logs", `sending_queue: {enabled: false}`, Unknown, "exporter type is outside"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := graphFor(t, "exporters: {"+tt.exporter+": {"+tt.settings+"}}\nservice: {pipelines: {"+tt.signal+": {exporters: ["+tt.exporter+"]}}}")
			got := evaluateExporters(g, SendingQueueDisabled, queueOutcome)
			if len(got) != 1 || got[0].Outcome != tt.want || got[0].PipelineID != tt.signal ||
				got[0].ComponentID != tt.exporter || got[0].ConfigPath != "exporters.*.sending_queue.enabled" ||
				!strings.Contains(got[0].Reason, tt.reason) {
				t.Fatalf("got %+v, want one %s result on %s with reason containing %q", got, tt.want, tt.signal, tt.reason)
			}
		})
	}
}

func TestSendingQueueSharedAndUnresolvedWiring(t *testing.T) {
	got := evaluateExporters(graphFor(t, `
exporters:
  otlp/shared: {sending_queue: {enabled: false}}
  otlp/inactive: {sending_queue: {enabled: false}}
service:
  pipelines:
    logs: {exporters: [otlp/shared, otlp/shared]}
    metrics: {exporters: [otlp/shared]}
    traces: {exporters: ['${env:EXPORTER}']}
`), SendingQueueDisabled, queueOutcome)
	if len(got) != 2 || got[0].Outcome != Finding || got[0].PipelineID != "" || got[0].ComponentID != "otlp/shared" ||
		got[1].Outcome != Unknown || got[1].PipelineID != "traces" || got[1].ComponentID != "" {
		t.Fatalf("expected shared finding and unattributed wiring gap only: %+v", got)
	}
}

func TestSendingQueueNoActiveExporters(t *testing.T) {
	got := evaluateExporters(graphFor(t, `exporters: {otlp/inactive: {sending_queue: {enabled: false}}}`), SendingQueueDisabled, queueOutcome)
	if len(got) != 1 || got[0].Outcome != NotApplicable {
		t.Fatalf("inactive declarations must not produce queue findings: %+v", got)
	}
}
