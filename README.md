# OtelLens — minimal rewrite

Read-only Collector metrics sampler. No config file, topology inference, or runtime writes.

```sh
go install .
otel-lens --endpoint http://localhost:8888/metrics \
  --duration 30s --interval 5s --timeout 10s
```

Defaults: 30s / 5s / 10s. Prometheus text exposition is parsed with `prometheus/common`. Rates use actual adjacent valid samples, per complete series identity. Queue pressure thresholds are initial defaults: **WARN >80%** and **CRITICAL >95%**, each requiring two consecutive valid observations. Peak occupancy includes isolated elevated samples and stays separate from sustained severity; later recovery does not erase findings. Missing measurements stay `-`; measured zero stays `0.0`; positive rates below 0.1/s render `<0.1`. Throughput and resource measurements do not count as diagnostic evidence. With valid scrape intervals but no evaluable failure counters or paired queue observations, the report says **insufficient diagnostic evidence**; with no valid adjacent scrape interval, it says **insufficient collection intervals**. Measurements remain visible in both cases. No findings is not a health claim.

## Failure and queue measurements

`FAILURES` reports receiver refusals and exporter send/enqueue failures by component and signal. Each cell shows average rate per second and summed observed counter increase during the window. A measured zero renders `0.0/s · 0`; an absent or unusable counter renders `—`. Counter resets, missing series, and scrape gaps are not bridged; totals include only valid adjacent increases. Send failures count failed attempts, not confirmed permanent loss. Refusals and enqueue failures also do not prove end-to-end telemetry loss.

`QUEUES` reports last valid size/capacity, current utilization, peak utilization, and signed average queue-unit growth/drain per second across valid adjacent observations with unchanged capacity. Series are paired by complete identity; queue values are never joined to throughput from a different identity. Existing sustained pressure conditions remain **WARN >80%** and **CRITICAL >95%**, each after two consecutive valid observations.

Processor input rates remain reported. No processor dropped/refused/failed counter family was verified in retained captures or live endpoints tested; input/output differences are not used to infer drops.

## Fixture terminal output

These outputs came from the sanitized Contrib 0.166.0 healthy and controlled-failure captures under `testdata/runtime/snapshots/`, served over local HTTP. Throughput values depend on replay interval.

Normal:

```text
OTEL LENS                         1s · 2 samples

ISSUES
  No issues detected in available measurements.

FAILURES (rate/s · window total)
  otlp logs refused 0.0/s · 0
  otlphttp/fixture [logs #2] logs send — · enqueue —

RESOURCES
  CPU       140m avg     140m peak
  Memory    231 MiB      231 MiB peak
  Heap      42 MiB
  Uptime    0m

RECEIVERS                 Logs/s  Points/s  Spans/s
  otlp                        99         -        -

PROCESSORS                Logs/s  Points/s  Spans/s
  (no supported measurements)

EXPORTERS                       Logs/s  Points/s  Spans/s
  otlphttp/fixture [logs #1]         -         -        -
  otlphttp/fixture [logs #2]        99         -        -

QUEUES (current size/capacity · utilization · peak · growth/s)
  otlphttp/fixture [logs #1] logs 0/4 · 0% · 0% · +0.0
  otlphttp/fixture [logs #2] logs — · — · — · —
```

Controlled failure:

```text
OTEL LENS                         1s · 2 samples

ISSUES
  WARN     otlp logs refused 92
  WARN     otlphttp/fixture logs enqueue failures 92
  CRITICAL otlphttp/fixture logs queue >95% sustained peak 100%
  WARN     otlphttp/fixture logs send failures 7

FAILURES (rate/s · window total)
  otlp logs refused 92/s · 92
  otlphttp/fixture [logs #1] logs send 7.0/s · 7 · enqueue —
  otlphttp/fixture [logs #2] logs send — · enqueue 92/s · 92
  otlphttp/fixture [logs #3] logs send — · enqueue —

RESOURCES
  CPU       60m avg     60m peak
  Memory    232 MiB      232 MiB peak
  Heap      49 MiB
  Uptime    0m

RECEIVERS                 Logs/s  Points/s  Spans/s
  otlp                       7.0         -        -

PROCESSORS                Logs/s  Points/s  Spans/s
  (no supported measurements)

EXPORTERS                       Logs/s  Points/s  Spans/s
  otlphttp/fixture [logs #1]         -         -        -
  otlphttp/fixture [logs #2]         -         -        -
  otlphttp/fixture [logs #3]       0.0         -        -

QUEUES (current size/capacity · utilization · peak · growth/s)
  otlphttp/fixture [logs #2] logs 4/4 · 100% · 100% · +0.0

4 issues detected.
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
