"""Capture isolated batch trigger counters, cardinality and size distributions without metadata values."""

import datetime as dt
import http.client
import json
import pathlib
import re
import sys
import time

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
from capture import MAX_SCRAPE_BYTES, PRIVATE_LABEL, payload  # noqa: E402

FAMILY = re.compile(
    r"(?:# (?:HELP|TYPE) )?(?:target_info|otelcol_processor_batch_"
    r"(?:metadata_cardinality|batch_send_size(?:_bytes)?(?:_bucket|_count|_sum)?|[a-z_]*(?:trigger|fallback)[a-z_]*))(?=[ {])"
)


def scrape():
    conn = http.client.HTTPConnection("127.0.0.1", 8888, timeout=2)
    try:
        conn.request("GET", "/metrics", headers={"Accept": "text/plain; version=0.0.4"})
        response = conn.getresponse()
        data = response.read(MAX_SCRAPE_BYTES + 1)
        media = response.getheader("Content-Type", "")
        if response.status != 200 or not media.startswith("text/plain") or "version=0.0.4" not in media:
            raise RuntimeError("expected Prometheus text 0.0.4")
        if len(data) > MAX_SCRAPE_BYTES or not data.startswith(b"# HELP "):
            raise RuntimeError("invalid or oversized fixture scrape")
        return "".join(PRIVATE_LABEL.sub(r'\1"fixture-instance"', line)
                       for line in data.decode().splitlines(keepends=True) if FAMILY.match(line))
    finally:
        conn.close()


def send(signal, count, partition):
    body = payload(signal)
    if signal == "logs":
        body["resourceLogs"][0]["scopeLogs"][0]["logRecords"] *= count
    conn = http.client.HTTPConnection("127.0.0.1", 4318, timeout=2)
    try:
        conn.request("POST", f"/v1/{signal}", json.dumps(body),
                     {"Content-Type": "application/json", "x-fixture-partition": partition})
        response = conn.getresponse()
        response.read()
        if response.status != 200:
            raise RuntimeError(f"{signal} fixture request status was {response.status}")
    finally:
        conn.close()


def capture(image, version):
    deadline = time.monotonic() + 10
    while True:
        try:
            scrape()
            break
        except ConnectionRefusedError:
            if time.monotonic() >= deadline:
                raise
            time.sleep(0.1)

    out = pathlib.Path("/out")
    start = time.monotonic()
    snapshots = []
    for i, (phase, requests) in enumerate((
        ("idle", ()),
        ("size_and_immediate", (("logs", 3, "synthetic-a"), ("traces", 1, "ignored"))),
        ("timeout", (("logs", 1, "synthetic-b"),)),
        ("size_and_timeout", (("logs", 3, "synthetic-a"), ("logs", 1, "synthetic-b"))),
    )):
        if requests:
            time.sleep(max(0, start + i * 2 - 1 - time.monotonic()))
            for signal, count, partition in requests:
                send(signal, count, partition)
            time.sleep(max(0, start + i * 2 - time.monotonic()))
        data = scrape()
        filename = f"{i + 1}.prom"
        (out / filename).write_text(data, encoding="utf-8")
        snapshots.append({
            "file": filename,
            "phase": phase,
            "captured_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(),
            "elapsed_seconds": round(time.monotonic() - start, 6),
            "log_records_in_http_200_requests": sum(count for signal, count, _ in requests if signal == "logs"),
            "spans_in_http_200_requests": sum(count for signal, count, _ in requests if signal == "traces"),
        })
    manifest = {"platform": "linux/amd64", "image": image, "version": version,
                "exposition": "Prometheus text 0.0.4", "snapshots": snapshots}
    (out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")


if __name__ == "__main__":
    capture(*sys.argv[1:])
