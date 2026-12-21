package main

import (
	"strings"
	"testing"
	"time"
)

func TestAnalyzeRefusalCounterIncrease(t *testing.T) {
	name := "otelcol_receiver_refused_log_records"
	s := []sample{{time.Unix(1, 0), map[string]float64{name + "|otlp|receiver=otlp": 3}}, {time.Unix(6, 0), map[string]float64{name + "|otlp|receiver=otlp": 9}}}
	r := analyze(s)
	if len(r.issues) != 1 || r.issues[0].value != "6" {
		t.Fatalf("issues=%+v", r.issues)
	}
}
func TestAnalyzeCounterResetDoesNotWarn(t *testing.T) {
	name := "otelcol_exporter_send_failed_spans"
	s := []sample{{time.Unix(1, 0), map[string]float64{name + "|exp|exporter=exp": 9}}, {time.Unix(6, 0), map[string]float64{name + "|exp|exporter=exp": 1}}}
	if got := analyze(s); len(got.issues) != 0 {
		t.Fatal(got.issues)
	}
}
func TestQueueNeedsTwoConsecutiveValidSamples(t *testing.T) {
	queue := func(size float64) sample {
		return sample{at: time.Now(), values: map[string]float64{"otelcol_exporter_queue_size|x|data_type=logs,exporter=exp": size, "otelcol_exporter_queue_capacity|x|data_type=logs,exporter=exp": 100}}
	}
	if got := queueIssues([]sample{queue(99)}); len(got) != 0 {
		t.Fatalf("one sample must not be sustained: %+v", got)
	}
	got := queueIssues([]sample{queue(82), queue(96)})
	if len(got) != 1 || got[0].severity != "CRITICAL" {
		t.Fatalf("got %+v", got)
	}
}
func TestReportNoHealthClaim(t *testing.T) {
	if strings.Contains(strings.ToLower(report(result{samples: 1})), "healthy") {
		t.Fatal("report must not claim health")
	}
}
