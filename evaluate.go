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
	component, signal                       string
	warningConsecutive, criticalConsecutive int
	highest                                 string
	peak, growthDelta, growthSeconds        float64
	hasPeak                                 bool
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
				m.queueSize = 0
				m.queueCapacity = 0
				m.hasQueueGrowth = false
				m.queueGrowth = 0
			}
		}
		if s.err != "" || len(s.values) == 0 {
			previous = nil
			for _, q := range queues {
				q.warningConsecutive = 0
				q.criticalConsecutive = 0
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
				r.hasValidInterval = true
				for k, value := range s.values {
					old, ok := previous[k]
					if !ok || value < old {
						continue
					}
					def, ok := lookupMetric(k.name)
					if !ok || !def.counter || (!isThroughputMetric(k.name, def.role) && !isFailureMetric(k.name) && k.name != "process_cpu_seconds") {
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
				q.warningConsecutive = 0
				q.criticalConsecutive = 0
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
			if id.component == "" || id.component == "unknown" || id.signal == "" || !okSize || !okCap || size < 0 || math.IsNaN(size) || math.IsInf(size, 0) || math.IsNaN(capacity) || math.IsInf(capacity, 0) {
				q.warningConsecutive = 0
				q.criticalConsecutive = 0
				continue
			}
			if capacity <= 0 {
				q.warningConsecutive = 0
				q.criticalConsecutive = 0
				continue
			}
			pct := size / capacity * 100
			m.queue = pct
			m.queueSize = size
			m.queueCapacity = capacity
			m.hasQueue = true
			m.queueSignals[id.signal] = true
			sizeKey := seriesKey{name: "exporter_queue_size", component: id.component, signal: id.signal, labels: id.labels}
			capacityKey := seriesKey{name: "exporter_queue_capacity", component: id.component, signal: id.signal, labels: id.labels}
			if previous != nil && s.at.After(previousAt) {
				oldSize, okSize := previous[sizeKey]
				oldCapacity, okCapacity := previous[capacityKey]
				elapsed := s.at.Sub(previousAt).Seconds()
				if okSize && okCapacity && oldSize >= 0 && oldCapacity > 0 && elapsed > 0 {
					r.hasDiagnosticEvidence = true
					if oldCapacity == capacity {
						q.growthDelta += size - oldSize
						q.growthSeconds += elapsed
					}
				}
			}
			if !q.hasPeak || pct > q.peak {
				q.peak = pct
				q.hasPeak = true
			}
			if pct > 80 {
				q.warningConsecutive++
			} else {
				q.warningConsecutive = 0
			}
			if pct > 95 {
				q.criticalConsecutive++
			} else {
				q.criticalConsecutive = 0
			}
			severity := ""
			if q.warningConsecutive >= 2 {
				severity = "WARN"
			}
			if q.criticalConsecutive >= 2 {
				severity = "CRITICAL"
			}
			if severityRank(severity) > severityRank(q.highest) {
				q.highest = severity
			}
		}
		for k := range s.values {
			def, ok := lookupMetric(k.name)
			if !ok || def.role == "process" {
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
			m := getView(views, viewKey{role: def.role, component: k.component, signal: rowSignal, labels: k.labels})
			if kind := failureKind(k.name); kind != "" {
				m.failureSeen[counterViewKey(signal, kind)] = true
			}
			if isThroughputMetric(k.name, def.role) {
				m.throughputObserved = true
				m.throughputSignals[signal] = true
			}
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
		if !ok || def.role == "process" {
			continue
		}
		if kind := failureKind(k.name); kind != "" {
			signal := def.signal
			rowSignal := ""
			if def.role == "exporter" {
				rowSignal = signal
			}
			m := getView(views, viewKey{role: def.role, component: k.component, signal: rowSignal, labels: k.labels})
			m.failures[counterViewKey(signal, kind)] = failureMeasurement{rate: stat.delta / stat.seconds, total: stat.delta}
			r.hasDiagnosticEvidence = true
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
		m.rates[signal] = stat.delta / stat.seconds
		m.available[signal] = true
	}
	for id, q := range queues {
		m := getView(views, viewKey{role: "exporter", component: id.component, signal: id.signal, labels: id.labels})
		if q.hasPeak {
			m.queuePeak = q.peak
			m.hasQueuePeak = true
		}
		if q.growthSeconds > 0 {
			m.queueGrowth = q.growthDelta / q.growthSeconds
			m.hasQueueGrowth = true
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
		id := findingKey{q.component, q.signal, "queue"}
		old, ok := queueFindings[id]
		severity, peak := q.highest, q.peak
		if ok {
			if severityRank(old.severity) > severityRank(severity) {
				severity = old.severity
			}
			if queuePeaks[id] > peak {
				peak = queuePeaks[id]
			}
		}
		threshold := ">80% sustained"
		if severity == "CRITICAL" {
			threshold = ">95% sustained"
		}
		queueFindings[id] = issue{severity, q.component, q.signal, "queue " + threshold, fmt.Sprintf("peak %.0f%%", peak)}
		queuePeaks[id] = peak
	}
	for _, v := range queueFindings {
		r.issues = append(r.issues, v)
	}
	for _, m := range views {
		r.components = append(r.components, *m)
	}
	// Join queue display only when component/signal identify one queue and one throughput row.
	queueRows, throughputRows := map[findingKey][]int{}, map[findingKey][]int{}
	for i, m := range r.components {
		if m.role != "exporter" {
			continue
		}
		key := findingKey{m.component, m.signal, ""}
		if m.queueObserved {
			queueRows[key] = append(queueRows[key], i)
		}
		if m.throughputObserved {
			throughputRows[key] = append(throughputRows[key], i)
		}
	}
	remove := map[int]bool{}
	for key, qi := range queueRows {
		ti := throughputRows[key]
		if len(qi) != 1 || len(ti) != 1 || qi[0] == ti[0] {
			continue
		}
		q := r.components[qi[0]]
		target := &r.components[ti[0]]
		if q.identity != target.identity {
			continue
		}
		target.queue = q.queue
		target.queueSize = q.queueSize
		target.queueCapacity = q.queueCapacity
		for signal, present := range q.queueSignals {
			target.queueSignals[signal] = present
		}
		target.queuePeak = q.queuePeak
		target.hasQueuePeak = q.hasQueuePeak
		target.hasQueue = q.hasQueue
		target.queueGrowth = q.queueGrowth
		target.hasQueueGrowth = q.hasQueueGrowth
		remove[qi[0]] = true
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
	r.components = collapseExporterRows(r.components)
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
func collapseExporterRows(rows []measurement) []measurement {
	byComponent := map[string][]int{}
	for i, m := range rows {
		if m.role == "exporter" {
			byComponent[m.component] = append(byComponent[m.component], i)
		}
	}
	remove := map[int]bool{}
	for _, indices := range byComponent {
		if len(indices) < 2 {
			continue
		}
		signalCount := map[string]int{}
		valid := true
		for _, i := range indices {
			m := rows[i]
			if !m.throughputObserved {
				valid = false
				break
			}
			signalCount[m.signal]++
		}
		for _, n := range signalCount {
			if n > 1 {
				valid = false
			}
		}
		base := rows[indices[0]]
		for _, i := range indices[1:] {
			m := rows[i]
			if m.hasQueue != base.hasQueue || m.queue != base.queue || m.queueSize != base.queueSize || m.queueCapacity != base.queueCapacity || m.hasQueuePeak != base.hasQueuePeak || m.queuePeak != base.queuePeak || m.hasQueueGrowth != base.hasQueueGrowth || m.queueGrowth != base.queueGrowth {
				valid = false
			}
		}
		if !valid {
			continue
		}
		for _, i := range indices[1:] {
			m := rows[i]
			for signal, rate := range m.rates {
				base.rates[signal] = rate
				base.available[signal] = m.available[signal]
			}
			for signal, present := range m.throughputSignals {
				base.throughputSignals[signal] = present
			}
			for signal, present := range m.queueSignals {
				base.queueSignals[signal] = present
			}
			for key, present := range m.failureSeen {
				base.failureSeen[key] = present
			}
			for key, failure := range m.failures {
				base.failures[key] = failure
			}
			remove[i] = true
		}
		base.signal = ""
		base.identity = ""
		rows[indices[0]] = base
	}
	if len(remove) == 0 {
		return rows
	}
	out := rows[:0]
	for i, m := range rows {
		if !remove[i] {
			out = append(out, m)
		}
	}
	return out
}
func getView(views map[viewKey]*measurement, k viewKey) *measurement {
	m := views[k]
	if m == nil {
		m = &measurement{
			component: k.component, role: k.role, signal: k.signal, identity: k.labels,
			rates: map[string]float64{}, available: map[string]bool{}, throughputSignals: map[string]bool{},
			failureSeen: map[string]bool{}, queueSignals: map[string]bool{}, failures: map[string]failureMeasurement{},
		}
		views[k] = m
	}
	return m
}
func isThroughputMetric(name, role string) bool {
	return role == "receiver" && strings.HasPrefix(name, "receiver_accepted_") || role == "processor" && name == "processor_incoming_items" || role == "exporter" && strings.HasPrefix(name, "exporter_sent_")
}
func failureKind(name string) string {
	switch {
	case strings.Contains(name, "refused_"):
		return "refused"
	case strings.Contains(name, "send_failed_"):
		return "send"
	case strings.Contains(name, "enqueue_failed_"):
		return "enqueue"
	default:
		return ""
	}
}
func isFailureMetric(name string) bool          { return failureKind(name) != "" }
func counterViewKey(signal, kind string) string { return signal + "\x00" + kind }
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
	cpuCount, cpuRate := 0, 0.0
	for k, stat := range series {
		if k.name == "process_cpu_seconds" && stat.seconds > 0 {
			cpuCount++
			cpuRate = stat.delta / stat.seconds
		}
	}
	r.hasCPU = cpuCount == 1
	if r.hasCPU {
		r.cpuAvg = cpuRate
	}
	prev := map[seriesKey]float64(nil)
	prevAt := time.Time{}
	rssPeakSet := false
	ambiguous := map[string]bool{}
	for _, s := range samples {
		if s.err != "" {
			prev = nil
			continue
		}
		r.hasRSS = false
		r.hasHeap = false
		r.hasUptime = false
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
				r.hasRSSPeak = true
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
		r.hasRSSPeak = false
	}
	if ambiguous["process_runtime_heap_alloc_bytes"] {
		r.hasHeap = false
	}
	if ambiguous["process_uptime"] {
		r.hasUptime = false
	}
}
