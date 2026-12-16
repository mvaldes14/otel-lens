package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"audit", "--help"}, {"inspect", "-h"}, {"diagnose", "--help"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr); code != 0 {
				t.Fatalf("exit = %d, want 0; stderr = %q", code, stderr.String())
			}
			if stdout.Len() == 0 || stderr.Len() != 0 {
				t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
			}
			if len(args) == 1 {
				for _, command := range []string{"audit", "inspect", "diagnose"} {
					if !strings.Contains(stdout.String(), command) {
						t.Errorf("root help missing %s", command)
					}
				}
			}
		})
	}
}

func TestRunDoesNotReportUnimplementedWorkflowsAsSuccess(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"inspect", []string{"inspect", "--endpoint", "http://localhost:8888/metrics"}},
		{"diagnose", []string{"diagnose", "--config", "collector.yaml", "--endpoint", "https://localhost:8888/metrics", "--duration", "30s", "--interval", "5s", "--timeout", "10s", "--collector-version", "v0.0.0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr); code != 2 {
				t.Fatalf("exit = %d, want 2", code)
			}
			if stdout.Len() != 0 || !strings.Contains(stderr.String(), "not implemented yet") {
				t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
			}
		})
	}
}

func TestAuditGoldenAndGate(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		want, err := os.ReadFile("../../testdata/audit.golden." + format)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			threshold string
			exit      int
		}{{"", 0}, {"info", 1}, {"warning", 0}, {"critical", 0}} {
			t.Run(format+"/"+tc.threshold, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				path := filepath.Join(t.TempDir(), "synthetic-path-secret.yaml")
				data, err := os.ReadFile("../../testdata/audit.yaml")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				code := Run([]string{"audit", "--config", path, "--format", format, "--fail-on", tc.threshold}, &stdout, &stderr)
				if code != tc.exit || stderr.Len() != 0 {
					t.Fatalf("exit = %d, want %d; stderr = %q", code, tc.exit, stderr.String())
				}
				if strings.Contains(stdout.String(), "secret") || strings.Contains(stdout.String(), "memory_limiter/shared") {
					t.Fatal("audit output leaked raw configuration")
				}
				if !bytes.Equal(stdout.Bytes(), want) {
					t.Errorf("report differs from golden:\n%s", stdout.Bytes())
				}
			})
		}
	}
}

func TestAuditTransportGoldenAndWarningGate(t *testing.T) {
	for _, format := range []string{"text", "json"} {
		want, err := os.ReadFile("../../testdata/audit-transport.golden." + format)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			threshold string
			exit      int
		}{{"", 0}, {"warning", 1}, {"critical", 0}} {
			t.Run(format+"/"+tc.threshold, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				code := Run([]string{"audit", "--config", "../../testdata/audit-transport.yaml", "--format", format, "--fail-on", tc.threshold}, &stdout, &stderr)
				if code != tc.exit || stderr.Len() != 0 {
					t.Fatalf("exit = %d, want %d; stderr = %q", code, tc.exit, stderr.String())
				}
				if strings.Contains(stdout.String(), "secret") {
					t.Fatal("audit output leaked raw configuration")
				}
				if !bytes.Equal(stdout.Bytes(), want) {
					t.Errorf("report differs from golden:\n%s", stdout.Bytes())
				}
			})
		}
	}
}

func TestAuditSendingQueueGate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue.yaml")
	if err := os.WriteFile(path, []byte(`
processors: {memory_limiter: {}}
exporters: {otlp: {sending_queue: {enabled: false}}}
service: {pipelines: {traces: {processors: [memory_limiter], exporters: [otlp]}}}
`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		threshold string
		exit      int
	}{{"", 0}, {"info", 1}, {"warning", 0}} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"audit", "--config", path, "--fail-on", tc.threshold}, &stdout, &stderr)
		if code != tc.exit || stderr.Len() != 0 || !strings.Contains(stdout.String(), "CFG005 finding [exporter#1]") {
			t.Errorf("threshold %q: exit=%d, stdout=%q, stderr=%q", tc.threshold, code, stdout.String(), stderr.String())
		}
	}
}

func TestAuditUnknownDoesNotTriggerGate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unresolved.yaml")
	if err := os.WriteFile(path, []byte("service: {pipelines: '${file:private}'}"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"audit", "--config", path, "--format", "json", "--fail-on", "info"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 || strings.Contains(stdout.String(), "private") {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}
	var audit struct {
		Coverage struct {
			Unknown int `json:"unknown"`
		} `json:"coverage"`
		Rules, Shared []struct {
			Rule, Outcome string
		}
	}
	if err := json.Unmarshal(stdout.Bytes(), &audit); err != nil {
		t.Fatal(err)
	}
	// Coverage counts rules, not YAML expressions. One opaque inventory
	// prevents both limiter checks, reference proof, and both exporter checks.
	want := [...]string{"CFG001", "CFG002", "CFG003", "CFG004", "CFG005"}
	if audit.Coverage.Unknown != len(want) || len(audit.Rules) != len(want) || len(audit.Shared) != len(want) {
		t.Fatalf("unexpected inventory coverage: %+v", audit)
	}
	for i, id := range want {
		if rule, target := audit.Rules[i], audit.Shared[i]; rule.Rule != id || rule.Outcome != "unknown" ||
			target.Rule != id || target.Outcome != "unknown" {
			t.Errorf("%s: unexpected rule/target outcomes: %+v / %+v", id, rule, target)
		}
	}
}

func TestAuditRejectsUnsafeInput(t *testing.T) {
	const marker = "synthetic-secret"
	cases := []struct{ name, content, diagnostic string }{
		{"malformed", "unknown: *" + marker, "malformed YAML"},
		{"duplicate", "unknown: {" + marker + ": 1, " + marker + ": 2}", "duplicate YAML mapping key"},
		{"multidocument", "{}\n---\n" + marker, "exactly one YAML document"},
		{"oversized", "# " + marker + strings.Repeat(" ", 1<<20), "size limit"},
		{"too deep", "unknown: " + strings.Repeat("[", 64) + marker + strings.Repeat("]", 64), "depth limit"},
		{"unsupported tag", "unknown: !custom " + marker, "unsupported YAML"},
		{"missing file", "", "cannot read a regular local config file"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), marker+".yaml")
			if tc.content != "" {
				if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, format := range []string{"text", "json"} {
				var stdout, stderr bytes.Buffer
				code := Run([]string{"audit", "--config", path, "--format", format}, &stdout, &stderr)
				if code != 2 || stdout.Len() != 0 || strings.Contains(stderr.String(), marker) ||
					!strings.Contains(stderr.String(), tc.diagnostic) {
					t.Errorf("%s: exit = %d, stdout = %q, stderr = %q", format, code, stdout.String(), stderr.String())
				}
			}
		})
	}
}

func TestInvalidArgumentsAreSanitized(t *testing.T) {
	const secret = "secret-should-not-appear"
	cases := []struct {
		name string
		args []string
	}{
		{"no command", nil},
		{"unknown command", []string{"unknown", secret}},
		{"missing config", []string{"audit", "--format", "json"}},
		{"missing endpoint", []string{"inspect", "--format", "json"}},
		{"invalid format", []string{"audit", "--config", "collector.yaml", "--format", secret}},
		{"invalid severity", []string{"audit", "--config", "collector.yaml", "--fail-on", secret}},
		{"bad flag", []string{"audit", "--config", "collector.yaml", "--format", "json", "--token=" + secret}},
		{"extra arg", []string{"audit", "--config", "collector.yaml", secret}},
		{"URL userinfo", []string{"inspect", "--format", "json", "--endpoint", "https://" + secret + "@localhost:8888/metrics"}},
		{"URL query", []string{"inspect", "--format", "json", "--endpoint", "https://localhost:8888/metrics?token=" + secret, "--duration", "0s"}},
		{"invalid duration", []string{"inspect", "--endpoint", "http://localhost:8888/metrics", "--duration", "wat" + secret}},
		{"unsupported flag", []string{"audit", "--config", "collector.yaml", "--strict-coverage"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr); code != 2 {
				t.Fatalf("exit = %d, want 2", code)
			}
			if stdout.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), secret) {
				t.Fatalf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
			}
		})
	}
}
