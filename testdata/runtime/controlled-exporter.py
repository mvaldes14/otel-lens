"""Drive isolated fixtures, assert inspect evidence, and write Markdown to stdout."""

import collections
import concurrent.futures
import datetime as dt
import errno
import http.server
import json
import re
import socket
import subprocess
import sys
import threading
import time
from contextlib import contextmanager

from capture import REQUEST_INTERVAL, feed, post, sink_handler, slow_reject

LOOPBACK = "127.0.0.1"
SINK = (LOOPBACK, 14318)
SIGNAL = "logs"
RETRY_AFTER = 12
INSPECT = ("/otellens", "inspect", "--endpoint", f"http://{LOOPBACK}:8888/metrics",
           "--duration", "7s", "--interval", "3s", "--timeout", "2s")
PRIVATE = re.compile(
    r"127\.0\.0\.1|:14318\b|:4318\b|:8888\b|/v1/logs|otlphttp/fixture|logs/fixture|"
    r"service_instance_id|server_address|server_port|error_type|error_permanent|url_path|"
    r"synthetic fixture|\b[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\b",
    re.IGNORECASE,
)


def now():
    return dt.datetime.now(dt.timezone.utc)


def await_collector():
    deadline = time.monotonic() + 15
    for port in (8888, 4318):
        while True:
            try:
                with socket.create_connection((LOOPBACK, port), timeout=1):
                    break
            except OSError as err:
                if time.monotonic() >= deadline:
                    raise RuntimeError("fixture Collector not ready") from err
                time.sleep(0.1)


@contextmanager
def background(run, stop):
    thread = threading.Thread(target=run, daemon=True)
    thread.start()
    try:
        yield
    finally:
        stop()
        thread.join(timeout=3)
        assert not thread.is_alive(), "fixture thread did not stop"


@contextmanager
def sink(respond):
    with http.server.ThreadingHTTPServer(SINK, sink_handler(SIGNAL, respond)) as server:
        with background(server.serve_forever, server.shutdown):
            yield


@contextmanager
def load(traffic, interval=REQUEST_INTERVAL):
    stop = threading.Event()
    with background(lambda: feed(SIGNAL, stop, traffic.count, interval), stop.set):
        yield


class Traffic:
    def __init__(self):
        self.counts = collections.Counter()
        self.lock = threading.Lock()

    def count(self, event):
        with self.lock:
            self.counts[event] += 1

    def snapshot(self):
        with self.lock:
            return self.counts.copy()


def cli(as_json):
    command = INSPECT + (("--format", "json") if as_json else ())
    proc = subprocess.run(command, capture_output=True, text=True, timeout=12)
    assert proc.returncode == 0 and not proc.stderr and proc.stdout.endswith("\n"), "inspect did not complete cleanly"
    assert "```" not in proc.stdout and not PRIVATE.search(proc.stdout), "unsafe stdout"
    return proc.stdout


def elapsed(window):
    return (dt.datetime.fromisoformat(window["through"]) - dt.datetime.fromisoformat(window["from"])).total_seconds()


def validate(report, text, case, start, end):
    assert report["command"] == "inspect" and report["schema_version"] == 1
    assert report["version_provenance"]["release"] == "0.166.0"
    window = report["observed_window"]
    assert start <= dt.datetime.fromisoformat(window["from"]) < dt.datetime.fromisoformat(window["through"]) <= end
    assert 5.5 <= elapsed(window) <= 6.5
    assert report["coverage"]["usable_samples"] == 3 and not report["coverage"]["collection_gaps"]
    assert "3 usable samples" in text
    assert not report.get("queue_pressure_by_signal")  # logs-only fixture
    assert len(report["exporter_failure_rules"]) == 4
    assert all(rule["outcome"] == "unknown" for rule in report["exporter_failure_rules"])

    exporter, = report["exporters"]
    assert exporter["label"] == "exporter#1" and exporter["scope"] == "exporter" and exporter["signal"] == "logs"
    saturation = case == "saturation"
    assert report["rule"]["outcome"] == exporter["outcome"] == ("finding" if saturation else "pass")
    if saturation:
        pressure = exporter["evaluated_window"]
        assert elapsed(pressure) >= 5 and pressure["observations"] >= 2
        assert pressure["min_size"] == pressure["max_size"] == pressure["capacity"] == 4
    else:
        assert exporter["latest"]["size"] <= 1 and exporter["latest"]["capacity"] == 4

    groups = {group["kind"]: group for group in report["operational_overview"]["groups"]}
    queue, = groups["exporter_queue"]["series"]
    trend = queue["queue"]["net_rate_queue_units_per_second"]
    assert queue["component"] == "exporter#1"
    if saturation:
        assert trend["value"] == 0  # net change, not throughput
        failures = queue["queue"]["failures_during_trend"]
        for action in ("enqueue", "send"):
            evidence = failures[f"{action}_failed_log_records"]
            assert evidence["delta"] > 0 and all(evidence[key] == trend[key] for key in ("from", "through"))
    in_flight, = groups["exporter_in_flight"]["series"]
    assert in_flight["component"] == "exporter#1"
    if case in ("retry-backoff", "retry-settled"):
        pending = 1 if case == "retry-backoff" else 0
        assert in_flight["instant"]["value"] == pending
        assert exporter["latest"]["size"] == pending  # independently measured, not summed
    if case in ("control", "unreachable", "saturation"):
        accepted, = groups["receiver_accepted"]["series"]
        assert accepted["component"] == "receiver#1" and accepted["rate"]["value"] > 0
    sent = groups["exporter_sent"]["series"]
    if case == "retry-backoff":
        assert not sent  # no observed sent series; not a measured zero
    else:
        observed, = sent
        rate = observed["rate"]["value"]
        assert (rate > 0) if case == "control" else (rate == 0)

    expected = {
        "RUN002": ("exporter", "finding" if saturation else "unknown"),
        "RUN003": ("exporter", "finding" if saturation or case == "unreachable" else "unknown"),
        "RUN004": ("receiver", "finding" if saturation else "pass"),
    }
    assert len(report["counter_rules"]) == len(expected)
    for rule in report["counter_rules"]:
        assert expected[rule["id"]] == (rule["scope"], rule["outcome"]), (case, rule["id"], rule["outcome"])
        if rule["outcome"] == "unknown":
            assert not rule["series"] and "missing_counter_family" in rule["gaps"]
            continue
        series, = rule["series"]
        if rule["outcome"] == "finding":
            evidence = series["evidence"]
            assert rule["units"] == "log_records" and evidence["delta"] > 0
            assert window["from"] <= evidence["from"] < evidence["through"] <= window["through"]
            assert 2.5 <= elapsed(evidence) <= 3.5  # one adjacent slot pair, not the sustained window
        else:
            assert series["outcome"] == "pass" and series["valid_intervals"] == 2
            assert series["evidence"]["delta"] == 0
    findings = set(re.findall(r"^  (RUN00[1-4])  ", text, re.MULTILINE))
    wanted = {rule for rule, (_, outcome) in expected.items() if outcome == "finding"}
    if saturation:
        wanted.add("RUN001")
    assert findings == wanted
    if not findings:
        assert "not a health assessment" in text


def observe(case, ground_truth, traffic=None):
    before = traffic.snapshot() if traffic else None
    start = now()
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        terminal = pool.submit(cli, False)
        structured = pool.submit(cli, True)
        text, raw_json = terminal.result(), structured.result()
    end = now()
    counts = traffic.snapshot() - before if traffic else None
    report = json.loads(raw_json)
    validate(report, text, case, start, end)
    print(f"\n## {case}\n\n- Harness ground truth: {ground_truth}")
    if counts is not None:
        print(f"- Harness events counted around both invocations ({start.isoformat()} to {end.isoformat()} UTC; not scrape-aligned): `{json.dumps(counts, sort_keys=True)}`.")
        assert not counts["receiver_request_error"]
    print(f"- Requested: 7s at 3s cadence, 2s scrape timeout; observed JSON interval: {elapsed(report['observed_window']):.3f}s, 3 usable samples. Text's separate observed interval is in its stdout below.")
    for lang, output in (("text", text), ("json", raw_json)):
        print(f"\n### {lang} stdout\n\n```{lang}\n{output}```")
    return counts


def baseline():
    reject = threading.Event()
    traffic = Traffic()

    def respond(_body):
        if reject.is_set():
            status = slow_reject()
            traffic.count("sink_400")
        else:
            status = 200
            traffic.count("sink_200")
        return status, {}

    with sink(respond), load(traffic):
        time.sleep(2)
        counts = observe("control", "Synthetic load with immediate sink HTTP 200; retry disabled.", traffic)
        assert counts["sink_200"] and counts["otlp_http_200"] and not counts["otlp_http_non_200"]
        reject.set()
        time.sleep(2)  # same warm-up and failure behavior as capture.py
        counts = observe("saturation", "Same offered load; one consumer, four-request queue, 750ms delay then HTTP 400 per send; retry disabled.", traffic)
        assert counts["sink_400"] and counts["otlp_http_non_200"] and not counts["sink_200"]


def unreachable():
    traffic = Traffic()

    def assert_no_listener():
        with socket.socket() as connection:
            connection.settimeout(1)
            assert connection.connect_ex(SINK) == errno.ECONNREFUSED

    assert_no_listener()
    with load(traffic, interval=0.25):
        time.sleep(2)
        counts = observe("unreachable", "No sink started; loopback TCP connect confirmed ECONNREFUSED before and after the window. Lower offered load, retry disabled.", traffic)
        assert counts["otlp_http_200"] and not counts["otlp_http_non_200"]
    assert_no_listener()


def throttle():
    first, retry = threading.Event(), threading.Event()
    attempts = []

    def respond(body):
        attempts.append((time.monotonic(), now(), body))
        if len(attempts) == 1:
            first.set()
            return 429, {"Retry-After": str(RETRY_AFTER)}
        retry.set()
        return 200, {}

    with sink(respond):
        assert post(SIGNAL) == 200 and first.wait(2), "fixture first send did not arrive"
        time.sleep(0.25)
        observe("retry-backoff", f"One synthetic submission. Sink received first attempt at {attempts[0][1].isoformat()} UTC, replied HTTP 429 with Retry-After {RETRY_AFTER}s; no further submissions.")
        assert not retry.is_set(), "retry occurred within backoff capture"
        assert retry.wait(RETRY_AFTER + 4), "retry did not reach sink"
        assert len(attempts) == 2 and attempts[0][2] == attempts[1][2], "retry changed payload or count"
        delay = attempts[1][0] - attempts[0][0]
        assert RETRY_AFTER - 0.1 <= delay <= RETRY_AFTER + 2, "retry delay did not match fixture throttle"
        time.sleep(0.25)
        observe("retry-settled", f"Sink answered the identical retry with HTTP 200 at {attempts[1][1].isoformat()} UTC, {delay:.3f}s after the first request arrived. No new traffic in this idle window.")
        assert len(attempts) == 2


if __name__ == "__main__":
    await_collector()
    {"baseline": baseline, "unreachable": unreachable, "throttle": throttle}[sys.argv[1]]()