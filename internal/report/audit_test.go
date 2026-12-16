package report

import (
	"bytes"
	"slices"
	"testing"

	"github.com/mvaldes14/otel-lens/internal/rules"
)

func TestAuditOrderingAndPartialCoverage(t *testing.T) {
	results := []rules.Result{
		{Rule: rules.MissingMemoryLimiter, PipelineID: "logs/z", Outcome: rules.Pass},
		{Rule: rules.MemoryLimiterOrder, PipelineID: "logs/z", Outcome: rules.Unknown},
		{Rule: rules.MissingMemoryLimiter, PipelineID: "logs/a", Outcome: rules.Unknown},
		{Rule: rules.MemoryLimiterOrder, PipelineID: "logs/a", Outcome: rules.Finding},
	}
	r := NewAudit(results)
	if r.Coverage != (coverage{Evaluated: 1, Unknown: 1}) ||
		r.Rules[0].Outcome != rules.Unknown || r.Rules[0].Unknown != 1 ||
		r.Rules[1].Outcome != rules.Finding || r.Rules[1].Unknown != 1 {
		t.Fatalf("bad partial coverage: %+v / %+v", r.Coverage, r.Rules)
	}
	if r.Pipelines[0].Label != "logs#1" || r.Pipelines[0].Checks[0].Outcome != rules.Unknown ||
		r.Pipelines[1].Label != "logs#2" || r.Pipelines[1].Checks[0].Outcome != rules.Pass {
		t.Fatalf("bad redacted ordering: %+v", r.Pipelines)
	}
	slices.Reverse(results)
	reordered := NewAudit(results)
	if !bytes.Equal(r.Text(), reordered.Text()) {
		t.Fatal("text changed with input order")
	}
	a, errA := r.JSON()
	b, errB := reordered.JSON()
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		t.Fatalf("JSON changed with input order: %v, %v", errA, errB)
	}
}
