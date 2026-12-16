# OtelLens

Local, read-only diagnostics for OpenTelemetry Collector pipelines. `audit` checks static YAML evidence; `inspect` and `diagnose` are not implemented. Audit does not start a Collector, resolve providers, contact endpoints, validate native Collector settings, or measure runtime behavior.

```sh
task check
.build/otellens audit --config testdata/collector.yaml
.build/otellens audit --config testdata/audit.yaml --format json --fail-on info
```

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
