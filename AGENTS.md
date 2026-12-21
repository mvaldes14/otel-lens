# AGENTS.md

## Project goal

OtelLens is a local, read-only diagnostic tool for OpenTelemetry Collectors. Ultimate runtime goal: point it at a Collector having issues and identify which component role—**receiver, processor, or exporter**—shows the issue, using measured evidence and clear next steps. Pipeline attribution is useful but secondary; never fabricate component or pipeline identity. Instance-only findings are unlocalized and do not satisfy component localization.

Current CLI is a prototype, not production-troubleshooting-ready. Read `README.md` and the relevant project notes before broadening claims or support.

## Runtime product priorities

The primary product is runtime troubleshooting through the standalone
`otel-lens` CLI in the repository root. It samples one running Collector's
metrics endpoint without requiring configuration.

- Prioritize useful measurements from running Collectors.
- Runtime inspection must work without Collector configuration.
- Fixtures provide regression coverage and compatibility
  evidence. Never use fixture membership as a runtime
  eligibility requirement.
- Determine measurement compatibility from observed metric
  semantics, types, units and required labels.
- Unknown distributions and versions must not prevent
  otherwise compatible measurements.
- Missing evidence degrades only the affected measurement.
- Separate measurement availability from diagnostic confidence.
- Prefer a useful partial report over an empty assessment.
- Default terminal output targets operators during incidents.
- Preserve detailed evidence in JSON and verbose output.
- Do not expand static audit functionality unless explicitly
  requested.
- Validate runtime improvements against representative live
  endpoints whenever available and authorized.

## Safety and evidence rules

- Runtime collection is read-only. Never inject failures into live Collectors; use isolated, pinned fixtures for controlled failures.
- Treat `pass`, exit 0, missing metrics, and partial coverage as insufficient to claim Collector health.
- Distinguish absent series from observed zero. Preserve unknowns, reset intervals, scrape gaps, and identity scope.
- Verify metric interpretations against source documentation and tested evidence. Verify family type, units, semantics, and identity labels before using them; treat version as provenance, not eligibility.
- Do not infer processor trouble from ingress/egress differences, map component metrics to pipelines from config names alone, or claim root cause/end-to-end telemetry loss without evidence.
- Keep output deterministic and redacted. Do not emit raw config IDs/settings, endpoint credentials, scrape bodies, or sensitive labels.
- Preserve legacy audit JSON v1 and legacy `inspect`/`diagnose` contracts while those packages remain. Root `otel-lens` has a separate terminal-only contract; do not imply legacy report schemas apply to it.

## Code and tests

- Primary rewrite is a single Go package in root (`main.go`, `scrape.go`, `metrics.go`, `evaluate.go`, `report.go`); root tests target this CLI. Legacy `cmd/otellens` and `internal/` packages remain preserved pending retirement and are not the primary runtime path.
- Keep changes in the root package unless a task explicitly targets legacy code. Do not introduce packages or dependencies for the minimal rewrite.
- Run `gofmt` on changed Go files. Standard verification: `task check` (format check, vet, rewrite and legacy tests, rewritten CLI build, help smoke test). `go install .` installs rewritten `otel-lens` CLI.
- Runtime regression fixtures are documented in `testdata/runtime/README.md`; do not treat them as blanket support for all Collector distributions.

## Execution and Delivery

- Assigning an implementation task authorizes its delivery
  through a draft PR by default.
- Do not stop at implemented, staged, committed, or pushed.
  These are intermediate states, not completed deliverables.
- Continue through verification, commit, push, PR creation,
  and task-result reporting without routine approval.
- Repair verification failures within scope before escalating.
- Local-only execution must be explicitly requested.
- Never merge, deploy, or enable auto-merge without approval.
- Follow higher-priority instructions when delivery authorization requirements conflict.
