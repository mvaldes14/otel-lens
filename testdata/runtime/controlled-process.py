"""Run isolated DO-995 scenarios; retain only verified, default-redacted CLI stdout."""

import concurrent.futures
from contextlib import contextmanager
import datetime as dt
import http.client
import http.server
import json
import re
import subprocess
import sys
import threading
import time

HOST = "127.0.0.1"
PRIVATE = re.compile(
    r"https?://|127\.0\.0\.1|localhost|/v1/|/signoz-otel-collector|otlphttp/fixture|"
    r"service_instance_id|fixture-(?:node|cluster|agent|reset)|[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}",
    re.IGNORECASE,
)
CPU = "process_cpu"
RSS = "process_rss"
HEAP = "process_heap_alloc"
ALLOC = "process_heap_allocation_rate"
UPTIME = "process_uptime"
QUEUE = "exporter_queue"


def utc():
    return dt.datetime.now(dt.timezone.utc)


def elapsed(window):
    return (dt.datetime.fromisoformat(window["through"]) - dt.datetime.fromisoformat(window["from"])).total_seconds()


def cli(port, duration, fmt):
    command = ("/otellens", "inspect", "--endpoint", f"http://{HOST}:{port}/metrics",
               "--duration", f"{duration}s", "--interval", "3s", "--timeout", "1s", "--format", fmt)
    result = subprocess.run(command, capture_output=True, text=True, timeout=duration + 4)
    assert result.returncode == 0 and not result.stderr and result.stdout.endswith("\n"), "inspect failed"
    assert "```" not in result.stdout and not PRIVATE.search(result.stdout), "unsafe inspect stdout"
    return result.stdout


def groups(report):
    return {g["kind"]: g for g in report["operational_overview"]["groups"]}


def only(report, kind):
    series, = groups(report)[kind]["series"]
    return series


def validate_process(report, profile):
    overview = report["operational_overview"]
    assert overview["resource_limits"] == "unknown" and overview["processor_operation"] == "unknown"
    assert overview["pipeline_identity"] == "unverified"
    for kind in (CPU, RSS, HEAP, ALLOC, UPTIME):
        group = groups(report)[kind]
        assert group["scope"] == "instance" and all("component" not in s for s in group["series"])
        if profile == "signoz" and kind in (HEAP, ALLOC, UPTIME):
            assert not group["series"] and "no_compatible_series" in group["gaps"], kind
            assert "unsupported_or_unattributed_series" in group["gaps"], kind
            continue
        assert group["series"], kind
        for item in group["series"]:
            if kind == CPU:
                average, peak, latest = (item[k] for k in ("average", "peak_sampled", "rate"))
                assert average["value"] >= 0 and peak["value"] + 1e-9 >= max(average["value"], latest["value"])
                for interval in (peak, latest):
                    assert average["from"] <= interval["from"] < interval["through"] <= average["through"]
                    assert 2.7 <= elapsed(interval) <= 3.3
            elif kind == RSS:
                assert item["instant"]["value"] > 0 and item["growth"]["through"] == item["instant"]["at"]
                assert "peak_sampled" not in item  # no RSS peak projection
            elif kind == ALLOC:
                assert item["rate"]["value"] >= 0
            else:
                assert item["instant"]["value"] > 0


def inspect(duration, profile, port=8888, json_port=None, gaps=None, ready=False):
    start = utc()
    if ready:
        print("<!-- ready -->", flush=True)
    with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
        text_job = pool.submit(cli, port, duration, "text")
        json_job = pool.submit(cli, json_port or port, duration, "json")
        text, raw_json = text_job.result(), json_job.result()
    end = utc()
    report = json.loads(raw_json)
    window = report["observed_window"]
    assert report["command"] == "inspect" and report["schema_version"] == 1
    provenance = report["version_provenance"]
    if ready and not gaps:  # actual restart with two distinct observed instances
        assert provenance["metadata"] == "conflicting_instances" and "release" not in provenance
    else:
        assert provenance["metadata"] == "observed_target_info"
        assert provenance.get("release", "") == ("0.166.0" if profile == "contrib" else "")
    assert start <= dt.datetime.fromisoformat(window["from"]) < dt.datetime.fromisoformat(window["through"]) <= end
    n = (duration + 2) // 3 - sum((gaps or {}).values())
    assert report["coverage"]["usable_samples"] == n and report["coverage"]["collection_gaps"] == (gaps or {})
    assert abs(elapsed(window) - (duration - 1)) <= 0.3 and f"{n} usable samples" in text
    assert "avg" in text and "peak sampled" in text and "change over" in text
    validate_process(report, profile)
    return text, raw_json, report, duration


def evidence(title, ground_truth, result):
    text, raw_json, report, duration = result
    n = report["coverage"]["usable_samples"]
    print(f"\n## {title}\n\n- Harness ground truth: {ground_truth}")
    print(f"- Requested {duration}s at 3s cadence with 1s timeout; JSON observed {elapsed(report['observed_window']):.3f}s first-to-last, {n} usable scrapes. Text reports its own window below.")
    for lang, output in (("text", text), ("json", raw_json)):
        print(f"\n### {lang} stdout\n\n```{lang}\n{output}```")


def request(method, port, path, body=None):
    conn = http.client.HTTPConnection(HOST, port, timeout=1)
    try:
        headers = {"Content-Type": "application/json"} if body is not None else {"Accept": "text/plain; version=0.0.4"}
        conn.request(method, path, body=body, headers=headers)
        response = conn.getresponse()
        data = response.read(256 * 1024 + 1)
        assert len(data) <= 256 * 1024, "fixture response too large"
        return response.status, data
    finally:
        conn.close()


def source():
    for _ in range(30):
        try:
            status, raw = request("GET", 8888, "/metrics")
            if status == 200:
                text = raw.decode()
                identity, = re.findall(r'^target_info\{[^\n]*service_instance_id="([^"\n]+)"', text, re.MULTILINE)
                uptime, = re.findall(r'^otelcol_process_uptime(?:_seconds)?(?:_total)?(?:\{[^\n]*\})? (\S+)$', text, re.MULTILINE)
                return identity, float(uptime)
        except (OSError, http.client.HTTPException):
            pass
        time.sleep(0.1)
    raise RuntimeError("fixture metrics not ready")


class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, content_type, body=b""):
        self.send_response(200)
        self.send_header("Content-Type", content_type)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


@contextmanager
def server(port, handler):
    with http.server.HTTPServer((HOST, port), handler) as listener:
        thread = threading.Thread(target=listener.serve_forever, daemon=True)
        thread.start()
        try:
            yield
        finally:
            listener.shutdown()
            thread.join(timeout=2)
            assert not thread.is_alive()


def offered(signal, body, max_requests, spacing, start_delay, limit):
    start = time.monotonic()
    time.sleep(start_delay)
    count = 0
    for _ in range(max_requests):
        if time.monotonic() - start >= limit:
            break
        status, _ = request("POST", 4318, f"/v1/{signal}", body)
        assert status == 200, "fixture receiver rejected bounded load"
        count += 1
        time.sleep(spacing)
    return count


def payloads():
    stamp = str(time.time_ns())
    spans = [dict(traceId=f"{i:032x}", spanId=f"{i:016x}", name="synthetic span",
                  startTimeUnixNano=stamp, endTimeUnixNano=stamp) for i in range(1, 513)]
    logs = [dict(timeUnixNano=stamp, body={"stringValue": "x" * 4096}) for _ in range(128)]
    traces = json.dumps({"resourceSpans": [{"scopeSpans": [{"spans": spans}]}]}, separators=(",", ":")).encode()
    logs = json.dumps({"resourceLogs": [{"scopeLogs": [{"logRecords": logs}]}]}, separators=(",", ":")).encode()
    assert len(traces) < 128 * 1024 and len(logs) < 544 * 1024
    return traces, logs


def pressure():
    delivered = threading.Event()
    sizes = []

    class Sink(Handler):
        def do_POST(self):
            n = int(self.headers.get("Content-Length", 0))
            assert self.path == "/v1/logs" and 0 < n <= 8 * 1024 * 1024
            self.connection.settimeout(2)
            assert len(self.rfile.read(n)) == n
            sizes.append(n)
            self.reply("application/x-protobuf")
            delivered.set()

    with server(14318, Sink), concurrent.futures.ThreadPoolExecutor(max_workers=1) as pool:
        identity, _ = source()
        traces, logs = payloads()
        idle = inspect(7, "contrib")
        evidence("Idle control", "Contrib fixture, no OTLP submissions and no sink requests.", idle)
        job = pool.submit(offered, "traces", traces, 210, 0.032, 0, 7.5)
        cpu = inspect(7, "contrib")
        count = job.result()
        assert count > 0 and not sizes
        assert only(cpu[2], CPU)["average"]["value"] > only(idle[2], CPU)["average"]["value"]
        assert only(cpu[2], "receiver_accepted_spans")["rate"]["value"] > 0
        evidence("CPU workload", f"{count} accepted OTLP/HTTP requests, 512 spans and {len(traces)} offered bytes per request; traces to nop exporter, no logs submitted. Request count brackets the invocations, not a scrape delta.", cpu)
        time.sleep(1)
        job = pool.submit(offered, "logs", logs, 12, 0.22, 0.6, 5)
        memory = inspect(7, "contrib")
        count = job.result()
        assert count == 12 and not sizes, ("buffered logs requests / early sink flushes", count, len(sizes))
        assert only(memory[2], RSS)["growth"]["value"] > 0, "no positive sampled RSS trend during buffered load"
        evidence("Memory workload", f"{count} accepted requests, 128 synthetic log records and {len(logs)} offered bytes per request. Below batch size trigger; no downstream request during either invocation. Offered bytes are not measured RSS or a CLI payload estimate.", memory)
        assert delivered.wait(26) and len(sizes) == 1, "buffer did not flush exactly once"
        settled = inspect(7, "contrib")
        assert len(sizes) == 1 and source()[0] == identity
        assert only(settled[2], "receiver_accepted")["rate"]["value"] == 0
        assert only(settled[2], "exporter_sent")["rate"]["value"] == 0
        evidence("Post-drain idle", "Loopback sink answered one batch HTTP 200 before capture, no further submissions or sink requests; same Collector instance marker. Drain does not require RSS to return to baseline.", settled)


def all_intervals(tree):
    if isinstance(tree, dict):
        if "from" in tree and "through" in tree:
            yield tree
        for v in tree.values():
            yield from all_intervals(v)
    elif isinstance(tree, list):
        for v in tree:
            yield from all_intervals(v)


def transition(mode):
    profile = "signoz" if mode == "signoz-restart" else "contrib"
    gap = mode == "gap"
    identity, uptime = source()
    result = inspect(13 if gap else 10, profile, gaps={"scrape_timeout": 1} if gap else {}, ready=True)
    _, _, report, _ = result
    new_identity, new_uptime = source()
    if gap:
        assert new_identity == identity and new_uptime > uptime
        assert "Scrape gaps: scrape timeout: 1." in result[0]
    else:
        assert new_identity != identity
    origin = dt.datetime.fromisoformat(report["observed_window"]["from"])

    def offset(point):
        return (dt.datetime.fromisoformat(point) - origin).total_seconds()

    before, after = (3.5, 8.5) if gap else (3.5, 5.5)
    # Check all exposed deltas, trends and evaluated windows, not just the latest rate.
    for key in ("operational_overview", "exporters", "counter_rules", "queue_pressure_by_signal", "exporter_failure_rules"):
        for interval in all_intervals(report.get(key, [])):
            assert offset(interval["through"]) <= before or offset(interval["from"]) >= after, (mode, key, "interval crossed transition")
    checks = {CPU: "average", RSS: "growth"}
    if profile == "contrib":
        checks[ALLOC] = "rate"
        checks[QUEUE] = "queue"
    for kind, key in checks.items():
        group = groups(report)[kind]
        expected_gap = "discontinuous_scrape_slots" if gap else "source_identity_changed"
        assert expected_gap in group["gaps"], (mode, kind, group["gaps"])
        intervals = [s[key] for s in group["series"]]
        if kind == QUEUE:
            intervals = [q["net_rate_queue_units_per_second"] for q in intervals]
            assert all(q["value"] == 0 for q in intervals)
        assert len(intervals) == (1 if gap else 2), (mode, kind)
        assert any(offset(w["from"]) >= after and 2.7 <= elapsed(w) <= 3.3 for w in intervals), (mode, kind)
        if not gap:
            assert any(offset(w["through"]) <= before and 2.7 <= elapsed(w) <= 3.3 for w in intervals), (mode, kind)
    if gap:
        for kind in ("receiver_accepted", "exporter_sent"):
            group = groups(report)[kind]
            assert "discontinuous_scrape_slots" in group["gaps"]
            w = only(report, kind)["rate"]
            assert w["value"] == 0 and offset(w["from"]) >= after and 2.7 <= elapsed(w) <= 3.3
    assert report["rule"]["outcome"] != "finding" and all(r["outcome"] != "finding" for r in report["counter_rules"])
    if gap:
        assert report["rule"]["outcome"] == "unknown"  # neither segment spans 5s
        exporter, = report["exporters"]
        assert exporter["latest"]["size"] == 0 and not exporter.get("evaluated_window")
    else:
        assert report["rule"]["outcome"] == "unknown" and not report["exporters"]
        assert "mapping_conflicting" in report["coverage"]["rule_gaps"]
        assert all(r["outcome"] == "unknown" and not r["series"] for r in report["counter_rules"])
    title = {"gap": "Contrib scrape gap and recovery", "contrib-restart": "Contrib restart and recovery",
             "signoz-restart": "SigNoz restart and recovery"}[mode]
    ground = ("Collector paused across slot 6s, resumed before 9s; unchanged target instance marker and advancing uptime."
              if gap else "Restart of actual Collector between slots 3s and 6s; target instance marker changed, values withheld.")
    evidence(title, ground, result)


def reset():
    samples = (
        (50, 10000, 100, 90, 10, 1000),
        (50.3, 10000, 100, 90, 13, 1000),
        (1, 500, 3, 2, 16, 1100),
        (1.6, 1400, 5, 6, 19, 1100),
    )

    def series(name, kind, help_text, value, labels=""):
        return f"# HELP {name} {help_text}\n# TYPE {name} {kind}\n{name}{labels} {value}\n"

    def handler(seen):
        class Reset(Handler):
            def do_GET(self):
                assert self.path == "/metrics" and len(seen) < len(samples)
                cpu, alloc, failed, accepted, uptime, rss = samples[len(seen)]
                seen.append(utc())
                exporter = '{exporter="otlphttp/fixture",data_type="logs"}'
                rows = (
                    ("target_info", "gauge", "Target metadata", 1, '{service_instance_id="fixture-reset"}'),
                    ("otelcol_process_cpu_seconds", "counter", "Total CPU user and system time in seconds", cpu),
                    ("otelcol_process_runtime_total_alloc_bytes", "counter", "Cumulative bytes allocated for heap objects (see 'go doc runtime.MemStats.TotalAlloc')", alloc),
                    ("otelcol_process_memory_rss", "gauge", "Total physical memory (resident set size)", rss),
                    ("otelcol_process_runtime_heap_alloc_bytes", "gauge", "Bytes of allocated heap objects (see 'go doc runtime.MemStats.HeapAlloc')", rss // 2),
                    ("otelcol_process_uptime", "counter", "Uptime of the process", uptime),
                    ("otelcol_exporter_enqueue_failed_log_records", "counter", "Number of log records failed to be added to the sending queue. [Alpha]", failed, '{exporter="otlphttp/fixture"}'),
                    ("otelcol_receiver_accepted_log_records", "counter", "Number of log records successfully pushed into the pipeline.", accepted, '{receiver="otlp",transport="http"}'),
                    ("otelcol_exporter_queue_size", "gauge", "Current size of the retry queue (in batches).", 1, exporter),
                    ("otelcol_exporter_queue_capacity", "gauge", "Fixed capacity of the retry queue (in batches).", 4, exporter),
                )
                self.reply("text/plain; version=0.0.4", "".join(series(*r) for r in rows).encode())
        return Reset

    text_seen, json_seen = [], []
    with server(8891, handler(text_seen)), server(8892, handler(json_seen)):
        result = inspect(10, "synthetic", port=8891, json_port=8892)
    assert len(text_seen) == len(json_seen) == 4
    text, _, report, _ = result

    def recovered(w, delta):
        assert json_seen[2] <= dt.datetime.fromisoformat(w["from"]) <= json_seen[2] + dt.timedelta(seconds=0.3)
        assert json_seen[3] <= dt.datetime.fromisoformat(w["through"]) <= json_seen[3] + dt.timedelta(seconds=0.3)
        if "delta" in w:
            assert w["delta"] == delta
        else:
            # Python's datetime drops sub-microsecond digits in Go timestamps.
            assert abs(w["value"] * elapsed(w) - delta) <= max(1, delta) * 1e-6

    for kind, delta in ((CPU, 0.6), (ALLOC, 900), ("receiver_accepted", 4)):
        s = only(report, kind)
        assert "counter_reset" in s["gaps"]
        recovered(s["rate"], delta)
        if kind == CPU:
            recovered(s["average"], delta)
            recovered(s["peak_sampled"], delta)
    run2, = (r for r in report["counter_rules"] if r["id"] == "RUN002")
    s, = run2["series"]
    w = s["evidence"]
    assert run2["outcome"] == "finding" and s["valid_intervals"] == 2 and "counter_reset" in s["gaps"]
    assert "RUN002" in text
    recovered(w, 2)
    q = only(report, QUEUE)["queue"]
    recovered(q["net_rate_queue_units_per_second"], 0)
    assert q["failures_during_trend"]["enqueue_failed_log_records"] == w
    assert report["rule"]["outcome"] == "pass"
    rss = only(report, RSS)["growth"]
    assert rss["value"] == 100 and rss["from"] == report["observed_window"]["from"]
    evidence("Synthetic counter reset and recovery", "No Collector behind these scrapes. Slots 0/3/6/9s: same fixture marker and uptime 10/13/16/19s; CPU 50/50.3/1/1.6 CPU-s, allocated bytes 10000/10000/500/1400, accepted logs 90/90/2/6, enqueue failures 100/100/3/5. Queue 1/4 throughout; independent RSS 1000/1000/1100/1100 bytes.", result)


if __name__ == "__main__":
    mode, = sys.argv[1:]
    if mode == "pressure":
        pressure()
    elif mode == "reset":
        reset()
    else:
        transition(mode)
