package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/prometheus/common/expfmt"
	"github.com/prometheus/common/model"
)

type sample struct {
	at     time.Time
	values map[string]float64
}

func scrape(client *http.Client, endpoint string) (sample, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, endpoint, nil)
	if err != nil {
		return sample{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return sample{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sample{}, fmt.Errorf("metrics endpoint returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return sample{}, err
	}
	parser := expfmt.NewTextParser(model.UTF8Validation)
	families, err := parser.TextToMetricFamilies(bytes.NewReader(body))
	if err != nil {
		return sample{}, err
	}
	out := sample{at: time.Now(), values: map[string]float64{}}
	for name, family := range families {
		if !supported(name) {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := make([]string, 0, len(metric.GetLabel()))
			component := ""
			for _, pair := range metric.GetLabel() {
				labels = append(labels, pair.GetName()+"="+pair.GetValue())
				if pair.GetName() == componentLabel(name) {
					component = pair.GetValue()
				}
			}
			sort.Strings(labels)
			id := name + "|" + component + "|" + strings.Join(labels, ",")
			var v float64
			if metric.Counter != nil {
				v = metric.GetCounter().GetValue()
			} else if metric.Gauge != nil {
				v = metric.GetGauge().GetValue()
			} else {
				continue
			}
			out.values[id] = v
		}
	}
	return out, nil
}

func collect(endpoint string, duration, interval, timeout time.Duration) []sample {
	client := &http.Client{Timeout: timeout}
	end := time.Now().Add(duration)
	var samples []sample
	for {
		if s, err := scrape(client, endpoint); err == nil {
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
