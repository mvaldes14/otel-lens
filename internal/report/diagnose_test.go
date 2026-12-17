package report

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mvaldes14/otel-lens/internal/metrics"
)

func TestDiagnoseKeepsSourceReportsSeparate(t *testing.T) {
	audit := NewAudit(nil)
	inspect := NewInspect(metrics.Result{}, 5, "")
	diagnose := NewDiagnose(audit, inspect)

	data, err := diagnose.JSON()
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		SchemaVersion int    `json:"schema_version"`
		Command       string `json:"command"`
		Binding       struct {
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"binding"`
		Audit   json.RawMessage `json:"audit"`
		Inspect json.RawMessage `json:"inspect"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.SchemaVersion != 1 || envelope.Command != "diagnose" || envelope.Binding.Status != "unverified" || envelope.Binding.Reason == "" {
		t.Fatalf("unexpected diagnose envelope: %+v", envelope)
	}
	wantAudit, err := audit.JSON()
	if err != nil {
		t.Fatal(err)
	}
	wantInspect, err := inspect.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(envelope.Audit, wantAudit) || !sameJSON(envelope.Inspect, wantInspect) {
		t.Fatal("diagnose changed nested audit or inspect report contract")
	}

	text := string(diagnose.Text())
	for _, marker := range []string{"Binding: unverified", "=== Static configuration audit ===", "=== Runtime endpoint inspection", "not attributed to config pipelines"} {
		if !strings.Contains(text, marker) {
			t.Errorf("text report missing %q", marker)
		}
	}
}

func sameJSON(a, b []byte) bool {
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}
