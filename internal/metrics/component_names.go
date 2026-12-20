package metrics

import (
	"strings"
	"time"
)

// ComponentNameEvidence checks name provenance without changing measurement
// admission or requiring target_info. A nil receiver never exposes a name.
type ComponentNameEvidence struct {
	captures map[time.Time]int
	frames   []componentNameFrame
}

type componentNameFrame struct {
	unverified bool
	resource   map[string]string
}

func (d QueueData) ComponentNameEvidence() *ComponentNameEvidence {
	e := &ComponentNameEvidence{captures: make(map[time.Time]int, len(d.frames)), frames: make([]componentNameFrame, len(d.frames))}
	for i, frame := range d.frames {
		resource := collectorResource(frame)
		e.frames[i] = componentNameFrame{frame.gap != "" || (frame.Families["target_info"] != nil && resource == nil), resource}
		if frame.gap == "" {
			e.captures[frame.CapturedAt.UTC()] = i
		}
	}
	return e
}

// ID is for callers already holding a normalized series and its observed point
// or interval. Competing role labels or contradictory source evidence prevent
// naming, even where a legacy measurement path still reports the value.
// The result still needs the report's text allowlist before rendering.
func (e *ComponentNameEvidence) ID(role string, labels map[string]string, from, through time.Time) string {
	if e == nil {
		return ""
	}
	switch role {
	case "receiver", "processor", "exporter":
	default:
		return ""
	}
	start, fromOK := e.captures[from]
	end, throughOK := e.captures[through]
	if !fromOK || !throughOK || start > end || !validOverviewComponent(labels[role]) {
		return ""
	}
	for _, other := range []string{"receiver", "processor", "exporter"} {
		if other != role && labels[other] != "" {
			return ""
		}
	}
	if instance, explicit := labels["service_instance_id"]; explicit && strings.TrimSpace(instance) == "" {
		return ""
	}
	for _, frame := range e.frames[start : end+1] {
		if frame.unverified || (frame.resource != nil && !CompatibleSharedLabels(labels, frame.resource)) {
			return ""
		}
	}
	return labels[role]
}

// ComponentID returns a name candidate from the normalized role and full
// series labels, not from a display ordinal or a different measurement.
func (s OverviewSeries) ComponentID(e *ComponentNameEvidence, from, through time.Time) string {
	return e.ID(s.Identity.component.role, s.labels, from, through)
}
