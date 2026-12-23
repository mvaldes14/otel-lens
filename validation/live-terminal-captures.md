# Live validation terminal captures

Both samples used read-only pod port-forwards, 60-second windows, and 5-second intervals. Reports are per Collector; no replicas aggregated. Neither endpoint exposed `k8s_pod_name` or `pod_name` in `target_info`, so Collector identity is omitted.

Underlying exposition snippets retain only component, signal, and transport labels; other labels removed. Live exposition HELP text defines incoming items as “Number of items passed to the processor” and outgoing items as “Number of items emitted from the processor”; both metric families declare `counter` type.

## SigNoz gateway · v0.166.0

Pod: `signoz/signoz-signoz-helm-otel-collector-d89bb6bfc-bztx4`

```text
OTEL LENS                         60s · 13 samples
No issues observed · 6 queues · 0% peak occupancy

RESOURCES
  CPU          95m avg      135m peak
  Memory   550 MiB       593 MiB peak
  Heap     233 MiB
  Uptime  1d 12h 34m

LOGS                                              records/s
  Receivers
    kafka/audit                                     0.0
    otlp/grpc                                       0.0
    otlp/http                                     143.4
  Processors                                     In/s  Out/s
    k8sattributes                                 143.4  143.4
    resource/cluster                              143.4  143.4
    signozlogspipeline/pipeline_------------      143.4  143.9
    signozlogspipeline/pipeline_json              143.4  143.4
    signozlogspipeline/pipeline_twitch-chat-msgs  143.9  143.4
  Exporters
    clickhouselogsexporter                        143.7  q 0%
    metadataexporter                              143.7  q 0%
    signozclickhouseaudit                           0.0

METRICS                      points/s
  Receivers
    k8s_cluster              114.6
    otlp/grpc                288.4
    otlp/http                191.1
  Processors                In/s  Out/s
    k8sattributes            594.1  594.1
    resource/cluster         594.1  594.1
  Exporters
    metadataexporter         594.1  q 0%
    signozclickhousemeter      0.0
    signozclickhousemetrics  595.3  q 0%

TRACES                spans/s
  Receivers
    otlp/grpc         0.3
    otlp/http         0.8
  Processors        In/s  Out/s
    k8sattributes      1.1    1.1
    resource/cluster   1.1    1.1
    signozllmpricing   1.1    1.1
    signozspanmapper   1.1    1.1
  Exporters
    clickhousetraces  1.1  q 0%
    metadataexporter  1.1  q 0%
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
No issues observed · 3 queues · 0% peak occupancy

RESOURCES
  CPU          47m avg       58m peak
  Memory   196 MiB       197 MiB peak
  Heap      32 MiB
  Uptime  1d 7h 50m

LOGS                    records/s
  Receivers
    filelog/k8s         1.1
  Processors          In/s  Out/s
    k8sattributes        1.1    1.1
    resource/deployenv   1.1    1.1
    resourcedetection    1.1    1.1
  Exporters
    otlphttp            1.1  q 0%

METRICS                 points/s
  Receivers
    hostmetrics          3.8
    kubeletstats        38.4
    otlp/http            0.3
  Processors          In/s  Out/s
    k8sattributes       42.5   42.5
    resource/deployenv  42.5   42.5
    resourcedetection   42.5   42.5
  Exporters
    otlphttp            42.5  q 0%

TRACES                  spans/s
  Receivers
    otlp/grpc           0.2
  Processors          In/s  Out/s
    k8sattributes        0.2    0.2
    resource/deployenv   0.2    0.2
    resourcedetection    0.2    0.2
  Exporters
    otlphttp            0.2  q 0%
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

No live Contrib gateway pod or endpoint exists in current Kubernetes context (`default`). Cluster inventory exposes SigNoz gateway and agent Collectors only. Repository test `TestScrapeProcessorSignalLabels` validates pinned Contrib 0.166.0 exposition at `testdata/runtime/processor-items/contrib-0.166.0-helper/1.prom`: both processor families are counters keyed by `processor` and `otel_signal`. Fixture is not a 60-second live validation; no live Contrib observation claimed.

## Component-name provenance

The live gateway exposition contains `processor="signozlogspipeline/pipeline_------------"`. OtelLens copies this processor label as the component name; it does not generate or mask the dashes. Name originates in Collector exposition and is preserved.
