# OtelLens

Local, read-only diagnostics for OpenTelemetry Collector pipelines. `audit` checks static YAML evidence; `inspect` samples runtime metrics for exporter queue pressure, exporter failures, and receiver refusals. Audit does not start a Collector, resolve providers, contact endpoints, validate native Collector settings, or measure runtime behavior. `diagnose` is not implemented.

```sh
task check
.build/otellens audit --config testdata/collector.yaml
.build/otellens audit --config testdata/audit.yaml --format json --fail-on info
.build/otellens inspect --endpoint http://127.0.0.1:8888/metrics --format json --fail-on warning
```

## Runtime inspect

`inspect` reads one HTTP(S) endpoint using Prometheus text 0.0.4. Defaults: 30s collection window, 5s cadence, 10s timeout per attempt, verified TLS, and no redirects. See [sampler bounds](internal/metrics/README.md).

RUN001 warns at **≥80% observed occupancy across ≥5s** of consecutive valid observations at unchanged positive capacity. Missing observations, skipped slots, ambiguous joins, and capacity changes break the window. This is sampled evidence, not proof of continuous saturation, data loss, or pipeline latency. If a target cannot establish a window, its outcome is unknown rather than healthy.

Current mapping is intentionally narrow: `otlphttp` logs queue gauges matching the upstream contrib **0.144.0** or **0.166.0** [fixtures](testdata/runtime/README.md). A single observed contrib `target_info` identity and tested release select a candidate profile; the pair must also match gauge types, HELP unit descriptions and version-specific labels. Metadata isn't attestation. `--collector-version` is optional corroboration only; a conflicting claim or missing, ambiguous, or unsupported mapping yields unknown. Units are reported generically as queue units; the endpoint doesn't establish the configured sizer. Evidence is only attributed to a redacted exporter ordinal, never a pipeline.

RUN002 warns on exporter enqueue failures, RUN003 on failed send attempts, and RUN004 on receiver refusals. Each warns on a positive log-record counter delta between adjacent valid scrape slots with positive elapsed time. The mapping is limited to the same upstream contrib releases, the fixture-backed OTLP/HTTP exporter and receiver profiles, and their declared counter types, HELP, and labels. An absent series is unknown, not zero. A reset, incompatible sample, or missing slot breaks the interval; later adjacent valid samples can recover. Failed attempts and refusals are independent observations, not end-to-end loss or config causality.

Inspect JSON v1 is separate from audit JSON v1. It reports the observed window, sanitized collection gap counts, version provenance, RUN001 outcome and policy, and per-exporter observations and gaps. `counter_rules` adds independently evaluated series with rule-local ordinals (not join keys across rules), gap reasons, and the largest valid delta and its interval per series. Destination, error and component labels remain internal; deltas are never added across series or intervals. Exit **0** on completion, including unknown coverage; **1** only if `--fail-on` matches a finding; **2** on invalid input or no usable samples, with sanitized stderr and empty stdout.

## Static audit

Each `audit` run evaluates CFG001–CFG005. Exporter and reference checks run alongside the memory-limiter rules.

For logs, metrics, and traces pipelines, CFG001 and CFG002 evaluate the ordered processor references in `service.pipelines` against local declarations. Limiter names such as `memory_limiter/edge` count only when referenced by the pipeline. Other signals and incomplete processor wiring are `unknown`. Limiter settings, runtime activation, and memory budgets are not evaluated.

| Rule | Advisory (`info`) | When no limiter is present |
| --- | --- | --- |
| `CFG001` | No `memory_limiter` in a pipeline's processor list. | `finding` |
| `CFG002` | First `memory_limiter` appears after another processor. | `not_applicable` |

Both rules follow the [upstream recommendation](https://github.com/open-telemetry/opentelemetry-collector/tree/main/processor/memorylimiterprocessor#best-practices) to put `memory_limiter` first. Neither finding establishes telemetry loss or a memory problem. A shared limiter's position is evaluated separately in each pipeline.

- **CFG003 (`info`): unreferenced declaration.** Reports a finding only in a [reviewed configuration subset](internal/config/README.md#negative-reference-coverage-cfg003) with complete reference coverage. A matched service pipeline, service extension, or supported configured authenticator reference counts as observed. For unreferenced declarations outside that subset, reports `unknown`, not `unused`.
- **CFG004 (`warning`): explicit insecure OTLP exporter setting.** Distinguishes cleartext gRPC due to `tls.insecure` from disabled certificate verification on a TLS connection. Accounts for endpoint selection, CA overrides, and OTLP/HTTP signal-specific URL overrides. An `http://` OTLP/HTTP URL alone is not flagged by this TLS-flag check. Unsupported or unresolved effective settings remain `unknown`. This check does not connect to the exporter.
- **CFG005 (`info`): explicit sending queue disable.** On upstream-style `otlp` and `otlphttp` exporters active in logs, metrics, or traces, literal `sending_queue.enabled: false` is advisory and literal `true` passes the check. Omitted, malformed, unresolved, and unsupported settings remain `unknown`. No Collector version flag is needed; this is a YAML check, not a claim about the running queue, delivery, or durability.

Reports use redacted pipeline labels (`traces#1`, `other#1`, etc.) and component labels (`exporter#1`, `processor#2`, etc.). Ordinals are one-based within each signal or component kind, in lexicographic order of the original YAML IDs. No raw IDs, paths to local files, or settings are printed. The `shared` section holds inventory checks and exporter evidence that applies to more than one pipeline. Overall coverage counts rules once: a finding takes precedence over unknown, then pass, then not applicable. Unknown targets remain visible even when another target yields a finding. JSON `schema_version: 1` covers static audit only; no runtime report contract is implied.

Exit status is **0** for a completed audit unless **1** is triggered by a finding at or above the supplied `--fail-on info|warning|critical` threshold. Unknown coverage does not trigger the gate. Fatal input errors exit **2**, with a sanitized diagnostic on stderr and no stdout report in either format. See [input policy](internal/config/README.md) for supported YAML and limits.
