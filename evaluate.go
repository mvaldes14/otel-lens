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
					a.rates[id] += (v - prev) / r.elapsed
					a.counters[id] += v - prev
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
	}
	r.issues = append(r.issues, queueIssues(samples)...)
	sort.Slice(r.issues, func(i, j int) bool {
		if r.issues[i].component == r.issues[j].component {
			return r.issues[i].text < r.issues[j].text
		}
		return r.issues[i].component < r.issues[j].component
	})
	sort.Slice(r.components, func(i, j int) bool {
		if r.components[i].role == r.components[j].role {
			return r.components[i].component < r.components[j].component
		}
		return r.components[i].role < r.components[j].role
	})
	return r
}
func queueIssues(samples []sample) []issue {
	type state struct {
		consecutive       int
		peak              float64
		component, signal string
	}
	states := map[string]*state{}
	for _, s := range samples {
		current := map[string]float64{}
		for id, value := range s.values {
			parts := strings.SplitN(id, "|", 3)
			if len(parts) != 3 {
				continue
			}
			name := strings.TrimPrefix(parts[0], "otelcol_")
			name = strings.TrimSuffix(name, "_total")
			if name != "exporter_queue_size" && name != "exporter_queue_capacity" {
				continue
			}
			current[name+"|"+parts[2]] = value
		}
		seen := map[string]bool{}
		for key, size := range current {
			if !strings.HasPrefix(key, "exporter_queue_size|") {
				continue
			}
			identity := strings.TrimPrefix(key, "exporter_queue_size|")
			cap, ok := current["exporter_queue_capacity|"+identity]
			st := states[identity]
			if st == nil {
				st = &state{}
				states[identity] = st
			}
			if !ok || cap <= 0 || size < 0 {
				st.consecutive = 0
				continue
			}
			pct := size / cap * 100
			if pct > 80 {
				st.consecutive++
				if pct > st.peak {
					st.peak = pct
				}
			} else {
				st.consecutive = 0
				st.peak = 0
			}
			st.component = "unknown"
			st.signal = ""
			for _, part := range strings.Split(identity, ",") {
				pair := strings.SplitN(part, "=", 2)
				if len(pair) != 2 {
					continue
				}
				if pair[0] == "exporter" {
					st.component = pair[1]
				}
				if pair[0] == "data_type" {
					st.signal = pair[1]
				}
			}
			seen[identity] = true
		}
		for identity, st := range states {
			if !seen[identity] {
				st.consecutive = 0
				st.peak = 0
			}
		}
	}
	byComponent := map[string]issue{}
	for _, st := range states {
		if st.consecutive < 2 {
			continue
		}
		sev := "WARN"
		if st.peak > 95 {
			sev = "CRITICAL"
		}
		key := st.component + "|" + st.signal
		old, ok := byComponent[key]
		if !ok || (sev == "CRITICAL" && old.severity != "CRITICAL") {
			byComponent[key] = issue{severity: sev, component: st.component, signal: st.signal, text: "queue reached", value: fmt.Sprintf("%.0f%%", st.peak)}
		}
	}
	out := make([]issue, 0, len(byComponent))
	for _, v := range byComponent {
		out = append(out, v)
	}
	return out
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
	// Keep series deltas separate; show largest matching series rather than inventing a combined total.
	largest := map[string]float64{}
	for id, n := range deltas {
		if n <= 0 {
			continue
		}
		name := strings.SplitN(id, "|", 2)[0]
		kind := ""
		switch {
		case strings.Contains(name, "refused_"):
			kind = "refused"
		case strings.Contains(name, "send_failed_"):
			kind = "send failures"
		case strings.Contains(name, "enqueue_failed_"):
			kind = "enqueue failures"
		}
		if n > largest[kind] {
			largest[kind] = n
		}
	}
	for kind, n := range largest {
		if kind != "" {
			r.issues = append(r.issues, issue{"WARN", m.component, m.signal, kind, fmt.Sprintf("%.0f", n)})
		}
	}
}
