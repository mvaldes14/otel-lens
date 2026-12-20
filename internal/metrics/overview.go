package metrics

import (
	"cmp"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	dto "github.com/prometheus/client_model/go"
)

type OverviewKind string

const (
	ReceiverAccepted       OverviewKind = "receiver_accepted"
	ExporterSent           OverviewKind = "exporter_sent"
	ExporterQueue          OverviewKind = "exporter_queue"
	ReceiverAcceptedPoints OverviewKind = "receiver_accepted_metric_points"
	ExporterSentPoints     OverviewKind = "exporter_sent_metric_points"
	ExporterMetricsQueue   OverviewKind = "exporter_queue_metrics"
	ReceiverAcceptedSpans  OverviewKind = "receiver_accepted_spans"
	ExporterSentSpans      OverviewKind = "exporter_sent_spans"
	ExporterTracesQueue    OverviewKind = "exporter_queue_traces"
	ExporterInFlight       OverviewKind = "exporter_in_flight"
	ProcessCPU             OverviewKind = "process_cpu"
	ProcessRSS             OverviewKind = "process_rss"
	ProcessHeap            OverviewKind = "process_heap_alloc"
	ProcessAllocRate       OverviewKind = "process_heap_allocation_rate"
	ProcessUptime          OverviewKind = "process_uptime"

	ExporterMetricsInFlight OverviewKind = "exporter_in_flight_metrics"
	ExporterTracesInFlight  OverviewKind = "exporter_in_flight_traces"
)

func (k OverviewKind) IsQueue() bool {
	return k == ExporterQueue || k == ExporterMetricsQueue || k == ExporterTracesQueue
}

func (k OverviewKind) IsInFlight() bool {
	return k == ExporterInFlight || k == ExporterMetricsInFlight || k == ExporterTracesInFlight
}

// OverviewIdentity is an opaque, comparable series key scoped to this endpoint.
// It includes the continuity segment, family spelling and complete series
// labels, not report ordinals.
type OverviewIdentity struct {
	component      OverviewComponent
	family, labels string
}

// OverviewComponent keys component evidence within a continuity segment. Its
// ID is untrusted: do not render it without validation and explicit opt-in.
type OverviewComponent struct {
	segment  int
	role, id string
	// A processor row may explicitly name its source independently of target_info.
	processorInstance string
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
	if n := cmp.Compare(c.segment, other.segment); n != 0 {
		return n
	}
	return strings.Compare(c.processorInstance, other.processorInstance)
}

type OverviewGroup struct {
	Kind   OverviewKind
	Role   string // receiver, processor, exporter, or instance
	Signal string // logs, metrics, or traces for component evidence; empty for instance evidence
	Series []OverviewSeries
	Gaps   []string

	// ProcessSourceAmbiguous blocks binding an operator budget to this
	// group. It does not change the legacy measurement projection.
	ProcessSourceAmbiguous bool
}

type OverviewSeries struct {
	Identity OverviewIdentity
	Metric   string
	Latest   *OverviewPoint
	Windows  []OverviewWindow
	Gaps     []string
	labels   map[string]string
}

type OverviewPoint struct {
	At       time.Time
	Value    float64
	Capacity float64 // queue only
}

// OverviewWindow retains both valid adjacent observations. Value is a rate
// for most counters, an event delta for batch triggers, signed bytes for
// RSS, or percentage-point change for queues.
type OverviewWindow struct {
	From, Through OverviewPoint
	Value         float64

	uniqueQueue bool
}

// InvestigationQueuePairs keeps validated queue pairs whose exporter and signal
// identify a single queue at both endpoints, independent of other observations.
func (s OverviewSeries) InvestigationQueuePairs() []OverviewWindow {
	var pairs []OverviewWindow
	for _, w := range s.Windows {
		if w.uniqueQueue {
			pairs = append(pairs, w)
		}
	}
	return pairs
}

// QueueTrend returns the net change in queue units per second over the latest
// valid pair ending at the displayed point. It is not gross enqueue or send rate.
func (s OverviewSeries) QueueTrend() (rate *OverviewWindow, secondsToFull *float64) {
	if s.Latest == nil || len(s.Windows) == 0 {
		return nil, nil
	}
	last := s.Windows[len(s.Windows)-1]
	if !last.Through.At.Equal(s.Latest.At) {
		return nil, nil
	}
	netRate := (last.Through.Value - last.From.Value) / last.Through.At.Sub(last.From.At).Seconds()
	if !finiteOverviewValue(netRate) {
		return nil, nil
	}
	rate = &OverviewWindow{From: last.From, Through: last.Through, Value: netRate}
	if netRate <= 0 || last.Through.Value >= last.Through.Capacity || slices.Contains(s.Gaps, "newer_evidence_unavailable") {
		return rate, nil
	}
	// Require at least three consecutive rising points at unchanged capacity.
	// Don't project farther than the length of the observed rising trend.
	first := last.From
	points := 2
	for i := len(s.Windows) - 2; i >= 0; i-- {
		w := s.Windows[i]
		if w.Through != first || w.Through.Value <= w.From.Value {
			break
		}
		first = w.From
		points++
	}
	elapsed := last.Through.At.Sub(first.At).Seconds()
	growth := (last.Through.Value - first.Value) / elapsed
	eta := (last.Through.Capacity - last.Through.Value) / growth
	if points < 3 || !finiteOverviewValue(growth) || !finiteOverviewValue(eta) || eta <= 0 || eta > elapsed {
		return rate, nil
	}
	return rate, &eta
}

// MatchesQueueSample links an exact queue identity and sample within this
// continuity segment without returning any of the labels to callers.
func (s OverviewSeries) MatchesQueueSample(labels map[string]string, at time.Time) bool {
	return s.Metric == QueueSizeFamily && len(labels) != 0 && maps.Equal(s.labels, labels) &&
		slices.ContainsFunc(s.Windows, func(w OverviewWindow) bool { return w.Through.At.Equal(at) })
}

// MatchesExporter compares runtime identity without exposing series labels.
func (s OverviewSeries) MatchesExporter(labels map[string]string) bool {
	return s.Identity.component.role == "exporter" && CompatibleSharedLabels(s.labels, labels)
}

// MatchesExporterFailure verifies the emitter dimensions after accounting for
// the signal encoded by a vetted failure family and the detailed send labels
// observed on that instrument. Extra, unexplained dimensions are not joined.
func (s OverviewSeries) MatchesExporterFailure(labels map[string]string, signal string, kind CounterKind) bool {
	if s.Metric != QueueSizeFamily || s.labels["data_type"] != signal ||
		s.labels["exporter"] == "" || s.labels["exporter"] != labels["exporter"] || !s.MatchesExporter(labels) {
		return false
	}
	for key := range s.labels {
		if key == "data_type" || key == "otel_signal" {
			continue
		}
		if _, shared := labels[key]; !shared {
			return false
		}
	}
	for key, value := range labels {
		if key == "data_type" || key == "otel_signal" {
			if value != signal {
				return false
			}
			continue
		}
		if _, shared := s.labels[key]; shared {
			continue
		}
		switch key {
		case "error_type", "error_permanent", "server_address", "server_port", "url_path":
			if kind != SendFailures {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func CompatibleSharedLabels(a, b map[string]string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for key, value := range a {
		if other, ok := b[key]; ok && other != value {
			return false
		}
	}
	return true
}

// CPUConsumption summarizes the most recent contiguous run of valid rate
// intervals. Peak is an interval average, not an instantaneous maximum.
func (s OverviewSeries) CPUConsumption() (average, peak *OverviewWindow) {
	windows := s.latestContinuousWindows()
	if len(windows) == 0 {
		return nil, nil
	}
	first, last := windows[0].From, windows[len(windows)-1].Through
	high := windows[0]
	for _, w := range windows[1:] {
		if w.Value > high.Value {
			high = w
		}
	}
	return &OverviewWindow{From: first, Through: last, Value: (last.Value - first.Value) / last.At.Sub(first.At).Seconds()}, &high
}

// RSSGrowth is a signed net change in resident bytes, not an allocation
// rate. Its run must end at the reported RSS point.
func (s OverviewSeries) RSSGrowth() *OverviewWindow {
	windows := s.latestContinuousWindows()
	if len(windows) == 0 || s.Latest == nil || !windows[len(windows)-1].Through.At.Equal(s.Latest.At) {
		return nil
	}
	first, last := windows[0].From, windows[len(windows)-1].Through
	return &OverviewWindow{From: first, Through: last, Value: last.Value - first.Value}
}

func (s OverviewSeries) latestContinuousWindows() []OverviewWindow {
	i := max(0, len(s.Windows)-1)
	for i > 0 && s.Windows[i-1].Through.At.Equal(s.Windows[i].From.At) {
		i--
	}
	return s.Windows[i:]
}

// Keep type, HELP and unit evidence together. Prometheus text 0.0.4 has no
// separate unit declaration: units come from verified instrument metadata
// and compatible HELP, with only these known exposition spellings.
type overviewFamily struct {
	names     []string
	help      string
	valueType dto.MetricType
}

type overviewProfile struct {
	kind         OverviewKind
	role, signal string
	overviewFamily
}

func receiverOverview(kind OverviewKind, signal, suffix, items string) overviewProfile {
	name := "otelcol_receiver_accepted_" + suffix
	return overviewProfile{kind, "receiver", signal, overviewFamily{[]string{name, name + "_total"},
		"Number of " + items + " successfully pushed into the pipeline.", dto.MetricType_COUNTER}}
}

func exporterOverview(kind OverviewKind, signal, suffix, items string) overviewProfile {
	name := "otelcol_exporter_sent_" + suffix
	return overviewProfile{kind, "exporter", signal, overviewFamily{[]string{name, name + "_total"},
		"Number of " + items + " successfully sent to destination.", dto.MetricType_COUNTER}}
}

func queueOverview(kind OverviewKind, signal string) overviewProfile {
	return overviewProfile{kind, "exporter", signal, queueSizeProfile}
}

const ExporterInFlightFamily = "otelcol_exporter_in_flight_requests"

func inFlightOverview(kind OverviewKind, signal string) overviewProfile {
	return overviewProfile{kind, "exporter", signal, overviewFamily{[]string{ExporterInFlightFamily},
		"Number of export requests currently in-flight (including retry backoff). [Development]", dto.MetricType_GAUGE}}
}

var overviewProfiles = [...]overviewProfile{
	receiverOverview(ReceiverAccepted, "logs", "log_records", "log records"),
	exporterOverview(ExporterSent, "logs", "log_records", "log record"),
	queueOverview(ExporterQueue, "logs"),
	inFlightOverview(ExporterInFlight, "logs"),
	receiverOverview(ReceiverAcceptedPoints, "metrics", "metric_points", "metric points"),
	exporterOverview(ExporterSentPoints, "metrics", "metric_points", "metric points"),
	queueOverview(ExporterMetricsQueue, "metrics"),
	receiverOverview(ReceiverAcceptedSpans, "traces", "spans", "spans"),
	exporterOverview(ExporterSentSpans, "traces", "spans", "spans"),
	queueOverview(ExporterTracesQueue, "traces"),
	{ProcessCPU, "instance", "", overviewCPU},
	{ProcessRSS, "instance", "", overviewRSS},
	{ProcessHeap, "instance", "", overviewFamily{[]string{"otelcol_process_runtime_heap_alloc", "otelcol_process_runtime_heap_alloc_bytes"},
		"Bytes of allocated heap objects (see 'go doc runtime.MemStats.HeapAlloc') [Alpha]", dto.MetricType_GAUGE}},
	{ProcessAllocRate, "instance", "", overviewFamily{[]string{"otelcol_process_runtime_total_alloc", "otelcol_process_runtime_total_alloc_total", "otelcol_process_runtime_total_alloc_bytes", "otelcol_process_runtime_total_alloc_bytes_total"},
		"Cumulative bytes allocated for heap objects (see 'go doc runtime.MemStats.TotalAlloc') [Alpha]", dto.MetricType_COUNTER}},
	{ProcessUptime, "instance", "", overviewUptime},
	inFlightOverview(ExporterMetricsInFlight, "metrics"),
	inFlightOverview(ExporterTracesInFlight, "traces"),
}

var (
	overviewCPU = overviewFamily{[]string{"otelcol_process_cpu_seconds", "otelcol_process_cpu_seconds_total"},
		"Total CPU user and system time in seconds [Alpha]", dto.MetricType_COUNTER}
	overviewRSS = overviewFamily{[]string{"otelcol_process_memory_rss", "otelcol_process_memory_rss_bytes"},
		"Total physical memory (resident set size) [Alpha]", dto.MetricType_GAUGE}
	overviewUptime = overviewFamily{
		[]string{"otelcol_process_uptime", "otelcol_process_uptime_total", "otelcol_process_uptime_seconds", "otelcol_process_uptime_seconds_total"},
		"Uptime of the process [Alpha]", dto.MetricType_COUNTER,
	}
)

// Ignore editorial changes to HELP, not changes to what is measured. Keep
// unrecognized descriptions (including missing HELP) out of known mappings.
func normalizedOverviewHelp(help string) string {
	help = strings.ToLower(strings.Join(strings.Fields(help), " "))
	help = strings.TrimSuffix(help, ".")
	for _, stability := range []string{" [development]", " [alpha]", " [beta]", " [stable]", " [deprecated]"} {
		if body, ok := strings.CutSuffix(help, stability); ok {
			help = body
			break
		}
	}
	return strings.TrimSuffix(help, ".")
}

func (p overviewFamily) matchesHelp(help string) bool {
	got := normalizedOverviewHelp(help)
	want := normalizedOverviewHelp(p.help)
	if want == "number of log record successfully sent to destination" {
		return got == want || got == "number of log records successfully sent to destination"
	}
	return got == want
}

func (p overviewFamily) resolve(families map[string]*dto.MetricFamily) (*dto.MetricFamily, string) {
	var chosen *dto.MetricFamily
	var spelling string
	for _, name := range p.names {
		if f := families[name]; f != nil {
			if chosen != nil {
				return nil, "ambiguous_metric_aliases"
			}
			chosen, spelling = f, name
		}
	}
	switch {
	case len(chosen.GetMetric()) == 0:
		return nil, "missing_metric_family"
	case chosen.GetName() != spelling || chosen.Type == nil || chosen.GetType() != p.valueType || !p.matchesHelp(chosen.GetHelp()) || chosen.GetUnit() != "":
		return nil, "incompatible_metric_type_or_semantics"
	default:
		return chosen, ""
	}
}

type overviewFrame struct {
	Sample
	segment       int // private ordinal; not an instance identity
	instance, gap string
	sourceBreak   string // applies to the interval ending at this sample
	uptime        *float64
	uptimeSeries  string
}

func readOverviewFrame(s Sample) overviewFrame {
	f := overviewFrame{Sample: s}
	if s.Slot.IsZero() || s.CapturedAt.Before(s.Slot) {
		f.gap = "invalid_capture_time"
		return f
	}
	// Only a compatible singleton identity or uptime drop can corroborate
	// source changes. Source metadata is never used to enable a metric.
	targetFamily := s.Families["target_info"]
	if target, gap := readQueueTarget(targetFamily); gap == "" && normalizedOverviewHelp(targetFamily.GetHelp()) == "target metadata" && targetFamily.GetUnit() == "" {
		if _, ok := labelIdentity(targetFamily.Metric[0].GetLabel()); ok {
			f.instance = target.instance
		}
	}
	family, _ := overviewUptime.resolve(s.Families)
	if len(family.GetMetric()) == 1 && instanceLabels(family.Metric[0]) {
		m := family.Metric[0]
		if id, ok := labelIdentity(m.GetLabel()); ok {
			f.uptime = overviewNumber(m, dto.MetricType_COUNTER)
			f.uptimeSeries = family.GetName() + id
		}
	}
	return f
}

func instanceLabels(m *dto.Metric) bool {
	// Scalar series may only carry the known instrumentation scope keys.
	for _, label := range m.GetLabel() {
		if !instanceScopeLabel(label) {
			return false
		}
	}
	return true
}

func instanceScopeLabel(label *dto.LabelPair) bool {
	switch label.GetName() {
	case "otel_scope_name":
		return label.GetValue() == "go.opentelemetry.io/collector/service"
	case "otel_scope_schema_url", "otel_scope_version":
		return true
	default:
		return false
	}
}

func overviewNumber(m *dto.Metric, kind dto.MetricType) *float64 {
	if m == nil || m.TimestampMs != nil {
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
	labels          map[string]string
	processResource map[string]string // corroboration only; identity uses all series labels
	uniqueQueue     bool              // investigation eligibility, not legacy queue evidence
}

// Collector component.ID syntax in the pinned sources. Rendering an ID has
// a separate, narrower allowlist and requires explicit text opt-in.
var (
	overviewComponentType = regexp.MustCompile(`^[a-zA-Z][0-9a-zA-Z_]{0,62}$`)
	overviewComponentName = regexp.MustCompile(`^[^\pZ\pC\pS]+$`)
)

func validOverviewComponent(id string) bool {
	typ, name, named := strings.Cut(id, "/")
	return overviewComponentType.MatchString(typ) && (!named || (len(name) <= 1024 && overviewComponentName.MatchString(name)))
}

func readOverviewSeries(f overviewFrame, p overviewProfile, gaps map[string]bool) map[OverviewIdentity]overviewReading {
	family, gap := p.resolve(f.Families)
	if gap != "" {
		gaps[gap] = true
		return nil
	}
	if p.role == "instance" && len(family.Metric) != 1 {
		gaps["ambiguous_instance_series"] = true
		return nil
	}
	spelling := family.GetName()
	series := make(map[OverviewIdentity]overviewReading)
	for _, m := range family.Metric {
		component := OverviewComponent{segment: f.segment, role: p.role}
		var resource map[string]string
		labels, valid := labelIdentity(m.GetLabel())
		if p.kind.isBatchObservation() {
			component.id = labelValue(m, "processor")
			component.processorInstance = labelValue(m, "service_instance_id")
			if gap := batchSeriesGap(f, m, component); gap != "" {
				gaps[gap] = true
				continue
			}
		} else if p.role == "processor" {
			signal := labelValue(m, "otel_signal")
			if signal != p.signal {
				if !processorSignal(signal) {
					gaps["unsupported_or_unattributed_series"] = true
				}
				continue
			}
			component.id = labelValue(m, "processor")
			component.processorInstance = labelValue(m, "service_instance_id")
			valid = valid && validProcessorLabels(m, component.id, signal)
			if valid && component.processorInstance != "" && f.instance != "" && component.processorInstance != f.instance {
				gaps["conflicting_source_identity"] = true
				continue
			}
		} else if p.role == "instance" {
			if valid && p.measuresProcessResources() && !instanceLabels(m) {
				resource, gap = readProcessResource(f, p.kind, m)
				if gap != "" {
					gaps[gap] = true
					continue
				}
			} else {
				valid = valid && instanceLabels(m)
			}
		} else {
			dataType := labelValue(m, "data_type")
			if p.kind.IsInFlight() && dataType != p.signal {
				if !queueSignal(dataType) {
					gaps["unsupported_or_unattributed_series"] = true
				}
				continue
			}
			component.id = labelValue(m, p.role)
			valid = valid && validOverviewComponent(component.id)
			if p.kind == ExporterMetricsInFlight || p.kind == ExporterTracesInFlight {
				// Reject conflicting component roles on the new signal profiles.
				valid = valid && labelValue(m, "receiver") == "" && labelValue(m, "processor") == ""
			}
			for _, label := range []string{"data_type", "otel_signal"} {
				if value := labelValue(m, label); value != "" && value != p.signal {
					valid = false
				}
			}
			if p.role == "receiver" {
				// Receiver helper identifies operations by receiver and transport;
				// transport can be explicitly empty.
				valid = valid && slices.ContainsFunc(m.GetLabel(), func(l *dto.LabelPair) bool { return l.GetName() == "transport" })
			}
		}
		if !valid {
			gaps["unsupported_or_unattributed_series"] = true
			continue
		}
		id := OverviewIdentity{component, spelling, labels}
		v := overviewNumber(m, p.valueType)
		switch _, duplicate := series[id]; {
		case duplicate:
			series[id] = overviewReading{gap: "ambiguous_metric_series"}
		case v == nil || ((p.signal != "" || p.kind.isBatchObservation()) && !isExactCount(*v)):
			series[id] = overviewReading{gap: "invalid_metric_sample"}
		default:
			reading := overviewReading{value: *v, processResource: resource}
			if p.role != "instance" {
				reading.labels = labelMap(m)
			}
			series[id] = reading
		}
	}
	if p.role == "processor" && p.signal != "" && len(series) == 0 {
		gaps["missing_signal_series"] = true
	}
	return series
}

func readOverviewQueues(f overviewFrame, queues QueueFrame, p overviewProfile, gaps map[string]bool) map[OverviewIdentity]overviewReading {
	for _, gap := range queues.groupGaps[p.signal] {
		gaps[gap] = true
	}
	series := make(map[OverviewIdentity]overviewReading)
	counts := make(map[string]int)
	for _, q := range queues.Queues {
		if q.Signal == p.signal {
			counts[q.ExporterID]++
		}
	}
	for key, q := range queues.Queues {
		if q.Signal != p.signal {
			continue
		}
		component := OverviewComponent{segment: f.segment, role: p.role, id: q.ExporterID}
		id := OverviewIdentity{component, QueueSizeFamily, key}
		gap := q.Gap
		switch gap {
		case "ambiguous_queue_pair":
			gap = "ambiguous_metric_series"
		case "missing_queue_pair":
			gap = "missing_queue_counterpart" // existing overview gap code
		}
		instance, explicitlyLabeled := q.Labels["service_instance_id"]
		consistentInstance := !explicitlyLabeled || (strings.TrimSpace(instance) != "" && (f.instance == "" || f.instance == instance))
		series[id] = overviewReading{value: q.Size, capacity: q.Capacity, gap: gap, labels: q.Labels,
			uniqueQueue: counts[q.ExporterID] == 1 && consistentInstance}
	}
	return series
}

type overviewTrack struct {
	OverviewSeries
	gaps     map[string]bool
	valid    int
	last     time.Time // slot of latest valid point
	lastPair time.Time // slot of latest valid interval
}

// ObserveOverview interprets only vetted metric shapes, independently of
// observed (or claimed) release and distribution metadata.
func ObserveOverview(result Result, cadence time.Duration) []OverviewGroup {
	return ObserveOverviewWithQueues(result, cadence, NormalizeQueues(result.Samples, ""))
}

// ObserveOverviewWithQueues projects the same queue pairs used by RUN001.
func ObserveOverviewWithQueues(result Result, cadence time.Duration, queues QueueData) []OverviewGroup {
	lastSlot := overviewLastSlot(result)
	groups := make([]OverviewGroup, 0, len(overviewProfiles))
	for _, p := range overviewProfiles {
		groups = append(groups, observeOverviewGroup(p, queues, cadence, lastSlot, len(result.Diagnostics) != 0))
	}
	return groups
}

func overviewLastSlot(result Result) time.Time {
	var lastSlot time.Time
	for _, s := range result.Samples {
		if s.Slot.After(lastSlot) {
			lastSlot = s.Slot
		}
	}
	for _, d := range result.Diagnostics {
		if d.Slot.After(lastSlot) {
			lastSlot = d.Slot
		}
	}
	return lastSlot
}

func overviewFrames(samples []Sample) []overviewFrame {
	frames := make([]overviewFrame, len(samples))
	var lastCapture time.Time
	segment, lastKnown := 0, -1
	for i, s := range samples {
		f := readOverviewFrame(s)
		if f.gap == "" && !s.CapturedAt.After(lastCapture) {
			f.gap = "non_monotonic_capture_time"
		}
		if f.gap == "" {
			lastCapture = s.CapturedAt
			if f.instance != "" {
				if lastKnown >= 0 && frames[lastKnown].instance != f.instance {
					// When metadata is intermittent, the exact transition
					// is unknown. Reject all pairs between the two IDs.
					for j := lastKnown + 1; j < i; j++ {
						frames[j].sourceBreak = "source_identity_changed"
					}
					f.sourceBreak = "source_identity_changed"
				}
				lastKnown = i
			}
			if i > 0 && f.sourceBreak == "" {
				prev := frames[i-1]
				if prev.gap == "" && prev.uptime != nil && f.uptime != nil &&
					prev.uptimeSeries == f.uptimeSeries && *f.uptime < *prev.uptime {
					f.sourceBreak = "process_restart_observed"
				}
			}
			if f.sourceBreak != "" {
				segment++
			}
		}
		f.segment = segment
		frames[i] = f
	}
	return frames
}

func observeOverviewGroup(p overviewProfile, queues QueueData, cadence time.Duration, lastSlot time.Time, collectionGap bool) OverviewGroup {
	group := OverviewGroup{Kind: p.kind, Role: p.role, Signal: p.signal, Series: []OverviewSeries{}}
	gaps := make(map[string]bool)
	if collectionGap {
		gaps["incomplete_collection"] = true
	}
	tracks := make(map[OverviewIdentity]*overviewTrack)
	var prev overviewFrame
	var previous map[OverviewIdentity]overviewReading
	var previousResource map[string]string
	var processSource string
	processRestarts := 0
	for i, frame := range queues.frames {
		if frame.gap == "" && p.role == "processor" {
			target := frame.Families["target_info"]
			if len(target.GetMetric()) > 1 || (p.kind.isBatchObservation() && target != nil && collectorResource(frame) == nil) {
				frame.gap = "ambiguous_source_identity"
			}
		}
		var current map[OverviewIdentity]overviewReading
		switch {
		case frame.gap != "":
			gaps[frame.gap] = true
		case p.kind.IsQueue():
			current = readOverviewQueues(frame, queues.Frames[i], p, gaps)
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
		var currentResource map[string]string
		for id, reading := range current {
			prior, hasPrior := previous[id]
			trackID := id
			if resource := reading.processResource; resource != nil {
				currentResource = resource // readOverviewSeries requires a singleton
				if previousResource != nil && previousResource["service_instance_id"] != resource["service_instance_id"] {
					gaps["source_identity_changed"] = true
				}
				if hasPrior && pairGap == "" && processResourceRestarted(prev, frame, resource) {
					processRestarts++
					pairGap = "process_restart_observed"
					gaps[pairGap] = true
				}
				trackID.component.segment += processRestarts
			}
			t := tracks[trackID]
			if t == nil {
				t = &overviewTrack{OverviewSeries: OverviewSeries{Identity: trackID, Metric: id.family, labels: reading.labels}, gaps: make(map[string]bool)}
				tracks[trackID] = t
			}
			if reading.gap != "" {
				t.gaps[reading.gap] = true
				continue
			}
			if t.labels == nil {
				t.labels = reading.labels
			}
			t.valid++
			t.last = frame.Slot
			t.Latest = &OverviewPoint{At: frame.CapturedAt.UTC(), Value: reading.value, Capacity: reading.capacity}
			if p.instantOnly() || pairGap != "" {
				continue
			}
			if hasPrior && prior.gap == "" {
				if p.kind.isBatchObservation() && batchResourceRestarted(prev, frame, reading.labels) {
					t.gaps["process_restart_observed"] = true
					continue
				}
				t.compare(p.kind, prev.CapturedAt, frame, prior, reading)
			}
		}
		if frame.gap == "" {
			if frame.instance == "" && currentResource == nil {
				gaps["source_continuity_unverified"] = true
			}
			if p.measuresProcessResources() {
				instance := frame.instance
				if currentResource != nil {
					instance = currentResource["service_instance_id"]
				}
				if (frame.Families["target_info"] != nil && strings.TrimSpace(frame.instance) == "") ||
					(instance != "" && processSource != "" && processSource != instance) {
					group.ProcessSourceAmbiguous = true
				}
				if instance != "" {
					processSource = instance
				}
			}
		}
		prev, previous, previousResource = frame, current, currentResource
	}
	for _, id := range slices.SortedFunc(maps.Keys(tracks), compareOverviewIdentity) {
		t := tracks[id]
		if t.valid < len(queues.frames) {
			t.gaps["incomplete_series_observations"] = true
		}
		if !p.instantOnly() && (len(t.Windows) == 0 || ((p.kind.IsQueue() || p.kind == ProcessRSS) && !t.lastPair.Equal(t.last))) {
			t.gaps["insufficient_interval"] = true
		}
		lastEvidence := t.last
		if p.valueType == dto.MetricType_COUNTER && !p.instantOnly() {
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
	if p.measuresProcessResources() {
		group.ProcessSourceAmbiguous = group.ProcessSourceAmbiguous || gaps["ambiguous_instance_series"] || gaps["conflicting_instance_identity"]
	}
	return group
}

func (p overviewProfile) instantOnly() bool {
	return p.kind == ProcessHeap || p.kind == ProcessUptime || p.kind.IsInFlight() || p.kind == BatchMetadataCardinality
}

func overviewPairGap(prev, current overviewFrame, cadence time.Duration) string {
	switch {
	case prev.gap != "" || current.gap != "":
		return "incompatible_source_or_capture"
	case cadence <= 0 || current.Slot.Sub(prev.Slot) != cadence:
		return "discontinuous_scrape_slots"
	case current.sourceBreak != "":
		return current.sourceBreak
	default:
		return ""
	}
}

func (t *overviewTrack) compare(kind OverviewKind, from time.Time, current overviewFrame, before, after overviewReading) {
	var value float64
	switch {
	case kind.IsQueue():
		if before.capacity != after.capacity {
			t.gaps["queue_capacity_changed"] = true
			return
		}
		value = 100 * ((after.value - before.value) / after.capacity)
	case kind == ProcessRSS:
		value = after.value - before.value
	case after.value < before.value:
		t.gaps["counter_reset"] = true
		return
	case kind == BatchTimeoutTrigger || kind == BatchSizeTrigger:
		value = after.value - before.value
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
		Value:   value, uniqueQueue: before.uniqueQueue && after.uniqueQueue,
	})
	t.lastPair = current.Slot
}

func compareOverviewIdentity(a, b OverviewIdentity) int {
	if n := a.component.Compare(b.component); n != 0 {
		return n
	}
	if n := strings.Compare(a.labels, b.labels); n != 0 {
		return n
	}
	return strings.Compare(a.family, b.family)
}

func overviewGapCodes(gaps map[string]bool) []string {
	return append([]string{}, slices.Sorted(maps.Keys(gaps))...)
}
