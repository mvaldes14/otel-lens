package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func TestInspectVerboseFlag(t *testing.T) {
	fixture, err := os.ReadFile("../../testdata/runtime/snapshots/contrib-0.166.0/healthy-1.prom")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, command string
		args          []string
		code          int
		stderr        string
		verbose       bool
	}{
		{"default", "inspect", nil, 0, "", false},
		{"verbose", "inspect", []string{"--verbose", "--format=text", "--show-component-names"}, 0, "", true},
		{"false text", "inspect", []string{"--verbose=false"}, 0, "", false},
		{"JSON", "inspect", []string{"--verbose", "--format=json"}, 2, "--verbose requires text format", false},
		{"false JSON", "inspect", []string{"--format", "json", "--verbose=false"}, 2, "--verbose requires text format", false},
		{"audit", "audit", []string{"--verbose"}, 2, "invalid arguments (use --help)", false},
		{"diagnose", "diagnose", []string{"--verbose"}, 2, "invalid arguments (use --help)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				if _, err := w.Write(fixture); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()
			args := []string{tc.command}
			if tc.command != "audit" {
				args = append(args, "--endpoint", srv.URL, "--duration=1s", "--interval=1s", "--fail-on=warning")
			}
			var stdout, stderr bytes.Buffer
			got := Run(slices.Concat(args, tc.args), &stdout, &stderr)
			if got != tc.code {
				t.Fatalf("exit %d, want %d: %s", got, tc.code, &stderr)
			}
			if got != 0 {
				if calls.Load() != 0 || stdout.Len() != 0 || stderr.String() != "otellens: "+tc.stderr+"\n" {
					t.Fatalf("invalid mode reached collection or wrong channels: %d requests; stdout %q, stderr %q", calls.Load(), &stdout, &stderr)
				}
				return
			}
			if calls.Load() != 1 || stderr.Len() != 0 || strings.Contains(stdout.String(), "CHECK COVERAGE DETAILS") != tc.verbose {
				t.Fatalf("text mode or scrape count changed: %d requests; stdout %q, stderr %q", calls.Load(), &stdout, &stderr)
			}
			for line := range strings.SplitSeq(stdout.String(), "\n") {
				if strings.ContainsAny(line, "\x1b\t\r") || utf8.RuneCountInString(line) > 80 {
					t.Fatalf("non-TTY report is not plain 80-column text: %q", line)
				}
			}
		})
	}
}

func TestInspectVerboseHelpAndPipeWidth(t *testing.T) {
	for _, command := range []string{"inspect", "audit", "diagnose"} {
		var out bytes.Buffer
		if code := Run([]string{command, "--help"}, &out, io.Discard); code != 0 ||
			strings.Contains(out.String(), "-verbose") != (command == "inspect") {
			t.Errorf("unexpected %s help: exit %d, output %q", command, code, &out)
		}
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	if width := inspectTerminalWidth(writer); width != 0 {
		t.Errorf("pipe unexpectedly detected terminal width %d", width)
	}
}
