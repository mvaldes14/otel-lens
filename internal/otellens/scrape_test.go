package otellens

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

type failingMetricsTransport struct{ err error }

func (transport failingMetricsTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, transport.err
}

func TestScrapeRedactsTransportErrors(t *testing.T) {
	const endpoint = "http://private-user:private-password@private-host/metrics?token=private-token"
	const sensitive = "private-secret\nbody: private-body\x1b[31m " + endpoint
	dialError := func(err error) error {
		return &net.OpError{
			Op: "dial", Net: "tcp", Source: &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 12345},
			Addr: &net.TCPAddr{IP: net.ParseIP("192.0.2.2"), Port: 8888},
			Err:  &os.SyscallError{Syscall: "connect", Err: err},
		}
	}
	for _, tc := range []struct {
		name  string
		err   error
		cause string
	}{
		{"unknown", errors.New(sensitive), ""},
		{"untyped_cause_words", errors.New("timeout: connection refused: DNS lookup failed " + sensitive), ""},
		{"deadline", context.DeadlineExceeded, "timeout"},
		{"network_timeout", dialError(syscall.ETIMEDOUT), "timeout"},
		{"canceled", context.Canceled, "request canceled"},
		{"dns", &net.DNSError{Err: sensitive, Name: "private-host", Server: "192.0.2.3", IsNotFound: true}, "DNS lookup failed"},
		{"dns_timeout", &net.DNSError{Err: sensitive, Name: "private-host", IsTimeout: true}, "timeout"},
		{"refused", dialError(syscall.ECONNREFUSED), "connection refused"},
		{"reset", dialError(syscall.ECONNRESET), "connection reset"},
		{"network_unreachable", dialError(syscall.ENETUNREACH), "network unreachable"},
		{"host_unreachable", dialError(syscall.EHOSTUNREACH), "network unreachable"},
		{"tls_certificate", &tls.CertificateVerificationError{Err: errors.New(sensitive)}, "TLS certificate verification failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, wrapped := range []bool{false, true} {
				transportError := tc.err
				if wrapped {
					transportError = fmt.Errorf("%s: %w", sensitive, &url.Error{Op: sensitive, URL: endpoint, Err: tc.err})
				}
				client := &http.Client{Transport: failingMetricsTransport{err: transportError}}
				_, err := scrape(client, endpoint)
				want := "metrics endpoint request failed"
				if tc.cause != "" {
					want += ": " + tc.cause
				}
				if err == nil || err.Error() != want {
					t.Fatalf("wrapped=%t: got %v, want %q", wrapped, err, want)
				}
				if errors.Unwrap(err) != nil {
					t.Fatal("sensitive transport error chain was retained")
				}
			}
		})
	}
}

func TestScrapeParsesSupportedAndIgnoresOther(t *testing.T) {
	const body = `# HELP otelcol_receiver_refused_log_records_total refused
# TYPE otelcol_receiver_refused_log_records_total counter
otelcol_receiver_refused_log_records_total{receiver="otlp",transport="http"} 12
# HELP unrelated x
# TYPE unrelated gauge
unrelated 2
`
	s := serveMetrics(t, body)
	if len(s.values) != 1 {
		t.Fatalf("got %d values", len(s.values))
	}
	for k, v := range s.values {
		if k.component != "otlp" || k.signal != "logs" || v != 12 {
			t.Fatalf("unexpected parsed series: %+v=%v", k, v)
		}
	}
}
func TestScrapePreservesProcessorComponentName(t *testing.T) {
	body := `# TYPE otelcol_processor_incoming_items counter
otelcol_processor_incoming_items{otel_signal="logs",processor="signozlogspipeline/pipeline_------------"} 42
`
	s := serveMetrics(t, body)
	for k := range s.values {
		if k.component != "signozlogspipeline/pipeline_------------" {
			t.Fatalf("processor name changed during scrape: %q", k.component)
		}
		return
	}
	t.Fatal("processor series missing")
}

func TestScrapeKeepsReceiverTransportAndTargetPodIdentityStructured(t *testing.T) {
	body := `# TYPE otelcol_receiver_accepted_spans counter
otelcol_receiver_accepted_spans{receiver="otlp",transport="grpc"} 2
# TYPE target_info gauge
target_info{k8s_pod_name="collector-0",service_name="/signoz-otel-collector"} 1
`
	s := serveMetrics(t, body)
	if s.podName != "collector-0" || s.podNameAmbiguous || s.targetName != "/signoz-otel-collector" || s.targetNameAmbiguous {
		t.Fatalf("pod identity=%q ambiguous=%v", s.podName, s.podNameAmbiguous)
	}
	for k := range s.values {
		if k.transport != "grpc" {
			t.Fatalf("transport not parsed structurally: %+v", k)
		}
	}
	if safePodName("collector-0\x1b[31m") || safePodName("") {
		t.Fatal("unsafe or empty pod identity accepted")
	}
}

func TestScrapeRejectsExplicitSignalConflict(t *testing.T) {
	body := `# TYPE otelcol_receiver_refused_log_records counter
otelcol_receiver_refused_log_records{receiver="otlp",data_type="traces"} 1
`
	_, err := serveMetricsErr(t, body)
	if err == nil || !strings.Contains(err.Error(), "no supported Collector metrics") {
		t.Fatalf("conflicting family and data_type signal accepted: %v", err)
	}
}

func TestScrapeRejectsConflictingSignalLabels(t *testing.T) {
	body := `# TYPE otelcol_processor_incoming_items counter
otelcol_processor_incoming_items{processor="batch",otel_signal="logs",data_type="traces"} 3
`
	_, err := serveMetricsErr(t, body)
	if err == nil || !strings.Contains(err.Error(), "no supported Collector metrics") {
		t.Fatalf("conflicting explicit signal labels accepted: %v", err)
	}
}

func TestScrapeRejectsHTTPAndUnrelatedEndpoints(t *testing.T) {
	bad := httptest.NewServer(http.NotFoundHandler())
	defer bad.Close()
	if _, err := scrape(bad.Client(), bad.URL); err == nil {
		t.Fatal("expected HTTP error")
	}
	_, unrelated := serveMetricsErr(t, "# TYPE unrelated gauge\nunrelated 2\n")
	if unrelated == nil || !strings.Contains(unrelated.Error(), "no supported Collector metrics") {
		t.Fatalf("got %v", unrelated)
	}
}
func TestScrapeRejectsAmbiguousNamingAliases(t *testing.T) {
	body := `# TYPE otelcol_receiver_accepted_log_records counter
otelcol_receiver_accepted_log_records{receiver="otlp"} 1
# TYPE otelcol_receiver_accepted_log_records_total counter
otelcol_receiver_accepted_log_records_total{receiver="otlp"} 1
`
	_, err := serveMetricsErr(t, body)
	if err == nil || !strings.Contains(err.Error(), "no supported Collector metrics") {
		t.Fatalf("got %v", err)
	}
}
func TestScrapeExistingCollectorCapture(t *testing.T) {
	body, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.166.0/healthy-1.prom")
	if err != nil {
		t.Fatal(err)
	}
	s := serveMetrics(t, string(body))
	found := map[string]bool{}
	for k := range s.values {
		found[k.name] = true
	}
	for _, name := range []string{"receiver_accepted_log_records", "exporter_sent_log_records", "process_cpu_seconds", "process_memory_rss", "process_runtime_heap_alloc_bytes", "process_uptime"} {
		if !found[name] {
			t.Errorf("capture missing supported family %q", name)
		}
	}
}
func TestScrapeProcessorSignalLabels(t *testing.T) {
	body, err := os.ReadFile("../../testdata/runtime/processor-items/contrib-0.166.0-helper/1.prom")
	if err != nil {
		t.Fatal(err)
	}
	s := serveMetrics(t, string(body))
	found := map[string]map[string]bool{}
	for k := range s.values {
		if k.name != "processor_incoming_items" && k.name != "processor_outgoing_items" {
			continue
		}
		if found[k.name] == nil {
			found[k.name] = map[string]bool{}
		}
		found[k.name][k.signal] = true
	}
	for _, metric := range []string{"processor_incoming_items", "processor_outgoing_items"} {
		for _, signal := range []string{"logs", "metrics", "traces"} {
			if !found[metric][signal] {
				t.Errorf("missing %s processor signal %s", metric, signal)
			}
		}
	}
}
func serveMetrics(t *testing.T, body string) sample {
	t.Helper()
	s, err := serveMetricsErr(t, body)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func serveMetricsErr(t *testing.T, body string) (sample, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	return scrape(srv.Client(), srv.URL)
}
func TestCollectKeepsFailedAttempts(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	samples := collect(srv.URL, 0, time.Second, time.Second)
	if len(samples) != 1 || samples[0].err == "" {
		t.Fatalf("samples=%+v", samples)
	}
}
