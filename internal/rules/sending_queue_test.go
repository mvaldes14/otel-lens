package rules

import "testing"

func TestSendingQueueLiteralScope(t *testing.T) {
	for _, tt := range []struct {
		name, exporter, signal, settings string
		want                             Outcome
	}{
		{"disabled gRPC", "otlp/named", "logs", `sending_queue: {enabled: false}`, Finding},
		{"disabled HTTP", "otlphttp", "metrics", `sending_queue: {enabled: false}`, Finding},
		{"enabled", "otlphttp", "traces", `sending_queue: {enabled: true}`, Pass},
		{"omitted block", "otlp", "traces", `endpoint: localhost:4317`, Unknown},
		{"omitted flag", "otlp", "traces", `sending_queue: {queue_size: 100}`, Unknown},
		{"quoted bool", "otlp", "traces", `sending_queue: {enabled: 'false'}`, Unknown},
		{"integer", "otlp", "traces", `sending_queue: {enabled: 0}`, Unknown},
		{"null flag", "otlp", "traces", `sending_queue: {enabled: null}`, Unknown},
		{"null block", "otlp", "traces", `sending_queue: null`, Unknown},
		{"provider flag", "otlp", "traces", `sending_queue: {enabled: '${env:QUEUE}'}`, Unknown},
		{"provider block", "otlp", "traces", `sending_queue: '${file:private}'`, Unknown},
		{"indeterminate override", "otlp", "traces", `sending_queue: {enabled: false, include: queue.yaml}`, Unknown},
		{"other unresolved settings", "otlp", "traces", `sending_queue: {enabled: false}, headers: {Authorization: '${env:TOKEN}'}`, Finding},
		{"other signal", "otlp", "profiles", `sending_queue: {enabled: false}`, Unknown},
		{"other exporter", "debug", "logs", `sending_queue: {enabled: false}`, Unknown},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := graphFor(t, "exporters: {"+tt.exporter+": {"+tt.settings+"}}\nservice: {pipelines: {"+tt.signal+": {exporters: ["+tt.exporter+"]}}}")
			got := evaluateExporters(g, SendingQueueDisabled, queueOutcome)
			if len(got) != 1 || got[0].Outcome != tt.want || got[0].PipelineID != tt.signal ||
				got[0].ComponentID != tt.exporter || got[0].ConfigPath != "exporters.*.sending_queue.enabled" {
				t.Fatalf("got %+v, want one %s result on %s", got, tt.want, tt.signal)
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
