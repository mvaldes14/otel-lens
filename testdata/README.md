# Test data

`runtime/` contains sanitized Prometheus exposition captures and manifests retained as parser/regression inputs and provenance records. Captures originate from isolated, pinned Collector runs; instance identifiers are replaced with `fixture-instance`. No live credentials or cluster identifiers are included.

The rewrite tests use `runtime/snapshots/contrib-0.166.0/healthy-1.prom` and selected processor-item captures. Other retained captures remain reference evidence, not a runtime compatibility allowlist. See [`runtime/README.md`](runtime/README.md) for capture boundaries and inventory.
