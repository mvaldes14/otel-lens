"""Check the known fixture series without selecting a runtime parser."""

import datetime as dt
import json
import pathlib
import re
import sys

PREFIX = "otelcol_"
QUEUE = ("exporter_queue_size", "exporter_queue_capacity")
COUNTERS = (
    "exporter_enqueue_failed_log_records",
    "exporter_send_failed_log_records",
    "receiver_refused_log_records",
)
INSTANCE = re.compile(r'service_instance_id="([^"]*)"')


def value(text, family, kind, labels):
    declared = f"# TYPE {family} {kind}" in text.splitlines()
    rows = [row for row in text.splitlines() if row.startswith(f"{family}{{")]
    if not declared and not rows:
        return None
    assert declared and len(rows) == 1, (family, "expected one typed fixture series")
    row = rows[0]
    assert all(label in row for label in labels), (family, "missing identity labels")
    return float(row.rsplit(" ", 1)[-1])


def verify(root, release, suffix):
    directory = root / f"contrib-{release}"
    manifest = json.loads((directory / "manifest.json").read_text(encoding="utf-8"))
    assert manifest["release"] == release and manifest["platform"] == "linux/amd64"
    assert re.fullmatch(r"docker\.io/otel/opentelemetry-collector-contrib@sha256:[0-9a-f]{64}", manifest["image"])
    assert manifest["exposition"] == "Prometheus text 0.0.4" and manifest["signal"] == "logs"
    previous = None
    elapsed = -1.0
    results = {}
    for scenario in ("healthy", "failed"):
        entry = manifest["scenarios"][scenario]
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

    healthy_send = 0 if release == "0.144.0" else None
    assert results["healthy"] == [(None, healthy_send, 0)] * 2
    first, second = results["failed"]
    assert all(x is not None and y is not None and y > x for x, y in zip(first, second)), (release, first, second)
    print(f"contrib {release}: healthy and failed fixtures verified; failure counter deltas {tuple(y - x for x, y in zip(first, second))}")


if __name__ == "__main__":
    root = pathlib.Path(sys.argv[1]) if len(sys.argv) > 1 else pathlib.Path(__file__).with_name("snapshots")
    for release, suffix in (("0.144.0", "_total"), ("0.166.0", "")):
        verify(root, release, suffix)
