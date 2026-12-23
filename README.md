# OtelLens

Read-only CLI that samples one OpenTelemetry Collector Prometheus endpoint. It reports observed receiver, processor, exporter, queue, failure, and Collector resource measurements. It does not parse Collector configuration or reconstruct pipelines.

## Build and run

Build canonical executable name from repository root:

```sh
go build -o otellens ./cmd/otellens
./otellens --endpoint http://localhost:8888/metrics \
  --duration 30s --interval 5s --timeout 10s
```

Defaults: 30s collection, 5s interval, 10s timeout. The CLI is built from Go source; no Collector process is bundled. `task build` writes `.build/otellens`.

Docker image entrypoint is `/otellens`:

```sh
docker build -t otellens:local .
docker run --rm otellens:local --endpoint http://host.docker.internal:8888/metrics
```

## Report behavior

The report groups observed measurements under LOGS (records/s), METRICS (points/s), and TRACES (spans/s), then by receiver, processor, and exporter. Sections without observations are omitted. Rates use adjacent valid samples and full series identity; measured zero remains `0.0`, unavailable measurements remain absent. Queue values and positive failure observations appear beneath associated components. Queue warnings preserve series identity and highest sustained severity even after recovery.

Failure observations are counter increases across valid adjacent scrapes; resets and scrape gaps are not bridged. Refusals and enqueue failures do not prove end-to-end telemetry loss. Queue thresholds are WARN above 80% and CRITICAL above 95%, each requiring two consecutive valid observations. Peak occupancy is historical; current occupancy and growth use the latest valid queue observation. Missing optional metrics are not treated as zero.

Unreachable endpoints and unsupported metrics endpoints return explicit errors. Failed scrape counts and insufficient consecutive samples are reported when applicable. Exit status alone is not a health claim.

## Kubernetes inspection

Use a stable single-Collector pod endpoint; do not inject failures or modify Collector configuration:

```sh
kubectl -n <namespace> port-forward pod/<collector-pod> 18888:8888
./otellens --endpoint http://127.0.0.1:18888/metrics \
  --duration 60s --interval 5s --timeout 10s
```

A load-balanced Service can route requests to distinct Collector processes. Their counter and resource histories are not interchangeable, and OtelLens does not aggregate replicas.

## Development

```sh
gofmt -w cmd/otellens/*.go internal/otellens/*.go
go vet ./...
go test -count=1 ./...
go build -o .build/otellens ./cmd/otellens
task check
docker build -t otellens:pr53 .
```

Sanitized runtime captures and provenance are in `testdata/runtime/`; tests use them for healthy and controlled-failure report behavior. The thin `cmd/otellens` entrypoint calls the single `internal/otellens` application package. Keep future subcommand dispatch in that package; split internal packages only when distinct responsibilities need independent boundaries. Docker embeds `internal/otellens/templates/report.tmpl` into the executable.

The repository and Go module retain the name `otel-lens`; the product is OtelLens and the executable is `otellens`. No release-binary/archive workflow currently exists; if added, it should package `otellens` under that executable name.
