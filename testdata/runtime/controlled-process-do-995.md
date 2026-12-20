# DO-995: Process pressure and continuity — CLI evidence

- CLI: Go `go1.27.5`; clean build revision `9ab0790dc2b54cac03941d616e20c0d2fb817cd7`.
- Actual Collector, scalar process profile: `docker.io/otel/opentelemetry-collector-contrib@sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118` (contrib 0.166.0, Linux amd64).
- Actual Collector, DO-978 resource-label profile: `docker.io/signoz/signoz-otel-collector@sha256:4c241eb80c3888d70f855c8a7331c61a9e0567c2092e2e6cae0867554b91fae1` (SigNoz 0.144.5 amd64 manifest, self-reports `dev`).
- Isolated runner, network namespace anchor and synthetic reset server: `docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391` (Linux amd64).
- Setup, bounds, interpretation and reproduction: [controlled validation index](controlled-validation.md#do-995--process-pressure-and-continuity).
- Default-redacted terminal and JSON stdout below are complete (exit 0, empty stderr; no config passed to `inspect`). Formats run concurrently with independent scrapes, including separate request sequences for the synthetic fixture.
- Invocation: `/otellens inspect --endpoint "$FIXTURE_METRICS" --duration "$WINDOW" --interval 3s --timeout 1s`; JSON adds `--format json`. Targets are private loopback listeners; elapsed observed windows and timestamps below vary by run.

## Idle control

- Harness ground truth: Contrib fixture, no OTLP submissions and no sink requests.
- Requested 7s at 3s cadence with 1s timeout; JSON observed 5.994s first-to-last, 3 usable scrapes. Text reports its own window below.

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
    logs, metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     —            —
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               0 cores latest · 0 cores avg · 0 cores peak sampled
  RSS               202.1 MiB · 28 KiB change over 6.001s
  Go heap           26.96 MiB
  Uptime            6.414 s
  Heap allocation   46.86 KiB/s

COVERAGE
  Observed: 2026-12-20T07:02:16.970193172Z to 2026-12-20T07:02:22.971574613Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 unknown · RUN004 unknown.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN004: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Receiver accepted logs; Exporter sent logs; Exporter in-flight requests (logs); Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:02:16.977596932Z",
    "through": "2026-12-20T07:02:22.971220573Z"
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
        "at": "2026-12-20T07:02:22.971220573Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T07:02:16.977596932Z",
        "through": "2026-12-20T07:02:22.971220573Z",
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
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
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
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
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
              "at": "2026-12-20T07:02:22.971220573Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:02:19.971424223Z",
                "through": "2026-12-20T07:02:22.971220573Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:02:19.971424223Z",
                "through": "2026-12-20T07:02:22.971220573Z",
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
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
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
              "from": "2026-12-20T07:02:19.971424223Z",
              "through": "2026-12-20T07:02:22.971220573Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T07:02:16.977596932Z",
              "through": "2026-12-20T07:02:22.971220573Z",
              "value": 0
            },
            "peak_sampled": {
              "from": "2026-12-20T07:02:16.977596932Z",
              "through": "2026-12-20T07:02:19.971424223Z",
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
              "at": "2026-12-20T07:02:22.971220573Z",
              "value": 211865600
            },
            "growth": {
              "from": "2026-12-20T07:02:16.977596932Z",
              "through": "2026-12-20T07:02:22.971220573Z",
              "value": 16384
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
              "at": "2026-12-20T07:02:22.971220573Z",
              "value": 28268128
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
              "from": "2026-12-20T07:02:19.971424223Z",
              "through": "2026-12-20T07:02:22.971220573Z",
              "value": 47992.59139038752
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
              "at": "2026-12-20T07:02:22.971220573Z",
              "value": 6.413270229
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
          "missing_metric_family",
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
          "missing_metric_family",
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

## CPU workload

- Harness ground truth: 210 accepted OTLP/HTTP requests, 512 spans and 92720 offered bytes per request; traces to nop exporter, no logs submitted. Request count brackets the invocations, not a scrape delta.
- Requested 7s at 3s cadence with 1s timeout; JSON observed 6.002s first-to-last, 3 usable scrapes. Text reports its own window below.

### text stdout

```text
OTEL LENS / INSPECT    6.002s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

EXPORTERS
  Component / series    Signal    Queue      Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      0% (0/4)   0             —               —
  —                     metrics   —          —             —               —
  —                     traces    —          —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    logs, metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     —            —
  Metrics (points)   —            —
  Traces (spans)     15532.2      —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               26.67 mCPU latest · 28.33 mCPU avg · 29.98 mCPU peak sampled
  RSS               219.6 MiB · 16.69 MiB change over 6.002s
  Go heap           41.58 MiB
  Uptime            12.42 s
  Heap allocation   11.69 MiB/s

COVERAGE
  Observed: 2026-12-20T07:02:22.978920653Z to 2026-12-20T07:02:28.980547827Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 unknown · RUN004 unknown.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN004: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Receiver accepted logs; Exporter sent logs; Exporter in-flight requests (logs); Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:02:22.978772453Z",
    "through": "2026-12-20T07:02:28.980476777Z"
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
        "at": "2026-12-20T07:02:28.980476777Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T07:02:22.978772453Z",
        "through": "2026-12-20T07:02:28.980476777Z",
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
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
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
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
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
              "at": "2026-12-20T07:02:28.980476777Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:02:25.980437749Z",
                "through": "2026-12-20T07:02:28.980476777Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:02:25.980437749Z",
                "through": "2026-12-20T07:02:28.980476777Z",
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
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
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
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_spans"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:02:25.980437749Z",
              "through": "2026-12-20T07:02:28.980476777Z",
              "value": 15530.464573907988
            },
            "gaps": []
          }
        ],
        "gaps": []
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
              "from": "2026-12-20T07:02:25.980437749Z",
              "through": "2026-12-20T07:02:28.980476777Z",
              "value": 0.02666631966673762
            },
            "average": {
              "from": "2026-12-20T07:02:22.978772453Z",
              "through": "2026-12-20T07:02:28.980476777Z",
              "value": 0.028325287422139925
            },
            "peak_sampled": {
              "from": "2026-12-20T07:02:22.978772453Z",
              "through": "2026-12-20T07:02:25.980437749Z",
              "value": 0.02998335637879646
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
              "at": "2026-12-20T07:02:28.980476777Z",
              "value": 230240256
            },
            "growth": {
              "from": "2026-12-20T07:02:22.978772453Z",
              "through": "2026-12-20T07:02:28.980476777Z",
              "value": 17502208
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
              "at": "2026-12-20T07:02:28.980476777Z",
              "value": 43603816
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
              "from": "2026-12-20T07:02:25.980437749Z",
              "through": "2026-12-20T07:02:28.980476777Z",
              "value": 12255376.524870407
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
              "at": "2026-12-20T07:02:28.980476777Z",
              "value": 12.421901783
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
          "missing_metric_family",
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
          "missing_metric_family",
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

## Memory workload

- Harness ground truth: 12 accepted requests, 128 synthetic log records and 532659 offered bytes per request. Below batch size trigger; no downstream request during either invocation. Offered bytes are not measured RSS or a CLI payload estimate.
- Requested 7s at 3s cadence with 1s timeout; JSON observed 6.002s first-to-last, 3 usable scrapes. Text reports its own window below.

### text stdout

```text
OTEL LENS / INSPECT    6.002s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

EXPORTERS
  Component / series    Signal    Queue      Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      0% (0/4)   0             —               —
  —                     metrics   —          —             —               —
  —                     traces    —          —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    logs, metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     42.661       —
  Metrics (points)   —            —
  Traces (spans)     0            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               0 cores latest · 4.998 mCPU avg · 9.994 mCPU peak sampled
  RSS               221.7 MiB · 644 KiB change over 6.002s
  Go heap           37.35 MiB
  Uptime            20.33 s
  Heap allocation   733.5 KiB/s

COVERAGE
  Observed: 2026-12-20T07:02:30.885973545Z to 2026-12-20T07:02:36.888126371Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 unknown · RUN004 unknown.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN004: missing counter family.
  RUN004 series#1: missing counter series.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  Receiver accepted logs: missing metric family.
  Receiver accepted logs receiver#1 series#1: incomplete series observations.
  No compatible series: Exporter sent logs; Exporter in-flight requests (logs); Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:02:30.885700335Z",
    "through": "2026-12-20T07:02:36.888101151Z"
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
        "at": "2026-12-20T07:02:36.888101151Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T07:02:30.885700335Z",
        "through": "2026-12-20T07:02:36.888101151Z",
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
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [
        "missing_counter_family"
      ],
      "series": [
        {
          "label": "series#1",
          "outcome": "pass",
          "valid_intervals": 1,
          "evidence": {
            "from": "2026-12-20T07:02:33.887063734Z",
            "through": "2026-12-20T07:02:36.888101151Z",
            "delta": 0
          },
          "gaps": [
            "missing_counter_series"
          ]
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
              "from": "2026-12-20T07:02:33.887063734Z",
              "through": "2026-12-20T07:02:36.888101151Z",
              "value": 42.65191739193833
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "missing_metric_family"
        ]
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
              "at": "2026-12-20T07:02:36.888101151Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:02:33.887063734Z",
                "through": "2026-12-20T07:02:36.888101151Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:02:33.887063734Z",
                "through": "2026-12-20T07:02:36.888101151Z",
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
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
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
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_spans"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:02:33.887063734Z",
              "through": "2026-12-20T07:02:36.888101151Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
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
              "from": "2026-12-20T07:02:33.887063734Z",
              "through": "2026-12-20T07:02:36.888101151Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T07:02:30.885700335Z",
              "through": "2026-12-20T07:02:36.888101151Z",
              "value": 0.004998000120223898
            },
            "peak_sampled": {
              "from": "2026-12-20T07:02:30.885700335Z",
              "through": "2026-12-20T07:02:33.887063734Z",
              "value": 0.009995457434427986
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
              "at": "2026-12-20T07:02:36.888101151Z",
              "value": 232464384
            },
            "growth": {
              "from": "2026-12-20T07:02:30.885700335Z",
              "through": "2026-12-20T07:02:36.888101151Z",
              "value": 655360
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
              "at": "2026-12-20T07:02:36.888101151Z",
              "value": 39159560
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
              "from": "2026-12-20T07:02:33.887063734Z",
              "through": "2026-12-20T07:02:36.888101151Z",
              "value": 750940.3205818143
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
              "at": "2026-12-20T07:02:36.888101151Z",
              "value": 20.328982018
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
          "missing_metric_family",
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
          "missing_metric_family",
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

## Post-drain idle

- Harness ground truth: Loopback sink answered one batch HTTP 200 before capture, no further submissions or sink requests; same Collector instance marker. Drain does not require RSS to return to baseline.
- Requested 7s at 3s cadence with 1s timeout; JSON observed 6.002s first-to-last, 3 usable scrapes. Text reports its own window below.

### text stdout

```text
OTEL LENS / INSPECT    6.002s observed · 3 usable samples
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
  Traces (spans)     0            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               0 cores latest · 0 cores avg · 0 cores peak sampled
  RSS               228.1 MiB · 4 KiB change over 6.002s
  Go heap           46.37 MiB
  Uptime            36.02 s
  Heap allocation   149.3 KiB/s

COVERAGE
  Observed: 2026-12-20T07:02:46.579188835Z to 2026-12-20T07:02:52.580967542Z.
  Source: observed target info (0.166.0); release claim absent.
  Rules: RUN001 pass · RUN002 unknown · RUN003 unknown · RUN004 pass.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  No compatible series: Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:02:46.579015635Z",
    "through": "2026-12-20T07:02:52.580652252Z"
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
        "at": "2026-12-20T07:02:52.580652252Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T07:02:46.579015635Z",
        "through": "2026-12-20T07:02:52.580652252Z",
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
            "from": "2026-12-20T07:02:46.579015635Z",
            "through": "2026-12-20T07:02:49.580271153Z",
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
              "from": "2026-12-20T07:02:49.580271153Z",
              "through": "2026-12-20T07:02:52.580652252Z",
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
              "from": "2026-12-20T07:02:49.580271153Z",
              "through": "2026-12-20T07:02:52.580652252Z",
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
              "at": "2026-12-20T07:02:52.580652252Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:02:49.580271153Z",
                "through": "2026-12-20T07:02:52.580652252Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:02:49.580271153Z",
                "through": "2026-12-20T07:02:52.580652252Z",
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
              "at": "2026-12-20T07:02:52.580652252Z",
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
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_spans"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:02:49.580271153Z",
              "through": "2026-12-20T07:02:52.580652252Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": []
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
              "from": "2026-12-20T07:02:49.580271153Z",
              "through": "2026-12-20T07:02:52.580652252Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T07:02:46.579015635Z",
              "through": "2026-12-20T07:02:52.580652252Z",
              "value": 0
            },
            "peak_sampled": {
              "from": "2026-12-20T07:02:46.579015635Z",
              "through": "2026-12-20T07:02:49.580271153Z",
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
              "at": "2026-12-20T07:02:52.580652252Z",
              "value": 239144960
            },
            "growth": {
              "from": "2026-12-20T07:02:46.579015635Z",
              "through": "2026-12-20T07:02:52.580652252Z",
              "value": 4096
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
              "at": "2026-12-20T07:02:52.580652252Z",
              "value": 48622552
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
              "from": "2026-12-20T07:02:49.580271153Z",
              "through": "2026-12-20T07:02:52.580652252Z",
              "value": 152847.25002195462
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
              "at": "2026-12-20T07:02:52.580652252Z",
              "value": 36.020914038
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

## Contrib scrape gap and recovery

- Harness ground truth: Collector paused across slot 6s, resumed before 9s; unchanged target instance marker and advancing uptime.
- Requested 13s at 3s cadence with 1s timeout; JSON observed 12.002s first-to-last, 4 usable scrapes. Text reports its own window below.

### text stdout

```text
OTEL LENS / INSPECT    12.002s observed · 4 usable samples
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
  Traces (spans)     0            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               3.333 mCPU latest · 3.333 mCPU avg · 3.333 mCPU peak sampled
  RSS               228.1 MiB · 4 KiB change over 3s
  Go heap           49.2 MiB
  Uptime            49.11 s
  Heap allocation   160.5 KiB/s

COVERAGE
  Observed: 2026-12-20T07:02:53.666086598Z to 2026-12-20T07:03:05.668570258Z.
  Source: observed target info (0.166.0); release claim absent.
  Scrape gaps: scrape timeout: 1.
  Rules: RUN001 unknown · RUN002 unknown · RUN003 unknown · RUN004 pass.
  RUN001 target 1: discontinuous queue samples, insufficient window.
  RUN002: missing counter family.
  RUN003: missing counter family.
  RUN004 series#1: discontinuous counter samples.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  Receiver accepted logs: discontinuous scrape slots.
  Exporter sent logs: discontinuous scrape slots.
  Exporter queue (logs): discontinuous scrape slots.
  Exporter in-flight requests (logs): discontinuous scrape slots.
  Receiver accepted metric points: discontinuous scrape slots.
  Exporter sent metric points: discontinuous scrape slots.
  Exporter queue (metrics): discontinuous scrape slots.
  Receiver accepted spans: discontinuous scrape slots.
  Exporter sent spans: discontinuous scrape slots.
  Exporter queue (traces): discontinuous scrape slots.
  Process CPU: discontinuous scrape slots.
  Process RSS: discontinuous scrape slots.
  Go heap allocated: discontinuous scrape slots.
  Go heap allocation rate: discontinuous scrape slots.
  Process uptime: discontinuous scrape slots.
  Exporter in-flight requests (metrics): discontinuous scrape slots.
  Exporter in-flight requests (traces): discontinuous scrape slots.
  No compatible series: Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:02:53.665988118Z",
    "through": "2026-12-20T07:03:05.668111888Z"
  },
  "coverage": {
    "usable_samples": 4,
    "collection_gaps": {
      "scrape_timeout": 1
    },
    "unknown_targets": 1,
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
    "outcome": "unknown",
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
      "outcome": "unknown",
      "valid_observations": 4,
      "latest": {
        "at": "2026-12-20T07:03:05.668111888Z",
        "size": 0,
        "capacity": 4
      },
      "gaps": [
        "discontinuous_queue_samples",
        "insufficient_window"
      ]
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
            "from": "2026-12-20T07:02:53.665988118Z",
            "through": "2026-12-20T07:02:56.667260176Z",
            "delta": 0
          },
          "gaps": [
            "discontinuous_counter_samples"
          ]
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
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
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
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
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
              "at": "2026-12-20T07:03:05.668111888Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:03:02.668089579Z",
                "through": "2026-12-20T07:03:05.668111888Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:03:02.668089579Z",
                "through": "2026-12-20T07:03:05.668111888Z",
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
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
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
              "at": "2026-12-20T07:03:05.668111888Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
      },
      {
        "kind": "receiver_accepted_metric_points",
        "scope": "component",
        "role": "receiver",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection",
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
          "discontinuous_scrape_slots",
          "incomplete_collection",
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
          "discontinuous_scrape_slots",
          "incomplete_collection",
          "no_compatible_series"
        ]
      },
      {
        "kind": "receiver_accepted_spans",
        "scope": "component",
        "role": "receiver",
        "signal": "traces",
        "unit": "spans/s",
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_spans"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 0
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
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
          "discontinuous_scrape_slots",
          "incomplete_collection",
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
          "discontinuous_scrape_slots",
          "incomplete_collection",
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
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 0.0033333085568508147
            },
            "average": {
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 0.0033333085457398688
            },
            "peak_sampled": {
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 0.0033333085568508147
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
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
              "at": "2026-12-20T07:03:05.668111888Z",
              "value": 239226880
            },
            "growth": {
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 4096
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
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
              "at": "2026-12-20T07:03:05.668111888Z",
              "value": 51587248
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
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
              "from": "2026-12-20T07:03:02.668089579Z",
              "through": "2026-12-20T07:03:05.668111888Z",
              "value": 164382.77814281007
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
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
              "at": "2026-12-20T07:03:05.668111888Z",
              "value": 49.107661964
            },
            "gaps": []
          }
        ],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection"
        ]
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "discontinuous_scrape_slots",
          "incomplete_collection",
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
          "discontinuous_scrape_slots",
          "incomplete_collection",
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

- Docker pause/resume commands bracketed by `2026-12-20T07:02:57.497739503Z` and `2026-12-20T07:03:01.052676162Z` UTC; start time unchanged.

## Contrib restart and recovery

- Harness ground truth: Restart of actual Collector between slots 3s and 6s; target instance marker changed, values withheld.
- Requested 10s at 3s cadence with 1s timeout; JSON observed 9.000s first-to-last, 4 usable scrapes. Text reports its own window below.

### text stdout

```text
OTEL LENS / INSPECT    9s observed · 4 usable samples
No findings in sampled evidence; this is not a health assessment.

EXPORTERS
  Component / series    Signal    Queue       Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      0% (0/4)*   0             —               —
  exporter#2 series#2   logs      0% (0/4)    0             —               —
  —                     metrics   —           —             —               —
  —                     traces    —           —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    exporter#1 series#1 [logs]: 0 requests*
    metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     0*           0*
  Metrics (points)   —            —
  Traces (spans)     0*           —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU series#1               3.332 mCPU* latest · 3.332 mCPU avg · 3.332 mCPU peak sampled
  CPU series#2               0 cores latest · 0 cores avg · 0 cores peak sampled
  RSS series#1               228.2 MiB* · 12 KiB change over 3.001s
  RSS series#2               201.2 MiB · 292 KiB change over 2.999s
  Go heap series#1           50.58 MiB*
  Go heap series#2           25.48 MiB
  Uptime series#1            52.71 s*
  Uptime series#2            4.95 s
  Heap allocation series#1   472.7 KiB/s*
  Heap allocation series#2   54.92 KiB/s

COVERAGE
  Observed: 2026-12-20T07:03:06.266167122Z to 2026-12-20T07:03:15.266062559Z.
  Source: conflicting instances; release claim absent.
  Rules: RUN001 unknown · RUN002 unknown · RUN003 unknown · RUN004 unknown.
  RUN001: mapping conflicting.
  RUN002: mapping conflicting.
  RUN003: mapping conflicting.
  RUN004: mapping conflicting.
  RUN002 [metrics]: unknown (mapping conflicting).
  RUN003 [metrics]: unknown (mapping conflicting).
  RUN002 [traces]: unknown (mapping conflicting).
  RUN003 [traces]: unknown (mapping conflicting).
  Receiver accepted logs: missing metric family, source identity changed.
  Receiver accepted logs receiver#1 series#1: incomplete series observations.
  Receiver accepted logs receiver#1 series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Exporter sent logs: missing metric family, source identity changed.
  Exporter sent logs exporter#1 series#1: incomplete series observations.
  Exporter sent logs exporter#1 series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Exporter queue (logs): source identity changed.
  Exporter queue (logs) exporter#1 series#1: incomplete series observations.
  Exporter queue (logs) exporter#1 series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Exporter queue (logs) exporter#2 series#2: incomplete series observations.
  Exporter in-flight requests (logs): missing metric family, source identity changed.
  Exporter in-flight requests (logs) exporter#1 series#1: incomplete series observations.
  Exporter in-flight requests (logs) exporter#1 series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Receiver accepted metric points: source identity changed.
  Exporter sent metric points: source identity changed.
  Exporter queue (metrics): source identity changed.
  Receiver accepted spans: missing metric family, source identity changed.
  Receiver accepted spans receiver#1 series#1: incomplete series observations.
  Receiver accepted spans receiver#1 series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Exporter sent spans: source identity changed.
  Exporter queue (traces): source identity changed.
  Process CPU: source identity changed.
  Process CPU series#1: incomplete series observations.
  Process CPU series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Process CPU series#2: incomplete series observations.
  Process RSS: source identity changed.
  Process RSS series#1: incomplete series observations.
  Process RSS series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Process RSS series#2: incomplete series observations.
  Go heap allocated: source identity changed.
  Go heap allocated series#1: incomplete series observations.
  Go heap allocated series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Go heap allocated series#2: incomplete series observations.
  Go heap allocation rate: source identity changed.
  Go heap allocation rate series#1: incomplete series observations.
  Go heap allocation rate series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Go heap allocation rate series#2: incomplete series observations.
  Process uptime: source identity changed.
  Process uptime series#1: incomplete series observations.
  Process uptime series#1: last usable evidence ended at 2026-12-20T07:03:09.26709387Z.
  Process uptime series#2: incomplete series observations.
  Exporter in-flight requests (metrics): source identity changed.
  Exporter in-flight requests (traces): source identity changed.
  No compatible series: Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  * Older evidence; newer compatible measurements were unavailable.
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:03:06.265904682Z",
    "through": "2026-12-20T07:03:15.265756529Z"
  },
  "coverage": {
    "usable_samples": 4,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": [
      "mapping_conflicting"
    ]
  },
  "version_provenance": {
    "metadata": "conflicting_instances",
    "claim": "absent"
  },
  "rule": {
    "id": "RUN001",
    "outcome": "unknown",
    "threshold_percent": 80,
    "minimum_window_seconds": 5,
    "size_metric": "otelcol_exporter_queue_size",
    "capacity_metric": "otelcol_exporter_queue_capacity",
    "units": "queue_units"
  },
  "exporters": [],
  "counter_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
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
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          }
        ],
        "gaps": [
          "missing_metric_family",
          "source_identity_changed"
        ]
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
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          }
        ],
        "gaps": [
          "missing_metric_family",
          "source_identity_changed"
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
              "at": "2026-12-20T07:03:09.26645329Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:03:06.265904682Z",
                "through": "2026-12-20T07:03:09.26645329Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:03:06.265904682Z",
                "through": "2026-12-20T07:03:09.26645329Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_queue_size",
              "otelcol_exporter_queue_capacity"
            ],
            "state": "observed",
            "queue": {
              "at": "2026-12-20T07:03:15.265756529Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:03:12.266867224Z",
                "through": "2026-12-20T07:03:15.265756529Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:03:12.266867224Z",
                "through": "2026-12-20T07:03:15.265756529Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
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
              "at": "2026-12-20T07:03:09.26645329Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          }
        ],
        "gaps": [
          "missing_metric_family",
          "source_identity_changed"
        ]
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
          "no_compatible_series",
          "source_identity_changed"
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
          "no_compatible_series",
          "source_identity_changed"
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
          "no_compatible_series",
          "source_identity_changed"
        ]
      },
      {
        "kind": "receiver_accepted_spans",
        "scope": "component",
        "role": "receiver",
        "signal": "traces",
        "unit": "spans/s",
        "series": [
          {
            "series": "series#1",
            "component": "receiver#1",
            "metrics": [
              "otelcol_receiver_accepted_spans"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          }
        ],
        "gaps": [
          "missing_metric_family",
          "source_identity_changed"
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
          "no_compatible_series",
          "source_identity_changed"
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
          "no_compatible_series",
          "source_identity_changed"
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
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 0.0033327238692321065
            },
            "average": {
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 0.0033327238803391545
            },
            "peak_sampled": {
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 0.0033327238692321065
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "metrics": [
              "otelcol_process_cpu_seconds"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:03:12.266867224Z",
              "through": "2026-12-20T07:03:15.265756529Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T07:03:12.266867224Z",
              "through": "2026-12-20T07:03:15.265756529Z",
              "value": 0
            },
            "peak_sampled": {
              "from": "2026-12-20T07:03:12.266867224Z",
              "through": "2026-12-20T07:03:15.265756529Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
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
              "at": "2026-12-20T07:03:09.26645329Z",
              "value": 239226880
            },
            "growth": {
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "metrics": [
              "otelcol_process_memory_rss"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T07:03:15.265756529Z",
              "value": 210931712
            },
            "growth": {
              "from": "2026-12-20T07:03:12.266867224Z",
              "through": "2026-12-20T07:03:15.265756529Z",
              "value": 286720
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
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
              "at": "2026-12-20T07:03:09.26645329Z",
              "value": 53039736
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "metrics": [
              "otelcol_process_runtime_heap_alloc_bytes"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T07:03:15.265756529Z",
              "value": 26716144
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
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
              "from": "2026-12-20T07:03:06.265904682Z",
              "through": "2026-12-20T07:03:09.26645329Z",
              "value": 484074.1427373199
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "metrics": [
              "otelcol_process_runtime_total_alloc_bytes"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:03:12.266867224Z",
              "through": "2026-12-20T07:03:15.265756529Z",
              "value": 56239.488493689125
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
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
              "at": "2026-12-20T07:03:09.26645329Z",
              "value": 52.706615077
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "metrics": [
              "otelcol_process_uptime"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T07:03:15.265756529Z",
              "value": 4.949426814
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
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
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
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
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    }
  ]
}
```

- Docker restart command bracketed by `2026-12-20T07:03:10.085464285Z` and `2026-12-20T07:03:10.231551370Z` UTC; start time changed.

## SigNoz restart and recovery

- Harness ground truth: Restart of actual Collector between slots 3s and 6s; target instance marker changed, values withheld.
- Requested 10s at 3s cadence with 1s timeout; JSON observed 9.001s first-to-last, 4 usable scrapes. Text reports its own window below.

### text stdout

```text
OTEL LENS / INSPECT    9.002s observed · 4 usable samples
No findings in sampled evidence; this is not a health assessment.

EXPORTERS
  Component / series   Signal    Queue   Net units/s   Enqueue fail¹   Send fail¹
  —                    logs      —       —             —               —
  —                    metrics   —       —             —               —
  —                    traces    —       —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    logs, metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     —            —
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU series#1      0 cores* latest · 0 cores avg · 0 cores peak sampled
  CPU series#2      0 cores latest · 0 cores avg · 0 cores peak sampled
  RSS series#1      157.2 MiB* · 160 KiB change over 3.002s
  RSS series#2      156.8 MiB · 212 KiB change over 3s
  Go heap           —
  Uptime            —
  Heap allocation   —

COVERAGE
  Observed: 2026-12-20T07:03:16.078987873Z to 2026-12-20T07:03:25.0806623Z.
  Source: conflicting instances; release claim absent.
  Rules: RUN001 unknown · RUN002 unknown · RUN003 unknown · RUN004 unknown.
  RUN001: mapping conflicting.
  RUN002: mapping conflicting.
  RUN003: mapping conflicting.
  RUN004: mapping conflicting.
  RUN002 [metrics]: unknown (mapping conflicting).
  RUN003 [metrics]: unknown (mapping conflicting).
  RUN002 [traces]: unknown (mapping conflicting).
  RUN003 [traces]: unknown (mapping conflicting).
  Receiver accepted logs: source identity changed.
  Exporter sent logs: source identity changed.
  Exporter queue (logs): source identity changed.
  Exporter in-flight requests (logs): source identity changed.
  Receiver accepted metric points: source identity changed.
  Exporter sent metric points: source identity changed.
  Exporter queue (metrics): source identity changed.
  Receiver accepted spans: source identity changed.
  Exporter sent spans: source identity changed.
  Exporter queue (traces): source identity changed.
  Process CPU: source identity changed.
  Process CPU series#1: incomplete series observations.
  Process CPU series#1: last usable evidence ended at 2026-12-20T07:03:19.080813971Z.
  Process CPU series#2: incomplete series observations.
  Process RSS: source identity changed.
  Process RSS series#1: incomplete series observations.
  Process RSS series#1: last usable evidence ended at 2026-12-20T07:03:19.080813971Z.
  Process RSS series#2: incomplete series observations.
  Go heap allocated: source identity changed, unsupported or unattributed series.
  Go heap allocation rate: source identity changed, unsupported or unattributed series.
  Process uptime: source identity changed, unsupported or unattributed series.
  Exporter in-flight requests (metrics): source identity changed.
  Exporter in-flight requests (traces): source identity changed.
  No compatible series: Receiver accepted logs; Exporter sent logs; Exporter queue (logs); Exporter in-flight requests (logs); Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Go heap allocated; Go heap allocation rate; Process uptime; Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  * Older evidence; newer compatible measurements were unavailable.
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:03:16.078433593Z",
    "through": "2026-12-20T07:03:25.07972197Z"
  },
  "coverage": {
    "usable_samples": 4,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": [
      "mapping_conflicting"
    ]
  },
  "version_provenance": {
    "metadata": "conflicting_instances",
    "claim": "absent"
  },
  "rule": {
    "id": "RUN001",
    "outcome": "unknown",
    "threshold_percent": 80,
    "minimum_window_seconds": 5,
    "size_metric": "otelcol_exporter_queue_size",
    "capacity_metric": "otelcol_exporter_queue_capacity",
    "units": "queue_units"
  },
  "exporters": [],
  "counter_rules": [
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "units": "log_records",
      "scope": "exporter",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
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
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
        ]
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
          "no_compatible_series",
          "source_identity_changed"
        ]
      },
      {
        "kind": "exporter_queue",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "queue_units",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
        ]
      },
      {
        "kind": "exporter_in_flight",
        "scope": "component",
        "role": "exporter",
        "signal": "logs",
        "unit": "requests",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
        ]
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
          "no_compatible_series",
          "source_identity_changed"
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
          "no_compatible_series",
          "source_identity_changed"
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
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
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
          "no_compatible_series",
          "source_identity_changed"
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
          "no_compatible_series",
          "source_identity_changed"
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
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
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
              "from": "2026-12-20T07:03:16.078433593Z",
              "through": "2026-12-20T07:03:19.080252611Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T07:03:16.078433593Z",
              "through": "2026-12-20T07:03:19.080252611Z",
              "value": 0
            },
            "peak_sampled": {
              "from": "2026-12-20T07:03:16.078433593Z",
              "through": "2026-12-20T07:03:19.080252611Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "metrics": [
              "otelcol_process_cpu_seconds"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T07:03:22.080833699Z",
              "through": "2026-12-20T07:03:25.07972197Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T07:03:22.080833699Z",
              "through": "2026-12-20T07:03:25.07972197Z",
              "value": 0
            },
            "peak_sampled": {
              "from": "2026-12-20T07:03:22.080833699Z",
              "through": "2026-12-20T07:03:25.07972197Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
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
              "at": "2026-12-20T07:03:19.080252611Z",
              "value": 164724736
            },
            "growth": {
              "from": "2026-12-20T07:03:16.078433593Z",
              "through": "2026-12-20T07:03:19.080252611Z",
              "value": 155648
            },
            "gaps": [
              "incomplete_series_observations",
              "newer_evidence_unavailable"
            ]
          },
          {
            "series": "series#2",
            "metrics": [
              "otelcol_process_memory_rss"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T07:03:25.07972197Z",
              "value": 164380672
            },
            "growth": {
              "from": "2026-12-20T07:03:22.080833699Z",
              "through": "2026-12-20T07:03:25.07972197Z",
              "value": 192512
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          }
        ],
        "gaps": [
          "source_identity_changed"
        ]
      },
      {
        "kind": "process_heap_alloc",
        "scope": "instance",
        "unit": "bytes",
        "series": [],
        "gaps": [
          "no_compatible_series",
          "source_identity_changed",
          "unsupported_or_unattributed_series"
        ]
      },
      {
        "kind": "process_heap_allocation_rate",
        "scope": "instance",
        "unit": "bytes/s",
        "series": [],
        "gaps": [
          "no_compatible_series",
          "source_identity_changed",
          "unsupported_or_unattributed_series"
        ]
      },
      {
        "kind": "process_uptime",
        "scope": "instance",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "no_compatible_series",
          "source_identity_changed",
          "unsupported_or_unattributed_series"
        ]
      },
      {
        "kind": "exporter_in_flight_metrics",
        "scope": "component",
        "role": "exporter",
        "signal": "metrics",
        "unit": "requests",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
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
          "missing_metric_family",
          "no_compatible_series",
          "source_identity_changed"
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
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "units": "metric_points",
      "scope": "exporter",
      "signal": "metrics",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN002",
      "title": "Exporter enqueue failures",
      "outcome": "unknown",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    },
    {
      "id": "RUN003",
      "title": "Exporter send failures",
      "outcome": "unknown",
      "units": "spans",
      "scope": "exporter",
      "signal": "traces",
      "gaps": [
        "mapping_conflicting"
      ],
      "series": []
    }
  ]
}
```

- Docker restart command bracketed by `2026-12-20T07:03:19.916652931Z` and `2026-12-20T07:03:20.061029364Z` UTC; start time changed.

## Synthetic counter reset and recovery

- Harness ground truth: No Collector behind these scrapes. Slots 0/3/6/9s: same fixture marker and uptime 10/13/16/19s; CPU 50/50.3/1/1.6 CPU-s, allocated bytes 10000/10000/500/1400, accepted logs 90/90/2/6, enqueue failures 100/100/3/5. Queue 1/4 throughout; independent RSS 1000/1000/1100/1100 bytes.
- Requested 10s at 3s cadence with 1s timeout; JSON observed 9.002s first-to-last, 4 usable scrapes. Text reports its own window below.

### text stdout

```text
OTEL LENS / INSPECT    9.002s observed · 4 usable samples
1 finding requires attention

FINDINGS
  RUN002  Exporter enqueue failures (exporter scope; rule-local series#1)
    2 log records failed to enqueue; 2026-12-20T07:03:31.757133992Z to 2026-12-20T07:03:34.757928034Z.
    Next: Check exporter queue pressure, downstream responsiveness, and enqueue errors.

EXPORTERS
  Component / series    Signal    Queue       Net units/s   Enqueue fail¹   Send fail¹
  exporter#1 series#1   logs      25% (1/4)   0             2               —
  —                     metrics   —           —             —               —
  —                     traces    —           —             —               —
  ¹ Log-record deltas over the same queue interval; not summed or evidence of final delivery.
  In flight (separate gauge; includes retry backoff):
    logs, metrics, traces: —

THROUGHPUT
  Signal             Accepted/s   Sent/s
  Logs (records)     1.33298      —
  Metrics (points)   —            —
  Traces (spans)     —            —
  Rates use independent scrape intervals; accepted and sent are not paired.

PROCESS (instance scope)
  CPU               199.9 mCPU latest · 199.9 mCPU avg · 199.9 mCPU peak sampled
  RSS               1.074 KiB · 100 B change over 9.002s
  Go heap           550 B
  Uptime            19 s
  Heap allocation   299.9 B/s

COVERAGE
  Observed: 2026-12-20T07:03:25.756394335Z to 2026-12-20T07:03:34.757928034Z.
  Source: observed target info; release claim absent.
  Rules: RUN001 pass · RUN002 finding · RUN003 unknown · RUN004 unknown.
  RUN002 series#1: counter reset.
  RUN003: missing counter family.
  RUN004: missing counter family.
  RUN002 [metrics]: unknown (missing counter family).
  RUN003 [metrics]: unknown (missing counter family).
  RUN002 [traces]: unknown (missing counter family).
  RUN003 [traces]: unknown (missing counter family).
  Receiver accepted logs receiver#1 series#1: counter reset.
  Process CPU series#1: counter reset.
  Go heap allocation rate series#1: counter reset.
  No compatible series: Exporter sent logs; Exporter in-flight requests (logs); Receiver accepted metric points; Exporter sent metric points; Exporter queue (metrics); Receiver accepted spans; Exporter sent spans; Exporter queue (traces); Exporter in-flight requests (metrics); Exporter in-flight requests (traces).
  — means unavailable, not zero. Queue sizer and resource limits/headroom are unknown.
  Processor operation and pipeline identity unverified. Direct stage latency and request/batch/wire size not measured.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T07:03:25.756416085Z",
    "through": "2026-12-20T07:03:34.757962004Z"
  },
  "coverage": {
    "usable_samples": 4,
    "collection_gaps": {},
    "unknown_targets": 0,
    "rule_gaps": []
  },
  "version_provenance": {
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
      "valid_observations": 4,
      "latest": {
        "at": "2026-12-20T07:03:34.757962004Z",
        "size": 1,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T07:03:25.756416085Z",
        "through": "2026-12-20T07:03:31.757309782Z",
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
            "from": "2026-12-20T07:03:31.757309782Z",
            "through": "2026-12-20T07:03:34.757962004Z",
            "delta": 2
          },
          "gaps": [
            "counter_reset"
          ]
        }
      ]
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
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_log_records",
      "units": "log_records",
      "scope": "receiver",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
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
              "from": "2026-12-20T07:03:31.757309782Z",
              "through": "2026-12-20T07:03:34.757962004Z",
              "value": 1.3330435198964554
            },
            "gaps": [
              "counter_reset"
            ]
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
              "at": "2026-12-20T07:03:34.757962004Z",
              "size": 1,
              "capacity": 4,
              "occupancy_percent": 25,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T07:03:31.757309782Z",
                "through": "2026-12-20T07:03:34.757962004Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T07:03:31.757309782Z",
                "through": "2026-12-20T07:03:34.757962004Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": {
                  "from": "2026-12-20T07:03:31.757309782Z",
                  "through": "2026-12-20T07:03:34.757962004Z",
                  "delta": 2
                },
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
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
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
              "from": "2026-12-20T07:03:31.757309782Z",
              "through": "2026-12-20T07:03:34.757962004Z",
              "value": 0.19995652798446834
            },
            "average": {
              "from": "2026-12-20T07:03:31.757309782Z",
              "through": "2026-12-20T07:03:34.757962004Z",
              "value": 0.19995652798446834
            },
            "peak_sampled": {
              "from": "2026-12-20T07:03:31.757309782Z",
              "through": "2026-12-20T07:03:34.757962004Z",
              "value": 0.19995652798446834
            },
            "gaps": [
              "counter_reset"
            ]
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
              "at": "2026-12-20T07:03:34.757962004Z",
              "value": 1100
            },
            "growth": {
              "from": "2026-12-20T07:03:25.756416085Z",
              "through": "2026-12-20T07:03:34.757962004Z",
              "value": 100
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
              "at": "2026-12-20T07:03:34.757962004Z",
              "value": 550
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
              "from": "2026-12-20T07:03:31.757309782Z",
              "through": "2026-12-20T07:03:34.757962004Z",
              "value": 299.93479197670246
            },
            "gaps": [
              "counter_reset"
            ]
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
              "at": "2026-12-20T07:03:34.757962004Z",
              "value": 19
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
          "missing_metric_family",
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
          "missing_metric_family",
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
