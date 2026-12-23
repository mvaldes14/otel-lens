package otellens

import (
	"math"
	"sort"
	"strings"
	"time"
)

const (
	queueWarningThreshold  = 80.0
	queueCriticalThreshold = 95.0
)

type viewKey struct{ role, component, signal, transport, labels string }
type intervalValue struct{ delta, seconds float64 }
type findingKey struct{ component, signal, kind, identity string }
type queueState struct {
	component, signal                       string
	warningConsecutive, criticalConsecutive int
	highest                                 string
	peak, growthDelta, growthSeconds        float64
	hasPeak                                 bool
}

func analyze(samples []sample) result {
	r := result{attempted: len(samples)}
	podName, targetName := "", ""
	podNameAmbiguous, targetNameAmbiguous := false, false
	for _, s := range samples {
		if s.err != "" {
			continue
		}
		if s.podNameAmbiguous {
			podNameAmbiguous = true
		} else if s.podName != "" {
			if podName != "" && podName != s.podName {
				podNameAmbiguous = true
			}
			podName = s.podName
		}
		if s.targetNameAmbiguous {
			targetNameAmbiguous = true
		} else if s.targetName != "" {
			if targetName != "" && targetName != s.targetName {
				targetNameAmbiguous = true
			}
			targetName = s.targetName
		}
	}
	if !podNameAmbiguous && podName != "" {
		r.collectorName, r.collectorIdentityKind = podName, "pod"
	} else if !targetNameAmbiguous && targetName != "" {
		r.collectorName, r.collectorIdentityKind = targetName, "target"
	}
	previous := map[seriesKey]float64(nil)
	previousAt := time.Time{}
	series := map[seriesKey]intervalValue{}
	processorIntervals := map[seriesKey][]int{}
	queues := map[seriesKey]*queueState{}
	views := map[viewKey]*measurement{}
	first, last := time.Time{}, time.Time{}
	for sampleIndex, s := range samples {
		for _, m := range views {
			if m.role == "exporter" {
				m.queueObserved = false
				m.hasQueue = false
				m.queue = 0
				m.queueSize = 0
				m.queueCapacity = 0
				clear(m.queueSignals)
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
					if k.name == "processor_incoming_items" || k.name == "processor_outgoing_items" {
						processorIntervals[k] = append(processorIntervals[k], sampleIndex)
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
					r.hasQueueEvaluation = true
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
			if pct > queueWarningThreshold {
				q.warningConsecutive++
			} else {
				q.warningConsecutive = 0
			}
			if pct > queueCriticalThreshold {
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
			m := getView(views, viewKey{role: def.role, component: k.component, signal: rowSignal, transport: k.transport, labels: k.labels})
			if isThroughputMetric(k.name, def.role) {
				m.throughputObserved = true
			}
		}
		previous = s.values
		previousAt = s.at
	}
	if !first.IsZero() {
		r.elapsed = last.Sub(first).Seconds()
	}
	// Rates and failure findings share accumulated deltas by full series identity.
	largest := map[findingKey]float64{}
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
			m := getView(views, viewKey{role: def.role, component: k.component, signal: rowSignal, transport: k.transport, labels: k.labels})
			m.failures[counterViewKey(signal, kind)] = failureMeasurement{rate: stat.delta / stat.seconds, total: stat.delta}
			id := findingKey{k.component, signal, kind, k.labels}
			if stat.delta > largest[id] {
				largest[id] = stat.delta
			}
			r.hasDiagnosticEvidence = true
			switch {
			case def.role == "receiver" && kind == "refused":
				r.hasReceiverRefusalEvaluation = true
			case def.role == "exporter" && kind == "send":
				r.hasExporterSendFailureEvaluation = true
			case def.role == "exporter" && kind == "enqueue":
				r.hasExporterEnqueueFailureEvaluation = true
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
		m := getView(views, viewKey{role: def.role, component: k.component, signal: rowSignal, transport: k.transport, labels: k.labels})
		rate := stat.delta / stat.seconds
		if def.role == "processor" {
			processor := m.processors[signal]
			direction := processorDirection{rate: rate, intervals: processorIntervals[k], available: true}
			if k.name == "processor_incoming_items" {
				processor.incoming = direction
			} else {
				processor.outgoing = direction
			}
			if m.processors == nil {
				m.processors = map[string]processorMeasurement{}
			}
			m.processors[signal] = processor
		} else {
			m.rates[signal] = rate
			m.available[signal] = true
		}
	}
	for id, q := range queues {
		m := getView(views, viewKey{role: "exporter", component: id.component, signal: id.signal, labels: id.labels})
		if q.hasPeak {
			m.queuePeak = q.peak
			m.hasQueuePeak = true
			m.queueSeriesCount = 1
		}
		if q.growthSeconds > 0 {
			m.queueGrowth = q.growthDelta / q.growthSeconds
			m.hasQueueGrowth = true
		}
	}
	processResources(&r, samples, series)
	// Counter findings report the largest independent series delta, never a sum across series.
	for key, delta := range largest {
		if delta > 0 {
			r.issues = append(r.issues, issue{severity: "WARN", component: key.component, signal: key.signal, identity: key.identity, kind: key.kind, value: delta})
		}
	}
	// Queue state is keyed by full series identity, so recovered and concurrent queues retain separate findings.
	for id, q := range queues {
		if q.highest == "" {
			continue
		}
		r.issues = append(r.issues, issue{
			severity: q.highest, component: id.component, signal: id.signal,
			identity: id.labels, kind: "queue", value: q.peak,
		})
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
		key := findingKey{m.component, m.signal, "", m.identity}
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
		target.queueSeriesCount = q.queueSeriesCount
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
		if a.kind != b.kind {
			return a.kind < b.kind
		}
		if a.identity != b.identity {
			return a.identity < b.identity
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
			if !m.throughputObserved || m.identity != rows[indices[0]].identity {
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
			base.queueSeriesCount += m.queueSeriesCount
			for signal, rate := range m.rates {
				base.rates[signal] = rate
				base.available[signal] = m.available[signal]
			}
			for signal, present := range m.queueSignals {
				base.queueSignals[signal] = present
			}
			for key, failure := range m.failures {
				base.failures[key] = failure
			}
			remove[i] = true
		}
		base.signal = ""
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
			component: k.component, role: k.role, signal: k.signal, identity: k.labels, transport: k.transport,
			rates: map[string]float64{}, available: map[string]bool{}, queueSignals: map[string]bool{},
			failures: map[string]failureMeasurement{},
		}
		views[k] = m
	}
	return m
}
func isThroughputMetric(name, role string) bool {
	return role == "receiver" && strings.HasPrefix(name, "receiver_accepted_") || role == "processor" && (name == "processor_incoming_items" || name == "processor_outgoing_items") || role == "exporter" && strings.HasPrefix(name, "exporter_sent_")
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
