# Runtime metrics fixtures (DO-959)

> Historical evidence and test-input index for the preserved legacy `internal/` CLI. These long-form `inspect`/`diagnose` projections are not emitted by root `otel-lens`. Root parser tests currently reuse selected sanitized captures; retirement inventory is in [`docs/legacy-retirement.md`](../../docs/legacy-retirement.md).

Prometheus text 0.0.4 snapshots from two upstream contrib releases on Linux amd64, generated with one synthetic logs pipeline and the same OTLP/HTTP fixture config. These are observations from pinned images, not a Collector compatibility matrix or evidence for other signals, readers, queue sizers, or distributions.

| Release | Pinned image digest | Snapshots and provenance |
|---|---|---|
| contrib `0.144.0` | `sha256:ab6a64aa05a6730ee9198ababe0bed0222b07afe3f5d77e58ad3ab4af6d13569` | [manifest](snapshots/contrib-0.144.0/manifest.json) |
| contrib `0.166.0` | `sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118` | [manifest](snapshots/contrib-0.166.0/manifest.json) |

## Legacy inspect terminal projection (DO-989)

The [default no-findings](inspect-terminal-healthy.golden.text), [partial finding](inspect-terminal-partial.golden.text), and [grouped findings](operational-overview.golden.text) text fixtures are the concise summary projection; the verbose goldens retain the full evidence view. They use the same pinned snapshots (synthetic gap and counter changes for the partial case). The [80-column verbose](inspect-terminal-healthy-verbose-80.golden.text) and [120-column verbose](inspect-terminal-partial-verbose-120.golden.text) examples show exact measurement windows and scoped coverage detail. Report tests also exercise 42-column and redirected layouts, with separate coverage for observed zero rates, below-threshold growth, and long opt-in names. Existing JSON fixtures are unchanged.

## Reproduce

Requires Docker with Linux amd64 image execution and Python 3 for the fixture verifier. From the repository root:

```sh
python3 testdata/runtime/verify.py
output=$(mktemp -d)
bash testdata/runtime/capture.sh "$output/snapshots"
python3 testdata/runtime/verify.py "$output/snapshots"
```

`capture.sh` refuses to overwrite an existing output directory. It pulls the pinned Collector and companion Python images, checks the image's `--version` and `validate`, and starts the Collector with `--network none`. The companion shares its loopback namespace; no ports are published or cluster targets contacted. It drives about 20 single-record OTLP/HTTP requests per second with generated logs. First the sink accepts requests; then it delays each response by 750 ms and returns HTTP 400 while one consumer drains a four-request queue. Retry is disabled to make permanent send failures visible along with queue saturation. Each phase yields two scrapes about five seconds apart. `manifest.json` records UTC and monotonic elapsed capture times and harness HTTP counts. Counts and timing may vary on replay; verify the expected shapes and transitions, not byte equality.

Scrapes preserve actual exposition, including `# HELP`/`# TYPE` and label sets, but replace the Collector instance identifier with `fixture-instance`. Addresses and paths are synthetic loopback values. No live config, payloads, version claims from live hosts, or identifiers from a real cluster are present. The harness's 128 KiB safety cap is not an OtelLens sampler decision.

## Controlled validation

See [controlled validation](controlled-validation.md) for isolated scenarios measured by the legacy `inspect` CLI, their limits, and complete redacted stdout.

## Metric inventory

Names below are prefixed with `otelcol_`. For the three counter rows, append `_total` in 0.144.0 but not in these 0.166.0 snapshots. Both declare `counter`. `target_info` is a separate gauge; `service_version` matched the digest-pinned image's CLI in both captures. Version metadata is evidence, not a sufficient mapping key: a live upstream instance of the same 0.166.0 release emitted `_total`, and a live SigNoz instance reported `dev`. Verify observed names, types, units, and identity before interpreting aliases.

| Rule | Observed family / type | Units and identity evidence | Healthy → controlled failure |
|---|---|---|---|
| RUN001 | `exporter_queue_size`, `exporter_queue_capacity` / gauges | HELP describes batches; fixture explicitly uses `sizer: requests` with one record per request. Both gauges expose one compatible `(exporter, data_type)` pair on one endpoint. Do not extrapolate units to other sizers. | Both releases: `0 / 4` in healthy captures, `4 / 4` at both failure observations. |
| RUN002 | `exporter_enqueue_failed_log_records` / counter | Log records; fixture exporter label. No pipeline label. | Absent in both healthy captures on both releases. `33 → 125` over the saved failure interval on both. |
| RUN003 | `exporter_send_failed_log_records` / counter | Log records in failed attempts; exporter label. 0.166.0 adds `error_type`, `error_permanent`, `server_address`, `server_port`, and `url_path` on the failed series. Keep source series distinct before considering aggregation; don't print endpoint labels. | Present at zero on 0.144.0 but **absent** on healthy 0.166.0. `2 → 9` in the failed samples on both. |
| RUN004 | `receiver_refused_log_records` / counter | Log records that could not be pushed into the pipeline; `(receiver, transport)` evidence. `receiver_failed_log_records` is a different family. | Present at zero in healthy snapshots on both. `33 → 125` in the failed samples on both. |

0.144.0 includes `otel_scope_*` labels on these rule families; they are absent from the matching 0.166.0 series. No pipeline label appears. The setup has a known synthetic pipeline, but `inspect` must not infer pipeline identity from the endpoint or signal. The HTTP client/server duration histograms describe specific operations; the queue batch/enqueue histograms measure size, not latency. This kit does not validate direct stage or end-to-end latency, prove loss, or cover reset intervals, multiple exporters with ambiguous identity, other signals, or unsupported versions. None of those cases should be assumed to pass or be zero.

## Operational overview (DO-973)

The following observed families and the queue gauges above are exercised by `TestOverviewPinnedFixtures` for both phases/releases. Names below omit the `otelcol_` prefix. The overview matches vetted names, compatible HELP, declared type, units and identity independently of any distribution or version. Regression tests cover editorial HELP variation and reject descriptions that change the meaning or unit. Adding `_total` to a counter and adding a unit suffix to an eligible family are independent reader choices. Alias collisions block that measurement; a change in alias or full label set between scrapes is not joined. The original logs regression snapshots are unchanged. Supplemental non-log excerpts are described below.

| Observation | `0.144.0` | `0.166.0` | Interpretation |
|---|---|---|---|
| Receiver accepted logs | `receiver_accepted_log_records_total` | `receiver_accepted_log_records` | Log-record `counter`; receiver helper `receiver` and `transport` attributes. Healthy `40 → 139`, failure `145 → 152` on each release. |
| Exporter sent logs | `exporter_sent_log_records_total` | `exporter_sent_log_records` | Log-record `counter`; exporter helper `exporter` attribute. Healthy `40 → 139`, failure `139 → 139` (observed zero rate). Keep destination labels private and separate across series. |
| Process CPU | `process_cpu_seconds_total` | `process_cpu_seconds` | `counter`; CPU seconds / elapsed seconds gives cores used, not quota utilization. |
| Process RSS | `process_memory_rss_bytes` | `process_memory_rss` | `gauge`; resident bytes at capture, with signed net change and sampled peak across the latest contiguous run. No memory budget in the scrape. |
| Go heap allocated | `process_runtime_heap_alloc_bytes` | Same | `gauge`; current `runtime.MemStats.HeapAlloc` in bytes. |
| Go heap allocation rate | `process_runtime_total_alloc_bytes_total` | `process_runtime_total_alloc_bytes` | `counter`; change in `runtime.MemStats.TotalAlloc` divided by elapsed capture time, in bytes/s. No inference about retained memory. |
| Process uptime | `process_uptime_seconds_total` | `process_uptime` | `counter`; latest elapsed seconds since process start, not a rate. |

Queue pairing is shared with RUN001. The pinned logs queue shows a zero net rate during the saved steady windows even when it remains full and failures rise. Synthetic variations in tests exercise growing and shrinking queues, capacity changes, restarted sources, and cases where failure deltas cannot be joined. The 0.166.0 logs capture also exposes the gauge `exporter_in_flight_requests{data_type="logs",exporter="otlphttp/fixture"}`: observed 0 in the healthy phase and 1 in the failure phase. Its HELP includes retry backoff. See the separate metrics and traces probe below; the gauge is absent in the 0.144.0 snapshots.

The upstream [receiver helper](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/receiverhelper/obsreport.go) sets `receiver` and `transport` from its settings, including an empty transport where applicable. The [exporter helper](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/obs_report_sender.go) binds its log-record count to the exporter operation; queue gauges additionally need an explicit, matching `data_type` for the signal. The fixture transport is HTTP, not a requirement of those helper measurements. The [process instruments](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/service/metadata.yaml) define CPU seconds, RSS bytes, and uptime seconds even when a reader omits a unit suffix. A decrease in compatible uptime corroborates a restart and breaks rate or growth windows. CPU averages are weighted by elapsed capture time and peaks are the largest per-interval average in that same contiguous run. Points and windows without a reliable instance marker are endpoint-scoped evidence, not authenticated instance identity.

The fixtures also carry HTTP body sizes/durations and exporter size histograms. Do not use HTTP body metrics as log bytes, or treat exporter size families as aliases based on similar names: for example, `0.144.0`'s `exporter_queue_batch_send_size_bytes` was [recorded before queue offer](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.144.0/exporter/exporterhelper/internal/queue/obs_queue.go) despite its name and HELP. `0.166.0`'s `exporter_enqueue_size_bytes` measures [request `BytesSize()` before queue offer](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/queue/obs_queue.go), not successful enqueue or bytes on the wire. Those fixture size series lack signal identity; no HTTP or exporter size/duration histogram is projected by this overview. A histogram mapping needs independently verified labels, boundaries, and interval validation, including rejection of incomplete or duplicate constituents.

Synthetic tests exercise cross-release suffixes, absent and untrusted metadata, resets, changed capacity and identity, partial scrapes, and conflicting evidence. The Python verifier checks fixture provenance and rule inputs, not overview projections.

### Supplemental metrics and traces evidence

The [signal excerpts](signals/) retain only the non-log receiver, exporter, and queue families from a separate isolated probe using the same two pinned image digests, Linux amd64, and the fixture Collector config plus `metrics/fixture` and `traces/fixture` pipelines using the same OTLP receiver and exporter. A loopback-only worker sent one synthetic OTLP/HTTP metric point and span, sampled after the sink accepted both, then sent three more of each and sampled again. No live endpoint was involved; the excerpts are from the first capture. The second capture reached four accepted/sent per signal, with matched empty 4-unit queues across both captures. Tests vary the second counter values and inject gaps to verify independent signal handling without changing the original logs snapshots or verifier.

| Signal | Receiver counter | Exporter counter | Rate unit |
|---|---|---|---|
| Metrics | `otelcol_receiver_accepted_metric_points[_total]` | `otelcol_exporter_sent_metric_points[_total]` | Metric points/s |
| Traces | `otelcol_receiver_accepted_spans[_total]` | `otelcol_exporter_sent_spans[_total]` | Spans/s |

Queue samples are paired on their complete label identity, including `data_type=logs`, `metrics`, or `traces`. Process measurements stay instance-scoped. Standalone `inspect` uses those same pairs to evaluate RUN001 independently by signal. Tests vary queue values from both pinned excerpts to exercise sustained pressure and evidence gaps; these variations are synthetic, not new failure captures. Only the standalone `inspect` gate includes the added non-log findings. Legacy logs evidence and `diagnose`/MIX001 remain unchanged.

### Standalone exporter failures (DO-980)

The [metrics-only](exporter-failures/metrics/) and [traces-only](exporter-failures/traces/) captures use the same two digest-pinned contrib images and Linux amd64 isolation as the logs fixtures. `capture.sh` replaces the logs pipeline with the requested signal, then sends one synthetic gauge point or span per OTLP/HTTP request to the loopback receiver. The same bounded queue and retry-disabled sink setup runs two healthy scrapes and two controlled-failure scrapes per release and signal. Each manifest records the actual image, timestamps and harness counts. Excerpts preserve only `target_info` and relevant enqueue/send failure families, including original HELP, TYPE, and complete metric label sets; the instance ID is sanitized as in the logs captures. To reproduce and verify without touching tracked files:

```sh
output=$(mktemp -d)
for signal in metrics traces; do
  bash testdata/runtime/capture.sh "$output/$signal" "$signal"
  python3 testdata/runtime/verify.py --signal "$signal" "$output/$signal"
done
```

| Rule | Observed names (`otelcol_` prefix omitted) | Item boundary | Saved healthy → failed observations |
|---|---|---|---|
| RUN002 | `exporter_enqueue_failed_metric_points[_total]`, `exporter_enqueue_failed_spans[_total]` | Metric points or spans in requests that failed to enter the sending queue | Absent in both healthy slots on both releases; `33 → 125` in the failure slots for each signal and release |
| RUN003 | `exporter_send_failed_metric_points[_total]`, `exporter_send_failed_spans[_total]` | Metric points or spans in failed attempts to send to destination, not a count of requests or confirmed final loss | `0 → 0` in healthy `0.144.0`; absent in healthy `0.166.0`; `2 → 9` in the failure slots for each signal and release |

Both releases declare `counter`. `0.144.0` emits `_total` and `otel_scope_*` labels; `0.166.0` emits the plain names and detailed send HELP and adds `error_type`, `error_permanent`, `server_address`, `server_port`, and `url_path` to failed-send rows. The [0.144.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.144.0/exporter/exporterhelper/metadata.yaml) and [0.166.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/metadata.yaml) instrument definitions specify monotonic counts in `{datapoints}`/`{datapoint}` and `{spans}`/`{span}`, respectively; these Prometheus captures have no separate unit or unit suffix. The exporter helper counts `ItemsCount()` at the [queue-offer boundary](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/queue/obs_queue.go) and the [send operation](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/obs_report_sender.go). The role comes from the `exporter` label and the signal from the family and HELP, not from the destination path. No `data_type` or pipeline label is emitted on these failure counters. Explicit conflicting signal labels are rejected; destination and error labels are kept only for complete series identity.

These captures verify independent standalone `inspect` findings, not simultaneous non-log queue correlation, in-flight requests, receiver refusals, or retry behavior. Logs counters and `diagnose`/MIX001 keep their existing projections.

### Exporter investigations (DO-987)

The two pinned logs failure pairs show a flat **4/4** queue with independent **+92** enqueue and **+7** failed-send log records over the exact queue interval. Healthy pairs do not produce an investigation. [DO-994 saturation](controlled-exporter-do-994.md#saturation) independently corroborates the multi-pair shape: sustained pressure with zero net growth and positive aligned enqueue/send deltas, plus independent receiver evidence. Its [unreachable](controlled-exporter-do-994.md#unreachable) and [retry-backoff](controlled-exporter-do-994.md#retry-backoff) examples do not support such a group: failed sends can rise with a flat empty queue, and in-flight requests do not substitute for failure deltas.

Metrics and traces grouping tests put the pinned queue and failure family shapes on one synthetic timeline for each release and signal, without deriving signal from a destination label or aggregating series. These tests verify label and interval compatibility, **not** simultaneous non-log outage, queue growth, or retry behavior in a live capture. The standalone investigation supports these measured families, not arbitrary queue sizers, signals, other failure families, or cross-component joins. Synthetics cover positive growth below the pressure threshold, exact multi-pair coverage, alias ambiguity, missing or reset counters, exporter/signal/label conflicts, capacity changes, and scrape/source breaks. Unsupported joins are omitted; independent valid evidence, severity gates, and the existing logs trend deltas are retained. No fixture membership gates runtime measurements.

### Co-temporal queue context (DO-988)

The existing logs failure pairs independently show sustained queue pressure and positive receiver refusals on the same sampled interval: 4/4 queue units and +92 refused log records on both releases. They do not show queue growth. The [context golden](queue-context.golden.json) uses the 0.166.0 pair with controlled capture timestamps. The receiver and queue rows are separate and carry no topology binding.

Report tests combine pinned non-log receiver and queue shapes, Contrib RSS, and the DO-978 resource-labeled RSS shape on synthetic timelines. Only the saved logs failure pair is simultaneous capture evidence; the combinations and growth inputs are synthetic, not new Collector captures or new profile admission. Regressions cover multiple receivers/exporters, different signals, overlap inside a multi-pair pressure window, unrelated RSS and queue growth, zero vs missing, resets, gaps, and missing or conflicting source identities. Tests verify RSS is not duplicated per exporter, scope is preserved, and neither the context nor missing alignment alters existing findings, explicit process budgets, or severity gates. The Python verifier still checks the original pinned fixture evidence, not the new projection.

### Standalone receiver refusals (DO-981)

The [metrics-only](receiver-refusals/metrics/) and [traces-only](receiver-refusals/traces/) excerpts were captured separately from the exporter fixtures, using the same Linux amd64 Collector digests, pinned worker, and network-disabled Collector namespace. No ports were published; the worker shared only the isolated loopback namespace. Each capture has two idle scrapes before any payload, two scrapes with generated OTLP/HTTP traffic and an accepting sink, and two with the bounded queue saturated by the slow, rejecting sink. Each request contains one synthetic metric point or span. Excerpts retain only `target_info` (instance ID replaced by `fixture-instance`) and the receiver refusal families with original HELP, TYPE, and complete series labels. Each manifest records the image, UTC and monotonic capture times, and harness counts.

| Signal | `0.144.0` family | `0.166.0` family | Saved values on both releases |
|---|---|---|---|
| Metrics | `otelcol_receiver_refused_metric_points_total` | `otelcol_receiver_refused_metric_points` | Idle absent; accepting `0 → 0`; saturated `33 → 125` |
| Traces | `otelcol_receiver_refused_spans_total` | `otelcol_receiver_refused_spans` | Idle absent; accepting `0 → 0`; saturated `33 → 125` |

Both releases declare `counter` with HELP `Number of metric points that could not be pushed into the pipeline. [Alpha]` or `Number of spans that could not be pushed into the pipeline. [Alpha]`. The [0.144.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.144.0/receiver/receiverhelper/metadata.yaml) and [0.166.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/receiverhelper/metadata.yaml) definitions specify monotonic integer sums in `{datapoints}`/`{datapoint}` and `{spans}`/`{span}`; no separate unit or item unit suffix is emitted here. The OTLP [metrics](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/otlpreceiver/internal/metrics/otlp.go) and [traces](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/otlpreceiver/internal/trace/otlp.go) implementations count data points and spans, respectively, and pass the downstream consume result to the receiver helper. The [helper](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/receiverhelper/obsreport.go) attaches the configured receiver ID and transport, which may be empty for a receiver using the helper without a transport. The distinction between refused items and other failed receives depends on the helper's [receiver metrics feature gate](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/receiverhelper/internal/obsreport.go). Neither a failed receive counter nor an HTTP status is a substitute for this family.

The saved receiver is `otlp`, the saved transport `http`, and only 0.144.0 adds `otel_scope_*` labels. The helper instrument and labels, not fixture receiver type or transport, establish eligibility. The family and HELP identify the signal; no explicit signal label is emitted here. Standalone `inspect` keeps complete series separate and uses receiver-scoped ordinals. No exporter or pipeline label is emitted on these counters. Refusal deltas do not establish the cause of a refusal or end-to-end loss.

```sh
output=$(mktemp -d)
for signal in metrics traces; do
  bash testdata/runtime/capture.sh "$output/$signal" "$signal" receiver-refusals
  python3 testdata/runtime/verify.py --profile receiver-refusals --signal "$signal" "$output/$signal"
done
```

### Standalone logs receiver refusals (DO-990)

The [filelog excerpts, exact config, and manifests](receiver-refusals/logs/) were captured on 2026-12-20 on both Linux amd64 Collector images pinned above and the worker `docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391`. Both Collectors validate the tracked config and run with `--network none`; the worker shares only that loopback namespace. No ports are published. The worker appends synthetic lines to one temporary file at about 20 records/s after the idle scrapes. The same retry-disabled exporter uses a four-request queue and one consumer. The local sink accepts traffic in the second phase and delays each response by 750 ms and returns HTTP 400 in the third. Harness sink counts are HTTP requests, not log records. Saved excerpts retain only the refusal family and `target_info`, with real HELP, TYPE, complete labels, and observed values; only the generated instance ID is replaced by `fixture-instance`.

| Release | Prometheus family | Idle | Accepting | Slow, rejecting sink |
|---|---|---|---|---|
| `0.144.0` | `otelcol_receiver_refused_log_records_total` | absent | `0 → 0` | `28 → 114` (+86) |
| `0.166.0` | `otelcol_receiver_refused_log_records` | absent | `0 → 0` | `28 → 116` (+88) |

Both declare `counter` with HELP `Number of log records that could not be pushed into the pipeline. [Alpha]`. Upstream [0.144.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.144.0/receiver/receiverhelper/metadata.yaml) and [0.166.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/receiverhelper/metadata.yaml) define a monotonic integer sum in `{records}` / `{record}`. The Stanza adapter ([0.144.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.144.0/pkg/stanza/adapter/factory.go), [0.166.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.166.0/pkg/stanza/adapter/factory.go)) passes its configured component ID to the [receiver helper](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/receiver/receiverhelper/obsreport.go) without setting a transport. It passes `LogRecordCount()` and the downstream consume result to `EndLogsOp` ([0.144.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.144.0/pkg/stanza/adapter/receiver.go), [0.166.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/v0.166.0/pkg/stanza/adapter/receiver.go)). Both releases expose `receiver="filelog/fixture",transport=""`; only 0.144.0 adds `otel_scope_*`. An explicitly empty transport is a valid helper attribute, not the same as a missing one. The legacy OTLP/HTTP gate rejects both actual profiles; standalone `inspect` uses the shared helper identity instead. The shipped logs `counter_rules` shape and series-local labels remain unchanged, as do `diagnose`/MIX001 admission and the legacy OTLP/HTTP regression fixtures.

DO-977 exposed family names and label keys, not the failed live label values. These isolated observations verify one formerly rejected identity, not what ran on any live workload or why it was rejected. Separate series are never summed, and refusal evidence does not establish pipeline identity, downstream cause, or final loss.

```sh
output=$(mktemp -d)
bash testdata/runtime/capture.sh "$output/logs" logs receiver-refusals
python3 testdata/runtime/verify.py --profile receiver-refusals --signal logs "$output/logs"
```

### Metrics and traces in-flight requests (DO-982)

The [backoff](in-flight/contrib-0.166.0-backoff.prom) and [settled](in-flight/contrib-0.166.0-settled.prom) excerpts contain only the gauge HELP/TYPE and the two synthetic series from a separate 2026-12-19 probe. It used both Linux amd64 Collector digests above and the same pinned Python image as `capture.sh`. The Collector ran with `--network none`; the worker shared its loopback namespace, with no published ports or live endpoints. The probe used `collector.yaml` with `metrics/fixture` and `traces/fixture` instead of `logs/fixture`, and `retry_on_failure` enabled with 8s initial/max intervals, randomization factor 0, and a 20s maximum elapsed time. The worker sent one OTLP/HTTP JSON gauge data point and one span. The sink replied immediately with HTTP 503 to each signal's first request and 200 to its retry. A scrape after both 503 responses and before either retry showed **1 request per signal** on 0.166.0. A scrape after both retries succeeded showed **0 per signal**. The 0.144.0 probe exposed both queue pairs (1/4 during backoff, 0/4 after retry) but no in-flight family in either scrape. No source, endpoint or payload labels were retained in the new excerpts.

The v0.166.0 [instrument metadata](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/metadata.yaml) declares an integer, non-monotonic request sum; Prometheus declares it a gauge with HELP explicitly including retry backoff. The [observation sender](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/obs_report_sender.go) increments and decrements around the [retry sender](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/base_exporter.go). Standalone `inspect` requires compatible exposition, an explicit `exporter` and `data_type`, and a non-negative exact integer. It reports each series independently without requiring a queue pair, reading queue values as in-flight counts, or substituting transport operations. The excerpts are regression evidence, not distribution or version gates.

### Resource-labeled process CPU and RSS (DO-978)

The [two process excerpts](process-identity/) come from an isolated Linux amd64 probe using `docker.io/signoz/signoz-otel-collector@sha256:4c241eb80c3888d70f855c8a7331c61a9e0567c2092e2e6cae0867554b91fae1` (the amd64 manifest from `v0.144.5`). `go version -m` on `/signoz-otel-collector` recorded VCS revision `75e04c080a6ffe51d02a8285ac1ea09429a0737d` (`vcs.modified=true`) and dependencies `collector/service v0.144.0`, `otelconf v0.18.0`, and `exporters/prometheus v0.60.0`. The declared reader options and synthetic resource are in [collector.yaml](process-identity/collector.yaml). The Collector ran with `--network none` and a digest-pinned Python worker (same image as `capture.sh`) shared its loopback namespace. No ports were published. The worker scraped `127.0.0.1:8888/metrics`, sent 256 synthetic single-point OTLP/HTTP requests to `127.0.0.1:4318/v1/metrics`, and scraped again about 5 seconds after the first capture. Both scrapes had the same generated instance ID on the saved rows; that value alone was replaced with `fixture-instance`. The excerpts retain original HELP, TYPE, names, complete label shapes and actual metric values. Fixtures for ambiguity, reset, and label changes in Go tests are deliberate mutations of these excerpts, not new captures.

- The pinned [SigNoz build uses the upstream telemetry factory](https://github.com/SigNoz/signoz-otel-collector/blob/75e04c080a6ffe51d02a8285ac1ea09429a0737d/components/components.go#L526). [Collector process callbacks](https://github.com/open-telemetry/opentelemetry-collector/blob/97f66a943c8a531254984272e399d3a7a5a64b1b/service/internal/proctelemetry/process_telemetry.go#L55-L139) read the current PID and emit CPU, RSS, and uptime without data-point dimensions. [Instrument definitions](https://github.com/open-telemetry/opentelemetry-collector/blob/97f66a943c8a531254984272e399d3a7a5a64b1b/service/metadata.yaml#L80-L99) specify monotonic CPU seconds and RSS bytes even when the reader omits type/unit suffixes. The saved counter goes from about 0.09 to 0.13 CPU-seconds; RSS from 165,937,152 to 171,593,728 bytes.
- The [Collector resource builder](https://github.com/open-telemetry/opentelemetry-collector/blob/97f66a943c8a531254984272e399d3a7a5a64b1b/service/internal/resource/config.go#L15-L43) defaults `service.name` and `service.version` from the build and generates `service.instance.id` unless configured. The [Prometheus reader](https://github.com/open-telemetry/opentelemetry-go/blob/63a9a86b682d1553a6393a31491a7797ae83931f/exporters/prometheus/exporter.go#L160-L230) exposes resource metadata on `target_info` and can copy a selected subset as constant series labels via `with_resource_constant_labels`. The fixture mirrors the resource keys described by the public [SigNoz DaemonSet](https://github.com/SigNoz/charts/blob/e2b570596edb38c9cfdc87149aef328c0564fcd5/charts/k8s-infra/templates/otel-agent/daemonset.yaml#L149-L163): `host.name` and `k8s.node.name` describe the node, `k8s.cluster.name` identifies the cluster, and `signoz.component` names the chart workload. These are resource context, not CPU cores, RSS partitions, or identities of Collector pipeline components. The fixture sets them explicitly on `service.telemetry.resource`; it does not assert that the chart's environment alone configures the internal reader.
- Standalone `inspect` allows only those verified resource keys plus `service_instance_id`, `service_name`, `service_version`, and the existing recognized instrumentation-scope labels. Resource-labeled series require an explicit, nonblank instance ID; names and node labels alone are insufficient. Included resource dimensions must match compatible singleton `target_info` when present, and independently compatible CPU/RSS resources may not disagree on shared dimensions. Full series labels and family spelling still determine intervals. Compatible resource-labeled uptime is used only as process restart evidence for CPU/RSS; heap and uptime report eligibility is unchanged. No identity values are exposed, and no limits, sums, or resource headroom are inferred.

DO-977's live inventory reported five of these keys and withheld two; the fixture demonstrates the public-source profile without identifying the withheld live keys or asserting matching live values/configuration. Other shapes remain unknown. The original snapshot verifier does not exercise these excerpts; the Go metrics and report regressions do.

### Batch trigger observations and cardinality (DO-986)

The [batch observation excerpts](batch-observations/) come from both pinned Linux amd64 images above, with a local OTLP/HTTP receiver, detailed telemetry and a debug consumer. The worker uses a separately pinned Python image and shares the Collector's network-disabled namespace. No ports are published and no live endpoints are contacted. The filter retains `target_info` and batch trigger, fallback and cardinality names; the instance ID is replaced with `fixture-instance`. Manifests record digests, UTC/elapsed capture times and synthetic item counts sent in HTTP 200 requests; request counts are not the trigger counter denominator.

| Metric (`otelcol_processor_batch_` prefix) | Prometheus type and HELP (before `[Development]`) | Upstream units, 0.144.0 / 0.166.0 |
|---|---|---|
| `timeout_trigger_send[_total]` | Counter: Number of times the batch was sent due to a timeout trigger | `{times}` / `{time}`; recorded sends, not time units |
| `batch_size_trigger_send[_total]` | Counter: Number of times the batch was sent due to a size trigger | `{times}` / `{time}`; recorded sends, not items |
| `metadata_cardinality` | Gauge: Number of distinct metadata value combinations being processed | `{combinations}` / `{combination}` |

The trigger counters have `_total` in the 0.144.0 capture and no suffix in 0.166.0. Neither capture declares a separate Prometheus unit. Rows carry `processor` and, in 0.144.0, `otel_scope_*`; no metadata values, signal or pipeline identity are emitted. In both releases `batch/fixture` shows size `absent → 1 → 1 → 2`, timeout `absent → absent → 1 → 2`, and cardinality `0 → 1 → 2 → 2`. The timer-disabled `batch/immediate` sends one item below the configured size threshold and shows size `absent → 1 → 1 → 1`, no timeout series, and cardinality `1` throughout. The pinned no-batch logs controls have neither counters nor gauge. Missing samples are not values of zero.

Upstream definitions and recording: [`v0.144.0`](https://github.com/open-telemetry/opentelemetry-collector/tree/v0.144.0/processor/batchprocessor) and [`v0.166.0`](https://github.com/open-telemetry/opentelemetry-collector/tree/v0.166.0/processor/batchprocessor), `metadata.yaml`, `metrics.go`, and `batch_processor.go`. The two trigger codes increment once per split batch only after the downstream `Consume*` call returns nil, not for failed attempts or as proof of delivery. The timer path and the nonempty residual flush on shutdown both use `triggerTimeout`; shutdown is source-verified, not captured after shutdown. The size path includes no-timer sends and does not prove threshold attainment. No separate fallback trigger family is defined or observed. The pinned source records a batch-size histogram at the same code boundary, but this projection does not use histogram counts or assume timeout plus size covers all comparable flushes on an inspected endpoint. No complete denominator is validated, so no percentage is emitted. The gauge callback reports the number of tracked metadata shards, or one with no metadata keys. A shard count does not measure currently buffered items, bytes, or memory pressure.

```sh
python3 -B testdata/runtime/batch-observations/verify.py
output=$(mktemp -d)
bash testdata/runtime/batch-observations/capture.sh "$output/snapshots"
python3 -B testdata/runtime/batch-observations/verify.py "$output/snapshots"
```

Runtime admission depends on family spelling, declared type, compatible HELP, units and complete identity, not the image release. The Go regressions independently check gaps, resets, aliases, ambiguous source/series and redacted projections. This verifies only the isolated telemetry behavior, not production workload patterns or delivery.

### Explicit process budgets (DO-993)

Report tests reuse the DO-978 excerpts with controlled CPU/RSS values and capture times, including an unequal scrape interval and an RSS peak before the last sample. The [budget JSON](inspect-process-budgets.golden.json) and [terminal](inspect-process-budgets.golden.text) goldens show separate elapsed-time-weighted CPU average, sampled CPU interval peak, RSS net change and sampled RSS peak, with arithmetic only against the applicable user-supplied process budget. Other tests exercise competing identities, incomplete and stale observations, reset/skip recovery, exact byte bounds, observed zero, redaction, and CLI validation. No process budget is supplied or inferred by any capture. The Python verifier still checks the original pinned fixture evidence, not budget projections.

### Processor helper item rates (DO-983)

The [processor-item excerpts and manifests](processor-items/) promote the logs-only DO-972 probe into regression coverage and verify metrics and traces separately. The tracked captures were collected on 2026-12-20 on both Linux amd64 Collector digests in the table above. Each validated config used the loopback OTLP/HTTP receiver, debug exporter, and detailed telemetry. The **helper** config uses `resource/fixture` for all three signals; the **batch-only** control substitutes `batch/fixture` for all three. Each Collector ran with `--network none` and the same digest-pinned Python worker as `capture.sh` shared its loopback namespace. No ports were published and no live endpoints were contacted. Each capture phase sent one request per signal with multiple items (one metric with several data points, not several metric names), so requests, batches, and items are distinguishable. Manifests record image, CLI version, UTC and elapsed capture times, and items sent in successful local requests. Excerpts preserve HELP, TYPE, complete labels, and actual values; only the generated `service_instance_id` is replaced with `fixture-instance`.

| Helper signal (`otel_signal`) | Counted by helper | Actual values for each direction, both builds |
|---|---|---|
| `logs` | Log records (`LogRecordCount`) | 2 → 6 |
| `metrics` | Data points (`DataPointCount`) | 3 → 9 |
| `traces` | Spans (`SpanCount`) | 4 → 12 |

Both declare `counter`. `0.144.0` exposes `otelcol_processor_incoming_items_total` / `otelcol_processor_outgoing_items_total` with `otel_scope_*` labels; `0.166.0` omits the `_total` suffix and scope labels in these captures. HELP is exactly “Number of items passed to the processor. [Alpha]” / “Number of items emitted from the processor. [Alpha]”. Upstream [0.144.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.144.0/processor/processorhelper/metadata.yaml) and [0.166.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/metadata.yaml) specify monotonic integer sums in `{items}` / `{item}`; neither Prometheus capture encodes a unit suffix. The [helper observer](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/obsreport.go) sets the processor ID and `otel.signal` (Prometheus `otel_signal`) without a pipeline label. The [logs](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/logs.go), [metrics](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/metrics.go), and [traces](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/traces.go) helpers count input around the processing callback and record output before invoking the next consumer. Callback error/skip paths can record zero output; the counters themselves do not identify such paths or their causes. Neither input nor output implies downstream success.

In both batch-only controls, the batch-send-size histogram count went 3 → 6 and its sum 9 → 27, while both processor-helper counters were completely absent. The histogram only corroborates active processing in this control; it is not a substitute for either directional rate. An endpoint without the helper counters cannot identify which processors are non-emitting from their absence. Logs, metrics, and traces are verified; profiles and other signals aren't mapped. No release/distribution eligibility gate applies. The Go tests exercise these real excerpts and synthetic zero, reset, alias/label changes, ambiguity, and scrape/source gaps. The baseline Python verifier still checks the earlier runtime captures, not processor rates.

To replay with the three pinned images already cached locally:

```sh
output=$(mktemp -d)
bash testdata/runtime/processor-items/capture.sh "$output/processor-items"
```

### Processor helper duration (DO-984)

The [minimal duration excerpts](processor-duration/) and per-image manifests come from isolated Linux amd64 captures on 2026-12-20 using the two Contrib image digests in the table above and the pinned Python worker in `processor-items/capture.sh`. The Collector ran with `--network none`; the worker shared its loopback namespace. No ports were published or live endpoints contacted. The [helper config](processor-items/collector.yaml) sent one successful OTLP/HTTP request per signal in each phase through `resource/fixture` with detailed telemetry. The two phases sent 2 → 4 log records, 3 → 6 metric points and 4 → 8 spans per request; each histogram's cumulative operation count went **1 → 2**, not the item counts. Both batch-only controls had no helper duration family. Excerpts retain every bucket, sum, count and label on the saved families; only the generated `service_instance_id` was replaced by `fixture-instance`.

| Pinned release | Observed classic histogram | Label evidence |
|---|---|---|
| `0.144.0` | `otelcol_processor_internal_duration_seconds` | `processor`, `otel_signal`, and `otel_scope_*` |
| `0.166.0` | `otelcol_processor_internal_duration` | `processor`, `otel_signal` |

Both declare `histogram` with HELP “Duration of time taken to process a batch of telemetry data through the processor. [Alpha]”. The pinned [0.144.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.144.0/processor/processorhelper/metadata.yaml) and [0.166.0](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/metadata.yaml) metadata specify seconds even when the reader omits the unit suffix. The [observer](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/obsreport.go) records elapsed seconds with component and signal labels. The [logs](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/logs.go), [metrics](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/metrics.go) and [traces](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/processorhelper/traces.go) helpers start timing before counting input items and record after the callback, before error/skip handling, output counting, or downstream consumption. This is elapsed time at that boundary, not CPU usage or end-to-end latency.

All six captured series place the new operation in `(0, 5]` seconds. Linear interpolation gives P50 `2.5s` and P95 `4.75s` with one operation, even though the actual sum deltas are measured in microseconds. The example establishes the arithmetic and illustrates how coarse the estimates can be; it does not establish actual processing time at those percentiles or a threshold. The runtime accepts compatible observed layouts, not a fixed list of default bounds. It detects an absent `+Inf`, duplicate bounds, and different layouts across samples; identical finite bounds missing from both captures cannot be distinguished from an intentionally coarser layout. Changed full labels or spelling, gaps, resets, source changes, and invalid bucket/count/sum evidence break intervals. No bound is invented for `+Inf`, and bucket constituents or counts from different series are never combined. Only the affected histogram loses an estimate for invalid constituent evidence; malformed Prometheus text can still fail the scrape. No distro or release gate applies.

To repeat, copy `capture.py` and `processor-items/` to a temporary runtime kit. In the copy of `processor-items/capture.py`, replace `(?:incoming|outgoing)_items(?:_total)?|batch_batch_send_size(?:_count|_sum|_bucket)?` in `FAMILY` with `internal_duration(?:_seconds)?(?:_count|_sum|_bucket)?`. Run the copied `processor-items/capture.sh` with a new output directory and locally cached pinned images. Track only the helper excerpts and their manifests; the batch controls verify absence and are not new fixtures. Go parser, metric, report, and CLI tests read these excerpts; the Python verifier continues to check the existing baseline fixtures.

### Live compatibility checks and remaining gaps

A read-only five-workload check on 2026-12-19 (two Contrib, three SigNoz) produced accepted/sent log rates and logs queue readings on all five using both naming variants. CPU and RSS were reported on four. These observations are not blanket distribution support or a health test. Existing fixture snapshots were not changed.

| Family observed in the live check | Overview projection or remaining limit |
|---|---|
| `otelcol_processor_incoming_items[_total]` / `otelcol_processor_outgoing_items[_total]` | Component and signal labels observed on all five; now projected using the isolated helper evidence above, not rerun live. These are item counts, not time, bytes, or a drop calculation. |
| `otelcol_processor_batch_batch_send_size` | Histogram observed on all five with processor identity but without an explicit signal label. Batch item counts are not per-log bytes. |
| `otelcol_receiver_accepted_metric_points[_total]`, `otelcol_receiver_accepted_spans[_total]`, `otelcol_exporter_sent_metric_points[_total]`, `otelcol_exporter_sent_spans[_total]` | Observed in the earlier live inventory; now mapped in the overview using the supplemental isolated evidence above. The new report projection was not yet rerun on live endpoints. |
| `otelcol_process_cpu_seconds` and `otelcol_process_memory_rss` on the SigNoz node agent | Present in live inventory but rejected by the original scalar matcher. DO-978 adds the verified resource-label mapping above; it was not rerun on live endpoints. |

No known direct processor duration or exporter/HTTP byte-size family from the inventory shortlist was found in the supplemental single scrapes. That is not evidence that every such metric is absent, disabled, or zero. No elapsed processing time, log size, or wire bytes were reported.

### Batch size distributions (DO-985)

`batch-sizes/` is a separate capture kit for the batch processor's item and byte distribution histograms. It uses the same synthetic batch topology and digest-pinned Linux amd64 Contrib images as the trigger/cardinality kit. Four snapshots record idle, a size-trigger batch of 3 log records plus an immediate trace send, a timeout-path log batch, and a combined interval. Metric rows carry only the synthetic `processor` identity (plus `otel_scope_*` on 0.144.0); no signal, pipeline, or metadata values are exposed.

Verified families, with matching HELP and histogram type on both pins:

| Family | Boundary and unit |
|---|---|
| `otelcol_processor_batch_batch_send_size` | `Number of units in the batch` at the batch processor output boundary. Treat units as items per batch, not records or bytes. |
| `otelcol_processor_batch_batch_send_size_bytes` | `Number of bytes in batch that was sent. Only available on detailed level.` at the same boundary; not compressed or wire size. |

Both releases use explicit classic buckets with a `+Inf` bucket; no Prometheus unit string is emitted. The 0.144.0 series carries `otel_scope_*`; 0.166.0 does not. Counts and sums are cumulative; valid intervals subtract only identical complete label sets and bounds. A changed bound, reset, malformed/duplicate constituent, gap, or source discontinuity suppresses that interval. The latest interval for `batch/fixture` covers two batches; `batch/immediate` remains a measured zero-batch interval. The byte and item observations do not imply signal or pipeline membership.

Source definitions and bucket boundaries: [0.144.0 metadata](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.144.0/processor/batchprocessor/metadata.yaml), [0.166.0 metadata](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/processor/batchprocessor/metadata.yaml), and the corresponding `batch_processor.go` record paths. The `bytes` metric is declared at detailed telemetry, so capture configs explicitly use `metrics.level: detailed`. Pin manifests/digests match `batch-observations/capture.sh`.

Reproduce with no network access beyond the already cached pinned images:

```sh
bash testdata/runtime/batch-sizes/capture.sh NEW_OUTPUT_DIRECTORY
python3 testdata/runtime/batch-sizes/verify.py NEW_OUTPUT_DIRECTORY
```
