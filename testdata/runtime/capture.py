"""Drive synthetic OTLP traffic and capture bounded Prometheus fixture samples."""

import collections
import datetime as dt
import http.client
import http.server
import json
import pathlib
import re
import sys
import threading
import time

MAX_SCRAPE_BYTES = 128 * 1024
SCRAPE_INTERVAL = 5
REQUEST_INTERVAL = 0.05
PRIVATE_LABEL = re.compile(r'([,{](?:service_instance_id|host_id|host_name|k8s_pod_uid|k8s_pod_name)=)"(?:[^"\\]|\\.)*"')


def payload(signal):
    now = str(time.time_ns())
    if signal == "metrics":
        return {"resourceMetrics": [{"scopeMetrics": [{"metrics": [{
            "name": "fixture_gauge", "gauge": {"dataPoints": [{"timeUnixNano": now, "asInt": "1"}]},
        }]}]}]}
    if signal == "traces":
        return {"resourceSpans": [{"scopeSpans": [{"spans": [{
            "traceId": "0102030405060708090a0b0c0d0e0f10", "spanId": "0102030405060708",
            "name": "fixture_span", "startTimeUnixNano": now, "endTimeUnixNano": now,
        }]}]}]}
    return {"resourceLogs": [{
        "resource": {"attributes": [{"key": "service.name", "value": {"stringValue": "fixture"}}]},
        "scopeLogs": [{"scope": {"name": "fixture"}, "logRecords": [{
            "timeUnixNano": now, "body": {"stringValue": "synthetic fixture"},
        }]}],
    }]}


def excerpt(data, signal, profile):
    if profile == "receiver-refusals":
        metric = r"receiver_refused_(?:log_records|metric_points|spans)"
    elif signal == "logs":
        return data
    else:
        item = "metric_points" if signal == "metrics" else "spans"
        metric = rf"exporter_(?:enqueue|send)_failed_{item}"
    families = re.compile(rf"(?:# (?:HELP|TYPE) )?(?:target_info|otelcol_{metric}(?:_total)?)(?=[ {{])")
    return "".join(line for line in data.splitlines(keepends=True) if families.match(line))


def sink_handler(signal, respond):
    class Sink(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            length = int(self.headers.get("Content-Length", "0"))
            if self.path != f"/v1/{signal}" or not 0 < length <= 64 * 1024:
                self.send_error(400)
                return
            status, headers = respond(self.rfile.read(length))
            self.send_response(status)
            for key, value in headers.items():
                self.send_header(key, value)
            self.send_header("Content-Type", "application/x-protobuf")
            self.send_header("Content-Length", "0")
            self.end_headers()

        def log_message(self, *args):
            pass

    return Sink


def slow_reject():
    # One queue consumer is slowed down, then gets an HTTP status
    # that OTLP treats as permanent. This exercises backlog and
    # send failure independently from retry-default changes.
    time.sleep(0.75)
    return 400


def post(signal):
    body = json.dumps(payload(signal)).encode()
    conn = http.client.HTTPConnection("127.0.0.1", 4318, timeout=2)
    try:
        conn.request("POST", f"/v1/{signal}", body, {"Content-Type": "application/json"})
        return conn.getresponse().status
    finally:
        conn.close()


def feed(signal, stop, count, interval=REQUEST_INTERVAL):
    while not stop.is_set():
        try:
            count("otlp_http_200" if post(signal) == 200 else "otlp_http_non_200")
        except (OSError, http.client.HTTPException):
            count("receiver_request_error")
        stop.wait(interval)


def feed_file(stop, count):
    with open("/synthetic.log", "a", encoding="utf-8", buffering=1) as log:
        while not stop.is_set():
            log.write("synthetic fixture\n")
            count("file_log_records_appended")
            stop.wait(REQUEST_INTERVAL)


def capture(release, image, platform, out, signal, profile):
    stop = threading.Event()
    fail = threading.Event()
    traffic = collections.Counter()
    lock = threading.Lock()

    def count(event):
        with lock:
            traffic[event] += 1

    def totals():
        with lock:
            return dict(traffic)

    def respond(_body):
        if fail.is_set():
            status = slow_reject()
            count("sink_rejected")
        else:
            status = 200
            count("sink_accepted")
        return status, {}

    def scrape():
        conn = http.client.HTTPConnection("127.0.0.1", 8888, timeout=3)
        try:
            conn.request("GET", "/metrics", headers={"Accept": "text/plain; version=0.0.4"})
            res = conn.getresponse()
            media = res.getheader("Content-Type", "")
            if res.status != 200 or not media.startswith("text/plain") or "version=0.0.4" not in media:
                raise RuntimeError("metrics endpoint did not return Prometheus text 0.0.4")
            data = res.read(MAX_SCRAPE_BYTES + 1)
            if len(data) > MAX_SCRAPE_BYTES or not data.startswith(b"# HELP "):
                raise RuntimeError("invalid or oversized fixture scrape")
            return PRIVATE_LABEL.sub(r'\1"fixture-instance"', data.decode("utf-8"))
        finally:
            conn.close()

    with http.server.ThreadingHTTPServer(("127.0.0.1", 14318), sink_handler(signal, respond)) as sink:
        worker = threading.Thread(target=sink.serve_forever, daemon=True)
        worker.start()
        sender = None
        try:
            deadline = time.monotonic() + 15
            while True:
                try:
                    scrape()
                    break
                except (OSError, http.client.HTTPException, RuntimeError) as err:
                    if time.monotonic() >= deadline:
                        raise RuntimeError("fixture Collector metrics not ready") from err
                    time.sleep(0.2)
            origin = time.monotonic()
            scenarios = {}
            phases = ("healthy", "failed")
            if profile == "receiver-refusals":
                phases = ("idle",) + phases
            for scenario in phases:
                before = collections.Counter(totals())
                if scenario == "healthy":
                    if signal == "logs" and profile == "receiver-refusals":
                        sender = threading.Thread(target=feed_file, args=(stop, count), daemon=True)
                    else:
                        sender = threading.Thread(target=feed, args=(signal, stop, count), daemon=True)
                    sender.start()
                elif scenario == "failed":
                    fail.set()
                time.sleep(2)
                samples = []
                for i in (1, 2):
                    if i == 2:
                        time.sleep(SCRAPE_INTERVAL)
                    data = scrape()
                    file = f"{scenario}-{i}.prom"
                    (out / file).write_text(excerpt(data, signal, profile), encoding="utf-8")
                    samples.append({
                        "file": file,
                        "captured_at_utc": dt.datetime.now(dt.timezone.utc).isoformat(timespec="milliseconds"),
                        "elapsed_seconds": round(time.monotonic() - origin, 3),
                    })
                scenarios[scenario] = {"samples": samples, "harness_counts": dict(collections.Counter(totals()) - before)}
            if scenarios["healthy"]["harness_counts"].get("sink_accepted", 0) == 0:
                raise RuntimeError(f"healthy sink did not receive synthetic {signal}")
            if scenarios["failed"]["harness_counts"].get("sink_rejected", 0) == 0:
                raise RuntimeError(f"controlled failure did not reject synthetic {signal}")
            manifest = {
                "distribution": "opentelemetry-collector-contrib",
                "release": release,
                "image": image,
                "platform": platform,
                "signal": signal,
                "exposition": "Prometheus text 0.0.4",
                "scenarios": scenarios,
            }
            if profile == "receiver-refusals":
                manifest["profile"] = profile
            (out / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n", encoding="utf-8")
        finally:
            stop.set()
            if sender is not None:
                sender.join(timeout=3)
            sink.shutdown()
            worker.join(timeout=3)


if __name__ == "__main__":
    release, image, platform, out, signal, profile = sys.argv[1:]
    capture(release, image, platform, pathlib.Path(out), signal, profile)
