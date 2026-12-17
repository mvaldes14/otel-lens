package report

import (
	"bytes"
	"fmt"

	"github.com/mvaldes14/otel-lens/internal/rules"
)

type MixedRule struct {
	ID             rules.ID            `json:"id"`
	Title          string              `json:"title"`
	Outcome        rules.Outcome       `json:"outcome"`
	Severity       string              `json:"severity,omitempty"`
	Impact         string              `json:"impact,omitempty"`
	Recommendation string              `json:"recommendation,omitempty"`
	Targets        []rules.MixedTarget `json:"targets"`
	Gaps           []string            `json:"gaps"`
}

func NewMixedRule(result rules.MixedReport) MixedRule {
	info := rules.MixedQueueEnqueueID.Info()
	r := MixedRule{ID: rules.MixedQueueEnqueueID, Title: info.Title, Outcome: result.Outcome,
		Targets: result.Targets, Gaps: result.Gaps}
	if result.Outcome == rules.Finding {
		r.Severity = info.Severity
		r.Impact = info.Impact
		r.Recommendation = info.Recommendation
	}
	return r
}

func (r MixedRule) MeetsThreshold(threshold string) bool {
	return (threshold == "info" || threshold == "warning") && r.Outcome == rules.Finding
}

func (r MixedRule) Text() []byte {
	var out bytes.Buffer
	fmt.Fprintf(&out, "%s %s — %s\n", r.ID, r.Outcome, r.Title)
	if r.Impact != "" {
		fmt.Fprintf(&out, "  Impact: %s\n", r.Impact)
	}
	if r.Recommendation != "" {
		fmt.Fprintf(&out, "  Next: %s\n", r.Recommendation)
	}
	for _, target := range r.Targets {
		fmt.Fprintf(&out, "  %s %s\n", target.Exporter, target.Outcome)
		if target.QueueWindow != nil && target.EnqueueDelta != nil {
			fmt.Fprintf(&out, "    Queue pressure: %d observations, %s to %s\n", target.QueueWindow.Observations,
				target.QueueWindow.From.Format("2006-01-02T15:04:05.999999999Z07:00"), target.QueueWindow.Through.Format("2006-01-02T15:04:05.999999999Z07:00"))
			fmt.Fprintf(&out, "    Enqueue failures: +%g log records, %s to %s\n", target.EnqueueDelta.Delta,
				target.EnqueueDelta.From.Format("2006-01-02T15:04:05.999999999Z07:00"), target.EnqueueDelta.Through.Format("2006-01-02T15:04:05.999999999Z07:00"))
		}
		for _, gap := range target.Gaps {
			fmt.Fprintf(&out, "    Coverage gap: %s\n", gap)
		}
	}
	for _, gap := range r.Gaps {
		fmt.Fprintf(&out, "  Coverage gap: %s\n", gap)
	}
	return out.Bytes()
}
