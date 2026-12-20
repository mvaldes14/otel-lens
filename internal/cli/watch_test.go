package cli

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
	"github.com/mvaldes14/otel-lens/internal/report"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

func watchTestFamilies(value float64) map[string]*dto.MetricFamily {
	labels := []*dto.LabelPair{
		{Name: proto.String("exporter"), Value: proto.String("otlphttp/fixture")},
		{Name: proto.String("data_type"), Value: proto.String("logs")},
	}
	queue := func(name, help string, v float64) *dto.MetricFamily {
		return &dto.MetricFamily{
			Name: proto.String(name), Help: proto.String(help), Type: dto.MetricType_GAUGE.Enum(),
			Metric: []*dto.Metric{{Label: labels, Gauge: &dto.Gauge{Value: proto.Float64(v)}}},
		}
	}
	return map[string]*dto.MetricFamily{
		"otelcol_exporter_queue_size":     queue("otelcol_exporter_queue_size", "Current size of the retry queue (in batches). [Alpha]", value),
		"otelcol_exporter_queue_capacity": queue("otelcol_exporter_queue_capacity", "Fixed capacity of the retry queue (in batches). [Alpha]", 4),
		"target_info": {
			Name: proto.String("target_info"), Help: proto.String("Target metadata"), Type: dto.MetricType_GAUGE.Enum(),
			Metric: []*dto.Metric{{Label: []*dto.LabelPair{{Name: proto.String("service_instance_id"), Value: proto.String("fixture-instance")}}, Gauge: &dto.Gauge{Value: proto.Float64(1)}}},
		},
	}
}

func fakeInspectWatch(results []metrics.Result) inspectWatchFunc {
	return func(_ context.Context, _ string, _ metrics.Options, emit func(metrics.Result) bool) error {
		for _, result := range results {
			if emit(result) {
				break
			}
		}
		return nil
	}
}

func watchTestResults(count int) []metrics.Result {
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	results := make([]metrics.Result, 0, count)
	samples := make([]metrics.Sample, 0, count)
	for i := range count {
		slot := start.Add(time.Duration(i) * 5 * time.Second)
		samples = append(samples, metrics.Sample{Slot: slot, CapturedAt: slot, Families: watchTestFamilies(4)})
		results = append(results, metrics.Result{Samples: append([]metrics.Sample(nil), samples...)})
	}
	return results
}

func TestInspectWatchAppendsSnapshotsWithoutANSI(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := inspectWatch(context.Background(), "http://collector.invalid", "", metrics.Options{Duration: time.Minute, Interval: 5 * time.Second, Timeout: time.Second},
		"", false, false, report.ProcessBudgets{}, &stdout, &stderr, fakeInspectWatch(watchTestResults(3)))
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	if strings.Count(stdout.String(), "OTEL LENS / INSPECT") != 3 || strings.Contains(stdout.String(), "\x1b[") {
		t.Fatalf("expected three plain snapshots:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "3 usable samples") {
		t.Fatalf("missing rolling sample count:\n%s", stdout.String())
	}
}

func TestInspectWatchFailOnStopsAtFirstFinding(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := inspectWatch(context.Background(), "http://collector.invalid", "", metrics.Options{Duration: time.Minute, Interval: 5 * time.Second, Timeout: time.Second},
		"warning", false, false, report.ProcessBudgets{}, &stdout, &stderr, fakeInspectWatch(watchTestResults(3)))
	if code != 1 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	if strings.Count(stdout.String(), "OTEL LENS / INSPECT") != 2 || !strings.Contains(stdout.String(), "Sustained queue pressure") {
		t.Fatalf("threshold did not stop at first valid finding:\n%s", stdout.String())
	}
}

func TestInspectWatchFailureAndInterruptBehavior(t *testing.T) {
	t.Run("no samples", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := inspectWatch(context.Background(), "http://collector.invalid", "", metrics.Options{Duration: time.Minute, Interval: time.Second, Timeout: time.Second},
			"", false, false, report.ProcessBudgets{}, &stdout, &stderr,
			func(context.Context, string, metrics.Options, func(metrics.Result) bool) error { return nil })
		if code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "no usable metrics samples") {
			t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
	t.Run("interrupt after sample", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		watcher := func(ctx context.Context, _ string, _ metrics.Options, emit func(metrics.Result) bool) error {
			_ = emit(metrics.Result{Samples: watchTestResults(1)[0].Samples})
			return context.Canceled
		}
		if code := inspectWatch(context.Background(), "http://collector.invalid", "", metrics.Options{Duration: time.Minute, Interval: time.Second, Timeout: time.Second},
			"", false, false, report.ProcessBudgets{}, &stdout, &stderr, watcher); code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
	})
	t.Run("collection error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		watcher := func(context.Context, string, metrics.Options, func(metrics.Result) bool) error {
			return metrics.ErrSampleBudget
		}
		if code := inspectWatch(context.Background(), "http://collector.invalid", "", metrics.Options{Duration: time.Minute, Interval: time.Second, Timeout: time.Second},
			"", false, false, report.ProcessBudgets{}, &stdout, &stderr, watcher); code != 2 || !strings.Contains(stderr.String(), "120 sample slots") {
			t.Fatalf("exit=%d stderr=%q", code, stderr.String())
		}
	})
}

func TestInspectWatchFramesAndJSONValidation(t *testing.T) {
	var out bytes.Buffer
	if err := writeWatchFrame(&out, []byte("frame"), true, true); err != nil || out.String() != "\x1b[H\x1b[2Jframe" {
		t.Fatalf("TTY frame = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := writeWatchFrame(&out, []byte("one"), false, true); err != nil {
		t.Fatal(err)
	}
	if err := writeWatchFrame(&out, []byte("two"), false, false); err != nil || out.String() != "one\ntwo" {
		t.Fatalf("non-TTY frames = %q, %v", out.String(), err)
	}
	if watchTerminal(&out) {
		t.Fatal("bytes.Buffer must not be a terminal")
	}
	for _, args := range [][]string{
		{"inspect", "--endpoint", "http://127.0.0.1:1/metrics", "--watch", "--format", "json"},
		{"diagnose", "--config", "../../testdata/audit.yaml", "--endpoint", "http://127.0.0.1:1/metrics", "--watch"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 2 || stdout.Len() != 0 {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"inspect", "--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "-watch") {
		t.Fatalf("help missing watch: %s", stdout.String())
	}
}

func TestInspectWatchLoopback(t *testing.T) {
	body := `# HELP target_info Target metadata
# TYPE target_info gauge
target_info{service_instance_id="fixture-instance"} 1
# HELP otelcol_exporter_queue_size Current size of the retry queue (in batches). [Alpha]
# TYPE otelcol_exporter_queue_size gauge
otelcol_exporter_queue_size{exporter="otlphttp/fixture",data_type="logs"} 4
# HELP otelcol_exporter_queue_capacity Fixed capacity of the retry queue (in batches). [Alpha]
# TYPE otelcol_exporter_queue_capacity gauge
otelcol_exporter_queue_capacity{exporter="otlphttp/fixture",data_type="logs"} 4
`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(2200*time.Millisecond, cancel)
	defer timer.Stop()
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := inspectWatch(ctx, srv.URL, "", metrics.Options{Duration: time.Minute, Interval: time.Second, Timeout: time.Second},
		"", false, false, report.ProcessBudgets{}, &stdout, &stderr, metrics.Watch)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	if strings.Count(stdout.String(), "OTEL LENS / INSPECT") < 2 || strings.Contains(stdout.String(), "\x1b[") {
		t.Fatalf("unexpected loopback watch output:\n%s", stdout.String())
	}
}
