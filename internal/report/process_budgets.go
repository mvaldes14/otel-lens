package report

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

// ProcessBudgets contains operator-supplied values, never discovered limits.
// Zero means not supplied for that resource.
type ProcessBudgets struct {
	CPUCores    float64
	MemoryBytes uint64
}

type overviewProcessBudgets struct {
	Scope       string  `json:"scope"`
	Provenance  string  `json:"provenance"`
	CPUCores    float64 `json:"cpu_cores,omitempty"`
	MemoryBytes uint64  `json:"memory_bytes,omitempty"`
	CPUGap      string  `json:"cpu_gap,omitempty"`
	MemoryGap   string  `json:"memory_gap,omitempty"`
}

type budgetComparison struct {
	UsedPercent *float64    `json:"used_percent,omitempty"`
	Headroom    json.Number `json:"headroom"` // measurement unit; memory can exceed signed 64-bit magnitude
}

func projectProcessBudgets(b ProcessBudgets) *overviewProcessBudgets {
	if b.CPUCores <= 0 || math.IsNaN(b.CPUCores) || math.IsInf(b.CPUCores, 0) {
		b.CPUCores = 0
	}
	if b.CPUCores == 0 && b.MemoryBytes == 0 {
		return nil
	}
	return &overviewProcessBudgets{Scope: "process", Provenance: "user_supplied", CPUCores: b.CPUCores, MemoryBytes: b.MemoryBytes}
}

func (b *overviewProcessBudgets) compare(g overviewGroup, ambiguous bool) {
	var gap *string
	switch {
	case g.Kind == metrics.ProcessCPU && b.CPUCores > 0:
		gap = &b.CPUGap
	case g.Kind == metrics.ProcessRSS && b.MemoryBytes > 0:
		gap = &b.MemoryGap
	default:
		return
	}
	if ambiguous {
		*gap = "ambiguous_process_source"
		return
	}
	var current *overviewSeries
	for i := range g.Series {
		s := &g.Series[i]
		if s.stale() || (s.CPUAverage == nil && s.RSSPeak == nil) {
			continue
		}
		if current != nil {
			*gap = "ambiguous_process_source"
			return
		}
		current = s
	}
	if current == nil {
		*gap = "no_fresh_process_observation"
		return
	}
	if g.Kind == metrics.ProcessCPU {
		for _, observation := range []*overviewInterval{current.CPUAverage, current.CPUPeak} {
			observation.Budget = &budgetComparison{
				UsedPercent: budgetPercent(observation.Value, b.CPUCores),
				Headroom:    json.Number(strconv.FormatFloat(b.CPUCores-observation.Value, 'g', -1, 64)),
			}
		}
		return
	}
	observed := current.RSSPeak.Value
	// Prometheus exposes float64 samples. Beyond the exact count range, a
	// one-byte difference can disappear. Do not claim exact byte headroom.
	if observed >= 1<<53 || observed != math.Trunc(observed) {
		*gap = "rss_not_exact_whole_bytes"
		return
	}
	used := uint64(observed)
	var headroom string
	if used > b.MemoryBytes {
		headroom = "-" + strconv.FormatUint(used-b.MemoryBytes, 10)
	} else {
		headroom = strconv.FormatUint(b.MemoryBytes-used, 10)
	}
	current.RSSPeak.Budget = &budgetComparison{
		UsedPercent: budgetPercent(observed, float64(b.MemoryBytes)),
		Headroom:    json.Number(headroom),
	}
}

func budgetPercent(observed, budget float64) *float64 {
	ratio := observed / budget
	percent := ratio * 100
	if ratio < 0x1p-1022 { // Smallest normal float64: scale first to avoid premature underflow.
		percent = (observed * 100) / budget
	}
	if math.IsInf(percent, 0) || (percent == 0 && observed > 0) {
		return nil // Out of numeric range; do not serialize infinity or a false zero.
	}
	return &percent
}
