package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScrapeParsesSupportedAndIgnoresOther(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`# HELP otelcol_receiver_refused_log_records_total refused
# TYPE otelcol_receiver_refused_log_records_total counter
otelcol_receiver_refused_log_records_total{receiver="otlp",transport="http"} 12
# HELP unrelated x
# TYPE unrelated gauge
unrelated 2
`))
	}))
	defer srv.Close()
	s, err := scrape(srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.values) != 1 {
		t.Fatalf("got %d values", len(s.values))
	}
	if !strings.Contains(strings.Join(keys(s.values), " "), "receiver=otlp") {
		t.Fatal(s.values)
	}
}
func TestScrapeRejectsHTTPFailure(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := scrape(srv.Client(), srv.URL); err == nil {
		t.Fatal("expected failure")
	}
}
func keys(m map[string]float64) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	return r
}
