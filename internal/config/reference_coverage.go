package config

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// boundedReferenceScope recognizes only a small upstream configuration subset
// where every possible component reference is an edge already modeled by the
// graph. Extra settings, even on known components, invalidate negative claims.
func (d *Document) boundedReferenceScope() bool {
	if len(d.gaps) != 0 || !onlyFields(d.root, "receivers", "processors", "exporters", "extensions", "service") {
		return false
	}
	if service := literalField(d.root, "service"); service != nil {
		if !onlyFields(service, "extensions", "pipelines") {
			return false
		}
		if pipelines := literalField(service, "pipelines"); pipelines != nil {
			for i := 0; i < len(pipelines.Content); i += 2 {
				signal, _, _ := strings.Cut(pipelines.Content[i].Value, "/")
				if (signal != "logs" && signal != "metrics" && signal != "traces") ||
					!onlyFields(pipelines.Content[i+1], "receivers", "processors", "exporters") {
					return false
				}
			}
		}
	}
	for _, kind := range []ComponentKind{Receiver, Processor, Exporter, Extension} {
		if section := literalField(d.root, string(kind)); section != nil {
			for i := 0; i < len(section.Content); i += 2 {
				typ, _, _ := strings.Cut(section.Content[i].Value, "/")
				if !knownReferenceShape(kind, typ, section.Content[i+1]) {
					return false
				}
			}
		}
	}
	return true
}

func knownReferenceShape(kind ComponentKind, typ string, n *yaml.Node) bool {
	// The structural parser accepts null component settings as an empty block.
	if n.Tag == "!!null" {
		n = &yaml.Node{Kind: yaml.MappingNode}
	}
	switch {
	case kind == Receiver && typ == "otlp":
		if !onlyFields(n, "protocols") {
			return false
		}
		if protocols := literalField(n, "protocols"); protocols != nil {
			if !onlyFields(protocols, "grpc", "http") {
				return false
			}
			for i := 1; i < len(protocols.Content); i += 2 {
				if !onlyScalars(protocols.Content[i], "endpoint") {
					return false
				}
			}
		}
		return true
	case kind == Processor && typ == "batch":
		return onlyScalars(n, "timeout", "send_batch_size", "send_batch_max_size", "metadata_cardinality_limit")
	case kind == Processor && typ == "memory_limiter":
		return onlyScalars(n, "check_interval", "limit_mib", "spike_limit_mib", "limit_percentage", "spike_limit_percentage")
	case kind == Exporter && (typ == "otlp" || typ == "otlphttp"):
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i].Value, n.Content[i+1]
			switch k {
			case "tls":
				if !onlyScalars(v, "insecure", "insecure_skip_verify", "ca_file", "ca_pem") {
					return false
				}
			case "auth":
				if typ != "otlp" || !onlyScalars(v, "authenticator") {
					return false
				}
			case "endpoint", "traces_endpoint", "metrics_endpoint", "logs_endpoint":
				if v.Kind != yaml.ScalarNode || (k != "endpoint" && typ != "otlphttp") {
					return false
				}
			default:
				return false
			}
		}
		return true
	case kind == Extension && typ == "health_check":
		return onlyScalars(n, "endpoint", "path")
	default:
		return false
	}
}

func onlyFields(n *yaml.Node, allowed ...string) bool {
	if n == nil || n.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i < len(n.Content); i += 2 {
		if !slices.Contains(allowed, n.Content[i].Value) {
			return false
		}
	}
	return true
}

func onlyScalars(n *yaml.Node, allowed ...string) bool {
	if !onlyFields(n, allowed...) {
		return false
	}
	for i := 1; i < len(n.Content); i += 2 {
		if n.Content[i].Kind != yaml.ScalarNode {
			return false
		}
	}
	return true
}
