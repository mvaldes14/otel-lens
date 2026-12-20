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
[[ "$revision" =~ ^[0-9a-f]{40}$ && "$build" == *vcs.modified=false* ]] || {
  printf 'Use a build with clean Git provenance (see controlled-validation.md).\n' >&2
  exit 2
}

# Use only the local socket and cached images; never publish ports.
unset DOCKER_HOST DOCKER_CONTEXT
docker=(docker --host unix:///var/run/docker.sock)
collector=docker.io/otel/opentelemetry-collector-contrib@sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118
worker=docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391
restricted=(--platform linux/amd64 --pull never --read-only --cap-drop ALL --security-opt no-new-privileges --user 65532:65532)
work=$(mktemp -d)
prefix=do-994-${work##*.}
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

sed '/^    retry_on_failure:/,+1c\    retry_on_failure:\n      enabled: true\n      initial_interval: 1s\n      max_interval: 15s\n      randomization_factor: 0\n      max_elapsed_time: 30s' \
  "$here/collector.yaml" > "$work/retrying.yaml"
chmod 644 "$work/retrying.yaml"
version=$("${docker[@]}" run --name "$prefix-validate" --rm --network none "${restricted[@]}" "$collector" --version)
[[ "$version" == 'otelcol-contrib version 0.166.0' ]]

run_fixture() {
  local case=$1 config=$2
  local mount="type=bind,src=$config,dst=/fixture.yaml,readonly"
  "${docker[@]}" run --name "$prefix-validate" --rm --network none "${restricted[@]}" \
    --mount "$mount" "$collector" validate --config=file:/fixture.yaml >/dev/null
  "${docker[@]}" run --name "$prefix-collector" -d --network none "${restricted[@]}" \
    --mount "$mount" "$collector" --config=file:/fixture.yaml >/dev/null
  "${docker[@]}" run --name "$prefix-worker" --rm --network "container:$prefix-collector" "${restricted[@]}" \
    --mount "type=bind,src=$bin,dst=/otellens,readonly" \
    --mount "type=bind,src=$here/capture.py,dst=/fixture/capture.py,readonly" \
    --mount "type=bind,src=$here/controlled-exporter.py,dst=/fixture/controlled-exporter.py,readonly" \
    "$worker" python -B /fixture/controlled-exporter.py "$case"
  "${docker[@]}" rm -f "$prefix-collector" >/dev/null
}

toolchain=$(sed -n '1s/^.*: //p' <<< "$build")
printf -v heading '# DO-994: Controlled exporter validation — CLI evidence\n\n- Collector: `%s` (`%s`, Linux amd64).\n- Sink, driver and CLI runner: `%s` (Linux amd64).\n- CLI: Go `%s`; clean build revision `%s`.\n' \
  "$collector" "$version" "$worker" "$toolchain" "$revision"
{
  printf '%s' "$heading"
  cat <<'EOF'
- Setup, interpretation and reproduction: [controlled validation index](controlled-validation.md).
- Both formats run concurrently against the same isolated fixture but scrape independently. No Collector configuration is passed to `inspect`; stdout uses default redaction. Each block is complete stdout from a separate invocation (exit 0, empty stderr; no fail-on gate).
- Per invocation (inside the pinned runner; `FIXTURE_METRICS` is the loopback-only fixture target defined in the harness):

  ```sh
  /otellens inspect --endpoint "$FIXTURE_METRICS" --duration 7s --interval 3s --timeout 2s
  /otellens inspect --endpoint "$FIXTURE_METRICS" --duration 7s --interval 3s --timeout 2s --format json
  ```
EOF
  run_fixture baseline "$here/collector.yaml"
  run_fixture unreachable "$here/collector.yaml"
  run_fixture throttle "$work/retrying.yaml"
} > "$work/evidence.md"
( set -o noclobber; cat "$work/evidence.md" > "$2" )
printf 'Controlled inspect captures verified: 5 windows, both formats.\n'
