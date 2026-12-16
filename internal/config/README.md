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
extension references without resolving them into a graph. Unknown settings are
retained privately without interpretation. Use `Document.CoverageGaps` with a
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

Fatal audit input errors are sanitized stderr-only messages (exit 2), also in
JSON mode. No settings, paths or parser diagnostics are printed. The audit
report, rule evaluation, and active graph are follow-up work; parse success
does not yet produce a success report and does not imply Collector validity.
