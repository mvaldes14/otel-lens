# Sanitized runtime captures

Prometheus text captures are preserved with their `manifest.json` provenance. They were collected from isolated, digest-pinned Collector images; generated instance IDs are replaced with `fixture-instance`. Captures are evidence and test inputs, not a distribution support matrix or runtime eligibility list. OtelLens evaluates observed metric semantics, types, units, and labels.

Capture groups retained:

- `snapshots/`: Contrib 0.144.0 and 0.166.0 healthy and controlled-failure logs scrapes.
- `signals/`: metrics and traces receiver/exporter excerpts.
- `exporter-failures/`, `receiver-refusals/`: isolated signal failure/refusal observations.
- `processor-items/`, `batch-observations/`, `batch-sizes/`, `processor-duration/`: processor-related observations.
- `in-flight/`, `process-identity/`: request and resource-identity examples.

Synthetic configurations, capture harnesses, legacy report goldens, and projections were removed with the legacy implementation. Retained `.prom` files preserve original exposition and label shapes except documented instance sanitization in their manifests. Values are historical captures, not assertions about current releases or live deployments.
