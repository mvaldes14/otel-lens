package rules

import (
	"strings"

	"github.com/mvaldes14/otel-lens/internal/config"
)

func queueOutcome(c *config.Component, signal string) Result {
	r := Result{Rule: SendingQueueDisabled, ComponentKind: c.Kind, ComponentID: c.ID,
		ConfigPath: "exporters.*.sending_queue.enabled", Outcome: Unknown}
	typ, _, _ := strings.Cut(c.ID, "/")
	if typ != "otlp" && typ != "otlphttp" {
		r.Reason = "exporter type is outside the supported sending queue check"
		return r
	}
	switch signal {
	case "logs", "metrics", "traces":
	default:
		r.Reason = "signal is outside the supported sending queue check"
		return r
	}
	switch c.SendingQueue {
	case config.QueueDisabled:
		r.Outcome, r.Reason = Finding, "sending_queue.enabled is explicitly false in YAML"
	case config.QueueEnabled:
		r.Outcome, r.Reason = Pass, "sending_queue.enabled is explicitly true in YAML"
	case config.QueueOmitted:
		r.Reason = "sending_queue.enabled is omitted; default not evaluated"
	case config.QueueUnresolved:
		r.Reason = "sending_queue.enabled cannot be determined because queue configuration is unresolved"
	default:
		r.Reason = "expected a sending_queue mapping and a literal boolean for enabled"
	}
	return r
}
