# OtelLens

Local, read-only diagnostics for OpenTelemetry Collector pipelines. `audit` checks static YAML evidence; `inspect` gives a config-free snapshot of sampled operations and checks for exporter queue pressure, exporter failures, and receiver refusals. `diagnose` combines both sources and evaluates MIX001 when queue pressure and enqueue failures overlap. Config/runtime binding is currently unverified, so runtime evidence is never attributed to config pipelines. Audit does not start a Collector, resolve providers, validate native Collector settings, or measure runtime behavior.

```sh
task check
.build/otellens audit --config testdata/collector.yaml
.build/otellens audit --config testdata/audit.yaml --format json --fail-on info
.build/otellens inspect --endpoint http://127.0.0.1:8888/metrics --format json --fail-on warning
.build/otellens diagnose --config testdata/collector.yaml --endpoint http://127.0.0.1:8888/metrics --format json --fail-on warning
```

## Runtime inspect

`inspect` reads one HTTP(S) endpoint using Prometheus text 0.0.4. Defaults: 30s collection window, 5s cadence, 10s timeout per attempt, verified TLS, and no redirects. See [sampler bounds](internal/metrics/README.md).

### Operational overview

No Collector config required. The overview shows separate receiver accepted-log and exporter sent-log rates in `log_records/s`; matched exporter logs queue size, capacity, occupancy, and change in occupancy; and process CPU in cores and RSS in bytes at **instance scope only**. Each rate uses the latest valid adjacent scrape pair for its complete series identity, divided by actual elapsed capture time. RSS and queue size/capacity are point-in-time observations. Queue change is in percentage points between adjacent samples ending at the displayed point, with matching labels and unchanged positive capacity. `queue_units` does not identify the configured sizer.

Missing families or counterparts, resets, changed identity/capacity, and failed or skipped scrapes can leave gaps. An older valid observation can still be displayed with its UTC interval/timestamp and a gap for newer evidence. Missing evidence is not zero. The overview requires matching observed contrib source metadata **and** the applicable metric profile from the pinned [0.144.0 and 0.166.0 fixtures](testdata/runtime/README.md); neither metadata nor `--collector-version` attests to the source binary, and the flag cannot enable a mapping. Other distributions, other signals, processor operation, and direct stage latency are not assessed by this overview. No quota, limit, or headroom is measured. Receiver and exporter rates do not establish a pipeline, delivery, loss, or health.

Component IDs are redacted by default. Use `inspect --show-component-names` to reveal only validated receiver/exporter IDs in text. IDs outside a bounded ASCII allowlist stay redacted. Review opted-in output before sharing because valid-looking IDs may still contain sensitive names. The flag is rejected with `--format json` before collection. Standalone inspect JSON adds one redacted `operational_overview` field; overview ordinals are display labels, not join keys or links to legacy rules. `audit` and `diagnose` do not include the overview.

### Operational findings

Standalone `inspect` adds component-localized findings to text and to `operational_overview.findings` in JSON. It reuses RUN001–RUN004 conditions but requires matching observed pinned Contrib source and metric profiles. This projection covers logs for `otlphttp` exporters and OTLP receivers on HTTP; compatibility evidence comes from the pinned fixtures, not every Collector with those version strings. Findings show UTC capture windows, units, metric evidence, remaining gaps, and a next investigation:

| Rule | Measured condition | Next investigation |
| --- | --- | --- |
| RUN001 | Exporter queue occupancy ≥80% at consecutive usable observations spanning ≥5s, at unchanged positive capacity. | Check queue drain and downstream responsiveness. |
| RUN002 | Exporter enqueue-failure log-record counter increased across one valid adjacent interval. | Check enqueue errors, queue admission, and downstream drain. |
| RUN003 | Exporter failed-send-attempt log-record counter increased across one valid adjacent interval. | Check exporter errors, retry outcomes, and downstream connectivity or rejections. Retries may succeed. |
| RUN004 | OTLP/HTTP receiver refused-log-record counter increased across one valid adjacent interval. | Check receiver errors and limits, upstream retries, and downstream backpressure. |

Counter findings show the largest valid delta **per complete series**, not a sum over the window or across series. Related queue and throughput observations are independent context, attached only to the same valid adjacent capture interval and a compatible private identity. For example, a destination-specific sent rate does not attach to component-wide enqueue failures without a matching identity. Coverage distinguishes observed zero change from an absent or unverified series. `issue_observed` can coexist with partial coverage; without a supported finding the overview reports `insufficient_evidence` for broader operation. Processor-stage bottlenecks and memory pressure remain unknown; RSS is instance consumption only, not a budget or pressure measure. None of these findings establishes cause, final delivery, permanent loss, or pipeline membership.

The existing inspect rules are unchanged and remain the only input to `inspect --fail-on`. Operational findings use separate, stricter evidence and can differ from the legacy rule projection. MIX001 remains `diagnose`-only.

### Existing runtime checks

RUN001 warns at **≥80% observed occupancy across ≥5s** of consecutive valid observations at unchanged positive capacity. Missing observations, skipped slots, ambiguous joins, and capacity changes break the window. This is sampled evidence, not proof of continuous saturation, data loss, or pipeline latency. If a target cannot establish a window, its outcome is unknown rather than healthy.

Queue mapping accepts known `otlphttp` and `clickhouse` exporter identities when gauge type, HELP, compatible size/capacity pair, and complete series labels match. Queue series can include extra labels; they are retained for identity, not emitted. Runtime metadata and `--collector-version` are provenance, not attestation or a blanket release gate. Missing, ambiguous, incompatible, or unsupported mappings yield unknown. Units are reported generically as queue units; the endpoint doesn't establish the configured sizer. Evidence is only attributed to a redacted exporter ordinal, never a pipeline. The pinned contrib **0.144.0** and **0.166.0** [fixtures](testdata/runtime/README.md) remain regression evidence, not a distro-wide support claim.

RUN002 warns on exporter enqueue failures, RUN003 on failed send attempts, and RUN004 on receiver refusals. Each warns on a positive log-record counter delta between adjacent valid scrape slots with positive elapsed time. Known aliases with and without `_total` require declared counter type, compatible HELP, and supported OTLP/HTTP exporter or receiver labels; this is not a claim of support for every Collector distribution. An absent series is unknown, not zero. A reset, incompatible sample, or missing slot breaks the interval; later adjacent valid samples can recover. Failed attempts and refusals are independent observations, not end-to-end loss or config causality.

Inspect JSON v1 is separate from audit JSON v1. It reports the observed window, sanitized collection gap counts, version provenance, RUN001 outcome and policy, and per-exporter observations and gaps. `counter_rules` adds independently evaluated series with rule-local ordinals (not join keys across rules), gap reasons, and the largest valid delta and its interval per series. Destination, error and component labels remain internal; deltas are never added across series or intervals.

`diagnose` JSON v1 wraps unchanged audit and inspect reports with explicit binding provenance and `mixed_rules`. MIX001 warns only when a sustained RUN001 queue-pressure window overlaps a positive RUN002 enqueue-failure interval for the same unambiguous logs exporter. It does not establish root cause or permanent telemetry loss. Missing, ambiguous, incompatible, or non-overlapping evidence stays unknown. `diagnose` retains the original runtime rule projection without the standalone `inspect` overview. Exit **0** on completion, including unknown coverage; **1** only if `--fail-on` matches a finding; **2** on invalid input or no usable samples, with sanitized stderr and empty stdout.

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
