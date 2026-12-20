# Controlled validation

| Ticket | Isolated fixture coverage | Complete CLI evidence |
|---|---|---|
| DO-994 | Logs: clean load, sustained exporter queue saturation, enqueue and send failures, unreachable destination, HTTP 429 retry/backoff and settled idle control. Existing non-log failure fixtures reverified separately. | [DO-994 terminal and JSON stdout](controlled-exporter-do-994.md) |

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
