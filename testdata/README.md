# Test fixtures

Synthetic YAML examples and sanitized Collector metric captures. Runtime captures came from isolated, pinned Collectors fed generated telemetry; no customer data, credentials, or real telemetry is included.

## Rewritten root CLI

- `runtime/snapshots/contrib-0.166.0/healthy-1.prom` is used by `scrape_test.go` for parser regression coverage.
- `runtime/processor-items/contrib-0.166.0-helper/1.prom` covers an alternate processor-label/metric shape in `scrape_test.go`.
- Keep sanitized healthy and controlled-failure capture pairs under `runtime/snapshots/`; they are useful for repeatable parser and report checks. These are not distribution-wide support claims.

## Legacy-only inputs pending retirement

- `audit.yaml`, `audit-transport.yaml`, `collector.yaml`, and `metrics.prom` support legacy config/audit/runtime tests. Their corresponding audit and diagnose goldens are likewise legacy-only.
- Other `runtime/` directories cover legacy batch observations/sizes, processor duration/items, receiver refusals, exporter failures, process budgets/identity, in-flight queues, fanout, watch, and inspect golden reports. Retain the sanitized capture sources during retirement review; remove generated goldens and synthetic configs only with their legacy test owners.
- `runtime/README.md` records capture provenance and controlled-validation boundaries. Update its older `inspect` wording when the legacy packages are removed; do not discard the underlying sanitized `.prom` evidence wholesale.
