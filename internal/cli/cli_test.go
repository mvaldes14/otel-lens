package cli

import (
	"bytes"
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
		{"audit", []string{"audit", "--config", "collector.yaml"}},
		{"audit json", []string{"audit", "--config", "collector.yaml", "--format", "json", "--fail-on", "warning"}},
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
