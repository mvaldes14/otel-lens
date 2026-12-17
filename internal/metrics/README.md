# Bounded metrics collection (DO-960)

`Collect` is the bounded sampling boundary used by `inspect` and `diagnose`. It does not select metric mappings, evaluate findings, or define report schemas; those belong to `internal/metrics` normalization, `internal/rules`, and `internal/report` respectively.

| Setting | Default | Inclusive bounds |
|---|---:|---:|
| Collection window | 30 s | 1 s–2 min |
| Scrape interval | 5 s | 1 s–30 s |
| Per-scrape timeout | 10 s | 1 s–30 s |
| Response body | — | 1 MiB per attempt |
| Response headers | — | 64 KiB per attempt |

Attempt immediately, then at fixed slots measured from collection start. Allow only one in-flight request. Skip and report slots elapsed during an attempt; no backfill or catch-up burst. The final slot starts before the end of the window. Last attempt's deadline is the earlier of the per-attempt timeout and the collection deadline; collection can return early after its last slot. Caller cancellation stops further attempts and returns its context error alongside any earlier samples. Successfully captured data survives failed scrapes; no usable samples returns `ErrNoSamples`. At most 120 slots are possible; raw response bytes are not retained after decoding.

One direct GET per attempt to the supplied HTTP(S) URL. System TLS verification stays enabled; no proxy, redirect following, or discovery. Request and require Prometheus text `0.0.4` with an identity body; reject OpenMetrics, protobuf, unversioned text, and compressed responses. Detect oversized bodies both from declared length and while reading (including chunked responses). Endpoint, raw status text, body, parser errors, and label values do not enter diagnostics. Parsed labels are source evidence, not safe diagnostic strings.

## Parser review

Use `github.com/prometheus/common/expfmt` **v0.74.0** (Apache-2.0), specifically `TextToMetricFamilies` in legacy Prometheus name validation mode. It parses both real fixture shapes without renaming counter families or inferring type from `_total`. It preserves DTO metric kind, labels, and optional source timestamp; local scrape completion time is separate. Untyped lines stay untyped and are not typed evidence for future rules. Whole malformed scrapes are discarded rather than using the parser's partial result. Empty scrapes do not create observations. Reject duplicate returned series by full, order-independent label identity. `expfmt` assembles histogram/summary rows into composite DTOs; this is not a semantic validator of bucket layout, counts, or quantiles. No stage-latency mapping relies on those data here.

This parser avoids reimplementing text and escaping or importing Prometheus server/storage packages. Direct dependencies are `prometheus/common` and its returned DTO package `prometheus/client_model` (v0.6.3, Apache-2.0). The sampler's non-standard transitive build packages are `google.golang.org/protobuf`, `munnerz/goautoneg`, and `pandatix/go-abnf`; versions are pinned in `go.mod` / `go.sum`. Collector-specific mapping and ambiguity checks belong downstream.

Verify with `go test ./internal/metrics`, `go test -race ./internal/metrics`, and `task check`.
