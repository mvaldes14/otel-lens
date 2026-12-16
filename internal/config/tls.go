package config

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// LiteralBool distinguishes an omitted setting from an explicit false or an
// uninspectable value. The zero value is omitted; it never implies a default.
type LiteralBool uint8

const (
	BoolOmitted LiteralBool = iota
	BoolFalse
	BoolTrue
	BoolUnknown
)

// ClientTLS is structural evidence for the upstream OTLP client settings.
// CAPresent indicates whether a nonempty CA file or PEM string is configured;
// the path and PEM never leave the parser. This does not check their validity.
type ClientTLS struct {
	Insecure, SkipVerify, CAPresent LiteralBool
	grpc                            bool
	endpoint, traces, metrics, logs EndpointHint
}

// EndpointHint is a literal URL scheme (or a gRPC host:port target with no
// scheme). It describes input syntax, not the transport actually selected.
type EndpointHint uint8

const (
	EndpointUnknown EndpointHint = iota
	EndpointPlain
	EndpointHTTPS
)

func (c *ClientTLS) EndpointFor(signal string) EndpointHint {
	if c.grpc {
		return c.endpoint
	}
	switch signal {
	case "traces":
		return c.traces
	case "metrics":
		return c.metrics
	case "logs":
		return c.logs
	default:
		return EndpointUnknown
	}
}

func (c *ClientTLS) projectEndpoints(settings *yaml.Node, grpc bool, gaps map[string]bool) {
	c.grpc = grpc
	if !gaps["endpoint"] {
		c.endpoint = endpointHint(literalField(settings, "endpoint"), grpc)
	}
	if grpc {
		return
	}
	for _, field := range []struct {
		key string
		dst *EndpointHint
	}{{"traces_endpoint", &c.traces}, {"metrics_endpoint", &c.metrics}, {"logs_endpoint", &c.logs}} {
		if gaps[field.key] {
			continue
		}
		n := literalField(settings, field.key)
		if n == nil || (n.Tag == "!!str" && n.Value == "") {
			*field.dst = c.endpoint
		} else {
			*field.dst = endpointHint(n, false)
		}
	}
}

func endpointHint(n *yaml.Node, grpc bool) EndpointHint {
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag != "!!str" || opaque(n) {
		return EndpointUnknown
	}
	raw := n.Value
	if grpc {
		https := strings.HasPrefix(raw, "https://")
		authority := strings.TrimPrefix(raw, "http://")
		if https {
			authority = strings.TrimPrefix(raw, "https://")
		}
		host, port, err := net.SplitHostPort(authority)
		if err != nil || host == "" || strings.ContainsAny(host, "/@?# \t\r\n") {
			return EndpointUnknown
		}
		if p, err := strconv.ParseUint(port, 10, 16); err != nil || p == 0 {
			return EndpointUnknown
		}
		if https {
			return EndpointHTTPS
		}
		return EndpointPlain
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return EndpointUnknown
	}
	switch u.Scheme {
	case "http":
		return EndpointPlain
	case "https":
		return EndpointHTTPS
	default:
		return EndpointUnknown
	}
}

func projectClientTLS(settings *yaml.Node, unresolvedTLS bool) *ClientTLS {
	unknown := ClientTLS{Insecure: BoolUnknown, SkipVerify: BoolUnknown, CAPresent: BoolUnknown}
	if unresolvedTLS {
		return &unknown
	}
	tls := literalField(settings, "tls")
	if tls == nil {
		return &ClientTLS{}
	}
	if tls.Kind != yaml.MappingNode || opaque(tls) {
		return &unknown
	}
	return &ClientTLS{
		Insecure:   literalBool(literalField(tls, "insecure")),
		SkipVerify: literalBool(literalField(tls, "insecure_skip_verify")),
		CAPresent:  caPresent(literalField(tls, "ca_file"), literalField(tls, "ca_pem")),
	}
}

func literalBool(n *yaml.Node) LiteralBool {
	if n == nil {
		return BoolOmitted
	}
	var value bool
	if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" || n.Decode(&value) != nil {
		return BoolUnknown
	}
	if value {
		return BoolTrue
	}
	return BoolFalse
}

func caPresent(nodes ...*yaml.Node) LiteralBool {
	present := BoolFalse
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.Kind != yaml.ScalarNode || n.Tag != "!!str" || opaque(n) {
			present = BoolUnknown
			continue
		}
		if n.Value != "" {
			return BoolTrue
		}
	}
	return present
}
