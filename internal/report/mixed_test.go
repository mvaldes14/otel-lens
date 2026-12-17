package report

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mvaldes14/otel-lens/internal/rules"
)

func TestMixedRuleFindingIsRedactedAndGated(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	through := from.Add(5 * time.Second)
	r := NewMixedRule(rules.MixedReport{
		Outcome: rules.Finding,
		Targets: []rules.MixedTarget{{Exporter: "exporter#1", Outcome: rules.Finding,
			QueueWindow:  &rules.QueueWindow{From: from, Through: through, Observations: 2, Capacity: 4, MinSize: 4, MaxSize: 4},
			EnqueueDelta: &rules.CounterDelta{From: from, Through: through, Delta: 92}}},
	})
	if !r.MeetsThreshold("info") || !r.MeetsThreshold("warning") || r.MeetsThreshold("critical") {
		t.Fatal("MIX001 warning threshold behavior incorrect")
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"otlphttp/private", "service.name", "private-label"} {
		if strings.Contains(string(data), private) || strings.Contains(string(r.Text()), private) {
			t.Fatalf("MIX001 report leaked %q", private)
		}
	}
	if !strings.Contains(string(data), `"exporter":"exporter#1"`) || !strings.Contains(string(r.Text()), "does not establish root cause") {
		t.Fatalf("MIX001 report lacks safe scope or causal guardrail: %s", data)
	}
}
