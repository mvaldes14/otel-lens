package config

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// ComponentKind is the declaration namespace, not a pipeline role. A
// connector can appear in both the receiver and exporter roles.
type ComponentKind string

const (
	Receiver  ComponentKind = "receivers"
	Processor ComponentKind = "processors"
	Exporter  ComponentKind = "exporters"
	Connector ComponentKind = "connectors"
	Extension ComponentKind = "extensions"
)

// Component is one literal declaration, shared by all references to it.
// SettingsGaps concern its settings, not whether the ID was declared.
type Component struct {
	Kind                ComponentKind
	ID                  string
	SettingsGaps        []Gap
	ExtensionReferences []Reference // supported explicit settings; does not activate extensions
	ClientTLS           *ClientTLS  // allowlisted OTLP client settings only
	SendingQueueEnabled LiteralBool // literal OTLP sending_queue.enabled only; never a default
}

type ReferenceStatus string

const (
	ReferenceMatched    ReferenceStatus = "matched"
	ReferenceUndeclared ReferenceStatus = "undeclared"
	ReferenceUnresolved ReferenceStatus = "unresolved"
	ReferenceAmbiguous  ReferenceStatus = "ambiguous"
)

// Reference represents one list position. ID is empty only for an opaque
// item. Target is the unique literal match, if any. A target can coexist
// with unresolved declaration coverage and never implies Collector validity.
type Reference struct {
	ID     string
	Status ReferenceStatus
	Target *Component
}

// ActivePipeline represents a literal entry in service.pipelines. Its lists
// preserve source order, including repeated and unresolved positions. Wiring
// coverage also depends on Graph.PipelineInventoryGaps and reference statuses;
// settings coverage for a matched reference is on its shared Target.
type ActivePipeline struct {
	ID, Signal                       string
	Receivers, Processors, Exporters []Reference
	WiringGaps                       []Gap
	ProcessorListGaps                []Gap // unresolved wiring affecting the processors list
	ExporterListGaps                 []Gap // unresolved wiring affecting the exporters list
}

type ReferenceScope string

const (
	ExplicitReferencesOnly    ReferenceScope = "supported explicit references only"
	PartialExplicitReferences ReferenceScope = "incomplete supported explicit references"
)

// Graph is internal structural evidence. Treat its slices and shared targets
// as read-only; IDs are untrusted and this is not a report schema.
type Graph struct {
	Pipelines             []ActivePipeline
	Components            []*Component // fixed kind order; source order within each kind
	ServiceExtensions     []Reference
	PipelineInventoryGaps []Gap
	ServiceExtensionGaps  []Gap
	DeclarationGaps       map[ComponentKind][]Gap
	ReferenceScope        ReferenceScope // never certifies arbitrary reference semantics
	UnusedCoverage        bool           // true only for a supported, fully bound subset

	// Unreferenced means no match was observed in supported explicit wiring.
	// It must not be interpreted as unused: coverage never includes arbitrary
	// component settings or distribution-specific wiring.
	Unreferenced []*Component
}

// ActiveGraph indexes direct service wiring and narrowly supported explicit
// extension references. It never infers additional edges from settings.
func (d *Document) ActiveGraph() Graph {
	g := Graph{DeclarationGaps: make(map[ComponentKind][]Gap), ReferenceScope: ExplicitReferencesOnly}
	sections := []struct {
		kind ComponentKind
		ids  []string
	}{
		{Receiver, d.Receivers}, {Processor, d.Processors}, {Exporter, d.Exporters},
		{Connector, d.Connectors}, {Extension, d.Extensions},
	}
	type key struct {
		kind ComponentKind
		id   string
	}
	definitions := make(map[key]*Component)
	for _, section := range sections {
		for _, id := range section.ids {
			c := &Component{Kind: section.kind, ID: id}
			definitions[key{section.kind, id}] = c
			g.Components = append(g.Components, c)
		}
	}

	pipelineGaps := make(map[string][]Gap)
	processorListGaps := make(map[string][]Gap)
	exporterListGaps := make(map[string][]Gap)
	tlsGaps := make(map[*Component]bool)
	queueGaps := make(map[*Component]bool)
	endpointGaps := make(map[*Component]map[string]bool)
	for _, gap := range d.gaps {
		path := gap.path
		switch {
		case len(path) == 0:
			g.PipelineInventoryGaps = append(g.PipelineInventoryGaps, gap.Gap)
			g.ServiceExtensionGaps = append(g.ServiceExtensionGaps, gap.Gap)
			for _, section := range sections {
				g.DeclarationGaps[section.kind] = append(g.DeclarationGaps[section.kind], gap.Gap)
			}
		case path[0] == "service":
			switch {
			case len(path) == 1:
				g.PipelineInventoryGaps = append(g.PipelineInventoryGaps, gap.Gap)
				g.ServiceExtensionGaps = append(g.ServiceExtensionGaps, gap.Gap)
			case path[1] == "extensions":
				g.ServiceExtensionGaps = append(g.ServiceExtensionGaps, gap.Gap)
			case path[1] == "pipelines" && len(path) == 2:
				g.PipelineInventoryGaps = append(g.PipelineInventoryGaps, gap.Gap)
			case path[1] == "pipelines":
				pipelineGaps[path[2]] = append(pipelineGaps[path[2]], gap.Gap)
				if len(path) == 3 || path[3] == "processors" {
					processorListGaps[path[2]] = append(processorListGaps[path[2]], gap.Gap)
				}
				if len(path) == 3 || path[3] == "exporters" {
					exporterListGaps[path[2]] = append(exporterListGaps[path[2]], gap.Gap)
				}
			}
		default:
			kind := ComponentKind(path[0])
			if len(path) == 1 {
				switch kind {
				case Receiver, Processor, Exporter, Connector, Extension:
					g.DeclarationGaps[kind] = append(g.DeclarationGaps[kind], gap.Gap)
				}
			} else if c := definitions[key{kind, path[1]}]; c != nil {
				c.SettingsGaps = append(c.SettingsGaps, gap.Gap)
				if kind == Exporter {
					field := ""
					if len(path) > 2 {
						field = path[2]
					}
					switch field {
					case "", "tls":
						tlsGaps[c] = true
					}
					switch field {
					case "", "sending_queue":
						queueGaps[c] = true
					}
					switch field {
					case "", "endpoint", "traces_endpoint", "metrics_endpoint", "logs_endpoint":
						if endpointGaps[c] == nil {
							endpointGaps[c] = make(map[string]bool)
						}
						endpointGaps[c][field] = true
					}
				}
			}
		}
	}

	if len(g.PipelineInventoryGaps)+len(g.ServiceExtensionGaps)+len(g.DeclarationGaps)+len(pipelineGaps) > 0 {
		g.ReferenceScope = PartialExplicitReferences
	}
	observed := make(map[*Component]bool)
	bind := func(ids []string, kind ComponentKind) []Reference {
		if ids == nil {
			return nil
		}
		refs := make([]Reference, len(ids))
		for i, id := range ids {
			ref := &refs[i]
			ref.ID = id
			if id == "" {
				ref.Status = ReferenceUnresolved
				g.ReferenceScope = PartialExplicitReferences
				continue
			}
			c := definitions[key{kind, id}]
			var connector *Component
			incomplete := len(g.DeclarationGaps[kind]) > 0
			if kind == Receiver || kind == Exporter {
				connector = definitions[key{Connector, id}]
				incomplete = incomplete || len(g.DeclarationGaps[Connector]) > 0
			}
			if c != nil {
				observed[c] = true
			}
			if connector != nil {
				observed[connector] = true
			}
			switch {
			case c != nil && connector != nil:
				ref.Status = ReferenceAmbiguous
			case incomplete:
				ref.Status = ReferenceUnresolved
				ref.Target = c
				if ref.Target == nil {
					ref.Target = connector
				}
			case c != nil:
				ref.Status, ref.Target = ReferenceMatched, c
			case connector != nil:
				ref.Status, ref.Target = ReferenceMatched, connector
			default:
				ref.Status = ReferenceUndeclared
			}
			if ref.Status != ReferenceMatched {
				g.ReferenceScope = PartialExplicitReferences
			}
		}
		return refs
	}

	for _, p := range d.Pipelines {
		signal, _, _ := strings.Cut(p.ID, "/")
		g.Pipelines = append(g.Pipelines, ActivePipeline{
			ID: p.ID, Signal: signal,
			Receivers: bind(p.Receivers, Receiver), Processors: bind(p.Processors, Processor),
			Exporters: bind(p.Exporters, Exporter), WiringGaps: pipelineGaps[p.ID],
			ProcessorListGaps: processorListGaps[p.ID], ExporterListGaps: exporterListGaps[p.ID],
		})
	}
	g.ServiceExtensions = bind(d.ServiceExtensions, Extension)
	if exporters := literalField(d.root, "exporters"); exporters != nil {
		_ = fields(exporters, func(id string, settings *yaml.Node) error {
			componentType, _, _ := strings.Cut(id, "/")
			c := definitions[key{Exporter, id}]
			if componentType == "otlp" || componentType == "otlphttp" {
				uncertainDecl := len(g.DeclarationGaps[Exporter]) != 0
				c.ClientTLS = projectClientTLS(settings, tlsGaps[c] || uncertainDecl)
				c.SendingQueueEnabled = projectSendingQueueEnabled(settings, queueGaps[c] || uncertainDecl)
				if !uncertainDecl && !endpointGaps[c][""] {
					c.ClientTLS.projectEndpoints(settings, componentType == "otlp", endpointGaps[c])
				}
			}
			if componentType != "otlp" {
				return nil
			}
			// Only OTLP gRPC auth references are supported. A configured
			// reference is evidence even on an inactive exporter.
			auth := literalField(settings, "auth")
			var authenticator *yaml.Node
			if auth != nil && (opaque(auth) || (auth.Kind != yaml.MappingNode && auth.Tag != "!!null")) {
				authenticator = auth
			} else {
				authenticator = literalField(auth, "authenticator")
			}
			if authenticator == nil {
				return nil
			}
			switch {
			case opaque(authenticator):
				c.ExtensionReferences = bind([]string{""}, Extension)
			case authenticator != auth && authenticator.Kind == yaml.ScalarNode && authenticator.Tag == "!!str" && authenticator.Value != "":
				c.ExtensionReferences = bind([]string{authenticator.Value}, Extension)
			default:
				c.ExtensionReferences = bind([]string{""}, Extension)
				c.SettingsGaps = append(c.SettingsGaps, Gap{authenticator.Line, authenticator.Column, "unsupported authenticator setting"})
			}
			return nil
		})
	}
	for _, c := range g.Components {
		if !observed[c] {
			g.Unreferenced = append(g.Unreferenced, c)
		}
	}
	g.UnusedCoverage = g.ReferenceScope == ExplicitReferencesOnly && d.boundedReferenceScope()
	return g
}

func literalField(n *yaml.Node, name string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode || opaque(n) {
		return nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == name {
			return n.Content[i+1]
		}
	}
	return nil
}
