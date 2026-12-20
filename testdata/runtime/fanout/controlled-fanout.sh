#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 2 || ! -x $1 || -e $2 ]]; then
  printf 'Usage: bash %s CLEAN_LINUX_AMD64_OTELLENS NEW_MARKDOWN_FILE\n' "$0" >&2
  exit 2
fi
here=$(cd -- "$(dirname -- "$0")" && pwd)
bin=$(realpath -- "$1")
build=$(go version -m "$bin")
revision=$(awk -F= '/build[[:space:]]+vcs.revision=/ {print $2}' <<< "$build")
[[ $revision =~ ^[0-9a-f]{40}$ && $build == *vcs.modified=false* && $build == *GOOS=linux* && $build == *GOARCH=amd64* ]] || {
  printf 'Use a clean Linux amd64 build (see controlled-validation.md).\n' "$0" >&2
  exit 2
}
unset DOCKER_HOST DOCKER_CONTEXT
docker=(docker --host unix:///var/run/docker.sock)
collector=docker.io/otel/opentelemetry-collector-contrib@sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118
worker=docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391
restricted=(--platform linux/amd64 --pull never --read-only --cap-drop ALL --security-opt no-new-privileges --user 65532:65532)
work=$(mktemp -d)
prefix=do-996-${work##*.}
cleanup() {
  local status=$? name
  for name in "$prefix-worker" "$prefix-collector" "$prefix-validate"; do
    if "${docker[@]}" container inspect "$name" >/dev/null 2>&1; then
      "${docker[@]}" rm -f "$name" >/dev/null || status=1
    fi
  done
  rm -rf -- "$work"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

version=$("${docker[@]}" run --name "$prefix-validate" --rm --network none "${restricted[@]}" "$collector" --version)
[[ $version == 'otelcol-contrib version 0.166.0' ]]
config=$here/collector.yaml
"${docker[@]}" run --name "$prefix-validate" --rm --network none "${restricted[@]}" \
  --mount "type=bind,src=$config,dst=/fixture.yaml,readonly" "$collector" validate --config=file:/fixture.yaml >/dev/null

run_case() {
  local case=$1 interval=$2
  "${docker[@]}" run --name "$prefix-collector" -d --network none "${restricted[@]}" \
    --mount "type=bind,src=$config,dst=/fixture.yaml,readonly" "$collector" --config=file:/fixture.yaml >/dev/null
  "${docker[@]}" run --name "$prefix-worker" --rm --network "container:$prefix-collector" "${restricted[@]}" \
    --mount "type=bind,src=$bin,dst=/otellens,readonly" \
    --mount "type=bind,src=$here/../capture.py,dst=/fixture/capture.py,readonly" \
    --mount "type=bind,src=$here/controlled-fanout.py,dst=/fixture/controlled-fanout.py,readonly" \
    "$worker" python -B /fixture/controlled-fanout.py "$case" "$interval"
  "${docker[@]}" rm -f "$prefix-collector" >/dev/null
}

toolchain=$(sed -n '1s/^.*: //p' <<< "$build")
{
  printf '# DO-996: Intermittent fan-out — CLI evidence\n\n'
  printf -- '- Collector: `%s` (`%s`, Linux amd64).\n' "$collector" "$version"
  printf -- '- Sink, traffic driver and CLI runner: `%s` (Linux amd64).\n' "$worker"
  printf -- '- CLI: Go `%s`; clean build revision `%s`.\n' "$toolchain" "$revision"
  printf -- '- Setup, interpretation and reproduction: [controlled validation index](controlled-validation.md#do-996--intermittent-fan-out-and-multi-exporter-independence).\n'
  printf -- '- Two OTLP/HTTP exporters receive the same receiver input, with independent bounded queues (four requests for A, five for B). No pipeline config is passed to `inspect`.\n'
  printf -- '- Default text and JSON blocks are complete stdout from independent concurrent invocations, each `--duration 7s --timeout 2s`, interval noted per case. The degraded case adds one text-only `--show-component-names` invocation with synthetic IDs. No raw scrape bodies retained.\n'
  for spec in 'idle 3' 'sustained 3' 'burst-fast 1' 'burst-slow 3' 'recovery-fast 1' 'recovery-slow 3' 'degraded 3'; do
    read -r case interval <<< "$spec"
    run_case "$case" "$interval"
  done
} > "$work/evidence.md"
( set -o noclobber; cat "$work/evidence.md" > "$2" )
printf 'Controlled fan-out captures verified: 7 cases, 15 complete stdout blocks.\n'