package rules

import (
	"strings"

	"github.com/mvaldes14/otel-lens/internal/config"
)

func queueOutcome(c *config.Component, signal string) Result {
	r := Result{Rule: SendingQueueDisabled, ComponentKind: c.Kind, ComponentID: c.ID,
		ConfigPath: "exporters.*.sending_queue.enabled", Outcome: Unknown}
	typ, _, _ := strings.Cut(c.ID, "/")
	if (typ != "otlp" && typ != "otlphttp") || (signal != "logs" && signal != "metrics" && signal != "traces") {
		r.Reason = "exporter or signal is outside the supported sending queue check"
		return r
	}
	switch c.SendingQueueEnabled {
	case config.BoolFalse:
		r.Outcome, r.Reason = Finding, "sending_queue.enabled is explicitly false in YAML"
	case config.BoolTrue:
		r.Outcome, r.Reason = Pass, "sending_queue.enabled is explicitly true in YAML"
	case config.BoolOmitted:
		r.Reason = "sending_queue.enabled is omitted; default not evaluated"
	default:
		r.Reason = "sending_queue.enabled is malformed or unresolved"
	}
	return r
}
