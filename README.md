# OtelLens (minimal rewrite)

Small, read-only CLI for sampling OpenTelemetry Collector Prometheus metrics. It reports observed receiver refusals, exporter failures, queue pressure, and process measurements; no configuration file or pipeline inference.

```sh
go install .
otel-lens --endpoint http://localhost:8888/metrics --duration 30s --interval 5s --timeout 10s
```

Defaults: 30s duration, 5s interval, 10s timeout. Findings are observational; absence of findings is not a Collector health claim. Queue warning/critical defaults are >80% and >95%; sustained operation means two consecutive valid samples (queue pressure evaluation remains intentionally simple in this first pass).

Example normal output:

```text
OTEL LENS  30s · 6 samples
No issues detected; measurements are observational, not a health check.
```

Example failing output:

```text
OTEL LENS                        30s · 6 samples

ISSUES
  WARN     otlp logs refused 120
  CRITICAL clickhouselogs logs queue reached 96%

RESOURCES
  CPU       116m avg     176m peak
  Memory    382 MiB      429 MiB peak

2 issues detected.
```

## Scope and comparison

This rewrite drops static configuration audit, pipeline correlation, inspect/diagnose JSON contracts, watch mode, histogram/batch analysis, budgets, detailed evidence and compatibility behavior. It starts from a small independent code path at repository root. Existing test fixtures and docs stay available as reference material.

## Size and dependencies

`origin/main`: 10,208 production Go LOC across existing commands and internal packages. Rewrite path: 386 production Go LOC across five files. Main `go.mod` has 5 direct and 3 indirect modules; root rewrite uses existing `github.com/prometheus/common` parser and adds no module dependency. The repository retains old implementation on this branch; rewrite is an independent root command, not a removal.

Deferred in this first pass: full throughput tables, per-signal processor attribution, sustained queue windows, accurate CPU interval summaries, and broader fixture-driven coverage. It is not yet feature-complete against the full proposed inventory. Existing main's config audit, pipeline correlation, JSON contracts, watch mode, histogram/batch analysis and budgets are intentionally not ported.
