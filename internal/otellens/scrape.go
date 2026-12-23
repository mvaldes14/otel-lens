package otellens

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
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
		return sample{}, fmt.Errorf("metrics endpoint request failed")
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
	for name, family := range families {
		def, ok := lookupMetric(name)
		if !ok {
			continue
		}
		if def.counter && family.GetType() != dto.MetricType_COUNTER || !def.counter && family.GetType() != dto.MetricType_GAUGE {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := make([]string, 0, len(metric.GetLabel()))
			component, signal, signalMismatch := "", def.signal, false
			signalSeen := def.signal != ""
			for _, pair := range metric.GetLabel() {
				if pair.GetName() != "otel_signal" && pair.GetName() != "data_type" {
					labels = append(labels, fmt.Sprintf("%s=%q", pair.GetName(), pair.GetValue()))
				}
				if pair.GetName() == def.role {
					component = pair.GetValue()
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
			key := seriesKey{name: normalizeMetric(name), component: component, signal: signal, labels: strings.Join(labels, ",")}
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
	if len(out.values) == 0 {
		return sample{}, fmt.Errorf("endpoint returned no supported Collector metrics")
	}
	return out, nil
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
