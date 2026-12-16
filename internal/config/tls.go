package config

import "go.yaml.in/yaml/v3"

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
}

func projectClientTLS(settings *yaml.Node, unresolvedTLS bool) *ClientTLS {
	unknown := ClientTLS{BoolUnknown, BoolUnknown, BoolUnknown}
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
