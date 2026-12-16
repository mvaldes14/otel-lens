package rules

import (
	"strings"
	"testing"

	"github.com/mvaldes14/otel-lens/internal/config"
)

func TestMemoryLimiter(t *testing.T) {
	const declarations = "processors:\n  memory_limiter/named: {limit_mib: '${env:LIMIT}'}\n  batch: {}\n  memory_limiter_other: {}\n"
	for _, tt := range []struct {
		name     string
		pipeline string
		settings string
		presence Outcome
		order    Outcome
		position int
	}{
		{"first", "logs", "processors: [memory_limiter/named, batch]", Pass, Pass, 1},
		{"late", "traces/one", "processors: [batch, memory_limiter/named]", Pass, Finding, 2},
		{"not active", "metrics", "processors: [batch, memory_limiter_other]", Finding, NotApplicable, 0},
		{"empty", "logs", "processors: []", Finding, NotApplicable, 0},
		{"omitted", "logs", "exporters: []", Finding, NotApplicable, 0},
		{"opaque slot", "logs", "processors: ['${env:PROCESSOR}', batch]", Unknown, Unknown, 0},
		{"opaque list", "logs", "processors: '${file:secret}'", Unknown, Unknown, 0},
		{"opaque pipeline", "logs", "include: secret.yaml", Unknown, Unknown, 0},
		{"undeclared limiter", "logs", "processors: [memory_limiter/other]", Unknown, Unknown, 0},
		{"unrelated wiring gap", "logs", "receivers: '${env:RECEIVERS}', processors: [memory_limiter/named]", Pass, Pass, 1},
		{"unreviewed signal", "profiles", "processors: [memory_limiter/named]", Unknown, Unknown, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			yaml := declarations + "service:\n  pipelines:\n    " + tt.pipeline + ": {" + tt.settings + "}\n"
			got := evaluate(t, yaml)
			if len(got) != 2 || got[0].Rule != MissingMemoryLimiter || got[1].Rule != MemoryLimiterOrder ||
				got[0].Outcome != tt.presence || got[1].Outcome != tt.order {
				t.Fatalf("unexpected outcomes: %+v", got)
			}
			for _, result := range got {
				if result.PipelineID != tt.pipeline || result.Position != tt.position || result.Reason == "" {
					t.Fatalf("unexpected target/evidence: %+v", result)
				}
			}
		})
	}
}

func TestMemoryLimiterSharedPositions(t *testing.T) {
	got := evaluate(t, `
processors: {memory_limiter/shared: {}, batch: {}}
service:
  pipelines:
    logs: {processors: [batch, memory_limiter/shared]}
    traces: {processors: [memory_limiter/shared, batch]}
`)
	if len(got) != 4 || got[1].PipelineID != "logs" || got[1].Position != 2 || got[1].Outcome != Finding ||
		got[3].PipelineID != "traces" || got[3].Position != 1 || got[3].Outcome != Pass {
		t.Fatalf("shared processor lost pipeline-specific ordering: %+v", got)
	}
}

func TestMemoryLimiterInventory(t *testing.T) {
	for _, tt := range []struct {
		yaml string
		want Outcome
	}{
		{"service: {pipelines: {}}", NotApplicable},
		{"service: {pipelines: '${file:secret}'}", Unknown},
	} {
		got := evaluate(t, tt.yaml)
		if len(got) != 2 || got[0].PipelineID != "" || got[1].PipelineID != "" ||
			got[0].Outcome != tt.want || got[1].Outcome != tt.want {
			t.Fatalf("unexpected inventory outcomes: %+v", got)
		}
	}
}

func evaluate(t *testing.T, yaml string) []Result {
	t.Helper()
	doc, err := config.Parse(strings.NewReader(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return MemoryLimiter(doc.ActiveGraph())
}
