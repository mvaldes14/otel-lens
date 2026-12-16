package config

import (
	"slices"
	"strings"
	"testing"
)

func graphFromYAML(t *testing.T, input string) Graph {
	t.Helper()
	doc, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return doc.ActiveGraph()
}

func TestActiveGraphOrderAndIdentity(t *testing.T) {
	g := graphFromYAML(t, `
receivers: {otlp/input: {}, same/id: {}}
processors: {batch/one: {}, batch/two: {}, batch/spare: {}}
exporters: {otlp/out: {}, same/id: {}}
connectors: {forward/bridge: {}}
service:
  pipelines:
    traces/z:
      receivers: [otlp/input, same/id]
      processors: [batch/two, batch/one, batch/two]
      exporters: [forward/bridge, otlp/out]
    traces/a:
      receivers: [forward/bridge, otlp/input]
      processors: [batch/one, batch/two]
      exporters: [same/id, otlp/out]
    metrics: {}
`)
	cases := []struct {
		id, signal                       string
		receivers, processors, exporters []string
	}{
		{"traces/z", "traces", []string{"otlp/input", "same/id"}, []string{"batch/two", "batch/one", "batch/two"}, []string{"forward/bridge", "otlp/out"}},
		{"traces/a", "traces", []string{"forward/bridge", "otlp/input"}, []string{"batch/one", "batch/two"}, []string{"same/id", "otlp/out"}},
		{"metrics", "metrics", nil, nil, nil},
	}
	if len(g.Pipelines) != len(cases) {
		t.Fatalf("got %d pipelines, want %d", len(g.Pipelines), len(cases))
	}
	for i, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			p := g.Pipelines[i]
			if p.ID != tc.id || p.Signal != tc.signal {
				t.Fatalf("got pipeline %q signal %q", p.ID, p.Signal)
			}
			for _, stage := range []struct {
				refs []Reference
				want []string
			}{{p.Receivers, tc.receivers}, {p.Processors, tc.processors}, {p.Exporters, tc.exporters}} {
				if len(stage.refs) != len(stage.want) {
					t.Fatalf("got %v for %v", stage.refs, stage.want)
				}
				for pos, ref := range stage.refs {
					if ref.ID != stage.want[pos] || ref.Status != ReferenceMatched || ref.Target == nil || ref.Target.ID != ref.ID {
						t.Errorf("position %d: got %+v, want a match for %q", pos, ref, stage.want[pos])
					}
				}
			}
		})
	}
	a, b := g.Pipelines[0], g.Pipelines[1]
	if a.Processors[0].Target != b.Processors[1].Target || a.Processors[0].Target != a.Processors[2].Target ||
		a.Exporters[1].Target != b.Exporters[1].Target || a.Receivers[0].Target != b.Receivers[1].Target ||
		a.Exporters[0].Target == nil || a.Exporters[0].Target.Kind != Connector || a.Exporters[0].Target != b.Receivers[0].Target ||
		a.Receivers[1].Target == b.Exporters[0].Target {
		t.Fatal("shared or namespaced declaration identity lost")
	}
	if len(g.Components) != 8 || len(g.Unreferenced) != 1 || g.Unreferenced[0].ID != "batch/spare" || g.ReferenceScope != ExplicitReferencesOnly {
		t.Fatalf("unexpected inventory or coverage: %+v", g)
	}
}

func TestActiveGraphReferenceCoverage(t *testing.T) {
	for _, tc := range []struct {
		name, input, id     string
		want                ReferenceStatus
		wantInventoryGaps   int
		wantWiringGaps      int
		wantDeclarationGaps int
	}{
		{"literal missing", `service: {pipelines: {traces: {receivers: [custom/missing]}}}`, "custom/missing", ReferenceUndeclared, 0, 0, 0},
		{"opaque slot", `service: {pipelines: {traces: {receivers: ['${env:SECRET}', otlp]}}}`, "", ReferenceUnresolved, 0, 1, 0},
		{"opaque declarations", `receivers: env:RECEIVERS
service: {pipelines: {traces: {receivers: [custom/input]}}}`, "custom/input", ReferenceUnresolved, 0, 0, 1},
		{"opaque pipeline map key", `service: {pipelines: {'${env:NAME}': {}, traces: {receivers: [otlp]}}}
receivers: {otlp: {}}`, "otlp", ReferenceMatched, 1, 0, 0},
		{"opaque entire list", `service: {pipelines: {traces: {receivers: !include private.yaml}}}`, "", "", 0, 1, 0},
		{"ambiguous namespace", `receivers: {custom/id: {}}
connectors: {custom/id: {}}
service: {pipelines: {traces: {receivers: [custom/id]}}}`, "custom/id", ReferenceAmbiguous, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := graphFromYAML(t, tc.input)
			if len(g.Pipelines) != 1 {
				t.Fatalf("got %d pipelines", len(g.Pipelines))
			}
			p := g.Pipelines[0]
			if tc.want == "" {
				if len(p.Receivers) != 0 {
					t.Fatalf("opaque list fabricated references: %v", p.Receivers)
				}
			} else if len(p.Receivers) == 0 || p.Receivers[0].ID != tc.id || p.Receivers[0].Status != tc.want {
				t.Fatalf("got references %v, want %q (%s)", p.Receivers, tc.id, tc.want)
			}
			if tc.name == "opaque slot" && (len(p.Receivers) != 2 || p.Receivers[1].ID != "otlp") {
				t.Fatal("reference following opaque slot lost its position")
			}
			if g.ReferenceScope != PartialExplicitReferences || len(g.PipelineInventoryGaps) != tc.wantInventoryGaps ||
				len(p.WiringGaps) != tc.wantWiringGaps || len(g.DeclarationGaps[Receiver]) != tc.wantDeclarationGaps {
				t.Fatalf("unexpected coverage: %+v", g)
			}
		})
	}
}

func TestActiveGraphScopedSettingsAndExtensions(t *testing.T) {
	g := graphFromYAML(t, `
extensions:
  basicauth/client: {}
  health_check: {}
  storage/spare: {}
receivers: {otlp: {}}
exporters:
  otlp/out:
    endpoint: '${env:ENDPOINT}'
    auth: {authenticator: basicauth/client}
  custom/out:
    auth: {authenticator: storage/spare}
service:
  extensions: [health_check, '${file:/private}', missing/ext]
  pipelines:
    traces/main: {receivers: [otlp], exporters: [otlp/out]}
    logs/shared: {receivers: [otlp], exporters: [otlp/out]}
    metrics/other: {receivers: [otlp], exporters: [custom/out]}
`)
	if len(g.ServiceExtensions) != 3 || g.ServiceExtensions[0].Status != ReferenceMatched ||
		g.ServiceExtensions[1].Status != ReferenceUnresolved || g.ServiceExtensions[1].ID != "" ||
		g.ServiceExtensions[2].Status != ReferenceUndeclared || len(g.ServiceExtensionGaps) != 1 || len(g.PipelineInventoryGaps) != 0 {
		t.Fatalf("unexpected service extension evidence: %v", g.ServiceExtensions)
	}
	primary, shared, other := g.Pipelines[0].Exporters[0].Target, g.Pipelines[1].Exporters[0].Target, g.Pipelines[2].Exporters[0].Target
	if primary == nil || shared != primary || len(primary.SettingsGaps) != 1 || other == nil || len(other.SettingsGaps) != 0 {
		t.Fatal("settings coverage did not follow shared targets or leaked into unrelated pipeline")
	}
	if len(primary.ExtensionReferences) != 1 || primary.ExtensionReferences[0].Status != ReferenceMatched ||
		primary.ExtensionReferences[0].Target.ID != "basicauth/client" || len(other.ExtensionReferences) != 0 {
		t.Fatal("extension model lost supported reference or guessed custom semantics")
	}
	if len(g.Unreferenced) != 1 || g.Unreferenced[0].ID != "storage/spare" || g.ReferenceScope != PartialExplicitReferences {
		t.Fatalf("unexpected explicit reference inventory: %v", g.Unreferenced)
	}
}

func TestActiveGraphOpaqueContainers(t *testing.T) {
	for _, tc := range []struct {
		name, input string
		root        bool
	}{
		{"root", `file:/private`, true},
		{"service", `service: 'env:SERVICE'`, false},
		{"pipelines", `service: {pipelines: 'yaml:{}', extensions: []}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := graphFromYAML(t, tc.input)
			if len(g.Pipelines) != 0 || len(g.PipelineInventoryGaps) != 1 ||
				(len(g.DeclarationGaps[Receiver]) > 0) != tc.root || g.ReferenceScope != PartialExplicitReferences {
				t.Fatalf("opaque container looked like complete empty wiring: %+v", g)
			}
		})
	}
}

func TestActiveGraphUnsupportedSemanticsAreNeverComplete(t *testing.T) {
	g := graphFromYAML(t, `extensions: {storage/custom: {}}
exporters: {custom/out: {auth: {authenticator: storage/custom}}}
service: {pipelines: {traces: {exporters: [custom/out]}}}
`)
	if g.ReferenceScope != ExplicitReferencesOnly || len(g.Unreferenced) != 1 || g.Unreferenced[0].ID != "storage/custom" {
		t.Fatal("custom wiring was inferred or wrongly treated as complete")
	}
}

func TestActiveGraphOpaqueAuthenticator(t *testing.T) {
	for _, tc := range []struct{ name, setting, reason string }{
		{"provider value", `auth: {authenticator: 'file:/private'}`, "unresolved provider"},
		{"provider block", `auth: '${env:AUTH}'`, "unresolved substitution"},
		{"wrong shape", `auth: {authenticator: [not, an, id]}`, "unsupported authenticator setting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := graphFromYAML(t, "exporters:\n  otlp/out:\n    "+tc.setting+"\nservice: {pipelines: {traces: {exporters: [otlp/out]}}}")
			c := g.Pipelines[0].Exporters[0].Target
			if c == nil || !slices.Equal(c.ExtensionReferences, []Reference{{Status: ReferenceUnresolved}}) ||
				len(c.SettingsGaps) != 1 || c.SettingsGaps[0].Reason != tc.reason || g.ReferenceScope != PartialExplicitReferences {
				t.Fatalf("unexpected settings coverage for %s", tc.name)
			}
		})
	}
}
