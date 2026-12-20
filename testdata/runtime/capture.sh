#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 1 || $# -gt 3 ]]; then
  printf 'Usage: bash %s NEW_OUTPUT_DIRECTORY [logs|metrics|traces] [exporter-failures|receiver-refusals]\n' "$0" >&2
  exit 2
fi
signal=${2:-logs}
case "$signal" in
  logs|metrics|traces) ;;
  *) printf 'Expected logs, metrics, or traces\n' >&2; exit 2 ;;
esac

profile=${3:-exporter-failures}
case "$profile:$signal" in
  exporter-failures:*|receiver-refusals:*) ;;
  *) printf 'Expected exporter-failures or receiver-refusals\n' >&2; exit 2 ;;
esac

here=$(cd -- "$(dirname -- "$0")" && pwd)
mkdir -- "$1"
out=$(cd -- "$1" && pwd)
platform=linux/amd64
collector=docker.io/otel/opentelemetry-collector-contrib
worker=docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391
restricted=(--platform "$platform" --read-only --cap-drop ALL --security-opt no-new-privileges)
cid=''
config=$here/collector.yaml
input=''
collector_mounts=()
worker_mounts=()
stop_collector() {
  if [[ -n "$cid" ]]; then docker rm -f "$cid" >/dev/null 2>&1 || true; fi
  cid=''
}
cleanup() {
  stop_collector
  if [[ "$config" == "$out/.collector.yaml" ]]; then rm -f -- "$config"; fi
  if [[ -n "$input" ]]; then rm -f -- "$input"; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [[ "$profile:$signal" == receiver-refusals:logs ]]; then
  config=$here/receiver-refusals/logs/collector.yaml
  input=$out/.synthetic.log
  touch -- "$input"
  chmod 0644 "$input"
  collector_mounts=(--mount "type=bind,src=$input,dst=/synthetic.log,readonly")
  worker_mounts=(--mount "type=bind,src=$input,dst=/synthetic.log")
elif [[ "$signal" != logs ]]; then
  config=$out/.collector.yaml
  sed "s|    logs/fixture:|    $signal/fixture:|" "$here/collector.yaml" > "$config"
fi

docker pull --platform "$platform" "$worker"

capture() {
  local release=$1 image=$collector@$2 target=$out/contrib-$1 version
  mkdir -- "$target"
  docker pull --platform "$platform" "$image"
  version=$(docker run --rm --network none "${restricted[@]}" --user 65532:65532 "$image" --version)
  printf '%s\n' "$version"
  [[ "$version" == "otelcol-contrib version $release" ]]
  if [[ -n "$input" ]]; then : > "$input"; fi
  docker run --rm --network none "${restricted[@]}" --user 65532:65532 \
    "${collector_mounts[@]}" --mount "type=bind,src=$config,dst=/fixture.yaml,readonly" \
    "$image" validate --config=file:/fixture.yaml
  cid=$(docker run -d --network none "${restricted[@]}" --user 65532:65532 \
    "${collector_mounts[@]}" --mount "type=bind,src=$config,dst=/fixture.yaml,readonly" \
    "$image" --config=file:/fixture.yaml)
  if ! docker run --rm --network "container:$cid" "${restricted[@]}" --user "$(id -u):$(id -g)" \
    "${worker_mounts[@]}" --mount "type=bind,src=$here/capture.py,dst=/capture.py,readonly" \
    --mount "type=bind,src=$target,dst=/out" \
    "$worker" python /capture.py "$release" "$image" "$platform" /out "$signal" "$profile"; then
    docker logs --tail 25 "$cid" >&2 || true
    return 1
  fi
  stop_collector
}

capture 0.144.0 sha256:ab6a64aa05a6730ee9198ababe0bed0222b07afe3f5d77e58ad3ab4af6d13569
capture 0.166.0 sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118
printf 'Fixtures written under %s\n' "$out"
