# Live validation terminal captures

Both samples used read-only pod port-forwards, 60-second windows, and 5-second intervals. Reports are per Collector; no replicas aggregated.

Underlying exposition snippets retain only component, signal, and transport labels; other labels removed. Live exposition HELP text defines incoming items as “Number of items passed to the processor” and outgoing items as “Number of items emitted from the processor”; both metric families declare `counter` type.

## SigNoz gateway · v0.166.0

Pod: `signoz/signoz-signoz-helm-otel-collector-d89bb6bfc-bztx4`

```text
OTEL LENS                         60s · 13 samples

RESOURCES
  CPU     98m avg  139m peak
  Memory  606 MiB  677 MiB peak
  Heap    194 MiB
  Uptime  1d 12h 0m

LOGS                                              records/s
  Receivers
    kafka/audit                                   0.0
    otlp/grpc                                     0.0
    otlp/http                                     135
  Processors                                    In/s  Out/s
    k8sattributes                                 136  136
    resource/cluster                              136  136
    signozlogspipeline/pipeline_------------      135  136
    signozlogspipeline/pipeline_json              135  135
    signozlogspipeline/pipeline_twitch-chat-msgs  136  136
  Exporters
    clickhouselogsexporter                        135
      Queue 0/10,000 · 0% · peak 0%
    metadataexporter                              135
      Queue 0/1,000 · 0% · peak 0%
    signozclickhouseaudit                         0.0

METRICS                      points/s
  Receivers
    k8s_cluster/http         115
    otlp/grpc                288
    otlp/http                191
  Processors               In/s  Out/s
    k8sattributes            594  594
    resource/cluster         594  594
  Exporters
    metadataexporter         634
      Queue 0/1,000 · 0% · peak 0%
    signozclickhousemeter    2.0
    signozclickhousemetrics  635
      Queue 0/1,000 · 0% · peak 0%

TRACES                spans/s
  Receivers
    otlp/grpc         0.3
    otlp/http         0.9
  Processors        In/s  Out/s
    k8sattributes     1.3  1.3
    resource/cluster  1.3  1.3
    signozllmpricing  1.3  1.3
    signozspanmapper  1.3  1.3
  Exporters
    clickhousetraces  1.3
      Queue 0/1,000 · 0% · peak 0%
    metadataexporter  1.3
      Queue 0/1,000 · 0% · peak 0%
```

### Exposition evidence

```prometheus
# TYPE otelcol_processor_incoming_items counter
otelcol_processor_incoming_items{otel_signal="logs",processor="k8sattributes"} 1.9644818e+07
otelcol_processor_incoming_items{otel_signal="logs",processor="resource/cluster"} 1.9644818e+07
otelcol_processor_incoming_items{otel_signal="logs",processor="signozlogspipeline/pipeline_------------"} 1.9644818e+07
otelcol_processor_incoming_items{otel_signal="logs",processor="signozlogspipeline/pipeline_json"} 1.9644818e+07
otelcol_processor_incoming_items{otel_signal="logs",processor="signozlogspipeline/pipeline_twitch-chat-msgs"} 1.9644818e+07
otelcol_processor_incoming_items{otel_signal="metrics",processor="k8sattributes"} 7.7106837e+07
otelcol_processor_incoming_items{otel_signal="metrics",processor="resource/cluster"} 7.7106837e+07
otelcol_processor_incoming_items{otel_signal="traces",processor="k8sattributes"} 159052
otelcol_processor_incoming_items{otel_signal="traces",processor="resource/cluster"} 159052
otelcol_processor_incoming_items{otel_signal="traces",processor="signozllmpricing"} 159052
otelcol_processor_incoming_items{otel_signal="traces",processor="signozspanmapper"} 159052
# TYPE otelcol_processor_outgoing_items counter
otelcol_processor_outgoing_items{otel_signal="logs",processor="k8sattributes"} 1.9644818e+07
otelcol_processor_outgoing_items{otel_signal="logs",processor="resource/cluster"} 1.9644818e+07
otelcol_processor_outgoing_items{otel_signal="logs",processor="signozlogspipeline/pipeline_------------"} 1.9644818e+07
otelcol_processor_outgoing_items{otel_signal="logs",processor="signozlogspipeline/pipeline_json"} 1.9644818e+07
otelcol_processor_outgoing_items{otel_signal="logs",processor="signozlogspipeline/pipeline_twitch-chat-msgs"} 1.9644818e+07
otelcol_processor_outgoing_items{otel_signal="metrics",processor="k8sattributes"} 7.7106837e+07
otelcol_processor_outgoing_items{otel_signal="metrics",processor="resource/cluster"} 7.7106837e+07
otelcol_processor_outgoing_items{otel_signal="traces",processor="k8sattributes"} 159052
otelcol_processor_outgoing_items{otel_signal="traces",processor="resource/cluster"} 159052
otelcol_processor_outgoing_items{otel_signal="traces",processor="signozllmpricing"} 159052
otelcol_processor_outgoing_items{otel_signal="traces",processor="signozspanmapper"} 159052
# TYPE otelcol_receiver_accepted_log_records counter
otelcol_receiver_accepted_log_records{receiver="kafka/audit",transport="kafka"} 3
otelcol_receiver_accepted_log_records{receiver="otlp",transport="grpc"} 675
otelcol_receiver_accepted_log_records{receiver="otlp",transport="http"} 1.9644143e+07
# TYPE otelcol_receiver_accepted_metric_points counter
otelcol_receiver_accepted_metric_points{receiver="k8s_cluster",transport="http"} 1.5011179e+07
otelcol_receiver_accepted_metric_points{receiver="otlp",transport="grpc"} 3.7133295e+07
otelcol_receiver_accepted_metric_points{receiver="otlp",transport="http"} 2.4962363e+07
# TYPE otelcol_receiver_accepted_spans counter
otelcol_receiver_accepted_spans{receiver="otlp",transport="grpc"} 33903
otelcol_receiver_accepted_spans{receiver="otlp",transport="http"} 125149
```

## SigNoz Kubernetes infrastructure agent · v0.144.5

Pod: `signoz/signoz-k8s-helm-k8s-infra-otel-agent-498nv`

```text
OTEL LENS                         60s · 13 samples

RESOURCES
  CPU     45m avg  60m peak
  Memory  196 MiB  198 MiB peak
  Heap    32 MiB
  Uptime  1d 7h 16m

LOGS                    records/s
  Receivers
    filelog/k8s         1.3
  Processors          In/s  Out/s
    k8sattributes       1.3  1.3
    resource/deployenv  1.3  1.3
    resourcedetection   1.3  1.3
  Exporters
    otlphttp            1.3
      Queue 0/1,000 · 0% · peak 0%

METRICS                 points/s
  Receivers
    hostmetrics         3.8
    kubeletstats        38
    otlp/http           0.3
  Processors          In/s  Out/s
    k8sattributes       42  42
    resource/deployenv  42  42
    resourcedetection   42  42
  Exporters
    otlphttp            42
      Queue 0/1,000 · 0% · peak 0%

TRACES                  spans/s
  Receivers
    otlp/grpc           0.3
  Processors          In/s  Out/s
    k8sattributes       0.3  0.3
    resource/deployenv  0.3  0.3
    resourcedetection   0.3  0.3
  Exporters
    otlphttp            0.3
      Queue 0/1,000 · 0% · peak 0%
```

### Exposition evidence

```prometheus
# TYPE otelcol_processor_incoming_items counter
otelcol_processor_incoming_items{otel_signal="logs",processor="k8sattributes"} 139951
otelcol_processor_incoming_items{otel_signal="logs",processor="resource/deployenv"} 139951
otelcol_processor_incoming_items{otel_signal="logs",processor="resourcedetection"} 139951
otelcol_processor_incoming_items{otel_signal="metrics",processor="k8sattributes"} 4.78897e+06
otelcol_processor_incoming_items{otel_signal="metrics",processor="resource/deployenv"} 4.78897e+06
otelcol_processor_incoming_items{otel_signal="metrics",processor="resourcedetection"} 4.78897e+06
otelcol_processor_incoming_items{otel_signal="traces",processor="k8sattributes"} 28037
otelcol_processor_incoming_items{otel_signal="traces",processor="resource/deployenv"} 28037
otelcol_processor_incoming_items{otel_signal="traces",processor="resourcedetection"} 28037
# TYPE otelcol_processor_outgoing_items counter
otelcol_processor_outgoing_items{otel_signal="logs",processor="k8sattributes"} 139951
otelcol_processor_outgoing_items{otel_signal="logs",processor="resource/deployenv"} 139951
otelcol_processor_outgoing_items{otel_signal="logs",processor="resourcedetection"} 139951
otelcol_processor_outgoing_items{otel_signal="metrics",processor="k8sattributes"} 4.78897e+06
otelcol_processor_outgoing_items{otel_signal="metrics",processor="resource/deployenv"} 4.78897e+06
otelcol_processor_outgoing_items{otel_signal="metrics",processor="resourcedetection"} 4.78897e+06
otelcol_processor_outgoing_items{otel_signal="traces",processor="k8sattributes"} 28037
otelcol_processor_outgoing_items{otel_signal="traces",processor="resource/deployenv"} 28037
otelcol_processor_outgoing_items{otel_signal="traces",processor="resourcedetection"} 28037
# TYPE otelcol_receiver_accepted_log_records counter
otelcol_receiver_accepted_log_records{receiver="filelog/k8s",transport=""} 139951
# TYPE otelcol_receiver_accepted_metric_points counter
otelcol_receiver_accepted_metric_points{receiver="hostmetrics",transport=""} 426816
otelcol_receiver_accepted_metric_points{receiver="kubeletstats",transport=""} 4.309906e+06
otelcol_receiver_accepted_metric_points{receiver="otlp",transport="http"} 52248
# TYPE otelcol_receiver_accepted_spans counter
otelcol_receiver_accepted_spans{receiver="otlp",transport="grpc"} 28037
```

## Contrib gateway validation status

No live Contrib gateway pod or endpoint exists in current Kubernetes context (`default`). Cluster inventory exposes SigNoz gateway and agent Collectors only. Existing pinned Contrib 0.166.0 runtime fixture confirms `processor_incoming_items` and `processor_outgoing_items` are counters keyed by `processor` and `otel_signal`, but fixture has two samples and is not a 60-second live validation. No live Contrib observation claimed.
