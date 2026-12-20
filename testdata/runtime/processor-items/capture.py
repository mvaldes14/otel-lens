"""Capture only the processor item counters and corroborating fixture evidence."""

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
    r"(?:# (?:HELP|TYPE) )?(?:target_info|otelcol_processor_(?:"
    r"(?:incoming|outgoing)_items(?:_total)?|batch_batch_send_size(?:_count|_sum|_bucket)?))(?=[ {])"
)
ITEMS = {"logs": 2, "metrics": 3, "traces": 4}


def send(signal, count):
    body = payload(signal)
    if signal == "logs":
        records = body["resourceLogs"][0]["scopeLogs"][0]["logRecords"]
        records *= count
    elif signal == "metrics":
        points = body["resourceMetrics"][0]["scopeMetrics"][0]["metrics"][0]["gauge"]["dataPoints"]
        points[:] = [dict(points[0], timeUnixNano=str(time.time_ns() + i)) for i in range(count)]
    else:
        spans = body["resourceSpans"][0]["scopeSpans"][0]["spans"]
        spans[:] = [dict(spans[0], spanId=f"{i:016x}") for i in range(1, count + 1)]
    conn = http.client.HTTPConnection("127.0.0.1", 4318, timeout=2)
    try:
        conn.request("POST", f"/v1/{signal}", json.dumps(body), {"Content-Type": "application/json"})
        response = conn.getresponse()
        response.read()
        if response.status != 200:
            raise RuntimeError(f"{signal} request status was {response.status}")
    finally:
        conn.close()


def scrape():
    conn = http.client.HTTPConnection("127.0.0.1", 8888, timeout=2)
    try:
        conn.request("GET", "/metrics", headers={"Accept": "text/plain; version=0.0.4"})
        response = conn.getresponse()
        media = response.getheader("Content-Type", "")
        data = response.read(MAX_SCRAPE_BYTES + 1)
        if response.status != 200 or not media.startswith("text/plain") or "version=0.0.4" not in media:
            raise RuntimeError("expected Prometheus text 0.0.4")
        if len(data) > MAX_SCRAPE_BYTES or not data.startswith(b"# HELP "):
            raise RuntimeError("invalid or oversized fixture scrape")
        clean = PRIVATE_LABEL.sub(r'\1"fixture-instance"', data.decode())
        return "".join(line for line in clean.splitlines(keepends=True) if FAMILY.match(line))
    finally:
        conn.close()


def capture(image, version, mode):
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
    for step in (1, 2):
        sent = {signal: items * step for signal, items in ITEMS.items()}
        for signal, items in sent.items():
            send(signal, items)
        time.sleep(0.5)  # Allow the asynchronous batch-only control to flush.
        data = scrape()
        filename = f"{step}.prom"
        (out / filename).write_text(data)
        snapshots.append({
            "file": filename,
            "utc": dt.datetime.now(dt.timezone.utc).isoformat(),
            "elapsed_seconds": round(time.monotonic() - start, 6),
            "items_in_http_200_requests_since_previous_capture": sent,
        })
        if step == 1:
            time.sleep(4.5)
    manifest = {"platform": "linux/amd64", "image": image, "version": version, "mode": mode, "snapshots": snapshots}
    (out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")


if __name__ == "__main__":
    capture(*sys.argv[1:])
