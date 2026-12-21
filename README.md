# OtelLens — minimal rewrite

Read-only Collector metrics sampler. No config file, topology inference, or runtime writes.

```sh
go install .
otel-lens --endpoint http://localhost:8888/metrics \
  --duration 30s --interval 5s --timeout 10s
```

Defaults: 30s / 5s / 10s. Prometheus text exposition is parsed with `prometheus/common`. Rates use actual adjacent valid samples, per complete series identity. Queue pressure thresholds are initial defaults: **WARN >80%** and **CRITICAL >95%**, each requiring two consecutive valid observations. Peak occupancy includes isolated elevated samples and stays separate from sustained severity; later recovery does not erase findings. Missing throughput rates stay `-`; measured zero throughput stays `0.0`; positive rates below 0.1/s render `<0.1`. Throughput and resource measurements do not count as diagnostic evidence. With valid scrape intervals but no evaluable failure counters or paired queue observations, the report says **insufficient diagnostic evidence**; with no valid adjacent scrape interval, it says **insufficient collection intervals**. Measurements remain visible in both cases. No findings is not a health claim.

## Failure and queue measurements

`FAILURES` appears only when one or more receiver refusal or exporter send/enqueue counters have a positive observed increase. Its compact table has one row per affected component, signal, and failure type, with rate/s and window total. Zero and unavailable counters never get individual failure rows. A measured zero is not listed as unavailable; an absent or unevaluable category appears in one compact `COVERAGE` note at the bottom. Counter resets, missing series, and scrape gaps are not bridged; totals include only valid adjacent increases. Send failures count failed attempts, not confirmed permanent loss. Refusals and enqueue failures also do not prove end-to-end telemetry loss.

A single `STATUS` line replaces an empty issues section and preserves insufficient-evidence messages. Failure details appear only in `FAILURES`, not duplicated in `ISSUES`; queue findings remain in `ISSUES`. Resource, throughput, and available queue measurements remain visible regardless of failure evidence.

`QUEUES` reports last valid size/capacity, current utilization, peak utilization, and signed average queue-unit growth/drain per second across valid adjacent observations with unchanged capacity. Series are paired by complete identity; queue values are never joined to throughput from a different identity. Existing sustained pressure conditions remain **WARN >80%** and **CRITICAL >95%**, each after two consecutive valid observations.

Processor input rates remain reported. No processor dropped/refused/failed counter family was verified in retained captures or live endpoints tested; input/output differences are not used to infer drops.

## Fixture output excerpts

Sanitized Contrib 0.166.0 healthy and controlled-failure captures under `testdata/runtime/snapshots/`, served over local HTTP. Rates and process-resource values vary with replay cadence.

Healthy capture: no failure table; observed zero refusal is not called unavailable. Missing exporter failure kinds share one bottom coverage note. Resource, throughput, and available queue sections remain in the full report.

```text
STATUS: No issues detected in available measurements.

QUEUES (current size/capacity · utilization · peak · growth/s)
  otlphttp/fixture [logs #1] logs 0/4 · 0% · 0% · +0.0

COVERAGE: unavailable — exporter send failures; exporter enqueue failures.
```

Controlled failure: failure detail appears once in the compact table; queue finding remains separate.

```text
STATUS: 4 issues detected; details below.

ISSUES
  CRITICAL otlphttp/fixture logs queue >95% sustained peak 100%

FAILURES
  COMPONENT                  SIGNAL   TYPE         RATE/S WINDOW TOTAL
  otlp                       logs     refused          92           92
  otlphttp/fixture [logs #1] logs     send             7.0            7
  otlphttp/fixture [logs #2] logs     enqueue           92           92

QUEUES (current size/capacity · utilization · peak · growth/s)
  otlphttp/fixture [logs #2] logs 4/4 · 100% · 100% · +0.0
```

## Scope and limitations

Single-package CLI; no JSON, watch mode, static audit, pipeline reconstruction, process budgets, histograms, processor duration, or automatic remediation. It reports supported receiver accepted/refused rates, exporter sent/send-failed/enqueue-failed rates, processor incoming rates, process CPU/RSS/heap/uptime, and exporter queue state. Missing and ambiguous series remain distinct; series are not summed across identities. Processor rates require `processor` and `otel_signal` labels. Queue gauges require matching exporter, signal, and remaining labels for size/capacity.

Read-only live validation succeeded against Contrib and SigNoz gateways with 60s windows, 5s cadence, and 13 samples. Actual output is attached to PR #46. Use a stable, single-Collector endpoint for per-process rates. For Kubernetes, port-forward one named pod, not a Service VIP:

```sh
kubectl -n <namespace> port-forward pod/<collector-pod> 18888:8888
otel-lens --endpoint http://127.0.0.1:18888/metrics \
  --duration 60s --interval 5s --timeout 10s
```

A load-balanced Service may route separate or reconnected HTTP connections to different Collector processes. Their counters, queues, and resource values have different histories; comparing or joining them can create apparent resets, jumps, or misleading per-instance rates. The CLI does not aggregate replicas. `target_info{service_instance_id=...}` was available on live endpoints, but it is optional and the value is currently ignored. A reliable identity guard would have to scope counters, queue streaks, CPU/resource peaks, and partial metadata consistently; that is more than a cheap local check, so implementation is deferred. This is not a distribution-wide compatibility claim.
