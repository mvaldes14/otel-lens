package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestInspectReceiverRefusalGate(t *testing.T) {
	for _, tc := range []struct {
		signal, phase, gate, format, outcome string
		names, gap                           bool
		exit                                 int
	}{
		{"metrics", "failed", "warning", "json", "finding", false, false, 1},
		{"traces", "failed", "info", "text", "finding", true, false, 1},
		{"traces", "failed", "critical", "json", "finding", false, false, 0},
		{"metrics", "failed", "", "text", "finding", false, false, 0},
		{"metrics", "healthy", "warning", "json", "pass", false, false, 0},
		{"traces", "idle", "warning", "json", "unknown", false, false, 0},
		{"traces", "failed", "warning", "json", "unknown", false, true, 0},
		{"logs", "failed", "warning", "json", "finding", false, false, 1},
		{"logs", "failed", "critical", "json", "finding", false, false, 0},
		{"logs", "failed", "warning", "text", "finding", true, false, 1},
		{"logs", "failed", "warning", "json", "unknown", false, true, 0},
		{"logs", "healthy", "warning", "json", "pass", false, false, 0},
		{"logs", "idle", "warning", "json", "unknown", false, false, 0},
	} {
		name := strings.Join([]string{tc.signal, tc.phase, tc.gate, tc.format}, "/")
		if tc.gap {
			name += "/scrape_gap"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			receiverID := "custom_ingest/PrivateReceiver"
			if tc.signal == "logs" {
				receiverID = "filelog/fixture"
			}
			var scrapes []string
			for _, n := range []string{"1", "2"} {
				path := filepath.Join("..", "..", "testdata", "runtime", "receiver-refusals", tc.signal, "contrib-0.166.0", tc.phase+"-"+n+".prom")
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				scrape := string(b)
				if tc.signal != "logs" {
					scrape = strings.NewReplacer(`receiver="otlp"`, `receiver="`+receiverID+`"`, `transport="http"`, `transport="private-transport"`).Replace(scrape)
				}
				scrapes = append(scrapes, scrape)
			}
			if tc.gap {
				scrapes = []string{scrapes[0], "broken private-token\n", scrapes[1]}
			}
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				if _, err := io.WriteString(w, scrapes[min(int(requests.Add(1))-1, len(scrapes)-1)]); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			duration := "2s"
			if tc.gap {
				duration = "3s"
			}
			args := []string{"inspect", "--endpoint", server.URL + "?token=private-token", "--duration", duration,
				"--interval", "1s", "--timeout", "1s", "--format", tc.format}
			if tc.gate != "" {
				args = append(args, "--fail-on", tc.gate)
			}
			if tc.names {
				args = append(args, "--show-component-names")
			}
			if tc.format == "text" {
				args = append(args, "--verbose")
			}
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr); code != tc.exit || stderr.Len() != 0 {
				t.Fatalf("exit %d, want %d; stderr %q; stdout %s", code, tc.exit, &stderr, &stdout)
			}
			for _, private := range []string{"private-token", "fixture-instance", "private-transport", "127.0.0.1"} {
				if strings.Contains(stdout.String(), private) {
					t.Fatalf("report leaked %q", private)
				}
			}
			if strings.Contains(stdout.String(), receiverID) != tc.names {
				t.Fatalf("receiver ID visibility not controlled by text opt-in: %s", &stdout)
			}
			if tc.format == "text" {
				want := "Receiver refusals [" + tc.signal + "]: receiver#1 series#1"
				if tc.signal == "logs" {
					want = `Receiver refusals [logs]: receiver series#1 ("filelog/fixture")`
				}
				if text := strings.Join(strings.Fields(stdout.String()), " "); !strings.Contains(text, want) || !strings.Contains(text, "(rule-local) (RUN004)") {
					t.Fatalf("missing receiver-local finding: %s", &stdout)
				}
				return
			}
			type counterRule struct {
				ID, Signal, Outcome, Scope string
				Series                     []struct {
					Evidence *struct{ Delta float64 }
				}
			}
			var r struct {
				Refusals []counterRule `json:"receiver_refusal_rules"`
				Logs     []counterRule `json:"counter_rules"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
				t.Fatal(err)
			}
			if len(r.Refusals) != 2 {
				t.Fatalf("unexpected receiver report: %s", &stdout)
			}
			rules, signal := r.Refusals, tc.signal
			if tc.signal == "logs" {
				rules, signal = r.Logs, ""
			}
			for _, rule := range rules {
				if rule.ID != "RUN004" || rule.Signal != signal {
					continue
				}
				if rule.Scope != "receiver" || rule.Outcome != tc.outcome {
					t.Fatalf("unexpected receiver rule: %+v", rule)
				}
				hasEvidence := len(rule.Series) == 1 && rule.Series[0].Evidence != nil
				if hasEvidence != (tc.outcome != "unknown") || hasEvidence && (rule.Series[0].Evidence.Delta > 0) != (tc.outcome == "finding") {
					t.Fatalf("unexpected receiver evidence: %s", &stdout)
				}
				if tc.signal == "logs" && tc.outcome == "finding" && rule.Series[0].Evidence.Delta != 88 {
					t.Fatal("logs finding does not match captured filelog delta")
				}
				if tc.gap && !strings.Contains(stdout.String(), "discontinuous_counter_samples") {
					t.Fatal("failed scrape did not break counter interval")
				}
				return
			}
			t.Fatalf("missing RUN004 [%s]", tc.signal)
		})
	}
}
