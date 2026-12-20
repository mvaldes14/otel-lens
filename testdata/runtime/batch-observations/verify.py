"""Verify pinned batch observations, independent of OtelLens's parser."""

import datetime as dt
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from verify import RELEASES  # noqa: E402

PREFIX = "otelcol_processor_batch_"
TIMEOUT = "timeout_trigger_send"
SIZE = "batch_size_trigger_send"
CARDINALITY = "metadata_cardinality"
HELP = {
    TIMEOUT: "Number of times the batch was sent due to a timeout trigger",
    SIZE: "Number of times the batch was sent due to a size trigger",
    CARDINALITY: "Number of distinct metadata value combinations being processed",
}
PROCESSORS = ("batch/fixture", "batch/immediate")
# Each tuple gives the value for each processor. None means no series.
STEPS = (
    ("idle", 0, 0, {CARDINALITY: (0, 1)}),
    ("size_and_immediate", 3, 1, {SIZE: (1, 1), CARDINALITY: (1, 1)}),
    ("timeout", 1, 0, {SIZE: (1, 1), TIMEOUT: (1, None), CARDINALITY: (2, 1)}),
    ("size_and_timeout", 4, 0, {SIZE: (2, 1), TIMEOUT: (2, None), CARDINALITY: (2, 1)}),
)


def verify(root, release, suffix, digest):
    directory = root / f"contrib-{release}"
    manifest = json.loads((directory / "manifest.json").read_text(encoding="utf-8"))
    assert manifest["platform"] == "linux/amd64"
    assert manifest["image"] == f"docker.io/otel/opentelemetry-collector-contrib@sha256:{digest}"
    assert manifest["version"] == f"otelcol-contrib version {release}"
    assert manifest["exposition"] == "Prometheus text 0.0.4"
    assert len(manifest["snapshots"]) == len(STEPS)
    previous, elapsed = None, -1
    for i, (sample, (phase, records, spans, values)) in enumerate(zip(manifest["snapshots"], STEPS), 1):
        assert sample["file"] == f"{i}.prom" and sample["phase"] == phase
        assert sample["log_records_in_http_200_requests"] == records and sample["spans_in_http_200_requests"] == spans
        utc = dt.datetime.fromisoformat(sample["captured_at_utc"])
        assert utc.utcoffset() == dt.timedelta(0) and (previous is None or utc > previous)
        assert sample["elapsed_seconds"] > elapsed
        previous, elapsed = utc, sample["elapsed_seconds"]
        expected = [
            '# HELP target_info Target metadata',
            '# TYPE target_info gauge',
            'target_info{service_instance_id="fixture-instance",service_name="otelcol-contrib",'
            f'service_version="{release}"}} 1',
        ]
        for metric, counts in values.items():
            gauge = metric == CARDINALITY
            name = PREFIX + metric + ("" if gauge else suffix)
            expected += [f"# HELP {name} {HELP[metric]} [Development]",
                         f"# TYPE {name} {'gauge' if gauge else 'counter'}"]
            scope = ('otel_scope_name="go.opentelemetry.io/collector/processor/batchprocessor",'
                     'otel_scope_schema_url="",otel_scope_version="",') if suffix else ''
            expected.extend(f'{name}{{{scope}processor="{processor}"}} {count}'
                            for processor, count in zip(PROCESSORS, counts) if count is not None)
        capture = (directory / sample["file"]).read_text(encoding="utf-8").splitlines()
        assert sorted(capture) == sorted(expected), (release, phase, "unexpected family, labels, or value")

    # Existing digest-pinned, no-batch control: absence is distinct from
    # the new idle capture's measured zero cardinality.
    control = pathlib.Path(__file__).resolve().parents[1] / "snapshots" / f"contrib-{release}"
    manifest = json.loads((control / "manifest.json").read_text(encoding="utf-8"))
    assert manifest["image"] == f"docker.io/otel/opentelemetry-collector-contrib@sha256:{digest}"
    idle = (control / "healthy-1.prom").read_text(encoding="utf-8")
    assert PREFIX not in idle
    print(f"contrib {release}: pinned batch trigger/cardinality transitions and no-batch control verified")


if __name__ == "__main__":
    if len(sys.argv) > 2:
        raise SystemExit("Usage: verify.py [capture-directory]")
    root = pathlib.Path(sys.argv[1]) if len(sys.argv) == 2 else pathlib.Path(__file__).resolve().parent
    for args in RELEASES:
        verify(root, *args)
