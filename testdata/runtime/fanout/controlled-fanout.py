"""Exercise intermittent fan-out through two independent OTLP/HTTP exporters."""

import collections
import concurrent.futures
import datetime as dt
import http.client
import http.server
import json
import re
import socket
import subprocess
import sys
import threading
import time
from contextlib import contextmanager

from capture import payload, sink_handler

LOOPBACK = "127.0.0.1"
SIGNAL = "logs"
SINKS = {"a": (LOOPBACK, 14318), "b": (LOOPBACK, 14319)}
PRIVATE = re.compile(
    r"127\.0\.0\.1|:14318\b|:14319\b|:4318\b|:8888\b|/v1/logs|"
    r"otlphttp/(?:a|b)|logs/fixture|service_instance_id|server_address|"
    r"server_port|url_path|synthetic fixture|"
    r"\b[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}\b",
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
            except OSError:
                if time.monotonic() >= deadline:
                    raise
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
def sink(port, respond):
    with http.server.ThreadingHTTPServer((LOOPBACK, port), sink_handler(SIGNAL, respond)) as server:
        with background(server.serve_forever, server.shutdown):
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


def send(count, traffic):
    body = payload(SIGNAL)
    body["resourceLogs"][0]["scopeLogs"][0]["logRecords"] *= count
    conn = http.client.HTTPConnection(LOOPBACK, 4318, timeout=2)
    try:
        conn.request("POST", "/v1/logs", json.dumps(body), {"Content-Type": "application/json"})
        response = conn.getresponse()
        response.read()
        traffic.count("receiver_200" if response.status == 200 else "receiver_non_200")
    except OSError:
        traffic.count("receiver_error")
    finally:
        conn.close()


def continuous(stop, traffic):
    while not stop.is_set():
        send(1, traffic)
        stop.wait(0.05)


def scripted(stop, traffic, bursts):
    start = time.monotonic()
    while not stop.is_set():
        elapsed = time.monotonic() - start
        if any(begin <= elapsed < end for begin, end in bursts):
            send(3, traffic)
            stop.wait(0.05)
        else:
            stop.wait(0.01)
        if elapsed > 9:
            break


def cli(as_json, interval, names=False):
    command = ["/otellens", "inspect", "--endpoint", f"http://{LOOPBACK}:8888/metrics",
               "--duration", "7s", "--interval", f"{interval}s", "--timeout", "2s"]
    if as_json:
        command += ["--format", "json"]
    if names:
        command += ["--show-component-names"]
    proc = subprocess.run(command, capture_output=True, text=True, timeout=12)
    assert proc.returncode == 0 and not proc.stderr and proc.stdout.endswith("\n"), (proc.returncode, proc.stderr)
    assert "```" not in proc.stdout
    if names:
        assert not re.search(r"127\.0\.0\.1|:14318\b|:14319\b|:4318\b|:8888\b", proc.stdout)
    else:
        assert not PRIVATE.search(proc.stdout), "unsafe stdout"
    return proc.stdout


def group(report, kind, signal="logs"):
    for candidate in report["operational_overview"]["groups"]:
        if candidate["kind"] == kind and candidate.get("signal") == signal:
            return candidate
    return {"series": []}


def rates(report, kind):
    return [s["rate"]["value"] for s in group(report, kind)["series"] if "rate" in s]


def queues(report):
    return [s["queue"]["size"] for s in group(report, "exporter_queue")["series"] if "queue" in s]


def elapsed(window):
    return (dt.datetime.fromisoformat(window["through"]) - dt.datetime.fromisoformat(window["from"])).total_seconds()


def validate_common(report, text, interval):
    assert report["command"] == "inspect" and report["schema_version"] == 1
    assert report["version_provenance"]["release"] == "0.166.0"
    assert report["coverage"]["usable_samples"] == (7 if interval == 1 else 3)
    assert not report["coverage"]["collection_gaps"]
    assert 5.5 <= elapsed(report["observed_window"]) <= 6.5
    assert f'{report["coverage"]["usable_samples"]} usable samples' in text
    return group(report, "exporter_queue")["series"]


def observe(case, mode, interval, named=False):
    traffic = Traffic()
    stop = threading.Event()
    start = threading.Event()

    def traffic_run():
        if mode == "degraded":
            continuous(stop, traffic)  # prefill B before the CLI windows
            return
        start.wait()
        if mode == "continuous":
            continuous(stop, traffic)
        elif mode != "idle":
            scripted(stop, traffic, [(1.0, 2.0)] if mode == "recovery" else [(1.0, 2.0), (5.0, 7.0)])

    worker = threading.Thread(target=traffic_run, daemon=True)
    worker.start()

    def responders():
        def response(name, slow):
            def respond(_body):
                if slow:
                    time.sleep(0.75)
                    traffic.count("sink_b_400")
                    return 400, {}
                traffic.count("sink_" + name + "_200")
                return 200, {}
            return respond
        return response("a", False), response("b", mode == "degraded")

    respond_a, respond_b = responders()
    with sink(SINKS["a"][1], respond_a), sink(SINKS["b"][1], respond_b):
        formats = [("text", False), ("json", False)]
        if named:
            formats.append(("text", True))
        barrier = threading.Barrier(len(formats) + 1)

        def call(fmt, opt_in):
            barrier.wait()
            return fmt, opt_in, cli(fmt == "json", interval, opt_in)

        with concurrent.futures.ThreadPoolExecutor(max_workers=len(formats)) as pool:
            futures = [pool.submit(call, fmt, opt_in) for fmt, opt_in in formats]
            if mode == "degraded":
                time.sleep(3)  # establish sustained 4/4 pressure in the report window
            barrier.wait()
            start.set()
            outputs = [future.result() for future in futures]
    stop.set()
    worker.join(timeout=4)
    assert not worker.is_alive(), "traffic thread did not stop"

    raw = next(output for fmt, opt_in, output in outputs if fmt == "json")
    report = json.loads(raw)
    text = next(output for fmt, opt_in, output in outputs if fmt == "text" and not opt_in)
    named_text = next((output for fmt, opt_in, output in outputs if opt_in), None)
    queue_series = validate_common(report, text, interval)
    sent_rates = rates(report, "exporter_sent")
    accepted = rates(report, "receiver_accepted")
    queue_sizes = queues(report)
    assert len(queue_series) == 2 and len(queue_sizes) == 2, (queue_series, queue_sizes)

    if case == "idle":
        assert not accepted and not sent_rates and queue_sizes == [0, 0], (accepted, sent_rates, queue_sizes)
        assert report["rule"]["outcome"] == "pass"
    elif case == "sustained":
        assert len(accepted) == 1 and len(sent_rates) == 2 and accepted[0] > 0 and min(sent_rates) > 0, (accepted, sent_rates)
        assert queue_sizes == [0, 0]
        assert report["rule"]["outcome"] == "pass"
    elif case.startswith("burst"):
        assert len(accepted) == 1 and len(sent_rates) == 2 and accepted[0] > 0 and min(sent_rates) > 0, (accepted, sent_rates)
        assert traffic.snapshot()["receiver_200"] > 0, "fixture did not deliver the bursts"
        assert report["rule"]["outcome"] == "pass"
    elif case.startswith("recovery"):
        assert accepted == [0] and sent_rates == [0, 0], (accepted, sent_rates)
        assert traffic.snapshot()["receiver_200"] > 0, "fixture did not deliver the early burst"
        assert report["rule"]["outcome"] == "pass"
    elif case == "degraded":
        assert len(accepted) == 1 and len(sent_rates) == 2 and accepted[0] > 0 and max(sent_rates) > 0 and min(sent_rates) == 0, (accepted, sent_rates)
        assert min(queue_sizes) == 0 and max(queue_sizes) >= 4, queue_sizes
        assert report["rule"]["outcome"] == "finding"
        outcomes = [e["outcome"] for e in report["exporters"]]
        assert len(outcomes) == 2 and outcomes.count("finding") == 1 and outcomes.count("pass") == 1, outcomes
        assert sorted(e["latest"]["capacity"] for e in report["exporters"]) == [4, 5]
        assert named_text is not None
        for component in ("otlphttp/a", "otlphttp/b"):
            assert f'("{component}")' in named_text, component
        assert "private" not in named_text
    else:
        raise AssertionError(case)

    counts = traffic.snapshot()
    if case == "degraded":
        assert counts["sink_a_200"] > 0 and counts["sink_b_400"] > 0, counts
    elif case != "idle":
        assert counts["sink_a_200"] > 0 and counts["sink_b_200"] > 0, counts
    print(f"\n## {case}\n")
    print(f"- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {dict(sorted(counts.items()))}.")
    print(f"- Requested: 7s at {interval}s cadence, 2s timeout; observed JSON interval {elapsed(report['observed_window']):.3f}s, {report['coverage']['usable_samples']} usable samples.")
    if case.startswith("burst"):
        print("- Harness sent an early burst (1–2s) and a late burst (5–7s); each CLI format scrapes independently. The report exposes the latest interval rate, not a spike history.")
    if case == "degraded":
        print("- Sink B delayed each response 750ms then returned HTTP 400; sink A returned HTTP 200. Retry disabled; queue capacities are four (A) and five (B) requests. Queue identity is independent by exporter; harness labels are not runtime topology input.")
    for fmt, opt_in, output in outputs:
        title = "opt-in named text stdout" if opt_in else fmt + " stdout"
        lang = "json" if fmt == "json" else "text"
        print(f"\n### {title}\n\n```{lang}\n{output}```")


if __name__ == "__main__":
    await_collector()
    case, interval = sys.argv[1], int(sys.argv[2])
    modes = {"idle": "idle", "sustained": "continuous", "burst": "scripted", "recovery": "recovery", "degraded": "degraded"}
    observe(case, modes[case.split("-")[0]], interval, case == "degraded")
