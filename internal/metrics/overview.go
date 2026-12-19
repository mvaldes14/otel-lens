package metrics

import (
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
)

type OverviewKind string

const (
	ReceiverAccepted OverviewKind = "receiver_accepted"
	ExporterSent     OverviewKind = "exporter_sent"
	ExporterQueue    OverviewKind = "exporter_queue"
	ProcessCPU       OverviewKind = "process_cpu"
	ProcessRSS       OverviewKind = "process_rss"
)

// OverviewIdentity is an opaque, comparable series key scoped to this endpoint.
// It includes source, metric kind, and all series labels, not report ordinals.
type OverviewIdentity struct {
	component OverviewComponent
	kind      OverviewKind
	labels    string
	context   string // private cross-family identity; populated only for finding evidence
}

// OverviewContextKey excludes only verified metric-specific dimensions. It is
// comparable but must not be rendered. It never replaces full series identity
// when evaluating a metric over time.
type OverviewContextKey struct {
	component OverviewComponent
	labels    string
}

func (id OverviewIdentity) ContextKey() (OverviewContextKey, bool) {
	return OverviewContextKey{id.component, id.context}, id.context != ""
}

// OverviewComponent keys component evidence within the sampled source. Its ID
// is untrusted: do not render it without validation and explicit opt-in.
type OverviewComponent struct {
	source, role, id string
}

func (id OverviewIdentity) Component() OverviewComponent { return id.component }
func (c OverviewComponent) ID() string                   { return c.id }

func (c OverviewComponent) Compare(other OverviewComponent) int {
	if n := strings.Compare(c.role, other.role); n != 0 {
		return n
	}
	if n := strings.Compare(c.id, other.id); n != 0 {
		return n
	}
	return strings.Compare(c.source, other.source)
}

type OverviewGroup struct {
	Kind   OverviewKind
	Role   string // receiver, exporter, or instance
	Signal string // logs for component evidence; empty for instance evidence
	Series []OverviewSeries
	Gaps   []string
}

type OverviewSeries struct {
	Identity OverviewIdentity
	Metric   string
	Latest   *OverviewPoint
	Windows  []OverviewWindow
	Gaps     []string
}

type OverviewPoint struct {
	At       time.Time
	Value    float64
	Capacity float64 // queue only
}

// OverviewWindow retains both valid adjacent observations. Value is a rate
// for counters, or a signed occupancy change in percentage points for queues.
type OverviewWindow struct {
	From, Through OverviewPoint
	Value         float64
}

type overviewProfile struct {
	kind      OverviewKind
	role      string
	names     [2]string // pinned 0.144.0, then pinned 0.166.0
	help      string
	valueType dto.MetricType
}

var overviewProfiles = [...]overviewProfile{
	{ReceiverAccepted, "receiver", [2]string{"otelcol_receiver_accepted_log_records_total", "otelcol_receiver_accepted_log_records"},
		"Number of log records successfully pushed into the pipeline. [Alpha]", dto.MetricType_COUNTER},
	{ExporterSent, "exporter", [2]string{"otelcol_exporter_sent_log_records_total", "otelcol_exporter_sent_log_records"},
		"Number of log record successfully sent to destination. [Alpha]", dto.MetricType_COUNTER},
	{ExporterQueue, "exporter", [2]string{QueueSizeFamily, QueueSizeFamily}, queueSizeHelp, dto.MetricType_GAUGE},
	{ProcessCPU, "instance", [2]string{"otelcol_process_cpu_seconds_total", "otelcol_process_cpu_seconds"},
		"Total CPU user and system time in seconds [Alpha]", dto.MetricType_COUNTER},
	{ProcessRSS, "instance", [2]string{"otelcol_process_memory_rss_bytes", "otelcol_process_memory_rss"},
		"Total physical memory (resident set size) [Alpha]", dto.MetricType_GAUGE},
}

var overviewQueueCapacity = overviewProfile{
	ExporterQueue, "exporter", [2]string{QueueCapacityFamily, QueueCapacityFamily}, queueCapacityHelp, dto.MetricType_GAUGE,
}

type overviewFrame struct {
	Sample
	source, gap  string
	profileIndex int
	uptime       *float64
	uptimeSeries string
	// Non-nil only for finding evidence, where component labels must also
	// agree with any resource dimensions shared with the sampled target.
	targetLabels map[string]string
}

func readOverviewFrame(s Sample) overviewFrame {
	f := overviewFrame{Sample: s}
	targetFamily := s.Families["target_info"]
	target, gap := readQueueTarget(targetFamily)
	switch {
	case s.Slot.IsZero() || s.CapturedAt.Before(s.Slot):
		f.gap = "invalid_capture_time"
	case gap == "missing":
		f.gap = "missing_source_metadata"
	case gap != "" || targetFamily.GetHelp() != "Target metadata":
		f.gap = "ambiguous_source_metadata"
	case target.service != "otelcol-contrib" || (target.release != "0.144.0" && target.release != "0.166.0"):
		f.gap = "unsupported_source_profile"
	default:
		var ok bool
		f.source, ok = labelIdentity(targetFamily.Metric[0].GetLabel())
		if !ok {
			f.gap = "ambiguous_source_metadata"
			return f
		}
		if target.release == "0.166.0" {
			f.profileIndex = 1
		}
		// Uptime is only optional restart evidence, never used for a value
		// or as a substitute for compatible target/series identity.
		uptime := [2]string{"otelcol_process_uptime_seconds_total", "otelcol_process_uptime"}
		family := s.Families[uptime[f.profileIndex]]
		if s.Families[uptime[1-f.profileIndex]] == nil && family.GetType() == dto.MetricType_COUNTER &&
			family.GetHelp() == "Uptime of the process [Alpha]" && len(family.GetMetric()) == 1 && instanceLabels(family.Metric[0]) {
			m := family.Metric[0]
			if id, ok := labelIdentity(m.GetLabel()); ok {
				f.uptime = overviewNumber(m, dto.MetricType_COUNTER)
				f.uptimeSeries = id
			}
		}
	}
	return f
}

func instanceLabels(m *dto.Metric) bool {
	// Do not treat a labelled component, replica, or resource series as the
	// sampled process. Only the pinned instrumentation scope keys are known.
	for _, label := range m.GetLabel() {
		switch label.GetName() {
		case "otel_scope_name":
			if label.GetValue() != "go.opentelemetry.io/collector/service" {
				return false
			}
		case "otel_scope_schema_url", "otel_scope_version":
		default:
			return false
		}
	}
	return true
}

func overviewNumber(m *dto.Metric, kind dto.MetricType) *float64 {
	if m.TimestampMs != nil {
		return nil
	}
	var v *float64
	if kind == dto.MetricType_COUNTER {
		if c := m.GetCounter(); c != nil {
			v = c.Value
		}
	} else if g := m.GetGauge(); g != nil {
		v = g.Value
	}
	if v == nil || *v < 0 || !finiteOverviewValue(*v) {
		return nil
	}
	return v
}

func finiteOverviewValue(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

type overviewReading struct {
	value, capacity float64
	gap             string
}

func readOverviewSeries(f overviewFrame, p overviewProfile, gaps map[string]bool) map[OverviewIdentity]overviewReading {
	name, alternate := p.names[f.profileIndex], p.names[1-f.profileIndex]
	family := f.Families[name]
	switch {
	case name != alternate && f.Families[alternate] != nil:
		if family == nil {
			gaps["incompatible_metric_alias"] = true
		} else {
			gaps["ambiguous_metric_aliases"] = true
		}
		return nil
	case len(family.GetMetric()) == 0:
		gaps["missing_metric_family"] = true
		return nil
	case (f.targetLabels != nil && family.Type == nil) || family.GetType() != p.valueType ||
		!p.acceptsHelp(f.profileIndex, family.GetHelp()) || family.GetUnit() != "":
		gaps["incompatible_metric_type_or_semantics"] = true
		return nil
	case p.role == "instance" && len(family.GetMetric()) != 1:
		gaps["ambiguous_instance_series"] = true
		return nil
	}
	series := make(map[OverviewIdentity]overviewReading)
	for _, m := range family.Metric {
		component := labelValue(m, p.role)
		typ, suffix, named := strings.Cut(component, "/")
		labels, valid := labelIdentity(m.GetLabel())
		switch p.kind {
		case ReceiverAccepted, OverviewReceiverRefusals:
			valid = valid && typ == "otlp" && labelValue(m, "transport") == "http"
		case ExporterSent, OverviewEnqueueFailures, OverviewSendFailures:
			valid = valid && typ == "otlphttp"
		case ExporterQueue:
			valid = valid && typ == "otlphttp" && labelValue(m, "data_type") == "logs"
		default:
			valid = valid && instanceLabels(m)
		}
		if p.role != "instance" {
			for _, label := range []string{"data_type", "otel_signal"} {
				if value := labelValue(m, label); value != "" && value != "logs" {
					valid = false
				}
			}
		}
		if !valid || (named && suffix == "") {
			gaps["unsupported_or_unattributed_series"] = true
			continue
		}
		id := OverviewIdentity{component: OverviewComponent{f.source, p.role, component}, kind: p.kind, labels: labels}
		if f.targetLabels != nil {
			id.context, valid = findingContextIdentity(f, p, m)
			if !valid {
				gaps["incompatible_finding_labels"] = true
				continue
			}
		}
		v := overviewNumber(m, p.valueType)
		switch _, duplicate := series[id]; {
		case duplicate:
			series[id] = overviewReading{gap: "ambiguous_metric_series"}
		case v == nil || (p.valueType == dto.MetricType_COUNTER && p.role != "instance" && !isExactCount(*v)):
			series[id] = overviewReading{gap: "invalid_metric_sample"}
		default:
			series[id] = overviewReading{value: *v}
		}
	}
	return series
}

func readOverviewQueues(f overviewFrame, p overviewProfile, gaps map[string]bool) map[OverviewIdentity]overviewReading {
	sizes := readOverviewSeries(f, p, gaps)
	capacities := readOverviewSeries(f, overviewQueueCapacity, gaps)
	queues := make(map[OverviewIdentity]overviewReading)
	maps.Copy(queues, sizes)
	maps.Copy(queues, capacities)
	var ambiguous map[OverviewComponent]bool
	if f.targetLabels != nil {
		ambiguous = make(map[OverviewComponent]bool)
		for _, gauge := range []map[OverviewIdentity]overviewReading{sizes, capacities} {
			seen := make(map[OverviewComponent]bool)
			for id := range gauge {
				component := id.Component()
				ambiguous[component] = ambiguous[component] || seen[component]
				seen[component] = true
			}
		}
	}
	for id := range queues {
		s, hasSize := sizes[id]
		c, hasCapacity := capacities[id]
		switch {
		case ambiguous[id.Component()]:
			queues[id] = overviewReading{gap: "ambiguous_queue_identity"}
		case s.gap != "":
			queues[id] = s
		case c.gap != "":
			queues[id] = c
		case !hasSize || !hasCapacity:
			queues[id] = overviewReading{gap: "missing_queue_counterpart"}
		case c.value <= 0 || s.value > c.value:
			queues[id] = overviewReading{gap: "invalid_queue_values"}
		default:
			queues[id] = overviewReading{value: s.value, capacity: c.value}
		}
	}
	return queues
}

type overviewTrack struct {
	OverviewSeries
	gaps     map[string]bool
	valid    int
	last     time.Time // slot of latest valid point
	lastPair time.Time // slot of latest valid interval
}

// ObserveOverview evaluates only the metric shapes verified in the pinned
// contrib fixtures. Observed metadata can narrow compatibility but cannot by
// itself establish metric semantics or attest to a live Collector binary.
func ObserveOverview(result Result, cadence time.Duration) []OverviewGroup {
	return observeOverview(result, cadence, false)
}

// ObserveFindingEvidence reuses overview normalization and interval tracking,
// but additionally verifies the label profiles needed for component findings.
// Neither legacy rule projections nor presentation ordinals are inputs.
func ObserveFindingEvidence(result Result, cadence time.Duration) []OverviewGroup {
	return observeOverview(result, cadence, true)
}

func observeOverview(result Result, cadence time.Duration, findings bool) []OverviewGroup {
	frames := make([]overviewFrame, 0, len(result.Samples))
	var lastSlot, lastCapture time.Time
	for _, s := range result.Samples {
		frame := readOverviewFrame(s)
		if findings && frame.gap == "" {
			target := s.Families["target_info"]
			if target.GetUnit() != "" {
				frame.gap = "ambiguous_source_metadata"
			} else {
				frame.targetLabels = labelMap(target.Metric[0])
			}
		}
		switch {
		case s.CapturedAt.After(lastCapture):
			lastCapture = s.CapturedAt
		case frame.gap == "":
			frame.gap = "non_monotonic_capture_time"
		}
		frames = append(frames, frame)
		if s.Slot.After(lastSlot) {
			lastSlot = s.Slot
		}
	}
	for _, d := range result.Diagnostics {
		if d.Slot.After(lastSlot) {
			lastSlot = d.Slot
		}
	}
	profiles := overviewProfiles[:]
	if findings {
		profiles = slices.Concat(profiles, overviewFailureProfiles[:])
	}
	groups := make([]OverviewGroup, 0, len(profiles))
	for _, p := range profiles {
		if findings && p.role == "instance" {
			continue
		}
		groups = append(groups, observeOverviewGroup(p, frames, cadence, lastSlot, len(result.Diagnostics) != 0))
	}
	return groups
}

func observeOverviewGroup(p overviewProfile, frames []overviewFrame, cadence time.Duration, lastSlot time.Time, collectionGap bool) OverviewGroup {
	group := OverviewGroup{Kind: p.kind, Role: p.role, Series: []OverviewSeries{}}
	if p.role != "instance" {
		group.Signal = "logs"
	}
	gaps := make(map[string]bool)
	if collectionGap {
		gaps["incomplete_collection"] = true
	}
	tracks := make(map[OverviewIdentity]*overviewTrack)
	var prev overviewFrame
	var previous map[OverviewIdentity]overviewReading
	for i, frame := range frames {
		var current map[OverviewIdentity]overviewReading
		switch {
		case frame.gap != "":
			gaps[frame.gap] = true
		case p.kind == ExporterQueue:
			current = readOverviewQueues(frame, p, gaps)
		default:
			current = readOverviewSeries(frame, p, gaps)
		}
		var pairGap string
		if i > 0 {
			pairGap = overviewPairGap(prev, frame, cadence)
			if pairGap != "" {
				gaps[pairGap] = true
			}
		}
		for id, reading := range current {
			t := tracks[id]
			if t == nil {
				t = &overviewTrack{OverviewSeries: OverviewSeries{Identity: id, Metric: p.names[frame.profileIndex]}, gaps: make(map[string]bool)}
				tracks[id] = t
			}
			if reading.gap != "" {
				t.gaps[reading.gap] = true
				continue
			}
			t.valid++
			t.last = frame.Slot
			t.Latest = &OverviewPoint{At: frame.CapturedAt.UTC(), Value: reading.value, Capacity: reading.capacity}
			if p.kind == ProcessRSS || pairGap != "" {
				continue
			}
			if prior, ok := previous[id]; ok && prior.gap == "" {
				t.compare(p.kind, prev.CapturedAt, frame, prior, reading)
			}
		}
		prev, previous = frame, current
	}
	for _, id := range slices.SortedFunc(maps.Keys(tracks), compareOverviewIdentity) {
		t := tracks[id]
		if t.valid < len(frames) {
			t.gaps["incomplete_series_observations"] = true
		}
		if p.kind != ProcessRSS && (len(t.Windows) == 0 || (p.kind == ExporterQueue && !t.lastPair.Equal(t.last))) {
			t.gaps["insufficient_interval"] = true
		}
		lastEvidence := t.last
		if p.valueType == dto.MetricType_COUNTER {
			lastEvidence = t.lastPair
		}
		if !lastEvidence.IsZero() && lastSlot.After(lastEvidence) {
			t.gaps["newer_evidence_unavailable"] = true
		}
		t.Gaps = overviewGapCodes(t.gaps)
		group.Series = append(group.Series, t.OverviewSeries)
	}
	if len(group.Series) == 0 {
		gaps["no_compatible_series"] = true
	}
	group.Gaps = overviewGapCodes(gaps)
	return group
}

func overviewPairGap(prev, current overviewFrame, cadence time.Duration) string {
	switch {
	case prev.gap != "" || current.gap != "":
		return "incompatible_source_or_capture"
	case cadence <= 0 || current.Slot.Sub(prev.Slot) != cadence:
		return "discontinuous_scrape_slots"
	case prev.source != current.source:
		return "source_identity_changed"
	case prev.uptime != nil && current.uptime != nil && prev.uptimeSeries == current.uptimeSeries && *current.uptime < *prev.uptime:
		return "process_restart_observed"
	default:
		return ""
	}
}

func (t *overviewTrack) compare(kind OverviewKind, from time.Time, current overviewFrame, before, after overviewReading) {
	var value float64
	switch {
	case kind == ExporterQueue:
		if before.capacity != after.capacity {
			t.gaps["queue_capacity_changed"] = true
			return
		}
		value = 100 * ((after.value - before.value) / after.capacity)
	case after.value < before.value:
		t.gaps["counter_reset"] = true
		return
	default:
		value = (after.value - before.value) / current.CapturedAt.Sub(from).Seconds()
	}
	if !finiteOverviewValue(value) {
		t.gaps["invalid_interval_value"] = true
		return
	}
	t.Windows = append(t.Windows, OverviewWindow{
		From:    OverviewPoint{At: from.UTC(), Value: before.value, Capacity: before.capacity},
		Through: OverviewPoint{At: current.CapturedAt.UTC(), Value: after.value, Capacity: after.capacity},
		Value:   value,
	})
	t.lastPair = current.Slot
}

func compareOverviewIdentity(a, b OverviewIdentity) int {
	if n := a.component.Compare(b.component); n != 0 {
		return n
	}
	return strings.Compare(a.labels, b.labels)
}

func overviewGapCodes(gaps map[string]bool) []string {
	return append([]string{}, slices.Sorted(maps.Keys(gaps))...)
}
