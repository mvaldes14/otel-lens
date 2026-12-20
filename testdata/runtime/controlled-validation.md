# Controlled validation

| Ticket | Isolated fixture coverage | Complete CLI evidence |
|---|---|---|
| DO-994 | Logs: clean load, sustained exporter queue saturation, enqueue and send failures, unreachable destination, HTTP 429 retry/backoff and settled idle control. Existing non-log failure fixtures reverified separately. | [DO-994 terminal and JSON stdout](controlled-exporter-do-994.md) |
| DO-995 | Instance process measurements: idle, CPU and buffered logs, post-drain, actual Contrib/SigNoz restarts and Contrib scrape gap, plus separate synthetic counter reset. | [DO-995 terminal and JSON stdout](controlled-process-do-995.md) |
| DO-996 | Intermittent ingestion at two cadences and multi-exporter fan-out: clean idle, sustained shared input, early and late bursts, post-burst recovery, and one healthy plus one rejecting exporter. | [DO-996 terminal and JSON stdout](controlled-fanout-do-996.md) |

## DO-994 — exporter outage, saturation and throttling

### Measured results

These five windows sampled a running, isolated contrib 0.166.0 fixture directly. Both CLI formats requested 7s at 3s cadence (2s scrape timeout), obtained three usable scrapes with no collection gaps, and observed about 6s from first to last scrape. Text and JSON are independent concurrent invocations, not identical samples. Exact UTC windows, counter intervals and point timestamps are in the [stdout artifact](controlled-exporter-do-994.md); the table summarizes the JSON captures. Fixture event counts bracket the invocations and are **not** per-scrape counter deltas.

| Window | Harness ground truth | What `inspect` measured and localized | What it did not establish |
|---|---|---|---|
| [Clean load control](controlled-exporter-do-994.md#control) | Retry off; sink returned immediate HTTP 200. Harness saw 119 receiver HTTP 200s and 119 sink HTTP 200s around the calls. | No findings. Exporter queue **0/4** across three scrapes (RUN001 pass); latest in-flight **0**. Positive accepted and sent log-record rates, independently scoped to receiver and exporter. Receiver refusals (RUN004) observed **0** over an adjacent interval. | Exporter enqueue/send failure families absent (RUN002/RUN003 unknown, not zero). No pairing of the two rates or health verdict. |
| [Slow rejection / saturation](controlled-exporter-do-994.md#saturation) | Same offered load; one consumer, four-request queue, retry off. Sink waited 750ms then returned HTTP 400. Harness saw 8 sink 400s and 111 receiver non-200s around the calls. | RUN001: logs exporter queue **4/4 at three observations over 6.002s**, latest net change **0**. Separately, RUN002 **+55 log records** not enqueued and RUN003 **+4 log records** in failed sends (exporter scope; each maximum adjacent delta here is from the first pair). RUN004 **+55 refused log records** (receiver scope). The overview separately reports **+55 enqueue, +4 send** over the last queue trend interval for the matched logs exporter; latest sent rate was **0**. | Zero queue change does not imply no activity. Receiver refusals do not establish an independent receiver fault. HTTP responses, aligned deltas and row ordinals do not prove an event-by-event match, causation, continuous saturation, or final loss; do not sum the failures. |
| [Unreachable destination](controlled-exporter-do-994.md#unreachable) | No sink listener; loopback TCP connection refused before and after sampling. Lower load with retry off. All 24 harness submissions during the calls got receiver HTTP 200. | RUN003 only: **+12 log records** in failed sends in the last adjacent pair (exporter scope; same interval as the matched queue trend). Queue stayed **0/4** at the scrapes, latest sent rate **0**, RUN004 observed **0**. | Not a diagnosis of connection refusal from the counter; the condition is known from the fixture. RUN002 unknown, not zero. Receiver success does not establish exporter success; failed sends do not quantify final loss. |
| [Throttled, during backoff](controlled-exporter-do-994.md#retry-backoff) | One synthetic submission. Sink answered its first attempt with HTTP 429 and `Retry-After: 12`; no second submission or retry during the scrape window. | No findings. The logs exporter had **1 in-flight request** at the last sample; queue independently **1/4** across three observations (RUN001 pass). Receiver accepted rate **0** after the single submission; sent rate **unavailable**. RUN002/RUN003 unknown, RUN004 observed **0**. | Queue and in-flight can overlap on the same request; do not add them. In-flight includes backoff but does not identify a retry or throttle cause, status code, or delay. No failed-send series was visible in this window despite the 429. |
| [Post-retry idle control](controlled-exporter-do-994.md#retry-settled) | Sink answered the single byte-identical retry HTTP 200, **12.003s** after first arrival. No new load during sampling. | No findings. Same fixture's logs exporter now showed **0 in flight** and queue **0/4**; receiver accepted and exporter sent rates both **0** in the idle interval. RUN002/RUN003 unknown, RUN004 observed **0**. | The successful retry is fixture ground truth, not a CLI delivery result. Both samples bounding the displayed sent rate were after the retry. No finding is not proof of health. |

The observations use the verified [family semantics and identities](README.md#metric-inventory). RUN001 localizes to an exporter with a matching queue identity. Logs RUN002/RUN003 and RUN004 identify the role and a rule-local series, not necessarily a named component or a link to an overview ordinal; only the overview's verified same-exporter, same-interval logs trend joins are interpreted above. Counter deltas are log records at different boundaries, not request counts. The contrib 0.166.0 [exporter observation sender](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/obs_report_sender.go) [wraps retry](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/base_exporter.go): an individual HTTP response during a pending retry need not produce a failed-send series. Neither that counter nor HTTP errors alone quantify final or end-to-end loss.

### Other signals and limits

- Reran the original slow-reject harness and verifier on Linux amd64 for **logs, metrics and traces**, both pinned releases (0.144.0 and 0.166.0). For metrics and traces see [DO-980](README.md#standalone-exporter-failures-do-980): positive enqueue and send deltas separately over each pair of failure scrapes (+92 and +7 metric points or spans on each fresh replay), not HTTP status inference. Healthy enqueue absent; healthy send observed zero on 0.144.0, absent on 0.166.0. Existing `task check` tests exercise inspect's projections for those excerpts. They are not new standalone CLI windows in this artifact.
- In the DO-994 logs-only CLI windows, non-log queue/rate/in-flight evidence is unavailable and non-log failure rules are unknown. Non-log queue pressure and in-flight mappings have separate [fixture evidence](README.md#supplemental-metrics-and-traces-evidence) and [backoff evidence](README.md#metrics-and-traces-in-flight-requests-do-982). This lane did not retest non-log outage or HTTP 429/recovery or 0.144.0 CLI output. Non-log receiver refusals and same-interval non-log queue/failure joins are not projected by `inspect`.
- No new detection support: `inspect` does not diagnose an HTTP status, retry count/exhaustion, or backoff time. DNS, timeout/TLS failures, prolonged or repeated throttling, retry exhaustion, gRPC, multi-exporter attribution, persistent queues, restarts and scrape gaps were not exercised here. No processor or pipeline localization, stage latency, payload size, distribution-wide compatibility, or end-to-end health or loss claims.

### Reproduce and verify

From a **clean** checkout containing the harness, with Go, Python 3, Docker on the local Unix socket, Linux amd64 execution and both exact images in the [evidence header](controlled-exporter-do-994.md) cached:

```sh
mkdir -p .build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o .build/otellens-controlled ./cmd/otellens
out=$(mktemp -d)
bash testdata/runtime/controlled-exporter.sh .build/otellens-controlled "$out/do-994.md"
```

The checked-in artifact used a clean CLI build before harness changes (full base SHA in the artifact header). The harness checks the build's embedded Git provenance and requires an unused output path. The output has the exact CLI flags with a symbolic fixture target. The Collector uses [`collector.yaml`](collector.yaml); the backoff config enables retry with 1s initial/15s max interval, no jitter, 30s max elapsed. The 15s cap permits the 12s delay; contrib 0.166.0's [retry sender](https://github.com/open-telemetry/opentelemetry-collector/blob/v0.166.0/exporter/exporterhelper/internal/retry_sender.go) bounds a destination-requested delay by the configured maximum interval. The shell validates the fixture config and Collector version, runs fresh Collectors with `--network none`, and connects only the pinned worker to each Collector's loopback namespace. No published ports, Docker socket mounts, network discovery, live targets, or raw scrape files in this harness. It fails on unexpected findings, values, windows, coverage, probe behavior or fixture label/endpoint leaks; it keeps only complete default-redacted CLI stdout and fixture counts/times. Counts and timestamps will vary. Containers and temporary generated config are removed on exit.

Verification for this run (all passed):

```sh
task check
go build ./...
python3 testdata/runtime/verify.py
bash -n testdata/runtime/capture.sh
bash -n testdata/runtime/controlled-exporter.sh
out=$(mktemp -d)
for signal in logs metrics traces; do
  bash testdata/runtime/capture.sh "$out/$signal" "$signal"
  python3 testdata/runtime/verify.py --signal "$signal" "$out/$signal"
done
rm -r "$out"
git diff --check
git diff --cached --check
```

The original harness pulls the same pinned images and writes synthetic snapshots only under its temporary output directory; no tracked captures were replaced. Also reran the standalone harness above: five asserted windows, ten complete stdout captures, redaction review passed. No DO-994 containers remained after verification.

## DO-995 — process pressure and continuity

### Measured results

JSON measurements below summarize the [complete captures](controlled-process-do-995.md). `mCPU` is thousandths of a core. Values rounded here; exact UTC endpoints, both formats, and intervention times are in the artifact. Each recovery row's CPU/RSS values describe the **post-break** run, not first-to-last across the break.

| Window / requested → observed / usable | Harness ground truth | CLI observation (instance scope for process metrics) |
|---|---|---|
| [Idle control](controlled-process-do-995.md#idle-control), 7s → 5.994s / 3 | No OTLP submissions or sink requests. | CPU average / sampled peak **0 / 0 mCPU**; RSS **202.05 MiB**, **+16 KiB**. Logs throughput and failure/refusal counters unavailable, not zero. |
| [CPU workload](controlled-process-do-995.md#cpu-workload), 7s → 6.002s / 3 | 210 synthetic trace requests got HTTP 200; no logs. | CPU **28.325 / 29.983 mCPU**, vs observed idle zero. RSS **219.57 MiB**, **+16.69 MiB**; accepted spans rate present. No CPU saturation claim. |
| [Memory workload](controlled-process-do-995.md#memory-workload), 7s → 6.002s / 3 | 12 bounded log requests got HTTP 200; no batch reached the sink during either call. | RSS **221.70 MiB**, **+640 KiB** across the sampled run; CPU **4.998 / 9.995 mCPU**. Logs exporter queue **0/4** is a different measurement from the harness's buffered batch. JSON retains one valid zero-delta refusal pair despite missing earlier evidence; the aggregate refusal rule is unknown in both formats. |
| [Post-drain idle](controlled-process-do-995.md#post-drain-idle), 7s → 6.002s / 3 | One batch got HTTP 200 at the loopback sink before capture; no new load. | CPU **0 / 0 mCPU**; RSS **228.07 MiB**, **+4 KiB**, still above the idle control. Accepted and sent log rates independently **0** over later valid pairs, not delivery measurements. |
| [Contrib scrape gap and recovery](controlled-process-do-995.md#contrib-scrape-gap-and-recovery), 13s → 12.002s / 4 | Docker paused the Collector during one scrape; resumed same process. | One `scrape_timeout`; CPU **3.333 / 3.333 mCPU**, RSS **228.14 MiB**, **+4 KiB** in the roughly 3s recovery pair, not across 12s. Recovered queue change and accepted/sent rates observed **0**. RUN004 observed **0** across its best valid pair and reports a discontinuity (two valid pairs total); RUN001 unknown (no contiguous 5s). |
| [Contrib restart and recovery](controlled-process-do-995.md#contrib-restart-and-recovery), 10s → 9.000s / 4 | Actual restart between successful scrapes; Docker start time and target instance marker changed. | CPU **0 / 0 mCPU**, RSS **201.16 MiB**, **+280 KiB** in the new pair. No scrape failure; overview separates old and new CPU/RSS, heap allocation and queue intervals. Legacy rules unknown; no cross-source rate or finding. |
| [SigNoz restart and recovery](controlled-process-do-995.md#signoz-restart-and-recovery), 10s → 9.001s / 4 | Actual restart between successful scrapes with the DO-978 labeled profile. | CPU **0 / 0 mCPU**, RSS **156.77 MiB**, **+188 KiB** in the new pair; old series retained separately. No heap, heap allocation or uptime measurement on this profile; no cross-source rate or finding. |
| [Synthetic counter reset and recovery](controlled-process-do-995.md#synthetic-counter-reset-and-recovery), 10s → 9.002s / 4 | No Collector; four fixed responses per format, same source marker and increasing uptime, selected counters fall between slots 3s and 6s. | `counter_reset` for affected counters. CPU average and sampled peak **199.957 mCPU** in the 6s→9s recovery pair. RUN002 **+2 log records** only in that pair, not across the reset; two valid intervals. Independent queue **1/4**, trend **0**, and RSS **+100 bytes** across its unchanged continuity. |

### How to read the evidence

- CPU is measured instance CPU-seconds per elapsed second (cores), not a limit, saturation indication, or peak between scrapes. RSS is a point and signed net change over the latest contiguous run at that point; **RSS peak is not reported**. Current allocated Go heap and cumulative heap allocation rate are different measurements. Released batches may not return RSS to baseline. No component culprit, processor operation, resource limit/headroom, end-to-end loss, or health is inferred.
- An observed zero can be scoped to a valid interval (for example, idle logs rate after drain); an absent series is not zero. Failure/refusal counters and nonmatching signal evidence are mostly absent here. The actual restart windows expose `conflicting_instances`/`mapping_conflicting`: legacy rules withhold results across the source change, while the overview keeps separate segments where adjacent observations are available. An older segment is not a current reading.
- SigNoz reuses the DO-978 resource-label profile for actual CPU/RSS validation. Its emitted heap and uptime series have resource labels and remain unsupported for the corresponding overview measurements; the harness can still independently observe its startup and changed instance marker. Pinned SigNoz lacks a `validate` subcommand; fixture readiness and real CLI scrapes are required instead. This is not a distribution/version eligibility test.
- Synthetic reset data never stand in for running Collector evidence. A falling CPU, allocation, throughput or failure counter breaks that counter's interval without invalidating an independently verified queue/gauge. Stable marker and rising uptime intentionally distinguish that case from a restart. No real same-process counter reset or uptime-only restart was injected. No OOM, throttling, multi-instance aggregation, malformed-scrape or skipped-slot cases tested here.

### Fixed fixture bounds

[Contrib workload config](controlled-process.yaml) uses local OTLP/HTTP only. CPU exercise offers up to 210 requests of 512 spans each (each body under 128 KiB, one in flight, at least 32ms between submissions, no new submissions after 7.5s), sent to a nop exporter. The memory workload offers at most 12 requests of 128 logs each (4 KiB synthetic body per record, under 544 KiB per request, one in flight, at least 220ms between submissions, no new submissions after 5s), held below the 4,096-record batch trigger and flushed to a local sink on its 30s timer. The sink accepts one request of up to 8 MiB; each OTLP client request has a 1s timeout and the sink has a 2s read limit. No OTLP submissions during idle, restart or gap windows. The SigNoz restart uses the [unmodified DO-978 config](process-identity/collector.yaml).

All containers: Linux amd64, cached digest pins, one CPU, 64 PIDs, read-only, unprivileged, no capabilities or persistent logs. Collectors capped at 384 MiB each, runner 128 MiB, anchor 32 MiB; swap disabled for all. One Collector and one runner at a time, sharing only the network namespace of a `--network none` anchor. Local Unix Docker socket only; no socket mounts, external access or published ports. Anchor exits after 145s, worker commands time out at 65s, engine operations at 10s; outer reproduction deadline 150s with normal exit/interrupt cleanup. No load injected into host processes or unrelated containers. These are fixture controls, not values obtained by `inspect`.

Each text/JSON invocation has fixed 3s cadence and 1s scrape timeout: 7s for each workload/control, 10s for each restart/reset, 13s for the pause-induced gap. The two independent invocations run concurrently. The restart is between slots 3s and 6s; pause spans slot 6s and its timeout but ends before 9s. Gap includes a post-resume adjacent pair. The separate synthetic reset fixture serves exactly four scrapes per format, no Collector process behind either listener.

### Reproduce

From a clean checkout with Go, Python 3, Docker on the local Unix socket and all three exact images from the [artifact header](controlled-process-do-995.md) already cached:

```sh
mkdir -p .build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o .build/otellens-do-995 ./cmd/otellens
out=$(mktemp -d)
timeout 150s bash testdata/runtime/controlled-process.sh .build/otellens-do-995 "$out/do-995.md"
```

The checked-in result uses merged `main` before this harness, with clean embedded Git SHA. Record counts, timings and byte readings can vary; process/queue data availability depends on emitted HELP/TYPE, labels and continuity, not digest membership. The harness retains no scrape body or input payload. The output has complete default-redacted CLI stdout and bounded fixture facts only; delete the temporary output directory when done.

Verification passed: bounded harness run (8 windows, 16 complete stdout blocks), independent JSON decoding and fixture-label/endpoint scan of the artifact, `task check`, `go build ./...`, `python3 testdata/runtime/verify.py` (existing logs/metrics/traces snapshots for both versions), `bash -n testdata/runtime/controlled-process.sh`, Python AST parse, and Git whitespace checks. No DO-995 containers remained.


## DO-996 — intermittent fan-out and multi-exporter independence

### Fixture and what it establishes

Both exporters received the same receiver input in all cases. Sink A returned HTTP 200; sink B also returned 200 except in the degraded case, where it delayed 750ms and returned HTTP 400. Retry was disabled. A had a four-request queue and B a five-request queue so that a slow B would not hide A's independent measurements. Each case used a fresh Collector and pinned runner. Default terminal and JSON invocations ran concurrently with independent scrapes; the degraded case added one opt-in names invocation. See [complete stdout](controlled-fanout-do-996.md) for exact windows, counts, rates and findings.

| Case | Harness ground truth | What `inspect` showed | Limits |
|---|---|---|---|
| [Idle control](controlled-fanout-do-996.md#idle), 3s cadence | No OTLP submissions; both sinks started. | Both exporter queues measured 0/4. Receiver accepted and exporter sent counter series were absent, so their rates were unavailable, not measured zero. No findings. | Confirms absent counters are not coerced into zero. Queues prove no backlog only. |
| [Sustained fan-out](controlled-fanout-do-996.md#sustained), 3s cadence | Continuous shared input; both sinks returned 200. | One receiver accepted rate and two independently listed exporter sent rates, all positive. Both exporter queues were 0; no findings. The two exporter rates were not summed. | Not a delivery reconciliation or proof that every input reached both sinks. |
| [Burst, fast](controlled-fanout-do-996.md#burst-fast), 1s cadence; [Burst, slow](controlled-fanout-do-996.md#burst-slow), 3s cadence | Bursts at 1–2s and 5–7s, three log records per request. | Latest accepted and both sent rates were positive because the final interval overlapped the 5–7s burst: about 60 records/s in the ~1s fast interval and 20/s in the 3s slow interval. Both exporter series stayed separate; no findings. | The earlier 1–2s burst was not a separate historical observation in the latest-rate view. Cadence changes the interval average; neither is an instantaneous maximum or full-window integral. |
| [Recovery, fast](controlled-fanout-do-996.md#recovery-fast), 1s; [Recovery, slow](controlled-fanout-do-996.md#recovery-slow), 3s | Same early burst at 1–2s, no late burst, then idle through 7s. | Both accepted and sent latest-interval rates were observed **0** even though the harness delivered traffic earlier in the window. No findings. | This is a missed-spike limitation of the current latest-interval projection, not evidence that no traffic occurred. The harness counts preserve ground truth. |
| [Degraded fan-out](controlled-fanout-do-996.md#degraded), 3s cadence; includes opt-in names | Sink B delayed 750ms then returned 400; A returned 200. Receiver had 17 successful and 172 non-200 submissions; B received only 12 requests against A's 188. | A queue **0/4**, B queue **4–5/5** at three observations. A sent rate stayed positive (about 19.7/s), B's latest sent rate was 0. RUN001, enqueue failures and failed sends localized to one exporter series; receiver refusals stayed receiver-scoped. | Does not establish an end-to-end loss count, root cause, or receiver-to-exporter path. Findings remain independent; totals are not summed across A/B. |

The opt-in named text showed `otlphttp/a` and `otlphttp/b` alongside their distinct redacted series; default text and JSON did not expose those IDs, raw labels, endpoints or sink responses. No pipeline ID was emitted. The queue pressure and failure findings did not merge different exporter identities, and the healthy A measurement remained available alongside B's finding.

### Reproduce and verify

From a clean checkout with Go, Python 3, Docker on the local Unix socket, Linux amd64 execution and the exact images in the [artifact header](controlled-fanout-do-996.md) cached:

```sh
mkdir -p .build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o .build/otellens-do-996 ./cmd/otellens
out=$(mktemp -d)
timeout 150s bash testdata/runtime/fanout/controlled-fanout.sh .build/otellens-do-996 "$out/do-996.md"
```

The harness uses `--network none` and a worker sharing the Collector's loopback namespace; no published ports, socket mounts, external targets, or raw scrape retention. It requires the clean embedded Git revision and validates all seven cases before writing a new output file. Timings and counts will vary; helper assertions check series independence, zero-vs-absent behavior, cadence coverage, degraded-queue separation and redactions rather than exact traffic counts. Containers and temporary files are removed on exit.

Verification for this run: full harness passed (7 cases, 15 complete stdout blocks), `task check`, `go build ./...`, `python3 testdata/runtime/verify.py`, `bash -n testdata/runtime/fanout/controlled-fanout.sh`, Python syntax check, artifact private-label scan, and Git whitespace checks. No DO-996 containers remained.
