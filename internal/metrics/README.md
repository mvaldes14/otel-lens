# Bounded metrics collection (DO-960)

`Collect` (`diagnose`) and `CollectInspect` (`inspect`) use the same bounded sampler. Neither evaluates findings or defines report schemas; those belong to `internal/rules` and `internal/report`.

| Setting | Default | Inclusive bounds |
|---|---:|---:|
| `inspect` collection window | 30 s | 1 s–10 min |
| `diagnose` collection window | 30 s | 1 s–2 min |
| Scrape interval | 5 s | 1 s–30 s |
| Per-scrape timeout | 10 s | 1 s–30 s |
| Sample-slot budget | 6 at defaults | At most 120 per invocation |
| Response body | — | 1 MiB per attempt |
| Response headers | — | 64 KiB per attempt |

Attempt immediately, then at fixed slots measured from collection start. Allow only one in-flight request. Skip and report slots elapsed during an attempt; no backfill or catch-up burst. The final slot starts before the end of the window. Last attempt's deadline is the earlier of the per-attempt timeout and the collection deadline; collection can return early after its last slot. Caller cancellation stops further attempts and returns its context error alongside any earlier samples. Successfully captured data survives failed scrapes; no usable samples returns `ErrNoSamples`. The slot count is `ceil(duration / interval)` and may not exceed 120. Thus `inspect --duration 10m` uses the default 5 s cadence (120 slots); a 1 s cadence is accepted through 2 min, but a longer 1 s window is rejected before scraping rather than silently sampled or truncated. This keeps retained sample memory bounded. Raw response bytes are not retained after decoding; parsed samples remain for the window. `diagnose` keeps its 2 min cap.

One direct GET per attempt to the supplied HTTP(S) URL. System TLS verification stays enabled; no proxy, redirect following, or discovery. Request and require Prometheus text `0.0.4` with an identity body; reject OpenMetrics, protobuf, unversioned text, and compressed responses. Detect oversized bodies both from declared length and while reading (including chunked responses). Endpoint, raw status text, body, parser errors, and label values do not enter diagnostics. Parsed labels are source evidence, not safe diagnostic strings.

## Parser review

Use `github.com/prometheus/common/expfmt` **v0.74.0** (Apache-2.0), specifically `TextToMetricFamilies` in legacy Prometheus name validation mode. It parses both real fixture shapes without renaming counter families or inferring type from `_total`. It preserves DTO metric kind, labels, and optional source timestamp; local scrape completion time is separate. Untyped lines stay untyped and are not typed evidence for future rules. Whole syntactically malformed scrapes are discarded rather than using the parser's partial result. Empty scrapes do not create observations. The parser does not validate identities for every returned family: supported-family readers reject or mark duplicate and invalid series locally, while unrelated families cannot invalidate a supported measurement. `expfmt` assembles histogram/summary rows into composite DTOs; this is not a semantic validator and can hide duplicate `_sum`/`_count` rows or a bucket with no `le` label. Standalone inspect separates the vetted processor-duration and batch-size histogram families before that consolidation. It uses the same text parser to read declarations and scalar constituents, then assembles rows by complete non-`le` labels. Invalid constituent evidence stays local to that histogram series; syntactically malformed text still fails the scrape. Diagnose retains its original decoding path.

This parser avoids reimplementing text and escaping or importing Prometheus server/storage packages. Direct metric dependencies are `prometheus/common` for exposition parsing, `prometheus/client_model` for DTOs, and `google.golang.org/protobuf` for cloning histogram rows during inspect-specific parsing. `munnerz/goautoneg` and `pandatix/go-abnf` are transitive parser dependencies; versions are pinned in `go.mod` / `go.sum`. Collector-specific mapping and ambiguity checks belong downstream.

Verify with `go test ./internal/metrics`, `go test -race ./internal/metrics`, and `task check`.

## Watch lifecycle

`Watch` is the standalone inspect stream, not a persistent monitor. It uses the same endpoint validation, transport protections, per-attempt timeout, `ParseInspect` decoding, and 1 MiB response bound as `CollectInspect`. Options are bounded to 10 minutes of rolling history and at most 120 slots (`ceil(duration / interval)`), with the same 1–30s cadence and 1–30s timeout. `opts.Duration` is not a total runtime; it is the trailing history horizon. One immediate scrape starts the stream, then at most one attempt is active at a time. A slow attempt skips elapsed slots as `busy_slot` diagnostics rather than issuing a catch-up burst. Each emitted result is a copy of the retained rolling samples and diagnostics; the next scrape cannot mutate an earlier snapshot.

Retained samples and diagnostics are independently capped at 120. Sample history also drops old points outside the configured duration while keeping enough adjacent evidence for a crossing interval; this does not bridge gaps. Failed scrapes add diagnostics while earlier valid samples remain available to report projections, which mark stale or unavailable evidence rather than treating it as zero. Context cancellation stops the timer and transport; a nil emit callback result means the caller requested a stop. No state is shared between concurrent watchers and no data is persisted.

Fake-clock tests cover 125 emissions at 5s cadence with 120 retained samples, a 12s slow scrape that skips 5s/10s slots without catch-up, malformed-scrape recovery, diagnostic bounds, cancellation, and invalid options. Loopback CLI tests cover plain non-TTY appends, terminal frame construction, JSON rejection, fail-fast thresholds, and interruption after samples.
