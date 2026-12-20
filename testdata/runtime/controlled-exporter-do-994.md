# DO-994: Controlled exporter validation — CLI evidence

- Collector: `docker.io/otel/opentelemetry-collector-contrib@sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118` (`otelcol-contrib version 0.166.0`, Linux amd64).
- Sink, driver and CLI runner: `docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391` (Linux amd64).
- CLI: Go `go1.27.5`; clean build revision `454594edd879608ce3909d94905fbfba91c44085`.
- Setup, interpretation and reproduction: [controlled validation index](controlled-validation.md).
- Both formats run concurrently against the same isolated fixture but scrape independently. No Collector configuration is passed to `inspect`; stdout uses default redaction. Each block is complete stdout from a separate invocation (exit 0, empty stderr; no fail-on gate).
- Per invocation (inside the pinned runner; `FIXTURE_METRICS` is the loopback-only fixture target defined in the harness):

  ```sh
  /otellens inspect --endpoint "$FIXTURE_METRICS" --duration 7s --interval 3s --timeout 2s
  /otellens inspect --endpoint "$FIXTURE_METRICS" --duration 7s --interval 3s --timeout 2s --format json
  ```

## control

- Harness ground truth: Synthetic load with immediate sink HTTP 200; retry disabled.
- Harness events counted around both invocations (2026-12-20T06:30:45.187554+00:00 to 2026-12-20T06:30:51.205244+00:00 UTC; not scrape-aligned): `{"otlp_http_200": 119, "sink_200": 119}`.
- Requested: 7s at 3s cadence, 2s scrape timeout; observed JSON interval: 6.000s, 3 usable samples. Text's separate observed interval is in its stdout below.

### text stdout

```text
OTEL LENS / INSPECT    6s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

EXPORTERS
  Component / series    Signal    Queue      Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      0% (0/4)   0             —               —
  —                     metrics   —          —             —               —
  —                     traces    —          —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    exporter#1 series#1 [logs]: 0 requests
    metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     19.6649      19.6649
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               26.66 mCPU latest · 26.67 mCPU avg · 26.67 mCPU peak sampled
  RSS               228.8 MiB · 16.59 MiB change over 6s
  Go heap           52.3 MiB
  Uptime            8.471 s
  Heap allocation   11.1 MiB/s

COVERAGE
  Observed: 2026-12-20T06:30:45.201773575Z to 2026-12-20T06:30:51.201978656Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 unknown · RUN004 pass.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T06:30:45.201342134Z",
    "through": "2026-12-20T06:30:51.201689345Z"
  },
  "coverage": {
    "usable_samples": 3,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": []
  },
  "version_provenance": {
    "distribution": "opentelemetry-collector-contrib",
    "release": "0.166.0",
    "metadata": "observed_target_info",
    "claim": "absent"
  },
  "rule": {
    "id": "RUN001",
    "outcome": "pass",
    "threshold_percent": 80,
    "minimum_window_seconds": 5,
    "size_metric": "otelcol_exporter_queue_size",
    "capacity_metric": "otelcol_exporter_queue_capacity",
    "units": "queue_units"
  },
  "exporters": [
    {
      "label": "exporter#1",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T06:30:51.201689345Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T06:30:45.201342134Z",
        "through": "2026-12-20T06:30:51.201689345Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    }
  ],
  "counter_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "pass",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "pass",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:30:45.201342134Z",
            "through": "2026-12-20T06:30:48.201569724Z",
            "delta": 0
          },
          "gaps": []
        }
      ]
    }
  ],
  "operational_overview": {
    "groups": [
      {
        "kind": "receiver_accepted",
        "scope": "component",
        "role": "receiver",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:48.201569724Z",
              "through": "2026-12-20T06:30:51.201689345Z",
              "value": 19.665882450272196
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_sent",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:48.201569724Z",
              "through": "2026-12-20T06:30:51.201689345Z",
              "value": 19.665882450272196
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_queue",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "queue_units",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_queue_size",
              "otelcol_exporter_queue_capacity"
            ],
            "state": "observed",
            "queue": {
              "at": "2026-12-20T06:30:51.201689345Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T06:30:48.201569724Z",
                "through": "2026-12-20T06:30:51.201689345Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T06:30:48.201569724Z",
                "through": "2026-12-20T06:30:51.201689345Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "requests",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:51.201689345Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "receiver_accepted_metric_points",
        "scope": "component",
        "role": "receiver",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_metric_points",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "receiver_accepted_spans",
        "scope": "component",
        "role": "receiver",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_spans",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "process_cpu",
        "scope": "instance",
        "unit": "cores",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_cpu_seconds"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:48.201569724Z",
              "through": "2026-12-20T06:30:51.201689345Z",
              "value": 0.026665603322402965
            },
            "average": {
              "from": "2026-12-20T06:30:45.201342134Z",
              "through": "2026-12-20T06:30:51.201689345Z",
              "value": 0.02666512359596185
            },
            "peak_sampled": {
              "from": "2026-12-20T06:30:48.201569724Z",
              "through": "2026-12-20T06:30:51.201689345Z",
              "value": 0.026665603322402965
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_rss",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_memory_rss"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:51.201689345Z",
              "value": 239931392
            },
            "growth": {
              "from": "2026-12-20T06:30:45.201342134Z",
              "through": "2026-12-20T06:30:51.201689345Z",
              "value": 17403904
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_alloc",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_heap_alloc_bytes"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:51.201689345Z",
              "value": 54841272
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_allocation_rate",
        "scope": "instance",
        "unit": "bytes/s",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_total_alloc_bytes"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:48.201569724Z",
              "through": "2026-12-20T06:30:51.201689345Z",
              "value": 11640839.798231365
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_uptime",
        "scope": "instance",
        "unit": "seconds",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_uptime"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:51.201689345Z",
              "value": 8.47088708
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_in_flight_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      }
    ],
    "pipeline_identity": "unverified",
    "processor_operation": "unknown",
    "stage_latency": "not_measured",
    "other_signals": "unknown",
    "resource_limits": "unknown",
    "measurement_gaps": [
      {
        "measurement": "request_batch_and_wire_size",
        "state": "not_measured",
        "next": "Verify a size histogram or counter at the specific request, queue, batch, or wire boundary; HTTP body size is not log payload size."
      },
      {
        "measurement": "processing_duration",
        "state": "not_measured",
        "next": "Verify a direct duration histogram with component and signal identity; HTTP request duration is not Collector stage timing."
      }
    ]
  },
  "exporter_failure_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## saturation

- Harness ground truth: Same offered load; one consumer, four-request queue, 750ms delay then HTTP 400 per send; retry disabled.
- Harness events counted around both invocations (2026-12-20T06:30:53.205892+00:00 to 2026-12-20T06:30:59.217033+00:00 UTC; not scrape-aligned): `{"otlp_http_200": 8, "otlp_http_non_200": 111, "sink_400": 8}`.
- Requested: 7s at 3s cadence, 2s scrape timeout; observed JSON interval: 6.002s, 3 usable samples. Text's separate observed interval is in its stdout below.

### text stdout

```text
OTEL LENS / INSPECT    6.001s observed · 3 usable samples
4 findings require attention

FINDINGS
  RUN001  exporter#1 series#1 [logs]: sustained queue pressure
    100% occupied at 3 observations over 6.001s (threshold ≥80% for ≥5s); 2026-12-20T06:30:53.212274207Z to 2026-12-20T06:30:59.212788513Z.
    Next: Check downstream exporter responsiveness and throughput before changing queue settings.
  RUN002  Exporter enqueue failures (exporter scope; rule-local series#1)
    55 log records failed to enqueue; 2026-12-20T06:30:53.212274207Z to 2026-12-20T06:30:56.212587266Z.
    Next: Check exporter queue pressure, downstream responsiveness, and enqueue errors.
  RUN003  Exporter send failures (exporter scope; rule-local series#1)
    4 log records in failed send attempts; 2026-12-20T06:30:53.212274207Z to 2026-12-20T06:30:56.212587266Z.
    Next: Check exporter error logs and downstream connectivity or rejections; failed attempts do not establish final delivery.
  RUN004  Receiver refusals (receiver scope; rule-local series#1)
    55 log records refused; 2026-12-20T06:30:53.212274207Z to 2026-12-20T06:30:56.212587266Z.
    Next: Check receiver errors and downstream pipeline backpressure before changing receiver limits.

EXPORTERS
  Component / series    Signal    Queue        Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      100% (4/4)   0             55              4
  —                     metrics   —            —             —               —
  —                     traces    —            —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    exporter#1 series#1 [logs]: 1 request
    metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     1.33324      0
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               9.999 mCPU latest · 13.33 mCPU avg · 16.66 mCPU peak sampled
  RSS               230.7 MiB · 776 KiB change over 6.001s
  Go heap           38.54 MiB
  Uptime            16.48 s
  Heap allocation   2.153 MiB/s

COVERAGE
  Observed: 2026-12-20T06:30:53.212274207Z to 2026-12-20T06:30:59.212788513Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 finding · RUN002 finding · RUN003 finding · RUN004 finding.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T06:30:53.212519167Z",
    "through": "2026-12-20T06:30:59.214188336Z"
  },
  "coverage": {
    "usable_samples": 3,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": []
  },
  "version_provenance": {
    "distribution": "opentelemetry-collector-contrib",
    "release": "0.166.0",
    "metadata": "observed_target_info",
    "claim": "absent"
  },
  "rule": {
    "id": "RUN001",
    "outcome": "finding",
    "severity": "warning",
    "recommendation": "Check downstream exporter responsiveness and throughput before changing queue settings.",
    "threshold_percent": 80,
    "minimum_window_seconds": 5,
    "size_metric": "otelcol_exporter_queue_size",
    "capacity_metric": "otelcol_exporter_queue_capacity",
    "units": "queue_units"
  },
  "exporters": [
    {
      "label": "exporter#1",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "finding",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T06:30:59.214188336Z",
        "size": 4,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T06:30:53.212519167Z",
        "through": "2026-12-20T06:30:59.214188336Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 4,
        "max_size": 4
      },
      "gaps": []
    }
  ],
  "counter_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "finding",
      "severity": "warning",
      "recommendation": "Check exporter queue pressure, downstream responsiveness, and enqueue errors.",
      "metric": "otelcol_exporter_enqueue_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "finding",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:30:53.212519167Z",
            "through": "2026-12-20T06:30:56.212923276Z",
            "delta": 55
          },
          "gaps": []
        }
      ]
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "finding",
      "severity": "warning",
      "recommendation": "Check exporter error logs and downstream connectivity or rejections; failed attempts do not establish final delivery.",
      "metric": "otelcol_exporter_send_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "finding",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:30:53.212519167Z",
            "through": "2026-12-20T06:30:56.212923276Z",
            "delta": 4
          },
          "gaps": []
        }
      ]
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "finding",
      "severity": "warning",
      "recommendation": "Check receiver errors and downstream pipeline backpressure before changing receiver limits.",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "finding",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:30:53.212519167Z",
            "through": "2026-12-20T06:30:56.212923276Z",
            "delta": 55
          },
          "gaps": []
        }
      ]
    }
  ],
  "operational_overview": {
    "groups": [
      {
        "kind": "receiver_accepted",
        "scope": "component",
        "role": "receiver",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:56.212923276Z",
              "through": "2026-12-20T06:30:59.214188336Z",
              "value": 1.3327713258780658
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_sent",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:56.212923276Z",
              "through": "2026-12-20T06:30:59.214188336Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_queue",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "queue_units",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_queue_size",
              "otelcol_exporter_queue_capacity"
            ],
            "state": "observed",
            "queue": {
              "at": "2026-12-20T06:30:59.214188336Z",
              "size": 4,
              "capacity": 4,
              "occupancy_percent": 100,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T06:30:56.212923276Z",
                "through": "2026-12-20T06:30:59.214188336Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T06:30:56.212923276Z",
                "through": "2026-12-20T06:30:59.214188336Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": {
                  "from": "2026-12-20T06:30:56.212923276Z",
                  "through": "2026-12-20T06:30:59.214188336Z",
                  "delta": 55
                },
                "send_failed_log_records": {
                  "from": "2026-12-20T06:30:56.212923276Z",
                  "through": "2026-12-20T06:30:59.214188336Z",
                  "delta": 4
                }
              }
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "requests",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:59.214188336Z",
              "value": 1
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "receiver_accepted_metric_points",
        "scope": "component",
        "role": "receiver",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_metric_points",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "receiver_accepted_spans",
        "scope": "component",
        "role": "receiver",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_spans",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "process_cpu",
        "scope": "instance",
        "unit": "cores",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_cpu_seconds"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:56.212923276Z",
              "through": "2026-12-20T06:30:59.214188336Z",
              "value": 0.009995784944085484
            },
            "average": {
              "from": "2026-12-20T06:30:53.212519167Z",
              "through": "2026-12-20T06:30:59.214188336Z",
              "value": 0.013329625100500097
            },
            "peak_sampled": {
              "from": "2026-12-20T06:30:53.212519167Z",
              "through": "2026-12-20T06:30:56.212923276Z",
              "value": 0.01666442186350031
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_rss",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_memory_rss"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:59.214188336Z",
              "value": 241938432
            },
            "growth": {
              "from": "2026-12-20T06:30:53.212519167Z",
              "through": "2026-12-20T06:30:59.214188336Z",
              "value": 794624
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_alloc",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_heap_alloc_bytes"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:59.214188336Z",
              "value": 40408408
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_allocation_rate",
        "scope": "instance",
        "unit": "bytes/s",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_total_alloc_bytes"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:30:56.212923276Z",
              "through": "2026-12-20T06:30:59.214188336Z",
              "value": 2256384.520254217
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_uptime",
        "scope": "instance",
        "unit": "seconds",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_uptime"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:30:59.214188336Z",
              "value": 16.481747238
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_in_flight_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      }
    ],
    "pipeline_identity": "unverified",
    "processor_operation": "unknown",
    "stage_latency": "not_measured",
    "other_signals": "unknown",
    "resource_limits": "unknown",
    "measurement_gaps": [
      {
        "measurement": "request_batch_and_wire_size",
        "state": "not_measured",
        "next": "Verify a size histogram or counter at the specific request, queue, batch, or wire boundary; HTTP body size is not log payload size."
      },
      {
        "measurement": "processing_duration",
        "state": "not_measured",
        "next": "Verify a direct duration histogram with component and signal identity; HTTP request duration is not Collector stage timing."
      }
    ]
  },
  "exporter_failure_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## unreachable

- Harness ground truth: No sink started; loopback TCP connect confirmed ECONNREFUSED before and after the window. Lower offered load, retry disabled.
- Harness events counted around both invocations (2026-12-20T06:31:02.409576+00:00 to 2026-12-20T06:31:08.427913+00:00 UTC; not scrape-aligned): `{"otlp_http_200": 24}`.
- Requested: 7s at 3s cadence, 2s scrape timeout; observed JSON interval: 6.000s, 3 usable samples. Text's separate observed interval is in its stdout below.

### text stdout

```text
OTEL LENS / INSPECT    6s observed · 3 usable samples
1 finding requires attention

FINDINGS
  RUN003  Exporter send failures (exporter scope; rule-local series#1)
    12 log records in failed send attempts; 2026-12-20T06:31:05.423910632Z to 2026-12-20T06:31:08.424166401Z.
    Next: Check exporter error logs and downstream connectivity or rejections; failed attempts do not establish final delivery.

EXPORTERS
  Component / series    Signal    Queue      Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      0% (0/4)   0             —               12
  —                     metrics   —          —             —               —
  —                     traces    —          —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    exporter#1 series#1 [logs]: 0 requests
    metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     3.99966      0
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               3.333 mCPU latest · 3.333 mCPU avg · 3.333 mCPU peak sampled
  RSS               205.1 MiB · 196 KiB change over 6s
  Go heap           33.4 MiB
  Uptime            8.458 s
  Heap allocation   338.4 KiB/s

COVERAGE
  Observed: 2026-12-20T06:31:02.423762305Z to 2026-12-20T06:31:08.424166401Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 finding · RUN004 pass.
  RUN002: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T06:31:02.424186855Z",
    "through": "2026-12-20T06:31:08.424400852Z"
  },
  "coverage": {
    "usable_samples": 3,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": []
  },
  "version_provenance": {
    "distribution": "opentelemetry-collector-contrib",
    "release": "0.166.0",
    "metadata": "observed_target_info",
    "claim": "absent"
  },
  "rule": {
    "id": "RUN001",
    "outcome": "pass",
    "threshold_percent": 80,
    "minimum_window_seconds": 5,
    "size_metric": "otelcol_exporter_queue_size",
    "capacity_metric": "otelcol_exporter_queue_capacity",
    "units": "queue_units"
  },
  "exporters": [
    {
      "label": "exporter#1",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T06:31:08.424400852Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T06:31:02.424186855Z",
        "through": "2026-12-20T06:31:08.424400852Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    }
  ],
  "counter_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "finding",
      "severity": "warning",
      "recommendation": "Check exporter error logs and downstream connectivity or rejections; failed attempts do not establish final delivery.",
      "metric": "otelcol_exporter_send_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "finding",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:31:05.424245683Z",
            "through": "2026-12-20T06:31:08.424400852Z",
            "delta": 12
          },
          "gaps": []
        }
      ]
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "pass",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "pass",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:31:02.424186855Z",
            "through": "2026-12-20T06:31:05.424245683Z",
            "delta": 0
          },
          "gaps": []
        }
      ]
    }
  ],
  "operational_overview": {
    "groups": [
      {
        "kind": "receiver_accepted",
        "scope": "component",
        "role": "receiver",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:05.424245683Z",
              "through": "2026-12-20T06:31:08.424400852Z",
              "value": 3.999793198692248
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_sent",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:05.424245683Z",
              "through": "2026-12-20T06:31:08.424400852Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_queue",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "queue_units",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_queue_size",
              "otelcol_exporter_queue_capacity"
            ],
            "state": "observed",
            "queue": {
              "at": "2026-12-20T06:31:08.424400852Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T06:31:05.424245683Z",
                "through": "2026-12-20T06:31:08.424400852Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T06:31:05.424245683Z",
                "through": "2026-12-20T06:31:08.424400852Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": {
                  "from": "2026-12-20T06:31:05.424245683Z",
                  "through": "2026-12-20T06:31:08.424400852Z",
                  "delta": 12
                }
              }
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "requests",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:08.424400852Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "receiver_accepted_metric_points",
        "scope": "component",
        "role": "receiver",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_metric_points",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "receiver_accepted_spans",
        "scope": "component",
        "role": "receiver",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_spans",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "process_cpu",
        "scope": "instance",
        "unit": "cores",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_cpu_seconds"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:05.424245683Z",
              "through": "2026-12-20T06:31:08.424400852Z",
              "value": 0.0033331609989102097
            },
            "average": {
              "from": "2026-12-20T06:31:02.424186855Z",
              "through": "2026-12-20T06:31:08.424400852Z",
              "value": 0.003333214450351214
            },
            "peak_sampled": {
              "from": "2026-12-20T06:31:02.424186855Z",
              "through": "2026-12-20T06:31:05.424245683Z",
              "value": 0.0033332678923958946
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_rss",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_memory_rss"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:08.424400852Z",
              "value": 215060480
            },
            "growth": {
              "from": "2026-12-20T06:31:02.424186855Z",
              "through": "2026-12-20T06:31:08.424400852Z",
              "value": 188416
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_alloc",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_heap_alloc_bytes"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:08.424400852Z",
              "value": 35017840
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_allocation_rate",
        "scope": "instance",
        "unit": "bytes/s",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_total_alloc_bytes"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:05.424245683Z",
              "through": "2026-12-20T06:31:08.424400852Z",
              "value": 346571.4145514868
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_uptime",
        "scope": "instance",
        "unit": "seconds",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_uptime"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:08.424400852Z",
              "value": 8.45849419
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_in_flight_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      }
    ],
    "pipeline_identity": "unverified",
    "processor_operation": "unknown",
    "stage_latency": "not_measured",
    "other_signals": "unknown",
    "resource_limits": "unknown",
    "measurement_gaps": [
      {
        "measurement": "request_batch_and_wire_size",
        "state": "not_measured",
        "next": "Verify a size histogram or counter at the specific request, queue, batch, or wire boundary; HTTP body size is not log payload size."
      },
      {
        "measurement": "processing_duration",
        "state": "not_measured",
        "next": "Verify a direct duration histogram with component and signal identity; HTTP request duration is not Collector stage timing."
      }
    ]
  },
  "exporter_failure_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## retry-backoff

- Harness ground truth: One synthetic submission. Sink received first attempt at 2026-12-20T06:31:09.569064+00:00 UTC, replied HTTP 429 with Retry-After 12s; no further submissions.
- Requested: 7s at 3s cadence, 2s scrape timeout; observed JSON interval: 6.000s, 3 usable samples. Text's separate observed interval is in its stdout below.

### text stdout

```text
OTEL LENS / INSPECT    6s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

EXPORTERS
  Component / series    Signal    Queue       Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      25% (1/4)   0             —               —
  —                     metrics   —           —             —               —
  —                     traces    —           —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    exporter#1 series#1 [logs]: 1 request
    metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     0            —
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               0 cores latest · 0 cores avg · 0 cores peak sampled
  RSS               204.1 MiB · 228 KiB change over 6s
  Go heap           26.97 MiB
  Uptime            6.71 s
  Heap allocation   115.9 KiB/s

COVERAGE
  Observed: 2026-12-20T06:31:09.83363965Z to 2026-12-20T06:31:15.834073693Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 unknown · RUN004 pass.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Exporter sent logs; Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T06:31:09.833799831Z",
    "through": "2026-12-20T06:31:15.833919833Z"
  },
  "coverage": {
    "usable_samples": 3,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": []
  },
  "version_provenance": {
    "distribution": "opentelemetry-collector-contrib",
    "release": "0.166.0",
    "metadata": "observed_target_info",
    "claim": "absent"
  },
  "rule": {
    "id": "RUN001",
    "outcome": "pass",
    "threshold_percent": 80,
    "minimum_window_seconds": 5,
    "size_metric": "otelcol_exporter_queue_size",
    "capacity_metric": "otelcol_exporter_queue_capacity",
    "units": "queue_units"
  },
  "exporters": [
    {
      "label": "exporter#1",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T06:31:15.833919833Z",
        "size": 1,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T06:31:09.833799831Z",
        "through": "2026-12-20T06:31:15.833919833Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 1,
        "max_size": 1
      },
      "gaps": []
    }
  ],
  "counter_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "pass",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "pass",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:31:09.833799831Z",
            "through": "2026-12-20T06:31:12.833847312Z",
            "delta": 0
          },
          "gaps": []
        }
      ]
    }
  ],
  "operational_overview": {
    "groups": [
      {
        "kind": "receiver_accepted",
        "scope": "component",
        "role": "receiver",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:12.833847312Z",
              "through": "2026-12-20T06:31:15.833919833Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_sent",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "queue_units",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_queue_size",
              "otelcol_exporter_queue_capacity"
            ],
            "state": "observed",
            "queue": {
              "at": "2026-12-20T06:31:15.833919833Z",
              "size": 1,
              "capacity": 4,
              "occupancy_percent": 25,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T06:31:12.833847312Z",
                "through": "2026-12-20T06:31:15.833919833Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T06:31:12.833847312Z",
                "through": "2026-12-20T06:31:15.833919833Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "requests",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:15.833919833Z",
              "value": 1
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "receiver_accepted_metric_points",
        "scope": "component",
        "role": "receiver",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_metric_points",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "receiver_accepted_spans",
        "scope": "component",
        "role": "receiver",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_spans",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "process_cpu",
        "scope": "instance",
        "unit": "cores",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_cpu_seconds"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:12.833847312Z",
              "through": "2026-12-20T06:31:15.833919833Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T06:31:09.833799831Z",
              "through": "2026-12-20T06:31:15.833919833Z",
              "value": 0
            },
            "peak_sampled": {
              "from": "2026-12-20T06:31:09.833799831Z",
              "through": "2026-12-20T06:31:12.833847312Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_rss",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_memory_rss"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:15.833919833Z",
              "value": 214020096
            },
            "growth": {
              "from": "2026-12-20T06:31:09.833799831Z",
              "through": "2026-12-20T06:31:15.833919833Z",
              "value": 159744
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_alloc",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_heap_alloc_bytes"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:15.833919833Z",
              "value": 28283600
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_allocation_rate",
        "scope": "instance",
        "unit": "bytes/s",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_total_alloc_bytes"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:12.833847312Z",
              "through": "2026-12-20T06:31:15.833919833Z",
              "value": 118701.13016277605
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_uptime",
        "scope": "instance",
        "unit": "seconds",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_uptime"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:15.833919833Z",
              "value": 6.709284408
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_in_flight_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      }
    ],
    "pipeline_identity": "unverified",
    "processor_operation": "unknown",
    "stage_latency": "not_measured",
    "other_signals": "unknown",
    "resource_limits": "unknown",
    "measurement_gaps": [
      {
        "measurement": "request_batch_and_wire_size",
        "state": "not_measured",
        "next": "Verify a size histogram or counter at the specific request, queue, batch, or wire boundary; HTTP body size is not log payload size."
      },
      {
        "measurement": "processing_duration",
        "state": "not_measured",
        "next": "Verify a direct duration histogram with component and signal identity; HTTP request duration is not Collector stage timing."
      }
    ]
  },
  "exporter_failure_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## retry-settled

- Harness ground truth: Sink answered the identical retry with HTTP 200 at 2026-12-20T06:31:21.572092+00:00 UTC, 12.003s after the first request arrived. No new traffic in this idle window.
- Requested: 7s at 3s cadence, 2s scrape timeout; observed JSON interval: 6.001s, 3 usable samples. Text's separate observed interval is in its stdout below.

### text stdout

```text
OTEL LENS / INSPECT    6.001s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

EXPORTERS
  Component / series    Signal    Queue      Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      0% (0/4)   0             —               —
  —                     metrics   —          —             —               —
  —                     traces    —          —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    exporter#1 series#1 [logs]: 0 requests
    metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     0            0
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               0 cores latest · 1.666 mCPU avg · 3.333 mCPU peak sampled
  RSS               204.2 MiB · 8 KiB change over 6.001s
  Go heap           29.64 MiB
  Uptime            18.7 s
  Heap allocation   127.8 KiB/s

COVERAGE
  Observed: 2026-12-20T06:31:21.828463725Z to 2026-12-20T06:31:27.829301015Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 unknown · RUN004 pass.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T06:31:21.828245385Z",
    "through": "2026-12-20T06:31:27.829210744Z"
  },
  "coverage": {
    "usable_samples": 3,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": []
  },
  "version_provenance": {
    "distribution": "opentelemetry-collector-contrib",
    "release": "0.166.0",
    "metadata": "observed_target_info",
    "claim": "absent"
  },
  "rule": {
    "id": "RUN001",
    "outcome": "pass",
    "threshold_percent": 80,
    "minimum_window_seconds": 5,
    "size_metric": "otelcol_exporter_queue_size",
    "capacity_metric": "otelcol_exporter_queue_capacity",
    "units": "queue_units"
  },
  "exporters": [
    {
      "label": "exporter#1",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T06:31:27.829210744Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T06:31:21.828245385Z",
        "through": "2026-12-20T06:31:27.829210744Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    }
  ],
  "counter_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_log_records",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "pass",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [],
      "series": [
        {
          "label": "series#1",
          "outcome": "pass",
          "valid_intervals": 2,
          "evidence": {
            "from": "2026-12-20T06:31:21.828245385Z",
            "through": "2026-12-20T06:31:24.828659537Z",
            "delta": 0
          },
          "gaps": []
        }
      ]
    }
  ],
  "operational_overview": {
    "groups": [
      {
        "kind": "receiver_accepted",
        "scope": "component",
        "role": "receiver",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:24.828659537Z",
              "through": "2026-12-20T06:31:27.829210744Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_sent",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:24.828659537Z",
              "through": "2026-12-20T06:31:27.829210744Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_queue",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "queue_units",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_queue_size",
              "otelcol_exporter_queue_capacity"
            ],
            "state": "observed",
            "queue": {
              "at": "2026-12-20T06:31:27.829210744Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T06:31:24.828659537Z",
                "through": "2026-12-20T06:31:27.829210744Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T06:31:24.828659537Z",
                "through": "2026-12-20T06:31:27.829210744Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "requests",
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:27.829210744Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "receiver_accepted_metric_points",
        "scope": "component",
        "role": "receiver",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_metric_points",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "receiver_accepted_spans",
        "scope": "component",
        "role": "receiver",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_sent_spans",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_queue_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "process_cpu",
        "scope": "instance",
        "unit": "cores",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_cpu_seconds"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:24.828659537Z",
              "through": "2026-12-20T06:31:27.829210744Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T06:31:21.828245385Z",
              "through": "2026-12-20T06:31:27.829210744Z",
              "value": 0.001666398554526297
            },
            "peak_sampled": {
              "from": "2026-12-20T06:31:21.828245385Z",
              "through": "2026-12-20T06:31:24.828659537Z",
              "value": 0.0033328732279622915
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_rss",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_memory_rss"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:27.829210744Z",
              "value": 214142976
            },
            "growth": {
              "from": "2026-12-20T06:31:21.828245385Z",
              "through": "2026-12-20T06:31:27.829210744Z",
              "value": 40960
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_alloc",
        "scope": "instance",
        "unit": "bytes",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_heap_alloc_bytes"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:27.829210744Z",
              "value": 31081440
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_heap_allocation_rate",
        "scope": "instance",
        "unit": "bytes/s",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_runtime_total_alloc_bytes"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T06:31:24.828659537Z",
              "through": "2026-12-20T06:31:27.829210744Z",
              "value": 130893.28356861467
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "process_uptime",
        "scope": "instance",
        "unit": "seconds",
        "series": [
          {
            "series": "series#1",
            "metrics": [
              "otelcol_process_uptime"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T06:31:27.829210744Z",
              "value": 18.703831878
            },
            "gaps": []
          }
        ],
        "gaps": []
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      },
      {
        "kind": "exporter_in_flight_traces",
        "scope": "component",
        "role": "exporter",
        "signal": "traces",
        "unit": "requests",
        "series": [],
        "gaps": [
          "no_compatible_series"
        ]
      }
    ],
    "pipeline_identity": "unverified",
    "processor_operation": "unknown",
    "stage_latency": "not_measured",
    "other_signals": "unknown",
    "resource_limits": "unknown",
    "measurement_gaps": [
      {
        "measurement": "request_batch_and_wire_size",
        "state": "not_measured",
        "next": "Verify a size histogram or counter at the specific request, queue, batch, or wire boundary; HTTP body size is not log payload size."
      },
      {
        "measurement": "processing_duration",
        "state": "not_measured",
        "next": "Verify a direct duration histogram with component and signal identity; HTTP request duration is not Collector stage timing."
      }
    ]
  },
  "exporter_failure_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_metric_points",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_enqueue_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "metric": "otelcol_exporter_send_failed_spans",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```
