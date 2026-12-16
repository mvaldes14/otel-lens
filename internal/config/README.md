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

Fatal audit input errors are sanitized stderr-only messages (exit 2), also in
JSON mode. No settings, paths or parser diagnostics are printed. Audit rule
evaluation and reporting are follow-up work; parse or graph success does not
yet produce a success report or imply Collector validity.
