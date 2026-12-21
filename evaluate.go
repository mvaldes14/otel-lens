package main

import (
	"fmt"
	"sort"
	"strings"
)

func analyze(samples []sample) result {
	r := result{samples: len(samples)}
	if len(samples) == 0 {
		return r
	}
	r.elapsed = samples[len(samples)-1].at.Sub(samples[0].at).Seconds()
	cpuTotal, cpuTime := 0.0, 0.0
	for i := 1; i < len(samples); i++ {
		elapsed := samples[i].at.Sub(samples[i-1].at).Seconds()
		if elapsed <= 0 {
			continue
		}
		for id, current := range samples[i].values {
			if !strings.Contains(id, "process_cpu_seconds") {
				continue
			}
			if previous, ok := samples[i-1].values[id]; ok && current >= previous {
				rate := (current - previous) / elapsed
				cpuTotal += rate * elapsed
				cpuTime += elapsed
				if !r.hasCPU || rate > r.cpuPeak {
					r.cpuPeak = rate
				}
				r.hasCPU = true
			}
		}
	}
	if cpuTime > 0 {
		r.cpuAvg = cpuTotal / cpuTime
	}
	type agg struct {
		measurement
		counters map[string]float64
		previous map[string]float64
	}
	groups := map[string]*agg{}
	for _, s := range samples {
		for id, v := range s.values {
			parts := strings.SplitN(id, "|", 3)
			name := parts[0]
			d := definition(name)
			if d.role == "process" {
				processValue(&r, name, v)
				continue
			}
			component := "unknown"
			if len(parts) > 1 && parts[1] != "" {
				component = parts[1]
			}
			key := d.role + "|" + component + "|" + d.signal
			a := groups[key]
			if a == nil {
				a = &agg{measurement: measurement{component: component, role: d.role, signal: d.signal, rates: map[string]float64{}, values: map[string]float64{}}, counters: map[string]float64{}, previous: map[string]float64{}}
				groups[key] = a
			}
			base := strings.TrimPrefix(name, "otelcol_")
			base = strings.TrimSuffix(base, "_total")
			if d.counter {
				if prev, ok := a.previous[id]; ok && v >= prev && r.elapsed > 0 {
					a.rates[base] += (v - prev) / r.elapsed
					a.counters[base] += v - prev
				}
				a.previous[id] = v
			} else {
				a.values[base] = v
			}
		}
	}
	for _, a := range groups {
		a.hasQueue = a.values["exporter_queue_capacity"] > 0
		if a.hasQueue {
			a.queue = a.values["exporter_queue_size"] / a.values["exporter_queue_capacity"] * 100
		}
		r.components = append(r.components, a.measurement)
		evaluateCounters(&r, a.counters, a.measurement)
		if a.hasQueue && a.queue > 80 {
			sev := "WARN"
			if a.queue > 95 {
				sev = "CRITICAL"
			}
			r.issues = append(r.issues, issue{severity: sev, component: a.component, text: "queue reached", value: fmt.Sprintf("%.0f%%", a.queue)})
		}
	}
	sort.Slice(r.components, func(i, j int) bool {
		if r.components[i].role == r.components[j].role {
			return r.components[i].component < r.components[j].component
		}
		return r.components[i].role < r.components[j].role
	})
	return r
}
func processValue(r *result, name string, v float64) {
	switch {
	case strings.Contains(name, "cpu_seconds"):
		// CPU rate and sampled peak are calculated from adjacent scrapes above.
	case strings.Contains(name, "memory_rss"):
		r.hasRSS = true
		r.rss = v
		if v > r.rssPeak {
			r.rssPeak = v
		}
	case strings.Contains(name, "heap_alloc"):
		r.hasHeap = true
		r.heap = v
	case strings.Contains(name, "uptime"):
		r.hasUptime = true
		r.uptime = v
	}
}
func evaluateCounters(r *result, deltas map[string]float64, m measurement) {
	for name, n := range deltas {
		if n <= 0 {
			continue
		}
		if strings.Contains(name, "refused_") {
			r.issues = append(r.issues, issue{"WARN", m.component, m.signal, "refused", fmt.Sprintf("%.0f", n)})
		}
		if strings.Contains(name, "send_failed_") {
			r.issues = append(r.issues, issue{"WARN", m.component, m.signal, "send failures", fmt.Sprintf("%.0f", n)})
		}
		if strings.Contains(name, "enqueue_failed_") {
			r.issues = append(r.issues, issue{"WARN", m.component, m.signal, "enqueue failures", fmt.Sprintf("%.0f", n)})
		}
	}
}
