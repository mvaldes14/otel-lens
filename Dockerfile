# Builds the standalone CLI; no Collector distribution or service is embedded.
FROM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY main.go scrape.go metrics.go evaluate.go report.go ./
COPY templates/ ./templates/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/otel-lens .

# Distroless static includes system CA roots for future HTTPS scrapes.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/otel-lens /otel-lens
COPY LICENSE THIRD_PARTY_NOTICES /licenses/otel-lens/
ENTRYPOINT ["/otel-lens"]
