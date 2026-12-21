package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type viewKey struct{ role, component, signal, labels string }
type intervalValue struct{ delta, seconds float64 }
type counterKey struct{ name, component, signal, labels string }
type findingKey struct{ component, signal, kind string }
type queueState struct {
	component, signal string
	consecutive       int
	highest           string
	peak              float64
}

func analyze(samples []sample) result {
	r := result{attempted: len(samples)}
	previous := map[seriesKey]float64(nil)
	previousAt := time.Time{}
	series := map[seriesKey]intervalValue{}
	counterDeltas := map[counterKey]float64{}
	queues := map[seriesKey]*queueState{}
	views := map[viewKey]*measurement{}
	first, last := time.Time{}, time.Time{}
	for _, s := range samples {
		for _, m := range views {
			if m.role == "exporter" {
				m.queueObserved = false
				m.hasQueue = false
				m.queue = 0
				m.hasQueueGrowth = false
				m.queueGrowth = 0
			}
		}
		if s.err != "" || len(s.values) == 0 {
			previous = nil
			for _, q := range queues {
				q.consecutive = 0
			}
			continue
		}
		r.samples++
		if first.IsZero() {
			first = s.at
		}
		last = s.at
		if previous != nil {
			elapsed := s.at.Sub(previousAt).Seconds()
			if elapsed > 0 {
				for k, value := range s.values {
					old, ok := previous[k]
					if !ok || value < old {
						continue
					}
					def, ok := lookupMetric(k.name)
					if !ok || !def.counter {
						continue
					}
					stat := series[k]
					stat.delta += value - old
					stat.seconds += elapsed
					series[k] = stat
					if isFailureMetric(k.name) {
						counterDeltas[counterKey{k.name, k.component, k.signal, k.labels}] += value - old
					}
				}
			}
		}
		// Match queue gauges by component, signal, complete labels, and scrape.
		gaugePairs := map[seriesKey]map[string]float64{}
		for k, v := range s.values {
			if k.name != "exporter_queue_size" && k.name != "exporter_queue_capacity" {
				continue
			}
			id := seriesKey{component: k.component, signal: k.signal, labels: k.labels}
			if gaugePairs[id] == nil {
				gaugePairs[id] = map[string]float64{}
			}
			gaugePairs[id][k.name] = v
		}
		for id, q := range queues {
			if _, ok := gaugePairs[id]; !ok {
				q.consecutive = 0
			}
		}
		for id, pair := range gaugePairs {
			q := queues[id]
			if q == nil {
				q = &queueState{component: id.component, signal: id.signal}
				queues[id] = q
			}
			size, okSize := pair["exporter_queue_size"]
			capacity, okCap := pair["exporter_queue_capacity"]
			vk := viewKey{role: "exporter", component: id.component, signal: id.signal, labels: id.labels}
			m := getView(views, vk)
			m.queueObserved = true
			if id.component == "" || id.component == "unknown" || id.signal == "" || !okSize || !okCap || capacity <= 0 || size < 0 || math.IsNaN(size) || math.IsInf(size, 0) || math.IsNaN(capacity) || math.IsInf(capacity, 0) {
				q.consecutive = 0
				continue
			}
			pct := size / capacity * 100
			m.queue = pct
			m.hasQueue = true
			sizeKey := seriesKey{name: "exporter_queue_size", component: id.component, signal: id.signal, labels: id.labels}
			capacityKey := seriesKey{name: "exporter_queue_capacity", component: id.component, signal: id.signal, labels: id.labels}
			if previous != nil && s.at.After(previousAt) {
				oldSize, okSize := previous[sizeKey]
				oldCapacity, okCapacity := previous[capacityKey]
				elapsed := s.at.Sub(previousAt).Seconds()
				if okSize && okCapacity && oldCapacity == capacity && elapsed > 0 {
					m.queueGrowth = (size - oldSize) / elapsed
					m.hasQueueGrowth = true
				}
			}
			if pct > 80 {
				q.consecutive++
				if q.consecutive >= 2 {
					severity := "WARN"
					if pct > 95 {
						severity = "CRITICAL"
					}
					if severityRank(severity) > severityRank(q.highest) {
						q.highest = severity
					}
					if pct > q.peak {
						q.peak = pct
					}
				}
			} else {
				q.consecutive = 0
			}
		}
		for k := range s.values {
			def, ok := lookupMetric(k.name)
			if !ok || def.role == "process" {
				continue
			}
			if !isThroughputMetric(k.name, def.role) {
				continue
			}
			signal := def.signal
			if def.role == "processor" {
				signal = k.signal
			}
			if signal == "" {
				continue
			}
			rowSignal := ""
			if def.role == "exporter" {
				rowSignal = signal
			}
			getView(views, viewKey{role: def.role, component: k.component, signal: rowSignal, labels: k.labels}).throughputObserved = true
		}
		previous = s.values
		previousAt = s.at
	}
	if !first.IsZero() {
		r.elapsed = last.Sub(first).Seconds()
	}
	// Rates average only valid adjacent intervals for each full series identity.
	for k, stat := range series {
		if stat.seconds <= 0 {
			continue
		}
		def, ok := lookupMetric(k.name)
		if !ok {
			continue
		}
		if k.name == "process_cpu_seconds" {
			if !r.hasCPU {
				r.cpuAvg = stat.delta / stat.seconds
				r.hasCPU = true
			}
			continue
		}
		if !isThroughputMetric(k.name, def.role) {
			continue
		}
		signal := def.signal
		if def.role == "processor" {
			signal = k.signal
		}
		rowSignal := ""
		if def.role == "exporter" {
			rowSignal = signal
		}
		m := getView(views, viewKey{role: def.role, component: k.component, signal: rowSignal, labels: k.labels})
		if def.role == "processor" && k.name == "processor_outgoing_items" {
			m.outgoingRates[signal] = stat.delta / stat.seconds
			m.outgoingAvailable[signal] = true
		} else {
			m.rates[signal] = stat.delta / stat.seconds
			m.available[signal] = true
		}
	}
	processResources(&r, samples, series)
	// Counter findings show largest independent series delta, never a sum across series.
	largest := map[findingKey]float64{}
	for key, delta := range counterDeltas {
		if delta <= 0 {
			continue
		}
		kind := ""
		switch {
		case strings.Contains(key.name, "refused_"):
			kind = "refused"
		case strings.Contains(key.name, "send_failed_"):
			kind = "send failures"
		case strings.Contains(key.name, "enqueue_failed_"):
			kind = "enqueue failures"
		}
		if kind == "" {
			continue
		}
		id := findingKey{key.component, key.signal, kind}
		if delta > largest[id] {
			largest[id] = delta
		}
	}
	for key, delta := range largest {
		r.issues = append(r.issues, issue{"WARN", key.component, key.signal, key.kind, fmt.Sprintf("%.0f", delta)})
	}
	// Preserve highest sustained severity even after a queue later recovers.
	queueFindings := map[findingKey]issue{}
	queuePeaks := map[findingKey]float64{}
	for _, q := range queues {
		if q.highest == "" {
			continue
		}
		id := findingKey{q.component, q.signal, "queue reached"}
		old, ok := queueFindings[id]
		if !ok || severityRank(q.highest) > severityRank(old.severity) || q.peak > queuePeaks[id] {
			queueFindings[id] = issue{q.highest, q.component, q.signal, "queue reached", fmt.Sprintf("%.0f%%", q.peak)}
			queuePeaks[id] = q.peak
		}
	}
	for _, v := range queueFindings {
		r.issues = append(r.issues, v)
	}
	for _, m := range views {
		r.components = append(r.components, *m)
	}
	// Queue labels include signal and exporter identity but omit destination labels. Join only when exactly one throughput row can receive it.
	remove := map[int]bool{}
	for i := range r.components {
		q := r.components[i]
		if q.role != "exporter" || !q.queueObserved || hasRate(q) {
			continue
		}
		candidate, count, queueCount := -1, 0, 0
		for j := range r.components {
			m := r.components[j]
			if m.role != "exporter" || m.component != q.component || m.signal != q.signal {
				continue
			}
			if m.queueObserved {
				queueCount++
			}
			if m.throughputObserved {
				candidate = j
				count++
			}
		}
		if count == 1 && queueCount == 1 {
			r.components[candidate].queue = q.queue
			r.components[candidate].hasQueue = q.hasQueue
			r.components[candidate].queueGrowth = q.queueGrowth
			r.components[candidate].hasQueueGrowth = q.hasQueueGrowth
			remove[i] = true
		}
	}
	if len(remove) > 0 {
		kept := r.components[:0]
		for i, m := range r.components {
			if !remove[i] {
				kept = append(kept, m)
			}
		}
		r.components = kept
	}
	sort.Slice(r.components, func(i, j int) bool {
		a, b := r.components[i], r.components[j]
		if a.role != b.role {
			return a.role < b.role
		}
		if a.component != b.component {
			return a.component < b.component
		}
		if a.signal != b.signal {
			return a.signal < b.signal
		}
		return a.identity < b.identity
	})
	sort.Slice(r.issues, func(i, j int) bool {
		a, b := r.issues[i], r.issues[j]
		if a.component != b.component {
			return a.component < b.component
		}
		if a.text != b.text {
			return a.text < b.text
		}
		return a.signal < b.signal
	})
	return r
}
func hasRate(m measurement) bool {
	for _, ok := range m.available {
		if ok {
			return true
		}
	}
	return false
}
func getView(views map[viewKey]*measurement, k viewKey) *measurement {
	m := views[k]
	if m == nil {
		m = &measurement{component: k.component, role: k.role, signal: k.signal, identity: k.labels, rates: map[string]float64{}, available: map[string]bool{}, outgoingRates: map[string]float64{}, outgoingAvailable: map[string]bool{}}
		views[k] = m
	}
	return m
}
func isThroughputMetric(name, role string) bool {
	return role == "receiver" && strings.HasPrefix(name, "receiver_accepted_") || role == "processor" && (name == "processor_incoming_items" || name == "processor_outgoing_items") || role == "exporter" && strings.HasPrefix(name, "exporter_sent_")
}
func isFailureMetric(name string) bool {
	return strings.Contains(name, "refused_") || strings.Contains(name, "send_failed_") || strings.Contains(name, "enqueue_failed_")
}
func severityRank(s string) int {
	if s == "CRITICAL" {
		return 2
	}
	if s == "WARN" {
		return 1
	}
	return 0
}
func processResources(r *result, samples []sample, series map[seriesKey]intervalValue) {
	cpuCount := 0
	for k, stat := range series {
		if k.name == "process_cpu_seconds" && stat.seconds > 0 {
			cpuCount++
			if stat.delta/stat.seconds > r.cpuAvg {
				r.cpuAvg = stat.delta / stat.seconds
			}
		}
	}
	r.hasCPU = cpuCount == 1
	prev := map[seriesKey]float64(nil)
	prevAt := time.Time{}
	rssPeakSet := false
	ambiguous := map[string]bool{}
	for _, s := range samples {
		if s.err != "" {
			prev = nil
			continue
		}
		current := map[seriesKey]float64{}
		resources := map[string][]struct {
			k seriesKey
			v float64
		}{}
		for k, v := range s.values {
			switch k.name {
			case "process_cpu_seconds":
				current[k] = v
			case "process_memory_rss", "process_runtime_heap_alloc_bytes", "process_uptime":
				resources[k.name] = append(resources[k.name], struct {
					k seriesKey
					v float64
				}{k, v})
			}
		}
		for name, points := range resources {
			if len(points) != 1 {
				ambiguous[name] = true
				continue
			}
			v := points[0].v
			switch name {
			case "process_memory_rss":
				if !rssPeakSet || v > r.rssPeak {
					r.rssPeak = v
				}
				r.rss = v
				r.hasRSS = true
				rssPeakSet = true
			case "process_runtime_heap_alloc_bytes":
				r.heap = v
				r.hasHeap = true
			case "process_uptime":
				r.uptime = v
				r.hasUptime = true
			}
		}
		if r.hasCPU && len(current) == 1 && prev != nil && s.at.After(prevAt) {
			for k, v := range current {
				if old, ok := prev[k]; ok && v >= old {
					rate := (v - old) / s.at.Sub(prevAt).Seconds()
					if rate > r.cpuPeak {
						r.cpuPeak = rate
					}
				}
			}
		}
		prev = current
		prevAt = s.at
	}
	if ambiguous["process_memory_rss"] {
		r.hasRSS = false
	}
	if ambiguous["process_runtime_heap_alloc_bytes"] {
		r.hasHeap = false
	}
	if ambiguous["process_uptime"] {
		r.hasUptime = false
	}
}
