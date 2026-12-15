# Foundation fixtures

Both fixtures are hand-written synthetic data; neither comes from a customer, employer, or a running Collector. They contain no credentials or real telemetry. They are **not** a claim that a Collector release supports these configuration settings or metric names/labels.

- `collector.yaml`: two active pipelines share a receiver, processors, and exporter. Intended for future parser/graph tests of ordering, pipeline membership, and shared-component attribution. It is not yet validated against a pinned Collector image.
- `metrics.prom`: one illustrative exporter queue gauge/capacity and enqueue-failure counter. Intended as a starting point for future exposition parser and identity tests; a single untimestamped snapshot cannot establish rates or pipeline-specific runtime findings. Family names, labels, units, and semantics require verification against pinned Collector releases before runtime checks use them.

M0 does not parse these files. Later milestones should replace or augment them with version-labelled, pinned-container fixtures and positive/unknown/boundary cases.
