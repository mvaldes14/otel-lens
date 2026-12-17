package report

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Binding describes whether supplied static config can be tied to the runtime
// instance. Diagnose currently has no verified binding evidence, so its results
// remain separate and runtime evidence is never attributed to config pipelines.
type Binding struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// Diagnose composes existing audit and inspect contracts without changing
// either report's schema or promoting unverified runtime evidence to pipelines.
type Diagnose struct {
	SchemaVersion int     `json:"schema_version"`
	Command       string  `json:"command"`
	Binding       Binding `json:"binding"`
	Audit         Audit   `json:"audit"`
	Inspect       Inspect `json:"inspect"`
}

const unverifiedBindingReason = "the supplied configuration cannot be verified as the configuration running at the metrics endpoint"

func NewDiagnose(audit Audit, inspect Inspect) Diagnose {
	return Diagnose{
		SchemaVersion: 1,
		Command:       "diagnose",
		Binding:       Binding{Status: "unverified", Reason: unverifiedBindingReason},
		Audit:         audit,
		Inspect:       inspect,
	}
}

func (r Diagnose) MeetsThreshold(threshold string) bool {
	return r.Audit.MeetsThreshold(threshold) || r.Inspect.MeetsThreshold(threshold)
}

func (r Diagnose) JSON() ([]byte, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetIndent("", "  ")
	if err := e.Encode(r); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (r Diagnose) Text() []byte {
	var out bytes.Buffer
	fmt.Fprintln(&out, "OtelLens diagnose — static and runtime evidence; config/runtime binding unverified")
	fmt.Fprintf(&out, "Binding: %s — %s\n", r.Binding.Status, r.Binding.Reason)
	fmt.Fprintln(&out, "\n=== Static configuration audit ===")
	out.Write(r.Audit.Text())
	fmt.Fprintln(&out, "\n=== Runtime endpoint inspection (not attributed to config pipelines) ===")
	out.Write(r.Inspect.Text())
	return out.Bytes()
}
