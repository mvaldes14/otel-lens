package metrics

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	dto "github.com/prometheus/client_model/go"
)

func TestParseCapturedFixtures(t *testing.T) {
	for _, release := range []string{"0.144.0", "0.166.0"} {
		for _, fixture := range []string{"healthy-1", "healthy-2", "failed-1", "failed-2"} {
			t.Run(release+"/"+fixture, func(t *testing.T) {
				body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "runtime", "snapshots", "contrib-"+release, fixture+".prom"))
				if err != nil {
					t.Fatal(err)
				}
				f, status := parse(body)
				if status != "" {
					t.Fatalf("status %q", status)
				}
				assertSeries := func(name string, kind dto.MetricType, labels map[string]string) *dto.Metric {
					t.Helper()
					family := f[name]
					if family.GetName() != name || family.GetType() != kind || len(family.GetMetric()) != 1 {
						t.Fatalf("did not preserve family %s (%s)", name, kind)
					}
					m := family.Metric[0]
					got := make(map[string]string, len(m.Label))
					for _, label := range m.Label {
						got[label.GetName()] = label.GetValue()
					}
					for key, want := range labels {
						if got[key] != want {
							t.Fatalf("did not preserve label %s in %s", key, name)
						}
					}
					return m
				}
				assertSeries("otelcol_exporter_queue_capacity", dto.MetricType_GAUGE, map[string]string{"exporter": "otlphttp/fixture", "data_type": "logs"})
				suffix := ""
				if release == "0.144.0" {
					suffix = "_total"
				}
				assertSeries("otelcol_receiver_refused_log_records"+suffix, dto.MetricType_COUNTER, map[string]string{"receiver": "otlp", "transport": "http"})
				name := "otelcol_exporter_send_failed_log_records" + suffix
				if fixture == "healthy-1" || fixture == "healthy-2" {
					if release == "0.166.0" {
						if _, ok := f[name]; ok {
							t.Fatal("fabricated missing healthy series")
						}
						return
					}
					if m := assertSeries(name, dto.MetricType_COUNTER, map[string]string{"exporter": "otlphttp/fixture"}); m.GetCounter() == nil || m.GetCounter().GetValue() != 0 {
						t.Fatal("expected observed zero")
					}
					return
				}
				labels := map[string]string{"exporter": "otlphttp/fixture"}
				if release == "0.166.0" {
					labels["error_type"] = "InvalidArgument"
					labels["error_permanent"] = "true"
				}
				assertSeries(name, dto.MetricType_COUNTER, labels)
			})
		}
	}
}

func TestParseTypeNotInferredAndIdentityPreserved(t *testing.T) {
	f, status := parse([]byte("plain_total 2 123\n# TYPE gauge_total gauge\ngauge_total{target=\"x\",tag=\"y\"} 1\ngauge_total{tag=\"y\",target=\"z\"} 2\n"))
	if status != "" || f["plain_total"].GetType() != dto.MetricType_UNTYPED || f["gauge_total"].GetType() != dto.MetricType_GAUGE {
		t.Fatalf("type inferred from name or parse failed: %s", status)
	}
	if f["plain_total"].Metric[0].GetTimestampMs() != 123 || len(f["gauge_total"].Metric) != 2 {
		t.Fatal("source timestamp or label identity dropped")
	}
}

func TestParseRejectsMalformedExposition(t *testing.T) {
	for _, tc := range []struct {
		body string
		want Status
	}{
		{"", StatusEmpty},
		{"# TYPE x gauge\n", StatusEmpty},
		{"x not_a_value\n", StatusMalformed},
		{fmt.Sprintf("x{a=\"%c\"} 1\n", 0xff) + "#\xff\n", StatusMalformed},
	} {
		if f, status := parse([]byte(tc.body)); f != nil || status != tc.want {
			t.Errorf("body %q: got %q; want %q", tc.body, status, tc.want)
		}
	}
}

func TestParseLeavesUnknownDuplicateSeriesOutOfGlobalValidation(t *testing.T) {
	f, status := parse([]byte("# TYPE unrelated gauge\nunrelated{a=\"p\",b=\"q\"} 1\nunrelated{b=\"q\",a=\"p\"} 2\n"))
	if status != "" || len(f["unrelated"].Metric) != 2 {
		t.Fatalf("unrelated duplicate series should not invalidate scrape: status=%q families=%v", status, f)
	}
}

func TestSupportedCounterReaderRejectsDuplicateSeriesAfterParse(t *testing.T) {
	const exposition = `# HELP otelcol_exporter_enqueue_failed_log_records Number of log records failed to be added to the sending queue. [Alpha]
# TYPE otelcol_exporter_enqueue_failed_log_records counter
otelcol_exporter_enqueue_failed_log_records{exporter="otlphttp/example"} 1
otelcol_exporter_enqueue_failed_log_records{exporter="otlphttp/example"} 2
`
	families, status := parse([]byte(exposition))
	if status != "" {
		t.Fatalf("parser rejected semantically ambiguous supported data: %q", status)
	}
	data := NormalizeCountersWithQueues(NormalizeQueues([]Sample{{Families: families}}, ""))[0]
	if len(data.Frames) != 1 || len(data.Frames[0].Series) != 0 || !slices.Contains(data.Frames[0].Gaps, "ambiguous_counter_series") {
		t.Fatalf("supported duplicate series must remain unknown: %+v", data)
	}
}
