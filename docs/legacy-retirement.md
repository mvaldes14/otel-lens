# Legacy retirement inventory

Status: inventory only. This PR keeps every legacy package and fixture. The primary executable is now the root `otel-lens` package; legacy commands remain buildable and tested until a separately reviewed removal.

## Retirement inventory

| Area | Legacy items | Retirement action |
|---|---|---|
| Entry point and CLI | `cmd/otellens/`; `internal/cli/` (audit, inspect, diagnose, code-task, watch, flags and terminal modes) | Remove after explicitly accepting that legacy command surface and behavior are not part of the rewritten MVP. |
| Business packages | `internal/config/` (YAML audit and graph), `internal/metrics/` (legacy sampler/projections), `internal/report/` (text/JSON/goldens), `internal/rules/` (static/runtime rules) | Remove with `cmd/otellens`; first preserve any evidence contract or runtime behavior deliberately selected for the MVP. Do not migrate these packages into the minimal root CLI by default. |
| Deployment/docs | `deploy/example-audit-job.yaml`, `deploy/README.md`, `internal/config/README.md`, `internal/metrics/README.md`; older `testdata/runtime/README.md` claims about legacy `inspect`; `AGENTS.md` instructions naming `cmd/otellens`/`internal` | Remove audit-only deployment and package docs; revise fixture docs. `AGENTS.md` now names root CLI as primary, but its legacy audit-JSON compatibility sentence remains until that contract is retired. |
| Legacy-only fixtures | `testdata/audit*.yaml`, `collector.yaml`, `metrics.prom`, audit/diagnose goldens, and runtime fixture families for batch observations/sizes, processor duration/items, refusals, exporter failures, process budgets/identity, in-flight queues, fanout, watch, and old inspect reports | Delete synthetic configs and generated goldens with their test owners. First map any capture that can strengthen root regression coverage. Preserve useful sanitized Collector `.prom` captures and manifests, especially healthy/controlled-failure snapshot pairs and process-identity examples. No blanket `testdata/runtime` deletion. |
| Module graph/notices | `go.mod`, `go.sum`, `THIRD_PARTY_NOTICES` | After deleting legacy imports, run `go mod tidy`. `go.yaml.in/yaml/v3` and `golang.org/x/term` are legacy-only. `prometheus/common` and `prometheus/client_model` are used by the rewrite. Re-evaluate protobuf and indirect `goautoneg`/`go-abnf` after tidy; regenerate notices from the resulting graph. Keep `LICENSE`. |
| Build/check | `Taskfile.yml`, `.github/workflows/ci.yml` | Current `task build`, `task test`, `go install .`, CI explicit build, and Dockerfile target root CLI. Keep broad `task test-legacy` and CI `./...` while legacy code exists; remove those legacy test paths after retirement. Keep formatting checks over root sources. |
| Image/release | `Dockerfile`, `.dockerignore`, `.github/workflows/publish-image.yml` | Dockerfile now builds root `otel-lens`. The only release workflow is a manual, main-only GHCR image publish; no binary/tagged-release workflow exists. Do not dispatch it as part of retirement. Recheck image entrypoint and license files after dependency cleanup. |

## Safe retirement sequence

1. Review the explicitly dropped legacy command/API surface, including audit JSON v1, before deleting its packages; keep this PR's root behavior and sanitized fixtures unchanged.
2. Remove legacy entry point/packages and their owned synthetic tests/goldens; retain and re-home useful sanitized captures with provenance.
3. Remove audit-only deploy/docs, update fixture and agent instructions, then tidy `go.mod`/`go.sum` and third-party notices.
4. Drop `test-legacy`, simplify CI to root package, and verify `task check`, `go install .`, Docker build, and the manual image workflow definition. Do not publish or deploy without separate authorization.

This plan does not authorize deletions or release actions in this PR.
