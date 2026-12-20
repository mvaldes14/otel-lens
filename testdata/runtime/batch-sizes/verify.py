#!/usr/bin/env python3
"""Verify tracked batch size distributions without retaining raw scrapes."""
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent
FAMILIES = {
    "otelcol_processor_batch_batch_send_size": "Number of units in the batch [Development]",
    "otelcol_processor_batch_batch_send_size_bytes": "Number of bytes in batch that was sent. Only available on detailed level. [Development]",
}
ROW = re.compile(r"^([a-z_:][a-z0-9_:]*)(?:\{(.*)\})?\s+(\S+)\s*$")
LABEL = re.compile(r'([a-z_][a-z0-9_]*)="((?:\\.|[^"\\])*)"')


def parse(path):
    helps, types, rows = {}, {}, []
    for line in path.read_text().splitlines():
        if line.startswith("# HELP "):
            _, _, name, help_text = line.split(" ", 3)
            helps[name] = help_text
        elif line.startswith("# TYPE "):
            _, _, name, kind = line.split(" ", 3)
            types[name] = kind
        elif line and not line.startswith("#"):
            match = ROW.match(line)
            if match:
                name, labels, value = match.groups()
                rows.append((name, dict(LABEL.findall(labels or "")), float(value)))
    return helps, types, rows


def selected(rows, name, suffix, processor):
    return [(labels, value) for metric, labels, value in rows
            if metric == name + suffix and labels.get("processor") == processor]


def verify_release(directory, expected_samples):
    assert (directory / "manifest.json").is_file()
    for index, expected in enumerate(expected_samples, 1):
        helps, types, rows = parse(directory / f"{index}.prom")
        for family, processor_counts in expected.items():
            assert types.get(family) == "histogram" and helps.get(family) == FAMILIES[family], (directory, index, family)
            for processor, (want_count, want_sum) in processor_counts.items():
                assert selected(rows, family, "_count", processor)[0][1] == want_count
                assert selected(rows, family, "_sum", processor)[0][1] == want_sum
                buckets = [(float(labels["le"]), value) for labels, value in
                           selected(rows, family, "_bucket", processor) if labels["le"] != "+Inf"]
                infinity = [value for labels, value in
                            selected(rows, family, "_bucket", processor) if labels["le"] == "+Inf"]
                assert infinity == [want_count], (directory, index, family, processor, infinity)
                assert [x[0] for x in buckets] == sorted({x[0] for x in buckets}), (directory, index, family, processor)
                assert all(value <= want_count for _, value in buckets), (directory, index, family, processor)
        if index == 1:
            assert not any(metric.startswith("otelcol_processor_batch_batch_send_size") for metric, _, _ in rows)
    print(f"{directory.name}: batch item/byte histograms and independent counts verified")


def main():
    root = pathlib.Path(sys.argv[1]) if len(sys.argv) == 2 else ROOT
    fixture = {"batch/fixture": (1, 3), "batch/immediate": (1, 1)}
    expected = [
        {},
        {
            "otelcol_processor_batch_batch_send_size": fixture,
            "otelcol_processor_batch_batch_send_size_bytes": {"batch/fixture": (1, 153), "batch/immediate": (1, 74)},
        },
        {
            "otelcol_processor_batch_batch_send_size": {"batch/fixture": (2, 4), "batch/immediate": (1, 1)},
            "otelcol_processor_batch_batch_send_size_bytes": {"batch/fixture": (2, 233), "batch/immediate": (1, 74)},
        },
        {
            "otelcol_processor_batch_batch_send_size": {"batch/fixture": (4, 8), "batch/immediate": (1, 1)},
            "otelcol_processor_batch_batch_send_size_bytes": {"batch/fixture": (4, 466), "batch/immediate": (1, 74)},
        },
    ]
    for release in ("0.144.0", "0.166.0"):
        verify_release(root / f"contrib-{release}", expected)


if __name__ == "__main__":
    main()
