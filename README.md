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

### Default terminal report

`inspect` opens with findings, the measured evidence, and what to check next. It then shows exporter queues and in-flight requests, accepted/sent throughput by signal, process resources, and coverage. The header shows elapsed time between the first and last usable scrapes, not the requested collection duration. `—` means unavailable; `0` means observed zero. A `*` flags older evidence when a newer compatible measurement was unavailable. Multiple throughput series are listed separately, not summed or paired. The failure columns count log records over the corresponding queue interval, not failed requests or final loss. Counter findings keep rule-local series labels rather than guessing a link to an exporter row.

This layout is for standalone `inspect` text only. Exit status, `audit`, and `diagnose` are unchanged.

### Operational overview

No Collector config required. The overview shows independent receiver accepted and exporter sent rates for logs, metrics, and traces in `log_records/s`, `metric_points/s`, and `spans/s`, respectively. It also shows matched exporter queue size, capacity, occupancy, and change in occupancy for each signal with compatible `data_type` labels. Process resource measurements are **instance-scoped only**. Each rate uses the latest valid adjacent scrape pair with the same family spelling and complete series labels, divided by actual elapsed capture time. RSS and queue size/capacity are point-in-time observations. Queue change reports percentage points and signed **net** queue units/s between adjacent samples ending at the displayed point, with matching labels and unchanged positive capacity. Negative means the queue shrank, not gross drain throughput. `queue_units` does not identify the configured sizer. Time to full is conditional on growth continuing: it requires at least three consecutive rising samples and is shown only when the estimated remaining time is no longer than that rising window. It is omitted when the trend is interrupted or stale, the queue is flat or already full, or observed instance metadata is ambiguous or conflicting.

In-flight requests for logs, metrics, and traces come from a separate exporter gauge that includes retry backoff. The pinned 0.166.0 captures expose this gauge; it was absent in the 0.144.0 probes. Each compatible series is a point-in-time request count, reported independently of queues and other series. Missing or incompatible gauges stay unknown, not zero. Standalone inspect JSON retains the logs `exporter_in_flight` group and adds `exporter_in_flight_metrics` and `exporter_in_flight_traces` with the same structure.

For logs queues, the overview pairs the displayed queue trend with observed enqueue-failure and failed-send deltas only for the same unambiguous exporter, compatible shared labels, and the exact same scrape interval. Counters remain separate (both count log records); missing or unjoinable evidence is unknown, not zero. Timing does not establish causation.

Process measurements include sampled CPU, resident memory (RSS), current allocated Go heap, Go heap allocation rate, and uptime. CPU keeps the latest adjacent-interval rate and adds an elapsed-time-weighted average plus the highest interval-average rate in the latest contiguous valid run. Peak sampled CPU is not an instantaneous peak. RSS growth is the signed net change over the contiguous run ending at the reported RSS point. Heap allocation rate is the increase in cumulative allocated bytes per second, not retained heap growth or processor-specific consumption. Uptime and current allocated heap are point-in-time readings. Text uses IEC byte units, human-readable uptime, and millicores below one core; JSON keeps base units and exact window timestamps.

The overview matches vetted family spellings, declared types, compatible HELP, units, and role/signal labels. Cosmetic HELP changes (case, whitespace, terminal periods, and known stability tags) and the known singular/plural spelling of exporter sent records do not block a measurement. Missing HELP or a different description of what is measured still leaves it unknown. Receiver and exporter identities come from the emitted component labels, not the transport or an inferred pipeline. The [pinned 0.144.0 and 0.166.0 fixtures](testdata/runtime/README.md) are regression evidence, not release/distribution filters or support claims. Distribution, version metadata, and `--collector-version` cannot enable or disable a metric mapping. A changed observed instance ID or decreasing compatible process uptime breaks an interval. Without usable instance metadata, intervals assume the endpoint kept serving the same source and report that continuity is unverified; a load-balanced endpoint can hide source changes. No instance ID is inferred.

Missing families or counterparts, resets, changed labels/capacity, and failed or skipped scrapes leave gaps. An older valid observation can still be shown with its UTC interval/timestamp and a gap for newer evidence. Missing evidence is not zero. Request/batch/wire size and direct processing duration are not measured in this report: verify the metric's precise boundary, units, component identity, and interval before interpreting it. HTTP body sizes and durations are not log payload size or component-stage timing. Signals beyond logs, metrics, and traces, processor operation, and resource limits/headroom remain unknown. Receiver and exporter rates are not subtracted or joined and do not establish a pipeline, delivery, loss, or health.

Component IDs are redacted by default. Use `inspect --show-component-names` to reveal only validated receiver/exporter IDs in text. IDs outside a bounded ASCII allowlist stay redacted. Review opted-in output before sharing because valid-looking IDs may still contain sensitive names. The flag is rejected with `--format json` before collection. Standalone inspect JSON adds one redacted `operational_overview` field; overview ordinals are display labels, not join keys or links to legacy rules. `audit` and `diagnose` do not include the overview.

### Existing runtime checks

RUN001 warns at **≥80% observed occupancy across ≥5s** of consecutive valid observations at unchanged positive capacity. Missing observations, skipped slots, ambiguous joins, and capacity changes break the window. This is sampled evidence, not proof of continuous saturation, data loss, or pipeline latency. If a target cannot establish a window, its outcome is unknown rather than healthy.

Overview and RUN001 use the same queue pairs. Matching requires a syntactically valid exporter component ID, explicit signal, compatible gauge type and HELP, and complete matching series labels, not a known exporter type. RUN001 remains scoped to logs. Queue series can include extra labels; they are retained for identity, not emitted. Runtime metadata and `--collector-version` are provenance, not attestation or a blanket release gate. Missing, ambiguous, incompatible, or unsupported mappings yield unknown. Units are reported generically as queue units; the endpoint doesn't establish the configured sizer. Evidence is only attributed to a redacted exporter ordinal, never a pipeline. The pinned contrib **0.144.0** and **0.166.0** [fixtures](testdata/runtime/README.md) remain regression evidence, not a distro-wide support claim.

RUN002 warns on exporter enqueue failures, RUN003 on failed send attempts, and RUN004 on receiver refusals. Each warns on a positive log-record counter delta between adjacent valid scrape slots with positive elapsed time. Known aliases with and without `_total` require declared counter type, compatible HELP, and valid exporter labels or the verified OTLP/HTTP receiver label profile; this is not a claim of support for every Collector distribution. An absent series is unknown, not zero. A reset, changed family spelling, incompatible sample, or missing slot breaks the interval; later adjacent valid samples can recover. Failed attempts and refusals are independent observations, not end-to-end loss or config causality.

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
