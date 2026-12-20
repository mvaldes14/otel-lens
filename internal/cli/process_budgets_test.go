package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInspectProcessBudgetFlagValidation(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests.Add(1) }))
	defer srv.Close()
	const cpu, memory = "--process-cpu-budget-cores", "--process-memory-budget-bytes"
	for _, tc := range []struct {
		name, command string
		args          []string
	}{
		{"missing CPU value", "inspect", []string{cpu}},
		{"empty CPU value", "inspect", []string{cpu + "="}},
		{"missing memory value", "inspect", []string{memory}},
		{"empty memory value", "inspect", []string{memory + "="}},
		{"zero CPU", "inspect", []string{cpu + "=0"}},
		{"negative CPU", "inspect", []string{cpu, "-0.5"}},
		{"CPU percent", "inspect", []string{cpu, "50%"}},
		{"millicores suffix", "inspect", []string{cpu, "500m"}},
		{"NaN CPU", "inspect", []string{cpu, "NaN"}},
		{"infinite CPU", "inspect", []string{cpu, "+Inf"}},
		{"overflow CPU", "inspect", []string{cpu, "1e309"}},
		{"underflow CPU", "inspect", []string{cpu, "1e-999"}},
		{"hex CPU", "inspect", []string{cpu, "0x1p0"}},
		{"zero memory", "inspect", []string{memory, "0"}},
		{"negative memory", "inspect", []string{memory, "-1"}},
		{"fractional memory", "inspect", []string{memory, "1.5"}},
		{"memory suffix", "inspect", []string{memory, "256MiB"}},
		{"overflow memory", "inspect", []string{memory, "18446744073709551616"}},
		{"private token", "inspect", []string{cpu, "private-token"}},
		{"audit rejects budgets", "audit", []string{memory, "1"}},
		{"diagnose rejects budgets", "diagnose", []string{cpu, "1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{tc.command, "--format=json"}
			if tc.command != "audit" {
				args = append(args, "--endpoint", srv.URL)
			}
			var stdout, stderr bytes.Buffer
			if code := Run(append(args, tc.args...), &stdout, &stderr); code != 2 || stdout.Len() != 0 ||
				stderr.String() != "otellens: invalid arguments (use --help)\n" || requests.Load() != 0 {
				t.Fatalf("exit=%d requests=%d stdout=%q stderr=%q", code, requests.Load(), &stdout, &stderr)
			}
		})
	}
	for _, command := range []string{"inspect", "diagnose", "audit"} {
		var stdout, stderr bytes.Buffer
		code := Run([]string{command, "--help"}, &stdout, &stderr)
		want := command == "inspect"
		if code != 0 || stderr.Len() != 0 || strings.Contains(stdout.String(), cpu[1:]) != want || strings.Contains(stdout.String(), memory[1:]) != want {
			t.Fatalf("%s help not scoped to inspect: %s", command, &stdout)
		}
	}
}

func TestInspectProcessBudgetsOnHTTP(t *testing.T) {
	body, err := os.ReadFile("../../testdata/runtime/process-identity/signoz-0.144.5-1.prom")
	if err != nil {
		t.Fatal(err)
	}
	// The CPU counter is constant across scrapes, and the RSS gauge is
	// positive. Exercise real zero, distinct from missing evidence.
	for _, tc := range []struct {
		name     string
		duration string
		want     []string
		absent   []string
		flags    []string
	}{
		{"omitted budgets", "1s", []string{`"rss_peak_sampled"`, `"resource_limits": "unknown"`}, []string{`"process_budgets"`, `"budget_comparison"`}, nil},
		{"independent memory budget", "1s", []string{`"memory_bytes": 1`, `"headroom": -165937151`}, []string{`"cpu_cores"`, `"cpu_gap"`}, []string{"--process-memory-budget-bytes=1"}},
		{"CPU needs two samples", "1s", []string{`"cpu_cores": 0.5`, `"cpu_gap": "no_fresh_process_observation"`}, []string{`"budget_comparison"`, `"memory_gap"`}, []string{"--process-cpu-budget-cores=0.5"}},
		{"measured zero CPU and over-budget RSS", "2s", []string{`"cpu_cores": 0.5`, `"used_percent": 0`, `"headroom": 0.5`, `"headroom": -165937151`}, []string{`"cpu_gap"`, `"memory_gap"`}, []string{"--process-cpu-budget-cores=5e-1", "--process-memory-budget-bytes=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				w.Write(body)
			}))
			defer srv.Close()
			var stdout, stderr bytes.Buffer
			args := []string{"inspect", "--endpoint", srv.URL + "/private-path?q=private-token", "--duration=" + tc.duration, "--interval=1s", "--format=json", "--fail-on=info"}
			code := Run(append(args, tc.flags...), &stdout, &stderr)
			if code != 0 || stderr.Len() != 0 || !json.Valid(stdout.Bytes()) {
				t.Fatalf("exit=%d, stdout=%s, stderr=%s", code, &stdout, &stderr)
			}
			for _, want := range tc.want {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("missing %q in %s", want, &stdout)
				}
			}
			for _, absent := range slices.Concat(tc.absent, []string{"private", "fixture-instance", "fixture-cluster", "host_name"}) {
				if strings.Contains(stdout.String(), absent) {
					t.Errorf("unexpected %q in %s", absent, &stdout)
				}
			}
		})
	}
}
