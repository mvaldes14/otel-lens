package rules

import (
	"fmt"
	"slices"
	"time"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

const (
	QueuePressureID      ID = "RUN001"
	QueuePressurePercent    = 80
	QueuePressureWindow     = 5 * time.Second
)

// QueuePressureReport contains evidence for one signal. Only exporter ordinals
// and vetted observations are projected; raw labels remain internal.
type QueuePressureReport struct {
	Outcome Outcome
	Targets []QueuePressureTarget
	Gaps    []string
}

type QueuePressureTarget struct {
	Exporter string
	Outcome  Outcome
	Valid    int
	Latest   *QueueObservation
	Window   *QueueWindow
	Gaps     []string

	exporterID      string
	signal          string
	labels          map[string]string
	validWindow     *QueueWindow
	pressureWindows []QueueWindow
}

// MatchesFindingSeries joins the finding to an overview series only when the
// full queue identity and the end of its evaluated window are present there.
func (t QueuePressureTarget) MatchesFindingSeries(s metrics.OverviewSeries) bool {
	return t.Outcome == Finding && t.Window != nil && s.MatchesQueueSample(t.labels, t.Window.Through)
}

// PressureWindowsForSeries restricts established RUN001 windows to the given
// eligible queue pairs. A subset must still meet the original duration and
// observation requirements; gaps split the window rather than shortening time.
func (t QueuePressureTarget) PressureWindowsForSeries(s metrics.OverviewSeries, pairs []metrics.OverviewWindow) []QueueWindow {
	var windows []QueueWindow
	for _, w := range t.pressureWindows {
		if !s.MatchesQueueSample(t.labels, w.Through) {
			continue
		}
		var run QueueWindow
		keepRun := func() {
			if qualifies(run) {
				windows = append(windows, run)
			}
		}
		add := func(p metrics.OverviewPoint) {
			growQueueWindow(&run, p.At, metrics.QueuePoint{Size: p.Value, Capacity: p.Capacity})
		}
		for _, pair := range pairs {
			if pair.From.At.Before(w.From) || pair.Through.At.After(w.Through) {
				continue
			}
			if !run.Through.Equal(pair.From.At) {
				keepRun()
				run = QueueWindow{}
				add(pair.From)
			}
			add(pair.Through)
		}
		keepRun()
	}
	return windows
}

type QueueObservation struct {
	At       time.Time `json:"at"`
	Size     float64   `json:"size"`
	Capacity float64   `json:"capacity"`
}

type QueueWindow struct {
	From         time.Time `json:"from"`
	Through      time.Time `json:"through"`
	Observations int       `json:"observations"`
	Capacity     float64   `json:"capacity"`
	MinSize      float64   `json:"min_size"`
	MaxSize      float64   `json:"max_size"`
}

type queueTrack struct {
	QueuePressureTarget
	lastIndex             int
	lastSlot, lastCapture time.Time
	validRun, highRun     QueueWindow
	gaps                  map[string]bool
}

// EvaluateQueuePressure preserves the logs projection used by legacy inspect
// reports and MIX001.
func EvaluateQueuePressure(data metrics.QueueData, interval time.Duration) QueuePressureReport {
	return evaluateQueuePressure(data, interval, "logs")
}

type SignalQueuePressureReport struct {
	Signal string
	QueuePressureReport
}

// EvaluateNonLogQueuePressure evaluates observed metrics and traces queue
// inputs independently, with the same policy and series-local windows as logs.
func EvaluateNonLogQueuePressure(data metrics.QueueData, interval time.Duration) []SignalQueuePressureReport {
	var reports []SignalQueuePressureReport
	for _, signal := range []string{"metrics", "traces"} {
		if data.ObservedSignal(signal) {
			reports = append(reports, SignalQueuePressureReport{signal, evaluateQueuePressure(data, interval, signal)})
		}
	}
	return reports
}

func evaluateQueuePressure(data metrics.QueueData, interval time.Duration, signal string) QueuePressureReport {
	out := QueuePressureReport{Outcome: Unknown, Targets: []QueuePressureTarget{}, Gaps: []string{}}
	if data.Gap != "" {
		out.Gaps = append(out.Gaps, data.Gap)
		return out
	}
	tracks := make(map[string]*queueTrack)
	frameGaps := make(map[string]bool)
	for i, frame := range data.Frames {
		if gap := frame.PressureGap(signal); gap != "" {
			frameGaps[gap] = true
		}
		for id, p := range frame.Queues {
			if p.Signal != signal && !(signal == "logs" && p.Signal == "") {
				continue
			}
			track := tracks[id]
			if track == nil {
				track = &queueTrack{QueuePressureTarget: QueuePressureTarget{
					Outcome: Unknown, exporterID: p.ExporterID,
					signal: p.Signal, labels: p.Labels,
				}, gaps: make(map[string]bool), lastIndex: -1}
				tracks[id] = track
			}
			track.observe(i, interval, frame, p)
		}
	}
	out.Gaps = sortedGapCodes(frameGaps)
	ids := make([]string, 0, len(tracks))
	for id := range tracks {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	allPass := len(ids) != 0 && len(out.Gaps) == 0
	for i, id := range ids {
		t := tracks[id]
		if t.Valid < len(data.Frames) {
			t.gaps["incomplete_queue_observations"] = true
		}
		if t.Outcome == Unknown {
			t.gaps["insufficient_window"] = true
		}
		t.Exporter = fmt.Sprintf("exporter#%d", i+1)
		t.Gaps = sortedGapCodes(t.gaps)
		out.Targets = append(out.Targets, t.QueuePressureTarget)
		if t.Outcome == Finding {
			out.Outcome = Finding
		}
		allPass = allPass && t.Outcome == Pass
	}
	if allPass {
		out.Outcome = Pass
	}
	return out
}

func sortedGapCodes(gaps map[string]bool) []string {
	out := make([]string, 0, len(gaps))
	for code := range gaps {
		out = append(out, code)
	}
	slices.Sort(out)
	return out
}

func (t *queueTrack) observe(index int, interval time.Duration, f metrics.QueueFrame, p metrics.QueuePoint) {
	if p.Gap != "" {
		t.gaps[p.Gap] = true
		return
	}
	if f.CaptureGap != "" || f.Slot.IsZero() || f.CapturedAt.Before(f.Slot) {
		t.gaps["incompatible_queue_sample"] = true
		return
	}
	if t.Valid > 0 {
		switch {
		case !f.CapturedAt.After(t.lastCapture):
			t.gaps["incompatible_queue_sample"] = true
			return
		case index != t.lastIndex+1 || interval <= 0 || f.Slot.Sub(t.lastSlot) != interval:
			t.gaps["discontinuous_queue_samples"] = true
			t.validRun, t.highRun = QueueWindow{}, QueueWindow{}
		case f.SourceBreak != "":
			t.gaps[f.SourceBreak] = true
			t.validRun, t.highRun = QueueWindow{}, QueueWindow{}
		case p.Capacity != t.validRun.Capacity:
			t.gaps["queue_capacity_changed"] = true
			t.validRun, t.highRun = QueueWindow{}, QueueWindow{}
		}
	}
	at := f.CapturedAt.UTC()
	t.lastIndex, t.lastSlot, t.lastCapture = index, f.Slot, f.CapturedAt
	t.Valid++
	t.Latest = &QueueObservation{At: at, Size: p.Size, Capacity: p.Capacity}
	growQueueWindow(&t.validRun, at, p)
	if p.Size/p.Capacity >= float64(QueuePressurePercent)/100 {
		growQueueWindow(&t.highRun, at, p)
	} else {
		t.highRun = QueueWindow{}
	}
	if qualifies(t.validRun) {
		w := t.validRun
		t.validWindow = &w
	}
	if qualifies(t.highRun) {
		n := len(t.pressureWindows)
		if n > 0 && t.pressureWindows[n-1].From.Equal(t.highRun.From) {
			t.pressureWindows[n-1] = t.highRun
		} else {
			t.pressureWindows = append(t.pressureWindows, t.highRun)
		}
	}
	if t.Outcome != Finding && qualifies(t.highRun) {
		w := t.highRun
		t.Window, t.Outcome = &w, Finding
	} else if t.Outcome == Unknown && qualifies(t.validRun) {
		w := t.validRun
		t.Window, t.Outcome = &w, Pass
	}
}

func qualifies(w QueueWindow) bool {
	return w.Observations >= 2 && w.Through.Sub(w.From) >= QueuePressureWindow
}

func growQueueWindow(w *QueueWindow, at time.Time, p metrics.QueuePoint) {
	if w.Observations == 0 {
		*w = QueueWindow{From: at, Capacity: p.Capacity, MinSize: p.Size, MaxSize: p.Size}
	}
	w.Through = at
	w.Observations++
	w.MinSize = min(w.MinSize, p.Size)
	w.MaxSize = max(w.MaxSize, p.Size)
}
