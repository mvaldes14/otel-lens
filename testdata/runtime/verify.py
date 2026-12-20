"""Check the known fixture series without selecting a runtime parser."""

import argparse
import datetime as dt
import json
import pathlib
import re

PREFIX = "otelcol_"
QUEUE = ("exporter_queue_size", "exporter_queue_capacity")
COUNTERS = (
    "exporter_enqueue_failed_log_records",
    "exporter_send_failed_log_records",
    "receiver_refused_log_records",
)
INSTANCE = re.compile(r'service_instance_id="([^"]*)"')
RELEASES = (
    ("0.144.0", "_total", "ab6a64aa05a6730ee9198ababe0bed0222b07afe3f5d77e58ad3ab4af6d13569"),
    ("0.166.0", "", "3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118"),
)


def value(text, family, kind, labels):
    declared = f"# TYPE {family} {kind}" in text.splitlines()
    rows = [row for row in text.splitlines() if row.startswith(f"{family}{{")]
    if not declared and not rows:
        return None
    assert declared and len(rows) == 1, (family, "expected one typed fixture series")
    row = rows[0]
    assert all(label in row for label in labels), (family, "missing identity labels")
    return float(row.rsplit(" ", 1)[-1])


def exporter_failures(text, signal, suffix):
    items = "metric points" if signal == "metrics" else "spans"
    tails = (
        "failed to be added to the sending queue.",
        "in failed attempts to send to destination.",
    )
    counts = []
    for action, tail in zip(("enqueue", "send"), tails):
        root = f"{PREFIX}exporter_{action}_failed_{items.replace(' ', '_')}"
        family = root + suffix
        alternative = root if suffix else root + "_total"
        assert value(text, alternative, "counter", ()) is None, (family, "unexpected alias")
        labels = ('exporter="otlphttp/fixture"',)
        if action == "send" and not suffix:
            tail += " At detailed telemetry level, includes attributes: error.type (semantic convention), error.permanent."
            labels += ('error_type="InvalidArgument"', 'error_permanent="true"', 'server_address="127.0.0.1"',
                       'server_port="14318"', f'url_path="/v1/{signal}"')
        count = value(text, family, "counter", labels)
        if count is not None:
            assert f"# HELP {family} Number of {items} {tail} [Alpha]" in text.splitlines()
        counts.append(count)
    return tuple(counts)


def receiver_refusals(text, signal, suffix):
    items = {"logs": "log records", "metrics": "metric points", "traces": "spans"}
    lines = text.splitlines()
    active = None
    for candidate, unit in items.items():
        name = f"{PREFIX}receiver_refused_{unit.replace(' ', '_')}"
        for alias in (name, name + "_total"):
            rows = [line for line in lines if re.match(rf"(?:# (?:HELP|TYPE) )?{alias}(?=[ {{])", line)]
            if candidate != signal or alias != name + suffix:
                assert not rows, (alias, "unexpected family or alias")
                continue
            if not rows:
                continue
            assert len(rows) == 3
            assert f"# HELP {alias} Number of {unit} that could not be pushed into the pipeline. [Alpha]" in rows
            labels = ('receiver="filelog/fixture"', 'transport=""') if signal == "logs" else ('receiver="otlp"', 'transport="http"')
            if suffix:
                labels += ('otel_scope_name="go.opentelemetry.io/collector/receiver/receiverhelper"',
                           'otel_scope_schema_url=""', 'otel_scope_version=""')
            active = value(text, alias, "counter", labels)
            assert active is not None and active.is_integer() and active >= 0
            row, = (line for line in rows if line.startswith(alias + "{"))
            assert len(row.split("{", 1)[1].split("}", 1)[0].split(",")) == len(labels)
    return (active,)


def verify(root, release, suffix, digest, signal, profile):
    directory = root / f"contrib-{release}"
    manifest = json.loads((directory / "manifest.json").read_text(encoding="utf-8"))
    assert manifest["release"] == release and manifest["platform"] == "linux/amd64"
    assert manifest["image"] == f"docker.io/otel/opentelemetry-collector-contrib@sha256:{digest}"
    assert manifest["exposition"] == "Prometheus text 0.0.4" and manifest["signal"] == signal
    previous = None
    elapsed = -1.0
    results = {}
    refusals = profile == "receiver-refusals"
    phases = ("healthy", "failed")
    if refusals:
        assert manifest["profile"] == profile
        phases = ("idle",) + phases
    for scenario in phases:
        entry = manifest["scenarios"][scenario]
        if scenario == "idle":
            assert entry["harness_counts"] == {}
        else:
            sink_event = "sink_accepted" if scenario == "healthy" else "sink_rejected"
            assert entry["harness_counts"].get(sink_event, 0) > 0
            if refusals and signal == "logs":
                assert entry["harness_counts"].get("file_log_records_appended", 0) > 0
        assert len(entry["samples"]) == 2
        results[scenario] = []
        for i, sample in enumerate(entry["samples"], 1):
            utc = dt.datetime.fromisoformat(sample["captured_at_utc"])
            assert utc.utcoffset() == dt.timedelta(0) and (previous is None or utc > previous)
            previous = utc
            assert sample["elapsed_seconds"] > elapsed
            elapsed = sample["elapsed_seconds"]
            assert sample["file"] == f"{scenario}-{i}.prom"
            text = (directory / sample["file"]).read_text(encoding="utf-8")
            assert INSTANCE.findall(text) == ["fixture-instance"]
            assert f'service_version="{release}"' in text
            if refusals:
                assert not re.search(r"(?:exporter|processor|pipeline|data_type)=", text)
                results[scenario].append(receiver_refusals(text, signal, suffix))
                continue
            if signal != "logs":
                results[scenario].append(exporter_failures(text, signal, suffix))
                continue
            queue_labels = ('exporter="otlphttp/fixture"', 'data_type="logs"')
            size, capacity = (value(text, PREFIX + k, "gauge", queue_labels) for k in QUEUE)
            assert capacity == 4 and size is not None
            assert (0 <= size < capacity) if scenario == "healthy" else (capacity - 1 <= size <= capacity)
            vals = tuple(
                value(text, PREFIX + k + suffix, "counter", ('receiver="otlp"', 'transport="http"')
                      if k.startswith("receiver_") else ('exporter="otlphttp/fixture"',))
                for k in COUNTERS
            )
            results[scenario].append(vals)

    healthy = (None, 0 if suffix else None)
    if signal == "logs":
        healthy += (0,)
    if refusals:
        assert results["idle"] == [(None,)] * 2
        healthy = (0,)
    assert results["healthy"] == [healthy] * 2
    first, second = results["failed"]
    assert all(x is not None and y is not None and y > x for x, y in zip(first, second)), (release, first, second)
    delta = tuple(y - x for x, y in zip(first, second))
    if refusals:
        print(f"contrib {release} {signal}: receiver refusals idle absent, healthy observed zero, failure delta {delta[0]:g}")
    else:
        print(f"contrib {release} {signal}: healthy and failed fixtures verified; failure counter deltas {delta}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=pathlib.Path, nargs="?")
    parser.add_argument("--signal", choices=("logs", "metrics", "traces"))
    parser.add_argument("--profile", choices=("exporter-failures", "receiver-refusals"))
    args = parser.parse_args()
    base = pathlib.Path(__file__).parent
    if args.profile or args.signal or args.directory:
        checks = ((args.profile or "exporter-failures", args.signal or "logs"),)
    else:
        checks = (("exporter-failures", "logs"), ("exporter-failures", "metrics"), ("exporter-failures", "traces"),
                  ("receiver-refusals", "logs"), ("receiver-refusals", "metrics"), ("receiver-refusals", "traces"))
    for profile, signal in checks:
        root = args.directory or (base / "snapshots" if (profile, signal) == ("exporter-failures", "logs") else base / profile / signal)
        for release, suffix, digest in RELEASES:
            verify(root, release, suffix, digest, signal, profile)
