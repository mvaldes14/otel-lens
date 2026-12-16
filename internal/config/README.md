# Collector YAML input boundary (DO-951)

`audit --config` reads one local regular file (symlinks to regular files are
permitted), up to **1 MiB** including whitespace and comments. The reader
consumes at most one byte beyond the cap to detect overflow, even if the file
size changes. The syntax-tree limit is **64 levels**: root at depth 1, each
mapping key, value or sequence item one level deeper. Both caps are intentionally
above the synthetic examples and leave room for nested component settings.
They are OtelLens input policy, not limits of the Collector.

## Parser review

- [YAML organization Go YAML v3.0.6](https://github.com/yaml/go-yaml/tree/v3.0.6)
  is a maintained pure-Go successor to the legacy go-yaml module. Its pinned
  runtime module graph has no third-party transitive dependencies.
- The decoder can read into `yaml.Node` and return EOF separately. In node
  mode it preserves duplicates and aliases rather than checking or expanding
  them as ordinary Go unmarshalling would. OtelLens requires EOF after the
  first document and checks decoded string keys for duplicates in every map,
  including unknown settings. It never decodes into an expanding Go map.
- The upstream scanner independently caps indentation and flow nesting at
  10,000 while building the tree; the stricter 64-level OtelLens check is on
  the resulting syntax tree. Plain/quoted string keys are supported; non-string
  keys, anchors, aliases, merge keys and explicit tags other than `!!str` and
  `!include` are rejected. The parser does not apply YAML 1.1-style typed Go
  coercions to component identifiers.
- Upstream licenses are MIT for the ported libyaml files and Apache-2.0
  otherwise. See [THIRD_PARTY_NOTICES](../../THIRD_PARTY_NOTICES) and
  [LICENSE](../../LICENSE); distribute both with binaries. The Dockerfile
  includes both in the runtime image.

## Evidence, not validation

The parser extracts literal component declarations and ordered pipeline and
extension references. Unknown settings are retained privately without interpretation. Use `Document.CoverageGaps` with a
YAML path before evaluating a setting: an unresolved ancestor or descendant
makes the queried subtree incomplete. An unresolved mapping key or include
directive marks its containing mapping incomplete; unresolved reference items
keep their positions without supplying an ID.

Coverage recognizes scalars containing `${` (including escaped or unfinished
forms, conservatively), bare `file:`, `env:`, and `yaml:` provider forms, and
`!include`, `include:` and `$include:` directives. Ordinary HTTP(S) endpoint
strings are not inferred to be provider calls; wrapped HTTP(S) providers such
as `${https://example.invalid/config}` are unresolved. No custom distribution
semantics are assumed. Nothing is interpolated, opened as an included file or
fetched from the network.

## Active graph (DO-952)

`Document.ActiveGraph()` keeps pipeline IDs in YAML order, with their signal
prefix and each receiver, processor and exporter position. References share
one declaration per exact `(kind, ID)`; connectors can be referenced on either
side of a pipeline. The graph keeps unresolved slots, undeclared literal IDs,
and ambiguous connector/component matches distinct. Read wiring coverage on
both the pipeline and graph; matched references link to settings coverage on
the shared declarations. Missing settings evidence does not erase a literal ID.

Reference tracking covers pipeline lists, `service.extensions`, and the
[OTLP gRPC exporter `auth.authenticator` setting](https://opentelemetry.io/docs/collector/configuration/#authentication).
The authenticator is a configured reference, not proof that the extension is
started or compatible. `Unreferenced` means no observed match within this
scope, not unused. Unresolved or unmatched references limit even explicit
coverage; arbitrary component fields, storage references and distribution
wiring remain outside coverage. The graph does not assume defaults or execute
Collector validation.

## Negative reference coverage (CFG003)

All configurations can supply positive reference evidence. A negative claim
requires every explicit reference to bind and the entire document to fit this
reviewed upstream subset:

- `service.pipelines` for logs, metrics and traces, with only receiver,
  processor and exporter lists, plus `service.extensions`.
- [`otlp` receivers](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/receiver/otlpreceiver/config.go)
  with only gRPC/HTTP protocols and endpoint overrides;
  [`batch`](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/processor/batchprocessor/config.go)
  and [`memory_limiter`](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/internal/memorylimiter/config.go)
  processors with only the scalar sizing/timing fields in `reference_coverage.go`.
- OTLP exporters with only endpoints and the TLS fields below, plus
  `auth.authenticator` on `otlp`; [`health_check`](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.128.0/extension/healthcheckextension/config.go)
  extensions with only endpoint and path settings.

Custom components, connectors, unknown fields (including settings that can
reference storage or middleware), and unresolved or ambiguous edges prevent
negative claims. `pass` means a supported reference was observed, not that a
component is running. The allowlist is source-reviewed, not a declaration of
release compatibility or native Collector validation.

## OTLP TLS evidence (CFG004)

Only upstream `otlp` and `otlphttp` declarations project `tls.insecure` and
`tls.insecure_skip_verify` as literal booleans. Omission is distinct from
false; YAML strings and numbers are not coerced. A CA file or PEM is reduced
to presence only. Unresolved TLS wiring or settings make this evidence unknown.
Endpoint evidence is reduced to a scheme/target category; raw endpoints,
certificate material, and file paths are not retained in the projection.

Source spot check (not a Collector compatibility claim): v0.128.0
[`configtls`](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/config/configtls/configtls.go)
returns no custom TLS config for `insecure: true` without a CA. With that
result, [`configgrpc`](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/config/configgrpc/configgrpc.go)
still uses TLS for `https://`, and [`confighttp`](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/config/confighttp/confighttp.go)
leaves the HTTP transport's default TLS behavior in place. Do not equate
`insecure: true` with cleartext for every exporter and endpoint. In
[`otlphttp`](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/exporter/otlphttpexporter/factory.go),
a nonempty signal URL takes precedence over the base endpoint. Only
unambiguous HTTP(S) URLs and reviewed gRPC targets are evaluated; for gRPC,
the supported targets are literal `host:port` (including bracketed IPv6)
and lowercase `http://` or `https://` prefixes on those targets.

CFG004 flags explicit `insecure: true` when the supported gRPC target is
configured for cleartext, or `insecure_skip_verify: true` when TLS uses that
setting. An HTTP URL without TLS does not turn either TLS flag into a finding.
Missing flags do not imply security; unavailable transport evidence is
`unknown` when needed to interpret an explicit flag. Shared exporter evidence
is emitted once for a condition even if multiple pipeline references agree.

## OTLP sending queue evidence (CFG005)

Project only a literal `sending_queue.enabled` boolean on upstream-style
`otlp` and `otlphttp` exporters. Omission, wrong types, and unresolved queue
subtrees never select a default. Rules evaluate referenced exporters on logs,
metrics, and traces; this does not inspect queue data or a running instance.

Scope was checked against the [upstream exporter helper](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.128.0/exporter/exporterhelper/README.md#configuration)
and the core `otelcol` 0.128.0 Linux amd64 image
(`otel/opentelemetry-collector@sha256:13a12b7217ee658d7ca6574ee254bc9be3505cb1773e6a8132612741950101ed`).
Native `validate` accepted both OTLP exporters with explicit `true`, explicit
`false`, and omission, and rejected a mapping in place of the boolean. The
pinned image documents verification, not a runtime version requirement.

Fatal audit input errors are sanitized stderr-only messages (exit 2), also in
JSON mode. No settings, paths or parser diagnostics are printed. A successful parse supplies structural evidence for [static audit checks](../../README.md); it does not imply Collector validity.
