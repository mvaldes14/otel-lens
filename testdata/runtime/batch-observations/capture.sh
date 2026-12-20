#!/usr/bin/env bash
# Replay isolated fixtures using locally cached, digest-pinned Linux amd64 images.
set -euo pipefail
if [[ $# -ne 1 ]]; then
  printf 'Usage: bash %s NEW_OUTPUT_DIRECTORY\n' "$0" >&2
  exit 2
fi
here=$(cd -- "$(dirname -- "$0")" && pwd)
mkdir -- "$1"
out=$(cd -- "$1" && pwd)
worker=docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391
options=(--pull never --platform linux/amd64 --read-only --cap-drop ALL --security-opt no-new-privileges)
cid=''
stop() {
  if [[ -n "$cid" ]]; then docker rm -f "$cid" >/dev/null; fi
  cid=''
}
trap stop EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

capture() {
  local release=$1 image=docker.io/otel/opentelemetry-collector-contrib@$2
  local config=$here/collector.yaml version
  local target=$out/contrib-$release
  mkdir -- "$target"
  version=$(docker run --rm --network none "${options[@]}" --user 65532:65532 "$image" --version)
  [[ "$version" == "otelcol-contrib version $release" ]]
  docker run --rm --network none "${options[@]}" --user 65532:65532 \
    --mount "type=bind,src=$config,dst=/fixture.yaml,readonly" "$image" validate --config=file:/fixture.yaml
  cid=$(docker run -d --network none "${options[@]}" --user 65532:65532 \
    --mount "type=bind,src=$config,dst=/fixture.yaml,readonly" "$image" --config=file:/fixture.yaml)
  if ! docker run --rm --network "container:$cid" "${options[@]}" --user "$(id -u):$(id -g)" \
    --mount "type=bind,src=$here/..,dst=/runtime,readonly" --mount "type=bind,src=$target,dst=/out" \
    "$worker" python -B /runtime/batch-observations/capture.py "$image" "$version"; then
    docker logs --tail 25 "$cid" >&2
    return 1
  fi
  stop
}


capture 0.144.0 sha256:ab6a64aa05a6730ee9198ababe0bed0222b07afe3f5d77e58ad3ab4af6d13569
capture 0.166.0 sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118
printf 'Fixtures written under %s\n' "$out"
