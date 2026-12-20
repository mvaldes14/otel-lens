package metrics

import (
	"strings"

	dto "github.com/prometheus/client_model/go"
)

// RSSPeak returns the largest sampled point within the same contiguous run
// as RSSGrowth, or the latest point alone if there is no valid interval.
// It is not a maximum between scrapes or a process high-water mark.
func (s OverviewSeries) RSSPeak() (window *OverviewWindow, at *OverviewPoint) {
	if s.Latest == nil {
		return nil, nil
	}
	windows := s.latestContinuousWindows()
	if len(windows) == 0 || !windows[len(windows)-1].Through.At.Equal(s.Latest.At) {
		return &OverviewWindow{From: *s.Latest, Through: *s.Latest, Value: s.Latest.Value}, s.Latest
	}
	first := windows[0].From
	peak := first
	for _, w := range windows {
		if w.Through.Value > peak.Value {
			peak = w.Through
		}
	}
	return &OverviewWindow{From: first, Through: *s.Latest, Value: peak.Value}, &peak
}

func (p overviewProfile) measuresProcessResources() bool {
	return p.kind == ProcessCPU || p.kind == ProcessRSS
}

// The Collector's CPU, RSS and uptime callbacks observe the local process
// without point attributes. A pull reader can copy selected attributes from
// the SDK resource as constant labels (see testdata/runtime/README.md).
// Only the verified dimensions qualify, and the series must identify an
// instance. Host, node and service names alone do not identify a process.
func processResourceLabels(m *dto.Metric) map[string]string {
	resource := make(map[string]string)
	for _, l := range m.GetLabel() {
		if isProcessResourceKey(l.GetName()) {
			resource[l.GetName()] = l.GetValue()
		} else if !instanceScopeLabel(l) {
			return nil
		}
	}
	if strings.TrimSpace(resource["service_instance_id"]) == "" {
		return nil
	}
	return resource
}

func isProcessResourceKey(key string) bool {
	switch key {
	case "host_name", "k8s_cluster_name", "k8s_node_name", "signoz_component",
		"service_instance_id", "service_name", "service_version":
		return true
	default:
		return false
	}
}

func readProcessResource(f overviewFrame, kind OverviewKind, metric *dto.Metric) (map[string]string, string) {
	resource := processResourceLabels(metric)
	if resource == nil {
		return nil, "unsupported_or_unattributed_series"
	}
	if gap := processTargetGap(f, resource); gap != "" {
		return nil, gap
	}
	peer := overviewCPU
	if kind == ProcessCPU {
		peer = overviewRSS
	}
	// Do not infer agreement with a scalar peer, or use an incompatible
	// measurement to suppress this one. Two valid, conflicting resource
	// identities in the same scrape cannot both describe its process.
	_, other := processResourceMetric(f, peer)
	if other != nil && !CompatibleSharedLabels(resource, other) {
		return nil, "conflicting_instance_identity"
	}
	return resource, ""
}

func processTargetGap(f overviewFrame, resource map[string]string) string {
	target := f.Families["target_info"]
	if target == nil {
		return ""
	}
	if f.instance == "" {
		return "ambiguous_instance_series"
	}
	// target_info exposes the whole resource while the process series may
	// include only a subset. Every copied dimension must agree.
	labels := labelMap(target.Metric[0])
	for name, value := range resource {
		if !resourceLabelMatches(labels, name, value) {
			return "conflicting_instance_identity"
		}
	}
	return ""
}

func processResourceMetric(f overviewFrame, profile overviewFamily) (*dto.MetricFamily, map[string]string) {
	family, _ := profile.resolve(f.Families)
	if len(family.GetMetric()) != 1 || overviewNumber(family.Metric[0], profile.valueType) == nil {
		return nil, nil
	}
	m := family.Metric[0]
	if _, ok := labelIdentity(m.GetLabel()); !ok {
		return nil, nil
	}
	return family, processResourceLabels(m)
}

func processResourceRestarted(prev, next overviewFrame, resource map[string]string) bool {
	before, beforeResource := processResourceMetric(prev, overviewUptime)
	after, afterResource := processResourceMetric(next, overviewUptime)
	if !CompatibleSharedLabels(resource, beforeResource) || !CompatibleSharedLabels(resource, afterResource) ||
		before.GetName() != after.GetName() || processTargetGap(prev, beforeResource) != "" || processTargetGap(next, afterResource) != "" {
		return false
	}
	a, _ := labelIdentity(before.Metric[0].GetLabel())
	b, _ := labelIdentity(after.Metric[0].GetLabel())
	return a == b && after.Metric[0].GetCounter().GetValue() < before.Metric[0].GetCounter().GetValue()
}
