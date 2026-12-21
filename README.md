# OtelLens — minimal rewrite

Read-only Collector metrics sampler. No config file, topology inference, or runtime writes.

```sh
go install .
otel-lens --endpoint http://localhost:8888/metrics \
  --duration 30s --interval 5s --timeout 10s
```

Defaults: 30s / 5s / 10s. Prometheus text exposition is parsed with `prometheus/common`. Rates use actual adjacent valid samples, per complete series identity. Queue pressure thresholds are initial defaults: **WARN >80%** and **CRITICAL >95%**, each requiring two consecutive valid observations. Peak occupancy includes isolated elevated samples and stays separate from sustained severity; later recovery does not erase findings. Missing measurements stay `-`; no findings is not a health claim.

## Fixture terminal output

These outputs came from the sanitized Contrib 0.166.0 healthy and controlled-failure captures under `testdata/runtime/snapshots/`, served over local HTTP at 500ms cadence. Captures were repeated to fill a short test window; throughput values depend on the replay interval.

Normal:

```text
OTEL LENS                         1s · 3 samples

ISSUES
  No issues detected in available measurements.

RESOURCES
  CPU       140m avg     275m peak
  Memory    231 MiB      231 MiB peak
  Heap      42 MiB
  Uptime    0m

RECEIVERS                 Logs/s  Points/s  Spans/s
  otlp                        99         -        -

PROCESSORS                Logs/s  Points/s  Spans/s
  (no supported measurements)

EXPORTERS                 Logs/s  Points/s  Spans/s        Queue
  otlphttp/fixture           99         -        -           0%
```

Controlled failure:

```text
OTEL LENS                         1s · 3 samples

ISSUES
  WARN     otlp logs refused 92
  WARN     otlphttp/fixture logs enqueue failures 92
  CRITICAL otlphttp/fixture logs queue >95% sustained peak 100%
  WARN     otlphttp/fixture logs send failures 7

RESOURCES
  CPU       60m avg     118m peak
  Memory    232 MiB      232 MiB peak
  Heap      49 MiB
  Uptime    0m

RECEIVERS                 Logs/s  Points/s  Spans/s
  otlp                       7.0         -        -

PROCESSORS                Logs/s  Points/s  Spans/s
  (no supported measurements)

EXPORTERS                 Logs/s  Points/s  Spans/s        Queue
  otlphttp/fixture          0.0         -        -         100%

4 issues detected.
```

## Scope

Single-package CLI; no JSON, watch mode, static audit, pipeline reconstruction, process budgets, histograms, processor duration, or automatic remediation. It reports supported receiver accepted rates, processor incoming rates, exporter sent rates, process CPU/RSS/heap/uptime, refusal/send/enqueue increases, and paired exporter queue utilization. Missing or ambiguous series are not combined. Processor rates require `processor` and `otel_signal` labels. Queues require matching `exporter`, signal and remaining labels for size/capacity. Queue output includes signed net units/s when nonzero and capacity is unchanged across adjacent valid samples.

Read-only live validation succeeded against Contrib and SigNoz gateways with 60s windows, 5s cadence, and 13 samples. Actual output is attached to PR #46. The Contrib service has two Collector backends with different `target_info` instance IDs; independent HTTP connections can land on different processes. The CLI keeps one client connection for a run, but does not inspect `target_info` or detect source changes if that connection is re-established. For stable per-process rates, target one Collector instance directly. This is not a distribution-wide compatibility claim.

## Size and dependencies

At this revision: **893 production Go LOC** in the five root files (excluding tests), versus **10,208** on `main` at PR creation. No module dependencies added; the rewrite uses the existing Prometheus exposition parser. Legacy implementation remains untouched on this branch.
