# Foundation fixtures

Fixtures are hand-written synthetic data; none comes from a customer, employer, or a running Collector. They contain no credentials or real telemetry. They are **not** a claim that a Collector release supports these configuration settings or metric names/labels.

- `collector.yaml`: two active pipelines share a receiver, processors, and exporter. Intended for future parser/graph tests of ordering, pipeline membership, and shared-component attribution. It is not yet validated against a pinned Collector image.
- `audit.yaml`: mixed CFG001/CFG002 outcomes, shared limiter positions, literal or omitted OTLP queue flags (CFG005), and synthetic sensitive names and values. `audit.golden.text` and `audit.golden.json` pin output and coverage without exposing those strings.
- `audit-transport.yaml`: unused declarations, gRPC/TLS findings, shared HTTP exporter evidence, a signal URL override, and synthetic sensitive IDs, URLs and CA data. Its text/JSON goldens cover findings without exposing these values.
- `metrics.prom`: one illustrative exporter queue gauge/capacity and enqueue-failure counter. Intended as a starting point for future exposition parser and identity tests; a single untimestamped snapshot cannot establish rates or pipeline-specific runtime findings. Family names, labels, units, and semantics require verification against pinned Collector releases before runtime checks use them.

M1 uses `collector.yaml` as a structural parser fixture. `metrics.prom` is not read by the CLI yet. Later milestones should add version-labelled, pinned-container fixtures and rule-specific positive, unknown, and boundary cases.
