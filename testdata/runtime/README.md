# Runtime metrics fixtures (DO-959)

Prometheus text 0.0.4 snapshots from two upstream contrib releases on Linux amd64, generated with one synthetic logs pipeline and the same OTLP/HTTP fixture config. These are observations from pinned images, not a Collector compatibility matrix or evidence for other signals, readers, queue sizers, or distributions.

| Release | Pinned image digest | Snapshots and provenance |
|---|---|---|
| contrib `0.144.0` | `sha256:ab6a64aa05a6730ee9198ababe0bed0222b07afe3f5d77e58ad3ab4af6d13569` | [manifest](snapshots/contrib-0.144.0/manifest.json) |
| contrib `0.166.0` | `sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118` | [manifest](snapshots/contrib-0.166.0/manifest.json) |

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

The following profiles and queue gauges above are exercised by `TestOverviewPinnedFixtures` for both phases/releases. Names below omit the `otelcol_` prefix. Observed metadata narrows compatibility; it is not attestation. Interpretation also requires the pinned aliases, exact HELP, declared type, valid samples, and compatible identity. No new fixture collection is required.

| Observation | `0.144.0` | `0.166.0` | Interpretation |
|---|---|---|---|
| Receiver accepted logs | `receiver_accepted_log_records_total` | `receiver_accepted_log_records` | `counter`; OTLP receiver and HTTP transport. Healthy `40 → 139`, failure `145 → 152` on each release. |
| Exporter sent logs | `exporter_sent_log_records_total` | `exporter_sent_log_records` | `counter`; OTLP/HTTP exporter. Healthy `40 → 139`, failure `139 → 139` (observed zero rate). Keep destination labels private and separate across series. |
| Process CPU | `process_cpu_seconds_total` | `process_cpu_seconds` | `counter`; CPU seconds / elapsed seconds gives cores used, not quota utilization. |
| Process RSS | `process_memory_rss_bytes` | `process_memory_rss` | `gauge`; resident memory in bytes at the capture time. No memory budget. |

Process uptime (`process_uptime_seconds_total` / `process_uptime`) can corroborate a restart when it decreases, but is not shown as an overview metric. Synthetic tests exercise continuity, restart, changed capacity and identity, partial scrapes, and unsupported/conflicting evidence. The legacy Python verifier remains focused on fixture provenance and RUN001–RUN004 inputs.

## Operational findings (DO-974)

`TestOperationalPinnedFindings` maps the saved failed pair for each release through strict standalone inspect normalization: sampled queue pressure at `4/4`, and independent counter changes of `+92` enqueue, `+7` failed send attempts, and `+92` refused log records. It also checks baseline zero versus absent counters. Synthetic variants of the pinned snapshots cover retryable failures alongside nonzero sent throughput, ambiguous/mismatched labels, partial scrapes, and reset/capacity changes. These variants exercise report logic, not behavior of a running Collector with retries enabled. The operational overview goldens show the component-scoped warnings and coverage for `0.166.0`; audit and diagnose goldens do not change.
