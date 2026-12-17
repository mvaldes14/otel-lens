// Package rules evaluates Collector configuration evidence without validating
// Collector settings or inferring runtime behavior.
package rules

import (
	"strings"

	"github.com/mvaldes14/otel-lens/internal/config"
)

type Outcome string

const (
	Pass          Outcome = "pass"
	Finding       Outcome = "finding"
	Unknown       Outcome = "unknown"
	NotApplicable Outcome = "not_applicable"
)

type ID string

const (
	MissingMemoryLimiter ID = "CFG001"
	MemoryLimiterOrder   ID = "CFG002"
	UnusedComponent      ID = "CFG003"
	InsecureExporterTLS  ID = "CFG004"
	SendingQueueDisabled ID = "CFG005"
)

type Info struct {
	Title, Severity, Impact, Recommendation, Reference string
}

func (id ID) Info() Info {
	const reference = "https://github.com/open-telemetry/opentelemetry-collector/tree/main/processor/memorylimiterprocessor#best-practices"
	switch id {
	case MissingMemoryLimiter:
		return Info{"Missing memory limiter", "info", "Pipeline has no configured memory limiter to apply backpressure under memory pressure.", "Consider adding a memory_limiter as the first processor and sizing it for the Collector's memory budget.", reference}
	case MemoryLimiterOrder:
		return Info{"Memory limiter ordering", "info", "Earlier processors can consume resources before the memory limiter applies backpressure.", "Consider moving the first memory_limiter to the start of the processor list.", reference}
	case UnusedComponent:
		return Info{"Unreferenced component", "info", "No reference to the declaration was found in the supported configuration subset.", "Review whether the unreferenced declaration can be removed.", "https://opentelemetry.io/docs/collector/configuration/#service"}
	case InsecureExporterTLS:
		return Info{"Insecure exporter transport", "warning", "The configured transport can expose telemetry or fail to authenticate the destination.", "Use TLS with server verification and the intended trust roots.", "https://opentelemetry.io/docs/collector/configuration/#tls-configuration-for-exporters-client-side"}
	case SendingQueueDisabled:
		return Info{"Sending queue explicitly disabled", "info", "Disabling the sending queue can reduce buffering during downstream slowdowns; configuration does not show delivery loss.", "Review buffering, latency, and resource requirements before enabling the sending queue.", "https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/exporter/exporterhelper/README.md#configuration"}
	case MixedQueueEnqueueID:
		return Info{"Queue pressure with enqueue failures", "warning", "Exporter queue pressure overlapped with increasing enqueue failures; this correlation does not establish root cause or permanent telemetry loss.", "Investigate exporter queueing and downstream responsiveness alongside Collector errors.", "https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/exporter/exporterhelper/README.md#sending-queue"}
	default:
		return Info{}
	}
}

// Result is a value snapshot of one rule on one target. PipelineID is an
// untrusted structural identifier, not safe to print. Empty means inventory
// scope. Position is the observed one-based position, or zero if unobserved.
// ComponentID is also untrusted. Reason and ConfigPath are rule-owned text,
// never config strings or settings. ConfigPath is an allowlisted wildcard path.
type Result struct {
	Rule          ID
	PipelineID    string
	ComponentID   string
	ComponentKind config.ComponentKind
	Outcome       Outcome
	Position      int
	Reason        string
	ConfigPath    string
}

// MemoryLimiter checks structural presence and position, not limiter settings.
// These advisories apply to traces, metrics and logs. Other signals are unknown
// until reviewed. A declaration alone does not activate a limiter.
func MemoryLimiter(g config.Graph) []Result {
	results := make([]Result, 0, 2*len(g.Pipelines)+2)
	appendPair := func(pipeline string, outcome Outcome, reason string) {
		results = append(results,
			Result{Rule: MissingMemoryLimiter, PipelineID: pipeline, Outcome: outcome, Reason: reason},
			Result{Rule: MemoryLimiterOrder, PipelineID: pipeline, Outcome: outcome, Reason: reason},
		)
	}
	if len(g.PipelineInventoryGaps) != 0 {
		appendPair("", Unknown, "active pipeline inventory is unresolved")
	} else if len(g.Pipelines) == 0 {
		appendPair("", NotApplicable, "no active pipelines")
	}
	for _, p := range g.Pipelines {
		switch p.Signal {
		case "traces", "metrics", "logs":
		default:
			appendPair(p.ID, Unknown, "memory limiter applicability is unverified for this signal")
			continue
		}
		if len(g.PipelineInventoryGaps) != 0 || len(p.ProcessorListGaps) != 0 {
			appendPair(p.ID, Unknown, "processor wiring is unresolved")
			continue
		}
		position, complete := firstLimiter(p.Processors)
		if !complete {
			appendPair(p.ID, Unknown, "a processor reference is unresolved or lacks a matching declaration")
			continue
		}
		if position == 0 {
			results = append(results,
				Result{Rule: MissingMemoryLimiter, PipelineID: p.ID, Outcome: Finding, Reason: "no memory_limiter in the processor list"},
				Result{Rule: MemoryLimiterOrder, PipelineID: p.ID, Outcome: NotApplicable, Reason: "no memory_limiter to order"},
			)
			continue
		}
		order := Result{Rule: MemoryLimiterOrder, PipelineID: p.ID, Outcome: Pass, Position: position, Reason: "first processor is a memory_limiter"}
		if position > 1 {
			order.Outcome = Finding
			order.Reason = "another processor precedes the first memory_limiter"
		}
		results = append(results,
			Result{Rule: MissingMemoryLimiter, PipelineID: p.ID, Outcome: Pass, Position: position, Reason: "processor list contains a memory_limiter"},
			order,
		)
	}
	return results
}

func firstLimiter(refs []config.Reference) (position int, complete bool) {
	for i, ref := range refs {
		if ref.Status != config.ReferenceMatched {
			return 0, false
		}
		kind, _, _ := strings.Cut(ref.ID, "/")
		if position == 0 && kind == "memory_limiter" {
			position = i + 1
		}
	}
	return position, true
}
