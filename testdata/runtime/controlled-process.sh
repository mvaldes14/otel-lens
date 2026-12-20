#!/usr/bin/env bash
set -euo pipefail
umask 077

if [[ $# != 2 || ! -x $1 || -e $2 ]]; then
  printf 'Usage: bash %s CLEAN_LINUX_AMD64_OTELLENS NEW_MARKDOWN_FILE\n' "$0" >&2
  exit 2
fi
here=$(cd -- "$(dirname -- "$0")" && pwd)
bin=$(realpath -- "$1")
build=$(go version -m "$bin")
revision=$(awk -F= '/build[[:space:]]+vcs.revision=/ {print $2}' <<< "$build")
[[ $revision =~ ^[0-9a-f]{40}$ && $build == *vcs.modified=false* && $build == *GOOS=linux* && $build == *GOARCH=amd64* ]] || {
  printf 'Use a clean Linux amd64 build (see controlled-validation.md).\n' >&2
  exit 2
}

unset DOCKER_HOST DOCKER_CONTEXT
socket=unix:///var/run/docker.sock
docker=(timeout 10s docker --host "$socket")
contrib=docker.io/otel/opentelemetry-collector-contrib@sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118
signoz=docker.io/signoz/signoz-otel-collector@sha256:4c241eb80c3888d70f855c8a7331c61a9e0567c2092e2e6cae0867554b91fae1
python=docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391
restricted=(--platform linux/amd64 --pull never --read-only --cap-drop ALL --security-opt no-new-privileges
  --user 65532:65532 --cpus 1 --pids-limit 64 --log-driver none)
work=$(mktemp -d)
prefix=do-995-${work##*.}
anchor=$prefix-anchor
collector=$prefix-collector
worker=$prefix-worker
verify=$prefix-validate
runner_pid=
cleanup() {
  local status=$? name state
  trap - EXIT
  for name in "$worker" "$collector" "$anchor" "$verify"; do
    if state=$("${docker[@]}" container inspect --format '{{.State.Paused}}' "$name" 2>/dev/null); then
      if [[ $state == true ]]; then
        "${docker[@]}" unpause "$name" >/dev/null || status=1
      fi
      "${docker[@]}" rm -f "$name" >/dev/null || status=1
    fi
  done
  if [[ -n $runner_pid ]]; then
    wait "$runner_pid" || status=1
  fi
  local remaining
  if ! remaining=$("${docker[@]}" ps -aq --filter "name=$prefix") || [[ -n $remaining ]]; then
    printf 'Could not confirm DO-995 fixture cleanup.\n' >&2
    status=1
  fi
  rm -rf -- "$work"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

for image in "$contrib" "$signoz" "$python"; do
  "${docker[@]}" image inspect "$image" >/dev/null
done

start_collector() {
  local image=$1 config=$2 memory=$3 mount
  mount="type=bind,src=$config,dst=/fixture.yaml,readonly"
  # The pinned SigNoz binary has no validate subcommand. Its runner checks readiness.
  if [[ $image == "$contrib" ]]; then
    "${docker[@]}" run --rm --name "$verify" --network none "${restricted[@]}" \
      --memory "$memory" --memory-swap "$memory" --mount "$mount" \
      "$image" validate --config=file:/fixture.yaml >/dev/null
  fi
  "${docker[@]}" run -d --name "$collector" --network "container:$anchor" "${restricted[@]}" \
    --memory "$memory" --memory-swap "$memory" --mount "$mount" \
    "$image" --config=file:/fixture.yaml >/dev/null
}

run_worker() {
  local mode=$1
  timeout --kill-after=3s 65s docker --host "$socket" run --rm --name "$worker" \
    --network "container:$anchor" "${restricted[@]}" --memory 128m --memory-swap 128m \
    --mount "type=bind,src=$bin,dst=/otellens,readonly" \
    --mount "type=bind,src=$here/controlled-process.py,dst=/fixture/controlled-process.py,readonly" \
    "$python" python -I -B -u /fixture/controlled-process.py "$mode"
}

transition() {
  local mode=$1 before after start end
  run_worker "$mode" > "$work/transition" &
  runner_pid=$!
  for ((i = 0; i < 120; i++)); do
    if grep -qx '<!-- ready -->' "$work/transition"; then break; fi
    kill -0 "$runner_pid" 2>/dev/null || break
    sleep 0.1
  done
  grep -qx '<!-- ready -->' "$work/transition"
  before=$("${docker[@]}" inspect --format '{{.State.StartedAt}}' "$collector")
  sleep 3.8  # after slots 0s and 3s; before slot 6s
  start=$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)
  if [[ $mode == gap ]]; then
    "${docker[@]}" pause "$collector" >/dev/null
    sleep 3.5  # span slot 6s + 1s timeout; resume before slot 9s
    "${docker[@]}" unpause "$collector" >/dev/null
  else
    "${docker[@]}" restart --time 0 "$collector" >/dev/null
  fi
  end=$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)
  after=$("${docker[@]}" inspect --format '{{.State.StartedAt}} {{.State.OOMKilled}}' "$collector")
  if [[ $mode == gap ]]; then
    [[ $after == "$before false" ]]
  else
    [[ $after == *' false' && $after != "$before false" ]]
  fi
  wait "$runner_pid"
  runner_pid=
  sed '1d' "$work/transition"
  if [[ $mode == gap ]]; then
    printf '\n- Docker pause/resume commands bracketed by `%s` and `%s` UTC; start time unchanged.\n' "$start" "$end"
  else
    printf '\n- Docker restart command bracketed by `%s` and `%s` UTC; start time changed.\n' "$start" "$end"
  fi
}

toolchain=$(sed -n '1s/^.*: //p' <<< "$build")
"${docker[@]}" run -d --name "$anchor" --network none "${restricted[@]}" --memory 32m --memory-swap 32m \
  "$python" sleep 145 >/dev/null
{
  cat <<EOF
# DO-995: Process pressure and continuity — CLI evidence

- CLI: Go \`$toolchain\`; clean build revision \`$revision\`.
- Actual Collector, scalar process profile: \`$contrib\` (contrib 0.166.0, Linux amd64).
- Actual Collector, DO-978 resource-label profile: \`$signoz\` (SigNoz 0.144.5 amd64 manifest, self-reports \`dev\`).
- Isolated runner, network namespace anchor and synthetic reset server: \`$python\` (Linux amd64).
- Setup, bounds, interpretation and reproduction: [controlled validation index](controlled-validation.md#do-995--process-pressure-and-continuity).
- Default-redacted terminal and JSON stdout below are complete (exit 0, empty stderr; no config passed to \`inspect\`). Formats run concurrently with independent scrapes, including separate request sequences for the synthetic fixture.
- Invocation: \`/otellens inspect --endpoint "\$FIXTURE_METRICS" --duration "\$WINDOW" --interval 3s --timeout 1s\`; JSON adds \`--format json\`. Targets are private loopback listeners; elapsed observed windows and timestamps below vary by run.
EOF
  start_collector "$contrib" "$here/controlled-process.yaml" 384m
  run_worker pressure
  transition gap
  transition contrib-restart
  "${docker[@]}" rm -f "$collector" >/dev/null
  start_collector "$signoz" "$here/process-identity/collector.yaml" 384m
  transition signoz-restart
  "${docker[@]}" rm -f "$collector" >/dev/null
  run_worker reset
} > "$work/evidence.md"
( set -o noclobber; cat "$work/evidence.md" > "$2" )
printf 'Verified controlled process captures: 8 windows, both formats.\n'
