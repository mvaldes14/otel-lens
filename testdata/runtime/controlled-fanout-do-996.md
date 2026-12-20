# DO-996: Intermittent fan-out — CLI evidence

- Collector: `docker.io/otel/opentelemetry-collector-contrib@sha256:3a457b435f530121ad979771bc23d11f7ddd2cc7be219d27db0e6c3751750118` (`otelcol-contrib version 0.166.0`, Linux amd64).
- Sink, traffic driver and CLI runner: `docker.io/library/python@sha256:8f4d8ec8d5b2dfa4e337d6d8daf296a1f71203635ba2a1986873e3f617ec8391` (Linux amd64).
- CLI: Go `go1.27.5`; clean build revision `e185de1a58d104d76f24df7b27463a37d05829a0`.
- Setup, interpretation and reproduction: [controlled validation index](controlled-validation.md#do-996--intermittent-fan-out-and-multi-exporter-independence).
- Two OTLP/HTTP exporters receive the same receiver input, with independent bounded queues (four requests for A, five for B). No pipeline config is passed to `inspect`.
- Default text and JSON blocks are complete stdout from independent concurrent invocations, each `--duration 7s --timeout 2s`, interval noted per case. The degraded case adds one text-only `--show-component-names` invocation with synthetic IDs. No raw scrape bodies retained.

## idle

- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {}.
- Requested: 7s at 3s cadence, 2s timeout; observed JSON interval 6.000s, 3 usable samples.

### text stdout

```text
OTEL LENS / INSPECT    6.001s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

MEASURED OBSERVATIONS

Exporter queues
  exporter#1 series#1 [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 [logs]: 0% (0/5); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  Queue units do not identify the configured sizer.

Process (instance scope)
  CPU: 3.334 mCPU latest; 1.667 mCPU average; 3.334 mCPU sampled interval peak
  RSS: 203.3 MiB; +352 KiB net change over 6.001s; 203.3 MiB sampled peak
  Go heap: 25.93 MiB
  Heap allocation: 47.11 KiB/s · over 3s
  Uptime: 6.445 s

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (logs, metrics, traces); exporter send failures (logs, metrics, traces);
    receiver refusals (logs, metrics, traces).
  Throughput unknown (missing metric family): accepted (logs, metrics, traces);
    sent (logs, metrics, traces).
  In-flight requests unknown (missing metric family): logs, metrics, traces.
  Exporter queues unknown (no compatible series): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T19:22:02.461994206Z",
    "through": "2026-12-20T19:22:08.461911276Z"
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
        "at": "2026-12-20T19:22:08.461911276Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:02.461994206Z",
        "through": "2026-12-20T19:22:08.461911276Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    },
    {
      "label": "exporter#2",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T19:22:08.461911276Z",
        "size": 0,
        "capacity": 5
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:02.461994206Z",
        "through": "2026-12-20T19:22:08.461911276Z",
        "observations": 3,
        "capacity": 5,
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
              "at": "2026-12-20T19:22:08.461911276Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:05.461995111Z",
                "through": "2026-12-20T19:22:08.461911276Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:05.461995111Z",
                "through": "2026-12-20T19:22:08.461911276Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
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
              "at": "2026-12-20T19:22:08.461911276Z",
              "size": 0,
              "capacity": 5,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:05.461995111Z",
                "through": "2026-12-20T19:22:08.461911276Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:05.461995111Z",
                "through": "2026-12-20T19:22:08.461911276Z",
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
              "from": "2026-12-20T19:22:05.461995111Z",
              "through": "2026-12-20T19:22:08.461911276Z",
              "value": 0.0033334264859364855
            },
            "average": {
              "from": "2026-12-20T19:22:02.461994206Z",
              "through": "2026-12-20T19:22:08.461911276Z",
              "value": 0.0033333794061923576
            },
            "peak_sampled": {
              "from": "2026-12-20T19:22:05.461995111Z",
              "through": "2026-12-20T19:22:08.461911276Z",
              "value": 0.0033334264859364855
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
              "at": "2026-12-20T19:22:08.461911276Z",
              "value": 213172224
            },
            "growth": {
              "from": "2026-12-20T19:22:02.461994206Z",
              "through": "2026-12-20T19:22:08.461911276Z",
              "value": 364544
            },
            "rss_peak_sampled": {
              "from": "2026-12-20T19:22:02.461994206Z",
              "through": "2026-12-20T19:22:08.461911276Z",
              "value": 213172224,
              "at": "2026-12-20T19:22:08.461911276Z"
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
              "at": "2026-12-20T19:22:08.461911276Z",
              "value": 27186296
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
              "from": "2026-12-20T19:22:05.461995111Z",
              "through": "2026-12-20T19:22:08.461911276Z",
              "value": 48233.34788090653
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
              "at": "2026-12-20T19:22:08.461911276Z",
              "value": 6.44412721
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
    ],
    "processor_item_rates": [
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      }
    ],
    "processor_duration": [
      {
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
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
  ],
  "receiver_refusal_rules": [
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_metric_points",
      "units": "metric_points",
      "scope": "receiver",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_spans",
      "units": "spans",
      "scope": "receiver",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## sustained

- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {'receiver_200': 120, 'sink_a_200': 120, 'sink_b_200': 119}.
- Requested: 7s at 3s cadence, 2s timeout; observed JSON interval 6.001s, 3 usable samples.

### text stdout

```text
OTEL LENS / INSPECT    6s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

MEASURED OBSERVATIONS

Exporter queues
  exporter#1 series#1 [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 [logs]: 0% (0/5); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  Queue units do not identify the configured sizer.

In-flight requests
  exporter#1 series#1 [logs]: 0 requests
  exporter#2 series#2 [logs]: 0 requests
  Separate gauge; includes retry backoff.

Throughput
  logs accepted (receiver#1 series#1): 19.6652 log records/s · over 3s
  logs sent: 2 measured series (0 with zero rate); see --verbose
  Rates are independent; accepted and sent are not paired.

Process (instance scope)
  CPU: 43.33 mCPU latest; 45 mCPU average; 46.67 mCPU sampled interval peak
  RSS: 241.8 MiB; +35.95 MiB net change over 6s; 241.8 MiB sampled peak
  Go heap: 35.77 MiB
  Heap allocation: 23.49 MiB/s · over 3s
  Uptime: 6.449 s

  Zero counter change (some series): receiver refusals (logs).

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (logs, metrics, traces); exporter send failures (logs, metrics, traces);
    receiver refusals (metrics, traces).
  Throughput unknown (missing metric family): accepted (metrics, traces); sent
    (metrics, traces).
  Exporter queues unknown (no compatible series): metrics, traces.
  In-flight requests unknown (no compatible series): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T19:22:10.302506045Z",
    "through": "2026-12-20T19:22:16.303365575Z"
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
        "at": "2026-12-20T19:22:16.303365575Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:10.302506045Z",
        "through": "2026-12-20T19:22:16.303365575Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 1
      },
      "gaps": []
    },
    {
      "label": "exporter#2",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T19:22:16.303365575Z",
        "size": 0,
        "capacity": 5
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:10.302506045Z",
        "through": "2026-12-20T19:22:16.303365575Z",
        "observations": 3,
        "capacity": 5,
        "min_size": 0,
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
            "from": "2026-12-20T19:22:10.302506045Z",
            "through": "2026-12-20T19:22:13.30322774Z",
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
              "from": "2026-12-20T19:22:13.30322774Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 19.665763123179975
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
              "from": "2026-12-20T19:22:13.30322774Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 19.665763123179975
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:13.30322774Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 19.665763123179975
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
              "at": "2026-12-20T19:22:16.303365575Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:13.30322774Z",
                "through": "2026-12-20T19:22:16.303365575Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:13.30322774Z",
                "through": "2026-12-20T19:22:16.303365575Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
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
              "at": "2026-12-20T19:22:16.303365575Z",
              "size": 0,
              "capacity": 5,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:13.30322774Z",
                "through": "2026-12-20T19:22:16.303365575Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:13.30322774Z",
                "through": "2026-12-20T19:22:16.303365575Z",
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
              "at": "2026-12-20T19:22:16.303365575Z",
              "value": 0
            },
            "gaps": []
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T19:22:16.303365575Z",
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
              "from": "2026-12-20T19:22:13.30322774Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 0.04333134247480333
            },
            "average": {
              "from": "2026-12-20T19:22:10.302506045Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 0.04665998239088926
            },
            "peak_sampled": {
              "from": "2026-12-20T19:22:10.302506045Z",
              "through": "2026-12-20T19:22:13.30322774Z",
              "value": 0.04998797480946653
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
              "at": "2026-12-20T19:22:16.303365575Z",
              "value": 253534208
            },
            "growth": {
              "from": "2026-12-20T19:22:10.302506045Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 37806080
            },
            "rss_peak_sampled": {
              "from": "2026-12-20T19:22:10.302506045Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 253534208,
              "at": "2026-12-20T19:22:16.303365575Z"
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
              "at": "2026-12-20T19:22:16.303365575Z",
              "value": 37505728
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
              "from": "2026-12-20T19:22:13.30322774Z",
              "through": "2026-12-20T19:22:16.303365575Z",
              "value": 24633740.202806383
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
              "at": "2026-12-20T19:22:16.303365575Z",
              "value": 6.44724001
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
    ],
    "processor_item_rates": [
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      }
    ],
    "processor_duration": [
      {
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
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
  ],
  "receiver_refusal_rules": [
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_metric_points",
      "units": "metric_points",
      "scope": "receiver",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_spans",
      "units": "spans",
      "scope": "receiver",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## burst-fast

- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {'receiver_200': 42, 'sink_a_200': 41, 'sink_b_200': 40}.
- Requested: 7s at 1s cadence, 2s timeout; observed JSON interval 6.001s, 7 usable samples.
- Harness sent an early burst (1–2s) and a late burst (5–7s); each CLI format scrapes independently. The report exposes the latest interval rate, not a spike history.

### text stdout

```text
OTEL LENS / INSPECT    6.001s observed · 7 usable samples
No findings in sampled evidence; this is not a health assessment.

MEASURED OBSERVATIONS

Exporter queues
  exporter#1 series#1 [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 [logs]: 0% (0/5); net -1.00101 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  Queue units do not identify the configured sizer.

In-flight requests
  exporter#1 series#1 [logs]: 0 requests
  exporter#2 series#2 [logs]: 0 requests
  Separate gauge; includes retry backoff.

Throughput
  logs accepted (receiver#1 series#1): 57.0575 log records/s · over 999ms
  logs sent: 2 measured series (0 with zero rate); see --verbose
  Rates are independent; accepted and sent are not paired.

Process (instance scope)
  CPU: 50.05 mCPU latest; 20 mCPU average; 59.85 mCPU sampled interval peak
  RSS: 220.8 MiB; +17.7 MiB net change over 6.001s; 220.8 MiB sampled peak
  Go heap: 42.16 MiB
  Heap allocation: 26.39 MiB/s · over 999ms
  Uptime: 6.441 s

  Zero counter change (some series): receiver refusals (logs).

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (logs, metrics, traces); exporter send failures (logs, metrics, traces);
    receiver refusals (logs, metrics, traces).
  Counter checks unknown (missing counter series): receiver refusals (logs).
  Throughput partial (missing metric family): accepted (logs); sent (logs).
  Throughput partial (incomplete series observations): accepted (logs); sent
    (logs).
  In-flight requests partial (missing metric family): logs.
  In-flight requests partial (incomplete series observations): logs.
  Throughput unknown (missing metric family): accepted (metrics, traces); sent
    (metrics, traces).
  Exporter queues unknown (no compatible series): metrics, traces.
  In-flight requests unknown (missing metric family): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T19:22:17.180589545Z",
    "through": "2026-12-20T19:22:23.181775099Z"
  },
  "coverage": {
    "usable_samples": 7,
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
      "valid_observations": 7,
      "latest": {
        "at": "2026-12-20T19:22:23.181775099Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:17.180589545Z",
        "through": "2026-12-20T19:22:22.182572052Z",
        "observations": 6,
        "capacity": 4,
        "min_size": 0,
        "max_size": 1
      },
      "gaps": []
    },
    {
      "label": "exporter#2",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 7,
      "latest": {
        "at": "2026-12-20T19:22:23.181775099Z",
        "size": 0,
        "capacity": 5
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:17.180589545Z",
        "through": "2026-12-20T19:22:22.182572052Z",
        "observations": 6,
        "capacity": 5,
        "min_size": 0,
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
          "valid_intervals": 4,
          "evidence": {
            "from": "2026-12-20T19:22:19.181820613Z",
            "through": "2026-12-20T19:22:20.182171479Z",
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
              "from": "2026-12-20T19:22:22.182572052Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 57.04546255251762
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
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:22.182572052Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 57.04546255251762
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:22.182572052Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 60.0478553184396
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
              "at": "2026-12-20T19:22:23.181775099Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:22.182572052Z",
                "through": "2026-12-20T19:22:23.181775099Z",
                "value": -25
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:22.182572052Z",
                "through": "2026-12-20T19:22:23.181775099Z",
                "value": -1.00079758864066
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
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
              "at": "2026-12-20T19:22:23.181775099Z",
              "size": 0,
              "capacity": 5,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:22.182572052Z",
                "through": "2026-12-20T19:22:23.181775099Z",
                "value": -20
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:22.182572052Z",
                "through": "2026-12-20T19:22:23.181775099Z",
                "value": -1.00079758864066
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
              "at": "2026-12-20T19:22:23.181775099Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T19:22:23.181775099Z",
              "value": 0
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
              "from": "2026-12-20T19:22:22.182572052Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 0.050039879432033016
            },
            "average": {
              "from": "2026-12-20T19:22:17.180589545Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 0.01999604893403368
            },
            "peak_sampled": {
              "from": "2026-12-20T19:22:18.180529686Z",
              "through": "2026-12-20T19:22:19.181820613Z",
              "value": 0.059922644240638354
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
              "at": "2026-12-20T19:22:23.181775099Z",
              "value": 231493632
            },
            "growth": {
              "from": "2026-12-20T19:22:17.180589545Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 18657280
            },
            "rss_peak_sampled": {
              "from": "2026-12-20T19:22:17.180589545Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 231493632,
              "at": "2026-12-20T19:22:23.181775099Z"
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
              "at": "2026-12-20T19:22:23.181775099Z",
              "value": 44204192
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
              "from": "2026-12-20T19:22:22.182572052Z",
              "through": "2026-12-20T19:22:23.181775099Z",
              "value": 27661516.92890104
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
              "at": "2026-12-20T19:22:23.181775099Z",
              "value": 6.440540995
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
    ],
    "processor_item_rates": [
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      }
    ],
    "processor_duration": [
      {
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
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
  ],
  "receiver_refusal_rules": [
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_metric_points",
      "units": "metric_points",
      "scope": "receiver",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_spans",
      "units": "spans",
      "scope": "receiver",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## burst-slow

- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {'receiver_200': 42, 'sink_a_200': 41, 'sink_b_200': 40}.
- Requested: 7s at 3s cadence, 2s timeout; observed JSON interval 6.002s, 3 usable samples.
- Harness sent an early burst (1–2s) and a late burst (5–7s); each CLI format scrapes independently. The report exposes the latest interval rate, not a spike history.

### text stdout

```text
OTEL LENS / INSPECT    6.001s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

MEASURED OBSERVATIONS

Exporter queues
  exporter#1 series#1 [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 [logs]: 0% (0/5); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  Queue units do not identify the configured sizer.

In-flight requests
  exporter#1 series#1 [logs]: 0 requests
  exporter#2 series#2 [logs]: 0 requests
  Separate gauge; includes retry backoff.

Throughput
  logs accepted (receiver#1 series#1): 20.0037 log records/s · over 2.999s
  logs sent: 2 measured series (0 with zero rate); see --verbose
  Rates are independent; accepted and sent are not paired.

Process (instance scope)
  CPU: 23.34 mCPU latest; 21.66 mCPU average; 23.34 mCPU sampled interval peak
  RSS: 227.7 MiB; +25.53 MiB net change over 6.001s; 227.7 MiB sampled peak
  Go heap: 55.56 MiB
  Heap allocation: 8.609 MiB/s · over 2.999s
  Uptime: 6.456 s

  Zero counter change (some series): receiver refusals (logs).

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (logs, metrics, traces); exporter send failures (logs, metrics, traces);
    receiver refusals (logs, metrics, traces).
  Counter checks unknown (missing counter series): receiver refusals (logs).
  Throughput partial (missing metric family): accepted (logs); sent (logs).
  Throughput partial (incomplete series observations): accepted (logs); sent
    (logs).
  In-flight requests partial (missing metric family): logs.
  In-flight requests partial (incomplete series observations): logs.
  Throughput unknown (missing metric family): accepted (metrics, traces); sent
    (metrics, traces).
  Exporter queues unknown (no compatible series): metrics, traces.
  In-flight requests unknown (missing metric family): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T19:22:24.095029574Z",
    "through": "2026-12-20T19:22:30.096665233Z"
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
        "at": "2026-12-20T19:22:30.096665233Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:24.095029574Z",
        "through": "2026-12-20T19:22:30.096665233Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    },
    {
      "label": "exporter#2",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T19:22:30.096665233Z",
        "size": 0,
        "capacity": 5
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:24.095029574Z",
        "through": "2026-12-20T19:22:30.096665233Z",
        "observations": 3,
        "capacity": 5,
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
            "from": "2026-12-20T19:22:27.096493023Z",
            "through": "2026-12-20T19:22:30.096665233Z",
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
              "from": "2026-12-20T19:22:27.096493023Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 19.99885193257339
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
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:27.096493023Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 19.99885193257339
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:27.096493023Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 19.99885193257339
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
              "at": "2026-12-20T19:22:30.096665233Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:27.096493023Z",
                "through": "2026-12-20T19:22:30.096665233Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:27.096493023Z",
                "through": "2026-12-20T19:22:30.096665233Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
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
              "at": "2026-12-20T19:22:30.096665233Z",
              "size": 0,
              "capacity": 5,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:27.096493023Z",
                "through": "2026-12-20T19:22:30.096665233Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:27.096493023Z",
                "through": "2026-12-20T19:22:30.096665233Z",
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
              "at": "2026-12-20T19:22:30.096665233Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T19:22:30.096665233Z",
              "value": 0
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
              "from": "2026-12-20T19:22:27.096493023Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 0.023331993921335625
            },
            "average": {
              "from": "2026-12-20T19:22:24.095029574Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 0.021660761730021575
            },
            "peak_sampled": {
              "from": "2026-12-20T19:22:27.096493023Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 0.023331993921335625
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
              "at": "2026-12-20T19:22:30.096665233Z",
              "value": 238747648
            },
            "growth": {
              "from": "2026-12-20T19:22:24.095029574Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 26750976
            },
            "rss_peak_sampled": {
              "from": "2026-12-20T19:22:24.095029574Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 238747648,
              "at": "2026-12-20T19:22:30.096665233Z"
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
              "at": "2026-12-20T19:22:30.096665233Z",
              "value": 58255120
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
              "from": "2026-12-20T19:22:27.096493023Z",
              "through": "2026-12-20T19:22:30.096665233Z",
              "value": 9024849.913449302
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
              "at": "2026-12-20T19:22:30.096665233Z",
              "value": 6.456578312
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
    ],
    "processor_item_rates": [
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      }
    ],
    "processor_duration": [
      {
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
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
  ],
  "receiver_refusal_rules": [
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_metric_points",
      "units": "metric_points",
      "scope": "receiver",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_spans",
      "units": "spans",
      "scope": "receiver",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## recovery-fast

- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {'receiver_200': 20, 'sink_a_200': 20, 'sink_b_200': 20}.
- Requested: 7s at 1s cadence, 2s timeout; observed JSON interval 6.002s, 7 usable samples.

### text stdout

```text
OTEL LENS / INSPECT    6.002s observed · 7 usable samples
No findings in sampled evidence; this is not a health assessment.

MEASURED OBSERVATIONS

Exporter queues
  exporter#1 series#1 [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 [logs]: 0% (0/5); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  Queue units do not identify the configured sizer.

In-flight requests
  exporter#1 series#1 [logs]: 0 requests
  exporter#2 series#2 [logs]: 0 requests
  Separate gauge; includes retry backoff.

Throughput
  logs accepted (receiver#1 series#1): 0 log records/s · over 1s
  logs sent: 2 measured series (2 with zero rate); see --verbose
  Rates are independent; accepted and sent are not paired.

Process (instance scope)
  CPU: 9.999 mCPU latest; 13.33 mCPU average; 69.89 mCPU sampled interval peak
  RSS: 206.6 MiB; +5.012 MiB net change over 6.002s; 206.6 MiB sampled peak
  Go heap: 34.82 MiB
  Heap allocation: 628.4 KiB/s · over 1s
  Uptime: 6.447 s

  Zero counter change (some series): receiver refusals (logs).

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (logs, metrics, traces); exporter send failures (logs, metrics, traces);
    receiver refusals (logs, metrics, traces).
  Counter checks unknown (missing counter series): receiver refusals (logs).
  Throughput partial (missing metric family): accepted (logs); sent (logs).
  Throughput partial (incomplete series observations): accepted (logs); sent
    (logs).
  In-flight requests partial (missing metric family): logs.
  In-flight requests partial (incomplete series observations): logs.
  Throughput unknown (missing metric family): accepted (metrics, traces); sent
    (metrics, traces).
  Exporter queues unknown (no compatible series): metrics, traces.
  In-flight requests unknown (missing metric family): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T19:22:31.009115388Z",
    "through": "2026-12-20T19:22:37.010670034Z"
  },
  "coverage": {
    "usable_samples": 7,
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
      "valid_observations": 7,
      "latest": {
        "at": "2026-12-20T19:22:37.010670034Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:31.009115388Z",
        "through": "2026-12-20T19:22:36.012255897Z",
        "observations": 6,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    },
    {
      "label": "exporter#2",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 7,
      "latest": {
        "at": "2026-12-20T19:22:37.010670034Z",
        "size": 0,
        "capacity": 5
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:31.009115388Z",
        "through": "2026-12-20T19:22:36.012255897Z",
        "observations": 6,
        "capacity": 5,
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
          "valid_intervals": 4,
          "evidence": {
            "from": "2026-12-20T19:22:33.011616395Z",
            "through": "2026-12-20T19:22:34.011016962Z",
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
              "from": "2026-12-20T19:22:36.012255897Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 0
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
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:36.012255897Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:36.012255897Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 0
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
              "at": "2026-12-20T19:22:37.010670034Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:36.012255897Z",
                "through": "2026-12-20T19:22:37.010670034Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:36.012255897Z",
                "through": "2026-12-20T19:22:37.010670034Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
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
              "at": "2026-12-20T19:22:37.010670034Z",
              "size": 0,
              "capacity": 5,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:36.012255897Z",
                "through": "2026-12-20T19:22:37.010670034Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:36.012255897Z",
                "through": "2026-12-20T19:22:37.010670034Z",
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
              "at": "2026-12-20T19:22:37.010670034Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T19:22:37.010670034Z",
              "value": 0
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
              "from": "2026-12-20T19:22:36.012255897Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 0.010015883919879653
            },
            "average": {
              "from": "2026-12-20T19:22:31.009115388Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 0.013329879459369667
            },
            "peak_sampled": {
              "from": "2026-12-20T19:22:32.009198758Z",
              "through": "2026-12-20T19:22:33.011616395Z",
              "value": 0.06983117357102128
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
              "at": "2026-12-20T19:22:37.010670034Z",
              "value": 216657920
            },
            "growth": {
              "from": "2026-12-20T19:22:31.009115388Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 5459968
            },
            "rss_peak_sampled": {
              "from": "2026-12-20T19:22:31.009115388Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 216657920,
              "at": "2026-12-20T19:22:37.010670034Z"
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
              "at": "2026-12-20T19:22:37.010670034Z",
              "value": 35865592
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
              "from": "2026-12-20T19:22:36.012255897Z",
              "through": "2026-12-20T19:22:37.010670034Z",
              "value": 0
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
              "at": "2026-12-20T19:22:37.010670034Z",
              "value": 6.44589299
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
    ],
    "processor_item_rates": [
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      }
    ],
    "processor_duration": [
      {
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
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
  ],
  "receiver_refusal_rules": [
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_metric_points",
      "units": "metric_points",
      "scope": "receiver",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_spans",
      "units": "spans",
      "scope": "receiver",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## recovery-slow

- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {'receiver_200': 20, 'sink_a_200': 20, 'sink_b_200': 20}.
- Requested: 7s at 3s cadence, 2s timeout; observed JSON interval 6.001s, 3 usable samples.

### text stdout

```text
OTEL LENS / INSPECT    6.003s observed · 3 usable samples
No findings in sampled evidence; this is not a health assessment.

MEASURED OBSERVATIONS

Exporter queues
  exporter#1 series#1 [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 [logs]: 0% (0/5); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  Queue units do not identify the configured sizer.

In-flight requests
  exporter#1 series#1 [logs]: 0 requests
  exporter#2 series#2 [logs]: 0 requests
  Separate gauge; includes retry backoff.

Throughput
  logs accepted (receiver#1 series#1): 0 log records/s · over 3.001s
  logs sent: 2 measured series (2 with zero rate); see --verbose
  Rates are independent; accepted and sent are not paired.

Process (instance scope)
  CPU: 0 cores latest; 11.66 mCPU average; 23.32 mCPU sampled interval peak
  RSS: 213.3 MiB; +9.742 MiB net change over 6.003s; 213.3 MiB sampled peak
  Go heap: 38.24 MiB
  Heap allocation: 134.9 KiB/s · over 3.001s
  Uptime: 6.457 s

  Zero counter change (some series): receiver refusals (logs).

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (logs, metrics, traces); exporter send failures (logs, metrics, traces);
    receiver refusals (logs, metrics, traces).
  Counter checks unknown (missing counter series): receiver refusals (logs).
  Throughput partial (missing metric family): accepted (logs); sent (logs).
  Throughput partial (incomplete series observations): accepted (logs); sent
    (logs).
  In-flight requests partial (missing metric family): logs.
  In-flight requests partial (incomplete series observations): logs.
  Throughput unknown (missing metric family): accepted (metrics, traces); sent
    (metrics, traces).
  Exporter queues unknown (no compatible series): metrics, traces.
  In-flight requests unknown (missing metric family): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T19:22:38.834875662Z",
    "through": "2026-12-20T19:22:44.836365085Z"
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
        "at": "2026-12-20T19:22:44.836365085Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:38.834875662Z",
        "through": "2026-12-20T19:22:44.836365085Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    },
    {
      "label": "exporter#2",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T19:22:44.836365085Z",
        "size": 0,
        "capacity": 5
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:38.834875662Z",
        "through": "2026-12-20T19:22:44.836365085Z",
        "observations": 3,
        "capacity": 5,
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
            "from": "2026-12-20T19:22:41.836345634Z",
            "through": "2026-12-20T19:22:44.836365085Z",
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
              "from": "2026-12-20T19:22:41.836345634Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 0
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
        "series": [
          {
            "series": "series#1",
            "component": "exporter#1",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:41.836345634Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:41.836345634Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 0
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
              "at": "2026-12-20T19:22:44.836365085Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:41.836345634Z",
                "through": "2026-12-20T19:22:44.836365085Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:41.836345634Z",
                "through": "2026-12-20T19:22:44.836365085Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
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
              "at": "2026-12-20T19:22:44.836365085Z",
              "size": 0,
              "capacity": 5,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:41.836345634Z",
                "through": "2026-12-20T19:22:44.836365085Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:41.836345634Z",
                "through": "2026-12-20T19:22:44.836365085Z",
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
              "at": "2026-12-20T19:22:44.836365085Z",
              "value": 0
            },
            "gaps": [
              "incomplete_series_observations"
            ]
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T19:22:44.836365085Z",
              "value": 0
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
              "from": "2026-12-20T19:22:41.836345634Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 0
            },
            "average": {
              "from": "2026-12-20T19:22:38.834875662Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 0.009997518244397312
            },
            "peak_sampled": {
              "from": "2026-12-20T19:22:38.834875662Z",
              "through": "2026-12-20T19:22:41.836345634Z",
              "value": 0.019990204986132038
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
              "at": "2026-12-20T19:22:44.836365085Z",
              "value": 223657984
            },
            "growth": {
              "from": "2026-12-20T19:22:38.834875662Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 10203136
            },
            "rss_peak_sampled": {
              "from": "2026-12-20T19:22:38.834875662Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 223657984,
              "at": "2026-12-20T19:22:44.836365085Z"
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
              "at": "2026-12-20T19:22:44.836365085Z",
              "value": 40098712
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
              "from": "2026-12-20T19:22:41.836345634Z",
              "through": "2026-12-20T19:22:44.836365085Z",
              "value": 138217.77050871527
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
              "at": "2026-12-20T19:22:44.836365085Z",
              "value": 6.457064932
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
    ],
    "processor_item_rates": [
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      }
    ],
    "processor_duration": [
      {
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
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
  ],
  "receiver_refusal_rules": [
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_metric_points",
      "units": "metric_points",
      "scope": "receiver",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_spans",
      "units": "spans",
      "scope": "receiver",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ]
}
```

## degraded

- Harness ground truth: both OTLP/HTTP exporters received the same receiver input; sink outcomes can diverge; {'receiver_200': 17, 'receiver_non_200': 172, 'sink_a_200': 188, 'sink_b_400': 12}.
- Requested: 7s at 3s cadence, 2s timeout; observed JSON interval 6.001s, 3 usable samples.
- Sink B delayed each response 750ms then returned HTTP 400; sink A returned HTTP 200. Retry disabled; queue capacities are four (A) and five (B) requests. Queue identity is independent by exporter; harness labels are not runtime topology input.

### text stdout

```text
OTEL LENS / INSPECT    6s observed · 3 usable samples
4 findings require attention

FINDINGS
  Sustained queue pressure [logs]: exporter#2 series#2 (RUN001)
    80% occupied (4/5 queue units) at 3 observations over 6s (threshold ≥80% for
      ≥5s); 2026-12-20T19:22:49.657046998Z to 2026-12-20T19:22:55.656976548Z.
    Next check: See exporter investigation 1 below.
  Exporter enqueue failures [logs]: exporter series#1 (rule-local) (RUN002)
    55 log records failed to enqueue; 2026-12-20T19:22:49.657046998Z to
      2026-12-20T19:22:52.656743198Z.
    Next check: See exporter investigation 1 below.
  Exporter send failures [logs]: exporter series#1 (rule-local) (RUN003)
    4 log records in failed send attempts; 2026-12-20T19:22:49.657046998Z to
      2026-12-20T19:22:52.656743198Z.
    Next check: See exporter investigation 1 below.
  Receiver refusals [logs]: receiver series#1 (rule-local) (RUN004)
    55 log records refused; 2026-12-20T19:22:49.657046998Z to
      2026-12-20T19:22:52.656743198Z.
    Next: Check receiver errors and downstream pipeline backpressure before
      changing receiver limits.

MEASURED OBSERVATIONS

EXPORTER INVESTIGATIONS
  Exporter investigation 1: exporter#2 series#2 [logs] (exporter scope);
    2026-12-20T19:22:49.657046998Z to 2026-12-20T19:22:55.656976548Z.
    Sustained queue pressure (RUN001): 4 / 5 queue units at 3 observations.
    55 log records failed to enqueue (RUN002) (largest matched interval delta);
      2026-12-20T19:22:49.657046998Z to 2026-12-20T19:22:52.656743198Z.
    4 log records in failed send attempts (RUN003) (largest matched interval
      delta); 2026-12-20T19:22:49.657046998Z to 2026-12-20T19:22:52.656743198Z.
    Next: Check exporter throughput and downstream responsiveness; review
      exporter logs for enqueue errors and failed send attempts.
  Matched observations do not establish cause or final delivery.

CO-TEMPORAL QUEUE CONTEXT (same observed Collector; timing only)
  Receiver refusals during queue pressure [logs]; 2026-12-20T19:22:49.657046998Z
    to 2026-12-20T19:22:52.656743198Z.
    RUN004 (receiver scope; rule-local series#1): 55 log records refused.
    exporter#2 series#2 (exporter scope): 80% occupied at 3 observations;
      2026-12-20T19:22:49.657046998Z to 2026-12-20T19:22:55.656976548Z.
    Next: Check receiver errors and exporter downstream responsiveness
      separately.
  Receiver refusals during queue pressure [logs]; 2026-12-20T19:22:52.656743198Z
    to 2026-12-20T19:22:55.656976548Z.
    RUN004 (receiver scope; rule-local series#1): 55 log records refused.
    exporter#2 series#2 (exporter scope): 80% occupied at 3 observations;
      2026-12-20T19:22:49.657046998Z to 2026-12-20T19:22:55.656976548Z.
    Next: Check receiver errors and exporter downstream responsiveness
      separately.
  Timing does not establish a receiver-to-exporter path, component memory use,
    cause, or loss.

Exporter queues
  exporter#1 series#1 [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 [logs]: 80% (4/5); net 0 queue units/s
    Log records in same interval: 55 enqueue failed; 4 in failed sends
  Queue units do not identify the configured sizer.

In-flight requests
  exporter#1 series#1 [logs]: 0 requests
  exporter#2 series#2 [logs]: 1 request
  Separate gauge; includes retry backoff.

Throughput
  logs accepted (receiver#1 series#1): 1.33323 log records/s · over 3s
  logs sent: 2 measured series (1 with zero rate); see --verbose
  Rates are independent; accepted and sent are not paired.

Process (instance scope)
  CPU: 26.66 mCPU latest; 31.67 mCPU average; 36.67 mCPU sampled interval peak
  RSS: 235.6 MiB; +16.66 MiB net change over 6s; 235.6 MiB sampled peak
  Go heap: 45.5 MiB
  Heap allocation: 14.13 MiB/s · over 3s
  Uptime: 9.443 s

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (metrics, traces); exporter send failures (metrics, traces); receiver
    refusals (metrics, traces).
  Throughput unknown (missing metric family): accepted (metrics, traces); sent
    (metrics, traces).
  Exporter queues unknown (no compatible series): metrics, traces.
  In-flight requests unknown (no compatible series): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.
```

### json stdout

```json
{
  "schema_version": 1,
  "command": "inspect",
  "observed_window": {
    "from": "2026-12-20T19:22:49.656716348Z",
    "through": "2026-12-20T19:22:55.657659298Z"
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
      "outcome": "pass",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T19:22:55.657659298Z",
        "size": 0,
        "capacity": 4
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:49.656716348Z",
        "through": "2026-12-20T19:22:55.657659298Z",
        "observations": 3,
        "capacity": 4,
        "min_size": 0,
        "max_size": 0
      },
      "gaps": []
    },
    {
      "label": "exporter#2",
      "signal": "logs",
      "scope": "exporter",
      "outcome": "finding",
      "valid_observations": 3,
      "latest": {
        "at": "2026-12-20T19:22:55.657659298Z",
        "size": 4,
        "capacity": 5
      },
      "evaluated_window": {
        "from": "2026-12-20T19:22:49.656716348Z",
        "through": "2026-12-20T19:22:55.657659298Z",
        "observations": 3,
        "capacity": 5,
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
            "from": "2026-12-20T19:22:49.656716348Z",
            "through": "2026-12-20T19:22:52.657184348Z",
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
            "from": "2026-12-20T19:22:49.656716348Z",
            "through": "2026-12-20T19:22:52.657184348Z",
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
            "from": "2026-12-20T19:22:49.656716348Z",
            "through": "2026-12-20T19:22:52.657184348Z",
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
              "from": "2026-12-20T19:22:52.657184348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "value": 1.3331222778580438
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
              "from": "2026-12-20T19:22:52.657184348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "value": 19.663553598406146
            },
            "gaps": []
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_sent_log_records"
            ],
            "state": "observed",
            "rate": {
              "from": "2026-12-20T19:22:52.657184348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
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
              "at": "2026-12-20T19:22:55.657659298Z",
              "size": 0,
              "capacity": 4,
              "occupancy_percent": 0,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:52.657184348Z",
                "through": "2026-12-20T19:22:55.657659298Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:52.657184348Z",
                "through": "2026-12-20T19:22:55.657659298Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": null,
                "send_failed_log_records": null
              }
            },
            "gaps": []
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
              "at": "2026-12-20T19:22:55.657659298Z",
              "size": 4,
              "capacity": 5,
              "occupancy_percent": 80,
              "occupancy_change_percentage_points": {
                "from": "2026-12-20T19:22:52.657184348Z",
                "through": "2026-12-20T19:22:55.657659298Z",
                "value": 0
              },
              "net_rate_queue_units_per_second": {
                "from": "2026-12-20T19:22:52.657184348Z",
                "through": "2026-12-20T19:22:55.657659298Z",
                "value": 0
              },
              "failures_during_trend": {
                "enqueue_failed_log_records": {
                  "from": "2026-12-20T19:22:52.657184348Z",
                  "through": "2026-12-20T19:22:55.657659298Z",
                  "delta": 55
                },
                "send_failed_log_records": {
                  "from": "2026-12-20T19:22:52.657184348Z",
                  "through": "2026-12-20T19:22:55.657659298Z",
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
              "at": "2026-12-20T19:22:55.657659298Z",
              "value": 0
            },
            "gaps": []
          },
          {
            "series": "series#2",
            "component": "exporter#2",
            "metrics": [
              "otelcol_exporter_in_flight_requests"
            ],
            "state": "observed",
            "instant": {
              "at": "2026-12-20T19:22:55.657659298Z",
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
              "from": "2026-12-20T19:22:52.657184348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "value": 0.026662445557160897
            },
            "average": {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "value": 0.03166169076811504
            },
            "peak_sampled": {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:52.657184348Z",
              "value": 0.03666094743666337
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
              "at": "2026-12-20T19:22:55.657659298Z",
              "value": 247050240
            },
            "growth": {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "value": 17473536
            },
            "rss_peak_sampled": {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "value": 247050240,
              "at": "2026-12-20T19:22:55.657659298Z"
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
              "at": "2026-12-20T19:22:55.657659298Z",
              "value": 47711448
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
              "from": "2026-12-20T19:22:52.657184348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "value": 14818283.352107305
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
              "at": "2026-12-20T19:22:55.657659298Z",
              "value": 9.443061393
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
    ],
    "processor_item_rates": [
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "log_records/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "metric_points/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_incoming_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      },
      {
        "kind": "processor_outgoing_items",
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "spans/s",
        "series": [],
        "gaps": [
          "missing_metric_family",
          "no_compatible_series"
        ]
      }
    ],
    "processor_duration": [
      {
        "scope": "component",
        "role": "processor",
        "signal": "logs",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "metrics",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
      },
      {
        "scope": "component",
        "role": "processor",
        "signal": "traces",
        "unit": "seconds",
        "series": [],
        "gaps": [
          "missing_metric_family"
        ],
        "next": "For processor helper duration, expose otelcol_processor_internal_duration (or _seconds) at detailed telemetry with processor and otel_signal labels."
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
  ],
  "receiver_refusal_rules": [
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_metric_points",
      "units": "metric_points",
      "scope": "receiver",
      "signal": "metrics",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    },
    {
      "id": "RUN004",
      "title": "Receiver refusals",
      "outcome": "unknown",
      "metric": "otelcol_receiver_refused_spans",
      "units": "spans",
      "scope": "receiver",
      "signal": "traces",
      "gaps": [
        "missing_counter_family"
      ],
      "series": []
    }
  ],
  "exporter_investigations": [
    {
      "from": "2026-12-20T19:22:49.656716348Z",
      "through": "2026-12-20T19:22:55.657659298Z",
      "component": "exporter#2",
      "queue_series": "series#2",
      "scope": "exporter",
      "signal": "logs",
      "queue_pressure_window": {
        "from": "2026-12-20T19:22:49.656716348Z",
        "through": "2026-12-20T19:22:55.657659298Z",
        "observations": 3,
        "capacity": 5,
        "min_size": 4,
        "max_size": 4
      },
      "failures": [
        {
          "rule": "RUN002",
          "rule_series": "series#1",
          "unit": "log_records",
          "intervals": [
            {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:52.657184348Z",
              "delta": 55
            },
            {
              "from": "2026-12-20T19:22:52.657184348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "delta": 55
            }
          ]
        },
        {
          "rule": "RUN003",
          "rule_series": "series#1",
          "unit": "log_records",
          "intervals": [
            {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:52.657184348Z",
              "delta": 4
            },
            {
              "from": "2026-12-20T19:22:52.657184348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "delta": 4
            }
          ]
        }
      ]
    }
  ],
  "queue_context": {
    "relationship": "co_temporal_only",
    "collector_continuity": "observed_target_info",
    "receiver_refusals": [
      {
        "from": "2026-12-20T19:22:49.656716348Z",
        "through": "2026-12-20T19:22:52.657184348Z",
        "signal": "logs",
        "refusals": [
          {
            "rule": "RUN004",
            "scope": "receiver",
            "rule_series": "series#1",
            "unit": "log_records",
            "delta": 55
          }
        ],
        "queue_pressure": [
          {
            "scope": "exporter",
            "component": "exporter#2",
            "queue_series": "series#2",
            "window": {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "observations": 3,
              "capacity": 5,
              "min_size": 4,
              "max_size": 4
            }
          }
        ]
      },
      {
        "from": "2026-12-20T19:22:52.657184348Z",
        "through": "2026-12-20T19:22:55.657659298Z",
        "signal": "logs",
        "refusals": [
          {
            "rule": "RUN004",
            "scope": "receiver",
            "rule_series": "series#1",
            "unit": "log_records",
            "delta": 55
          }
        ],
        "queue_pressure": [
          {
            "scope": "exporter",
            "component": "exporter#2",
            "queue_series": "series#2",
            "window": {
              "from": "2026-12-20T19:22:49.656716348Z",
              "through": "2026-12-20T19:22:55.657659298Z",
              "observations": 3,
              "capacity": 5,
              "min_size": 4,
              "max_size": 4
            }
          }
        ]
      }
    ]
  }
}
```

### opt-in named text stdout

```text
OTEL LENS / INSPECT    6s observed · 3 usable samples
4 findings require attention

FINDINGS
  Sustained queue pressure [logs]: exporter#2 series#2 ("otlphttp/b") (RUN001)
    80% occupied (4/5 queue units) at 3 observations over 6s (threshold ≥80% for
      ≥5s); 2026-12-20T19:22:49.657218068Z to 2026-12-20T19:22:55.657261568Z.
    Next check: See exporter investigation 1 below.
  Exporter enqueue failures [logs]: exporter series#1 ("otlphttp/b")
    (rule-local) (RUN002)
    55 log records failed to enqueue; 2026-12-20T19:22:49.657218068Z to
      2026-12-20T19:22:52.657384318Z.
    Next check: See exporter investigation 1 below.
  Exporter send failures [logs]: exporter series#1 ("otlphttp/b") (rule-local)
    (RUN003)
    4 log records in failed send attempts; 2026-12-20T19:22:49.657218068Z to
      2026-12-20T19:22:52.657384318Z.
    Next check: See exporter investigation 1 below.
  Receiver refusals [logs]: receiver series#1 ("otlp") (rule-local) (RUN004)
    55 log records refused; 2026-12-20T19:22:49.657218068Z to
      2026-12-20T19:22:52.657384318Z.
    Next: Check receiver errors and downstream pipeline backpressure before
      changing receiver limits.

MEASURED OBSERVATIONS

EXPORTER INVESTIGATIONS
  Exporter investigation 1: exporter#2 series#2 ("otlphttp/b") [logs] (exporter
    scope); 2026-12-20T19:22:49.657218068Z to 2026-12-20T19:22:55.657261568Z.
    Sustained queue pressure (RUN001): 4 / 5 queue units at 3 observations.
    55 log records failed to enqueue (RUN002) (largest matched interval delta);
      2026-12-20T19:22:49.657218068Z to 2026-12-20T19:22:52.657384318Z.
    4 log records in failed send attempts (RUN003) (largest matched interval
      delta); 2026-12-20T19:22:49.657218068Z to 2026-12-20T19:22:52.657384318Z.
    Next: Check exporter throughput and downstream responsiveness; review
      exporter logs for enqueue errors and failed send attempts.
  Matched observations do not establish cause or final delivery.

CO-TEMPORAL QUEUE CONTEXT (same observed Collector; timing only)
  Receiver refusals during queue pressure [logs]; 2026-12-20T19:22:49.657218068Z
    to 2026-12-20T19:22:52.657384318Z.
    RUN004 (receiver scope; rule-local series#1 ("otlp")): 55 log records
      refused.
    exporter#2 series#2 ("otlphttp/b") (exporter scope): 80% occupied at 3
      observations; 2026-12-20T19:22:49.657218068Z to
      2026-12-20T19:22:55.657261568Z.
    Next: Check receiver errors and exporter downstream responsiveness
      separately.
  Receiver refusals during queue pressure [logs]; 2026-12-20T19:22:52.657384318Z
    to 2026-12-20T19:22:55.657261568Z.
    RUN004 (receiver scope; rule-local series#1 ("otlp")): 55 log records
      refused.
    exporter#2 series#2 ("otlphttp/b") (exporter scope): 80% occupied at 3
      observations; 2026-12-20T19:22:49.657218068Z to
      2026-12-20T19:22:55.657261568Z.
    Next: Check receiver errors and exporter downstream responsiveness
      separately.
  Timing does not establish a receiver-to-exporter path, component memory use,
    cause, or loss.

Exporter queues
  exporter#1 series#1 ("otlphttp/a") [logs]: 0% (0/4); net 0 queue units/s
    Log records in same interval: — enqueue failed; — in failed sends
  exporter#2 series#2 ("otlphttp/b") [logs]: 80% (4/5); net 0 queue units/s
    Log records in same interval: 55 enqueue failed; 4 in failed sends
  Queue units do not identify the configured sizer.

In-flight requests
  exporter#1 series#1 ("otlphttp/a") [logs]: 0 requests
  exporter#2 series#2 ("otlphttp/b") [logs]: 1 request
  Separate gauge; includes retry backoff.

Throughput
  logs accepted (receiver#1 series#1 ("otlp")): 1.33339 log records/s · over 3s
  logs sent (exporter#1 series#1 ("otlphttp/a")): 19.6675 log records/s · over
    3s
  logs sent (exporter#2 series#2 ("otlphttp/b")): 0 log records/s · over 3s
  Rates are independent; accepted and sent are not paired.

Process (instance scope)
  CPU: 26.67 mCPU latest; 31.67 mCPU average; 36.66 mCPU sampled interval peak
  RSS: 235.6 MiB; +16.65 MiB net change over 6s; 235.6 MiB sampled peak
  Go heap: 45.5 MiB
  Heap allocation: 14.13 MiB/s · over 3s
  Uptime: 9.444 s

COVERAGE LIMITATIONS
  Queue pressure check unknown (no queue target identified): metrics, traces.
  Counter checks unknown (missing counter family): exporter enqueue failures
    (metrics, traces); exporter send failures (metrics, traces); receiver
    refusals (metrics, traces).
  Throughput unknown (missing metric family): accepted (metrics, traces); sent
    (metrics, traces).
  Exporter queues unknown (no compatible series): metrics, traces.
  In-flight requests unknown (no compatible series): metrics, traces.
  Processor helper rates unknown (missing metric family): incoming (logs,
    metrics, traces); outgoing (logs, metrics, traces).
  Processor helper duration unknown (missing metric family): logs, metrics,
    traces.
  — means unavailable, not zero. Enforced resource limits are unknown.
  Pipeline identity unverified.
  Other stage latency and request/batch/wire size not measured.
  For processor helper duration, expose otelcol_processor_internal_duration (or
    _seconds) at detailed telemetry with processor and otel_signal labels.
  Use --verbose for exact windows and per-series coverage.

Component names opted in; review before sharing.
```
