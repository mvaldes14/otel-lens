# AGENTS.md

## Project goal

OtelLens is a local, read-only diagnostic tool for OpenTelemetry Collectors. Ultimate runtime goal: point it at a Collector having issues and identify which component role—**receiver, processor, or exporter**—shows the issue, using measured evidence and clear next steps. Pipeline attribution is useful but secondary; never fabricate component or pipeline identity. Instance-only findings are unlocalized and do not satisfy component localization.

Current CLI is a prototype, not production-troubleshooting-ready. Read `README.md` and the relevant project notes before broadening claims or support.

## Safety and evidence rules

- Runtime collection is read-only. Never inject failures into live Collectors; use isolated, pinned fixtures for controlled failures.
- Treat `pass`, exit 0, missing metrics, and partial coverage as insufficient to claim Collector health.
- Distinguish absent series from observed zero. Preserve unknowns, reset intervals, scrape gaps, and identity scope.
- Add metric interpretations only for tested Collector versions. Verify family type, units, semantics, and identity labels before using them.
- Do not infer processor trouble from ingress/egress differences, map component metrics to pipelines from config names alone, or claim root cause/end-to-end telemetry loss without evidence.
- Keep output deterministic and redacted. Do not emit raw config IDs/settings, endpoint credentials, scrape bodies, or sensitive labels.
- Preserve audit JSON v1. Treat inspect/diagnose report changes as compatibility-sensitive; stop and ask before a breaking contract change.

## Code and tests

- Go project. Keep business logic in `internal/`; CLI entrypoint is `cmd/otellens`.
- Follow existing package patterns and favor focused changes with tests and deterministic golden output where applicable.
- Run `gofmt` on changed Go files. Standard verification: `task check` (format check, vet, tests, build, CLI help smoke test). Run targeted tests while iterating.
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
