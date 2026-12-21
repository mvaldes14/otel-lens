# Project guidance

OtelLens is a read-only Go CLI that samples one OpenTelemetry Collector Prometheus endpoint. Root package is the complete product; keep implementation in root and avoid extra packages/dependencies absent explicit need.

## Runtime evidence

- Do not require configuration or fixture membership at runtime.
- Determine compatibility from observed metric semantics, type, units, and required labels; version is provenance only.
- Preserve missing vs zero, reset intervals, scrape gaps, and identity scope. Missing evidence degrades only affected measurements.
- Separate available measurements from diagnostic confidence. Never claim health from exit 0, missing metrics, or no finding.
- Do not infer pipeline identity, processor trouble from ingress/egress differences, or root cause/end-to-end loss without evidence.
- Collection is read-only. Never inject failures into live Collectors.
- Keep output deterministic and redacted; do not emit credentials, scrape bodies, or sensitive labels.

## Development

- Go project, single package at repository root.
- Run `gofmt` on changed Go files.
- Standard verification: `task check` (format, vet, tests, build, CLI help smoke test).
- Runtime fixtures and sanitized capture provenance are documented in `testdata/runtime/README.md`.
