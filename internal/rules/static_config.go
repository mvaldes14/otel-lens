package rules

import (
	"strings"

	"github.com/mvaldes14/otel-lens/internal/config"
)

func StaticAudit(g config.Graph) []Result {
	results := MemoryLimiter(g)
	results = append(results, unusedComponents(g)...)
	results = append(results, exporterTLS(g)...)
	return append(results, evaluateExporters(g, SendingQueueDisabled, queueOutcome)...)
}

func unusedComponents(g config.Graph) []Result {
	used := make(map[*config.Component]bool)
	observe := func(refs []config.Reference) {
		for _, ref := range refs {
			if ref.Status == config.ReferenceMatched && ref.Target != nil {
				used[ref.Target] = true
			}
		}
	}
	for _, p := range g.Pipelines {
		observe(p.Receivers)
		observe(p.Processors)
		observe(p.Exporters)
	}
	observe(g.ServiceExtensions)
	for _, c := range g.Components {
		observe(c.ExtensionReferences)
	}

	if len(g.Components) == 0 {
		if !g.UnusedCoverage {
			return []Result{{Rule: UnusedComponent, Outcome: Unknown, Reason: "component inventory or reference coverage is incomplete"}}
		}
		return []Result{{Rule: UnusedComponent, Outcome: NotApplicable, Reason: "no component declarations"}}
	}
	results := make([]Result, 0, len(g.Components))
	for _, c := range g.Components {
		r := Result{Rule: UnusedComponent, ComponentID: c.ID, ComponentKind: c.Kind}
		switch c.Kind {
		case config.Receiver, config.Processor, config.Exporter, config.Connector, config.Extension:
			r.ConfigPath = string(c.Kind) + ".*"
		}
		switch {
		case used[c]:
			r.Outcome, r.Reason = Pass, "a supported explicit reference was observed"
		case g.UnusedCoverage:
			r.Outcome, r.Reason = Finding, "no reference was found in the supported configuration subset"
		default:
			r.Outcome, r.Reason = Unknown, "cannot establish absence of references outside the supported subset"
		}
		results = append(results, r)
	}
	return results
}

func exporterTLS(g config.Graph) []Result {
	return evaluateExporters(g, InsecureExporterTLS, tlsOutcome)
}

func evaluateExporters(g config.Graph, rule ID, evaluate func(*config.Component, string) Result) []Result {
	var results []Result
	// One exporter and one observed condition are one item of evidence, even
	// if several pipeline references reach it. Distinct signal overrides can
	// still produce different outcomes for the same exporter.
	seen := make(map[Result]int)
	if len(g.PipelineInventoryGaps) != 0 {
		results = append(results, Result{Rule: rule, Outcome: Unknown, Reason: "active exporter inventory is unresolved"})
	}
	for _, p := range g.Pipelines {
		uncertain := len(g.PipelineInventoryGaps) != 0 || len(p.ExporterListGaps) != 0
		if !uncertain {
			for _, ref := range p.Exporters {
				if ref.Status != config.ReferenceMatched || ref.Target == nil {
					uncertain = true
					continue
				}
				c := ref.Target
				if c.Kind != config.Exporter {
					continue // connectors are not network exporters in this check
				}
				r := evaluate(c, p.Signal)
				if i, exists := seen[r]; exists {
					if results[i].PipelineID != p.ID {
						results[i].PipelineID = ""
					}
				} else {
					seen[r] = len(results)
					withTarget := r
					withTarget.PipelineID = p.ID
					results = append(results, withTarget)
				}
			}
		}
		if uncertain {
			results = append(results, Result{Rule: rule, PipelineID: p.ID, Outcome: Unknown,
				ConfigPath: "service.pipelines.*.exporters", Reason: "an exporter reference or its wiring is unresolved"})
		}
	}
	if len(results) == 0 {
		results = append(results, Result{Rule: rule, Outcome: NotApplicable, Reason: "no active exporter references"})
	}
	return results
}

func tlsOutcome(c *config.Component, signal string) Result {
	r := Result{Rule: InsecureExporterTLS, ComponentKind: c.Kind, ComponentID: c.ID, ConfigPath: "exporters.*.tls"}
	set := func(o Outcome, reason string) Result {
		r.Outcome, r.Reason = o, reason
		return r
	}
	tls := c.ClientTLS
	if tls == nil || (signal != "logs" && signal != "metrics" && signal != "traces") {
		return set(Unknown, "exporter or signal TLS semantics are outside the supported subset")
	}
	if tls.Insecure == config.BoolUnknown || tls.SkipVerify == config.BoolUnknown {
		return set(Unknown, "TLS flags are malformed or unresolved")
	}
	if tls.Insecure == config.BoolOmitted && tls.SkipVerify == config.BoolOmitted {
		return set(NotApplicable, "neither insecure TLS flag is explicitly configured")
	}
	if tls.Insecure != config.BoolTrue && tls.SkipVerify != config.BoolTrue {
		return set(Pass, "neither inspected flag requests weaker TLS")
	}
	endpoint := tls.EndpointFor(signal)
	if endpoint == config.EndpointUnknown {
		return set(Unknown, "effective endpoint scheme or gRPC target is unresolved or unsupported")
	}
	typ, _, _ := strings.Cut(c.ID, "/")
	if typ == "otlphttp" && endpoint == config.EndpointPlain {
		return set(NotApplicable, "HTTP URL selects plaintext independently of these TLS flags")
	}
	if tls.Insecure == config.BoolTrue && tls.CAPresent == config.BoolUnknown {
		return set(Unknown, "CA configuration may change how the insecure flag is applied")
	}
	if tls.Insecure == config.BoolTrue && tls.CAPresent == config.BoolFalse {
		if typ == "otlp" && endpoint == config.EndpointPlain {
			r.ConfigPath += ".insecure"
			return set(Finding, "insecure is true without a custom CA and this gRPC target does not force TLS")
		}
		return set(Pass, "HTTPS retains default verification when no custom TLS configuration is loaded")
	}
	if tls.SkipVerify == config.BoolTrue {
		r.ConfigPath += ".insecure_skip_verify"
		return set(Finding, "insecure_skip_verify is true for the selected TLS transport")
	}
	return set(Pass, "a custom CA keeps TLS configured and verification is not explicitly skipped")
}
