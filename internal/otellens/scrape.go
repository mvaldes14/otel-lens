package otellens

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"sort"
	"strings"
	"syscall"
	"time"

	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

func scrape(client *http.Client, endpoint string) (sample, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, endpoint, nil)
	if err != nil {
		return sample{}, fmt.Errorf("invalid metrics endpoint URL")
	}
	resp, err := client.Do(req)
	if err != nil {
		return sample{}, metricsRequestError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sample{}, fmt.Errorf("metrics endpoint returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return sample{}, fmt.Errorf("failed reading metrics endpoint")
	}
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(bytes.NewReader(body))
	if err != nil {
		return sample{}, fmt.Errorf("invalid Prometheus exposition")
	}
	out := sample{at: time.Now(), values: map[seriesKey]float64{}}
	seen, ambiguous := map[seriesKey]bool{}, map[seriesKey]bool{}
	podNames, targetNames := map[string]bool{}, map[string]bool{}
	for name, family := range families {
		if name == "target_info" && family.GetType() == dto.MetricType_GAUGE {
			for _, metric := range family.GetMetric() {
				for _, pair := range metric.GetLabel() {
					switch pair.GetName() {
					case "k8s_pod_name", "pod_name":
						if safePodName(pair.GetValue()) {
							podNames[pair.GetValue()] = true
						} else {
							out.podNameAmbiguous = true
						}
					case "service_name":
						if safeTargetName(pair.GetValue()) {
							targetNames[pair.GetValue()] = true
						} else {
							out.targetNameAmbiguous = true
						}
					}
				}
			}
			continue
		}
		def, ok := lookupMetric(name)
		if !ok {
			continue
		}
		if def.counter && family.GetType() != dto.MetricType_COUNTER || !def.counter && family.GetType() != dto.MetricType_GAUGE {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := make([]string, 0, len(metric.GetLabel()))
			component, signal, transport, signalMismatch := "", def.signal, "", false
			transportSeen, transportMismatch := false, false
			signalSeen := def.signal != ""
			for _, pair := range metric.GetLabel() {
				if pair.GetName() != "otel_signal" && pair.GetName() != "data_type" {
					labels = append(labels, fmt.Sprintf("%s=%q", pair.GetName(), pair.GetValue()))
				}
				if pair.GetName() == def.role {
					component = pair.GetValue()
				}
				if def.role == "receiver" && pair.GetName() == "transport" {
					if transportSeen && transport != pair.GetValue() {
						transportMismatch = true
					}
					transport = pair.GetValue()
					transportSeen = true
				}
				if pair.GetName() == "otel_signal" || pair.GetName() == "data_type" {
					observed := normalizeSignal(pair.GetValue())
					if signalSeen && observed != signal {
						signalMismatch = true
					} else {
						signal = observed
						signalSeen = true
					}
				}
			}
			sort.Strings(labels)
			if signalMismatch {
				continue
			}
			if transportMismatch {
				transport = ""
			}
			if def.role != "process" && component == "" {
				component = "unknown"
			}
			var value float64
			switch {
			case metric.Counter != nil:
				value = metric.GetCounter().GetValue()
			case metric.Gauge != nil:
				value = metric.GetGauge().GetValue()
			default:
				continue
			}
			key := seriesKey{name: normalizeMetric(name), component: component, signal: signal, transport: transport, labels: strings.Join(labels, ",")}
			if ambiguous[key] {
				continue
			}
			if seen[key] {
				delete(out.values, key)
				ambiguous[key] = true
				continue
			}
			seen[key] = true
			if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
				continue
			}
			out.values[key] = value
		}
	}
	for podName := range podNames {
		if out.podName != "" && out.podName != podName {
			out.podNameAmbiguous = true
		}
		out.podName = podName
	}
	if out.podNameAmbiguous {
		out.podName = ""
	}
	for targetName := range targetNames {
		if out.targetName != "" && out.targetName != targetName {
			out.targetNameAmbiguous = true
		}
		out.targetName = targetName
	}
	if out.targetNameAmbiguous {
		out.targetName = ""
	}
	if len(out.values) == 0 {
		return sample{}, fmt.Errorf("endpoint returned no supported Collector metrics")
	}
	return out, nil
}

// metricsRequestError exposes only fixed causes, never transport error text or
// its wrapped chain: either can contain URLs, credentials, addresses, or bodies.
func metricsRequestError(err error) error {
	var dnsError *net.DNSError
	var certificateError *tls.CertificateVerificationError
	cause := ""
	// url.Error.Timeout only checks its immediate cause. Inspect the chain so
	// a contextual wrapper cannot hide a deeper network timeout.
	for wrapped := err; wrapped != nil; wrapped = errors.Unwrap(wrapped) {
		if networkError, ok := wrapped.(net.Error); ok && networkError.Timeout() {
			cause = "timeout"
			break
		}
	}
	switch {
	case cause == "timeout", errors.Is(err, context.DeadlineExceeded):
		cause = "timeout"
	case errors.Is(err, context.Canceled):
		cause = "request canceled"
	case errors.As(err, &dnsError):
		cause = "DNS lookup failed"
	case errors.Is(err, syscall.ECONNREFUSED):
		cause = "connection refused"
	case errors.Is(err, syscall.ECONNRESET):
		cause = "connection reset"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		cause = "network unreachable"
	case errors.As(err, &certificateError):
		cause = "TLS certificate verification failed"
	}
	message := "metrics endpoint request failed"
	if cause != "" {
		message += ": " + cause
	}
	return errors.New(message)
}

func safePodName(name string) bool {
	if name == "" || len(name) > 253 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '-' && r != '.' && r != '_' {
			return false
		}
	}
	return true
}

func safeTargetName(name string) bool {
	if name == "" || len(name) > 253 {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '-' && r != '.' && r != '_' && r != '/' {
			return false
		}
	}
	return true
}

func normalizeSignal(s string) string {
	switch s {
	case "log_records", "logs":
		return "logs"
	case "metric_points", "metric_data_points", "metrics":
		return "metrics"
	case "spans", "traces":
		return "traces"
	}
	return s
}

func collect(endpoint string, duration, interval, timeout time.Duration) []sample {
	client := &http.Client{Timeout: timeout}
	end := time.Now().Add(duration)
	var samples []sample
	for {
		s, err := scrape(client, endpoint)
		if err != nil {
			samples = append(samples, sample{at: time.Now(), err: err.Error()})
		} else {
			samples = append(samples, s)
		}
		if !time.Now().Before(end) {
			break
		}
		next := time.Now().Add(interval)
		if next.After(end) {
			next = end
		}
		time.Sleep(time.Until(next))
	}
	return samples
}
