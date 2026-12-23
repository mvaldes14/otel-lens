package otellens

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunHelpUsesCanonicalExecutableName(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run(--help) exit code = %d", code)
	}
	if !strings.Contains(stderr.String(), "Usage of otellens:") {
		t.Fatalf("help did not use canonical command name:\n%s", stderr.String())
	}
}

func TestRunRejectsInvalidCollectionIntervals(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"--interval", "0s"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "interval and timeout must be positive") {
		t.Fatalf("invalid interval: code=%d stderr=%q", code, stderr.String())
	}
}
