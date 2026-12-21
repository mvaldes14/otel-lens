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
func TestReportNoHealthClaim(t *testing.T) {
	if strings.Contains(strings.ToLower(report(result{samples: 1})), "healthy") {
		t.Fatal("report must not claim health")
	}
}
