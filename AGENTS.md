# Project guidance

OtelLens is a read-only Go CLI that samples one OpenTelemetry Collector Prometheus endpoint. Keep `cmd/otellens` as a thin entrypoint and the current application in the single `internal/otellens` package. Add internal package boundaries only when a distinct responsibility needs one; avoid extra dependencies absent explicit need.

## Runtime evidence

- Do not require configuration or fixture membership at runtime.
- Determine compatibility from observed metric semantics, type, units, and required labels; version is provenance only.
- Preserve missing vs zero, reset intervals, scrape gaps, and identity scope. Missing evidence degrades only affected measurements.
- Separate available measurements from diagnostic confidence. Never claim health from exit 0, missing metrics, or no finding.
- Do not infer pipeline identity, processor trouble from ingress/egress differences, or root cause/end-to-end loss without evidence.
- Collection is read-only. Never inject failures into live Collectors.
- Keep output deterministic and redacted; do not emit credentials, scrape bodies, or sensitive labels.

## Development

- Go project: executable entrypoint in `cmd/otellens`; application implementation and tests in `internal/otellens`.
- Embedded report template lives in `internal/otellens/templates/report.tmpl`.
- Build with `go build -o .build/otellens ./cmd/otellens`.
- Run `gofmt` on changed Go files.
- Standard verification: `task check` (format, vet, tests, build, CLI help smoke test).
- Runtime fixtures and sanitized capture provenance are documented in `testdata/runtime/README.md`.
