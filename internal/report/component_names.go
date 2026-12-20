package report

import (
	"regexp"
	"strconv"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

// Deliberately narrower than the Collector ID grammar. No syntax allowlist
// can detect sensitive content in an otherwise valid-looking ID.
var componentNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(/[A-Za-z0-9][A-Za-z0-9_-]*)?$`)

func validComponentName(id string) string {
	if len(id) <= 128 && componentNamePattern.MatchString(id) {
		return id
	}
	return ""
}

func withComponentName(label, name string) string {
	if name == "" {
		return label
	}
	return label + " (" + strconv.Quote(name) + ")"
}

func (s overviewSeries) terminalLabel() string {
	return withComponentName(s.Component+" "+s.Label, s.componentName)
}

func (s *overviewSeries) addComponentName(series metrics.OverviewSeries, names *metrics.ComponentNameEvidence) {
	if names == nil || s.Component == "" {
		return
	}
	var w inspectWindow
	switch {
	case s.Rate != nil:
		w = s.Rate.inspectWindow
	case s.Delta != nil:
		w = s.Delta.inspectWindow
	case s.Queue != nil && s.Queue.NetRate != nil:
		w = s.Queue.NetRate.inspectWindow
	case s.Queue != nil:
		w = inspectWindow{s.Queue.At, s.Queue.At}
	case s.Instant != nil:
		w = inspectWindow{s.Instant.At, s.Instant.At}
	default:
		return // no compatible measurement to name
	}
	s.componentName = validComponentName(series.ComponentID(names, w.From, w.Through))
}
