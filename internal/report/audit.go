// Package report projects static findings onto a redacted, deterministic report.
package report

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mvaldes14/otel-lens/internal/config"
	"github.com/mvaldes14/otel-lens/internal/rules"
)

type Audit struct {
	SchemaVersion int          `json:"schema_version"`
	Command       string       `json:"command"`
	Coverage      coverage     `json:"coverage"`
	Rules         []ruleStatus `json:"rules"`
	Pipelines     []pipeline   `json:"pipelines"`
	Shared        []check      `json:"shared"`
}

type coverage struct {
	Evaluated     int `json:"evaluated"`
	Unknown       int `json:"unknown"`
	NotApplicable int `json:"not_applicable"`
}

type ruleStatus struct {
	Rule    rules.ID      `json:"rule"`
	Outcome rules.Outcome `json:"outcome"`
	Unknown int           `json:"unknown_targets"`
}

type pipeline struct {
	Label  string  `json:"label"`
	Checks []check `json:"checks"`
}

type check struct {
	Rule       rules.ID      `json:"rule"`
	Outcome    rules.Outcome `json:"outcome"`
	Component  string        `json:"component,omitempty"`
	Reason     string        `json:"reason"`
	ConfigPath string        `json:"config_path,omitempty"`
	Position   int           `json:"processor_position,omitempty"`
	Finding    *finding      `json:"finding,omitempty"`
}

type finding struct {
	Title          string `json:"title"`
	Severity       string `json:"severity"`
	Impact         string `json:"impact"`
	Confidence     string `json:"confidence"`
	Recommendation string `json:"recommendation"`
	Reference      string `json:"reference"`
}

// NewAudit does not retain raw pipeline/component identities, configuration
// settings or file paths. Labels use an allowlisted prefix and an ordinal.
func NewAudit(results []rules.Result) Audit {
	r := Audit{
		SchemaVersion: 1, Command: "audit", Rules: []ruleStatus{},
		Pipelines: []pipeline{}, Shared: []check{},
	}
	sorted := slices.Clone(results)
	slices.SortFunc(sorted, func(a, b rules.Result) int {
		return cmp.Or(cmp.Compare(a.PipelineID, b.PipelineID), cmp.Compare(a.Rule, b.Rule),
			compareComponents(componentKey{a.ComponentKind, a.ComponentID}, componentKey{b.ComponentKind, b.ComponentID}),
			cmp.Compare(a.ConfigPath, b.ConfigPath), cmp.Compare(a.Reason, b.Reason))
	})
	componentLabels := labelComponents(sorted)
	summaries := make(map[rules.ID]ruleStatus)
	ordinals := make(map[string]int)
	var lastID string
	for _, result := range sorted {
		status := summaries[result.Rule]
		status.Rule = result.Rule
		if outcomeRank(result.Outcome) > outcomeRank(status.Outcome) {
			status.Outcome = result.Outcome
		}
		if result.Outcome == rules.Unknown {
			status.Unknown++
		}
		summaries[result.Rule] = status

		c := check{Rule: result.Rule, Outcome: result.Outcome, Reason: result.Reason, Position: result.Position,
			ConfigPath: result.ConfigPath, Component: componentLabels[componentKey{result.ComponentKind, result.ComponentID}]}
		if c.ConfigPath == "" && result.PipelineID != "" && (result.Rule == rules.MissingMemoryLimiter || result.Rule == rules.MemoryLimiterOrder) {
			c.ConfigPath = "service.pipelines.*.processors"
		}
		if result.Outcome == rules.Finding {
			info := result.Rule.Info()
			c.Finding = &finding{info.Title, info.Severity, info.Impact, "structural observation", info.Recommendation, info.Reference}
		}
		if result.PipelineID == "" {
			r.Shared = append(r.Shared, c)
			continue
		}
		if result.PipelineID != lastID {
			signal := reportSignal(result.PipelineID)
			ordinals[signal]++
			r.Pipelines = append(r.Pipelines, pipeline{Label: fmt.Sprintf("%s#%d", signal, ordinals[signal])})
			lastID = result.PipelineID
		}
		p := &r.Pipelines[len(r.Pipelines)-1]
		p.Checks = append(p.Checks, c)
	}
	for _, s := range summaries {
		r.Rules = append(r.Rules, s)
		switch s.Outcome {
		case rules.Pass, rules.Finding:
			r.Coverage.Evaluated++
		case rules.Unknown:
			r.Coverage.Unknown++
		case rules.NotApplicable:
			r.Coverage.NotApplicable++
		}
	}
	slices.SortFunc(r.Rules, func(a, b ruleStatus) int { return cmp.Compare(a.Rule, b.Rule) })
	return r
}

type componentKey struct {
	kind config.ComponentKind
	id   string
}

func compareComponents(a, b componentKey) int {
	return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.id, b.id))
}

func labelComponents(results []rules.Result) map[componentKey]string {
	labels := make(map[componentKey]string)
	var keys []componentKey
	for _, r := range results {
		if r.ComponentID == "" {
			continue
		}
		key := componentKey{r.ComponentKind, r.ComponentID}
		if _, ok := labels[key]; !ok {
			keys = append(keys, key)
			labels[key] = ""
		}
	}
	slices.SortFunc(keys, compareComponents)
	ordinals := make(map[string]int)
	for _, key := range keys {
		prefix := "component"
		switch key.kind {
		case config.Receiver, config.Processor, config.Exporter, config.Connector, config.Extension:
			prefix = strings.TrimSuffix(string(key.kind), "s")
		}
		ordinals[prefix]++
		labels[key] = fmt.Sprintf("%s#%d", prefix, ordinals[prefix])
	}
	return labels
}

func reportSignal(id string) string {
	signal, _, _ := strings.Cut(id, "/")
	switch signal {
	case "logs", "metrics", "traces":
		return signal
	default:
		return "other"
	}
}

func outcomeRank(o rules.Outcome) int {
	switch o {
	case rules.Finding:
		return 4
	case rules.Unknown:
		return 3
	case rules.Pass:
		return 2
	case rules.NotApplicable:
		return 1
	default:
		return 0
	}
}

func severityRank(s string) int {
	switch s {
	case "info":
		return 1
	case "warning":
		return 2
	case "critical":
		return 3
	default:
		return 0
	}
}

// MeetsThreshold considers only findings. Empty threshold disables the gate.
func (r Audit) MeetsThreshold(threshold string) bool {
	rank := severityRank(threshold)
	if rank == 0 {
		return false
	}
	match := func(c check) bool { return c.Finding != nil && severityRank(c.Finding.Severity) >= rank }
	for _, p := range r.Pipelines {
		if slices.ContainsFunc(p.Checks, match) {
			return true
		}
	}
	return slices.ContainsFunc(r.Shared, match)
}

func (r Audit) JSON() ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetIndent("", "  ")
	if err := e.Encode(r); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (r Audit) Text() []byte {
	var b bytes.Buffer
	fmt.Fprintln(&b, "OtelLens audit — static checks only; not Collector validation")
	fmt.Fprintf(&b, "Coverage: %d evaluated | %d unknown | %d not applicable\n", r.Coverage.Evaluated, r.Coverage.Unknown, r.Coverage.NotApplicable)
	for _, s := range r.Rules {
		fmt.Fprintf(&b, "  %s: %s (%d unknown targets)\n", s.Rule, s.Outcome, s.Unknown)
	}
	for _, p := range r.Pipelines {
		fmt.Fprintf(&b, "\nPipeline %s\n", p.Label)
		for _, c := range p.Checks {
			printCheck(&b, c)
		}
	}
	if len(r.Shared) != 0 {
		fmt.Fprintln(&b, "\nShared (inventory or cross-pipeline evidence)")
		for _, c := range r.Shared {
			printCheck(&b, c)
		}
	}
	return b.Bytes()
}

func printCheck(b *bytes.Buffer, c check) {
	fmt.Fprintf(b, "  %s %s", c.Rule, c.Outcome)
	if c.Component != "" {
		fmt.Fprintf(b, " [%s]", c.Component)
	}
	fmt.Fprintf(b, ": %s", c.Reason)
	if c.Position != 0 {
		fmt.Fprintf(b, " (processor %d)", c.Position)
	}
	fmt.Fprintln(b)
	if f := c.Finding; f != nil {
		fmt.Fprintf(b, "    %s: %s\n    Next: %s\n    Reference: %s\n", f.Severity, f.Impact, f.Recommendation, f.Reference)
	}
}
