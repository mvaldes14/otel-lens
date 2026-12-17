# Test fixtures

Fixtures use synthetic inputs only. Static examples are hand-written; runtime captures come from isolated, digest-pinned Collectors fed generated logs. No employer/customer data, secrets, or real telemetry is included.

- `collector.yaml`: two active pipelines share a receiver, processors, and exporter. Intended for future parser/graph tests of ordering, pipeline membership, and shared-component attribution. It is not yet validated against a pinned Collector image.
- `audit.yaml`: mixed CFG001/CFG002 outcomes, shared limiter positions, literal or omitted OTLP queue flags (CFG005), and synthetic sensitive names and values. `audit.golden.text` and `audit.golden.json` pin output and coverage without exposing those strings.
- `audit-transport.yaml`: unused declarations, gRPC/TLS findings, shared HTTP exporter evidence, a signal URL override, and synthetic sensitive IDs, URLs and CA data. Its text/JSON goldens cover findings without exposing these values.
- `metrics.prom`: one illustrative exporter queue gauge/capacity and enqueue-failure counter. Intended as a starting point for future exposition parser and identity tests; a single untimestamped snapshot cannot establish rates or pipeline-specific runtime findings. Family names, labels, units, and semantics require verification against pinned Collector releases before runtime checks use them.

- [`runtime/`](runtime/README.md): timestamped healthy and controlled-failure metrics from upstream contrib 0.144.0 and 0.166.0, with digest provenance, reproduction, and RUN001–RUN004 evidence inventory. These are not runtime support claims; `inspect` is not implemented yet.
