package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type codeTaskTestResult struct {
	SchemaVersion int    `json:"schema_version"`
	Trace         string `json:"trace"`
	Task          string `json:"task"`
	Outcome       string `json:"outcome"`
	DurationMS    int64  `json:"duration_ms"`
	Workflow      struct {
		Status   string   `json:"status"`
		Summary  string   `json:"summary"`
		Trace    string   `json:"trace"`
		Evidence []string `json:"evidence"`
	} `json:"workflow"`
}

func writeCodeTaskTestFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "task.yaml")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func decodeCodeTaskTestResult(t *testing.T, out []byte) codeTaskTestResult {
	t.Helper()
	var result codeTaskTestResult
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("invalid JSON %q: %v", out, err)
	}
	return result
}

func TestCodeTaskReadsDirectWrappedAndDescription(t *testing.T) {
	const description = "private-description-must-not-leak"
	direct := writeCodeTaskTestFile(t, "key: DO-101\ntitle: private-title\ntype: code\nstate: doing\ndescription: |\n  "+description+"\n")
	wrapped := writeCodeTaskTestFile(t, "task:\n  key: DO-102\n  type: Code\n  state: in_progress\n  description: "+description+"\n")
	plain := writeCodeTaskTestFile(t, description+"\n")
	for _, tc := range []struct {
		name, taskKey, expected, state string
		args                           []string
	}{
		{"direct", "DO-101", "dry_run", "doing", []string{"--task", direct}},
		{"wrapped", "DO-102", "dry_run", "doing", []string{"--task", wrapped}},
		{"plain description", "DO-103", "dry_run", "doing", []string{"--description", plain, "--key", "DO-103", "--task-state", "doing"}},
		{"state filter", "DO-101", "skipped", "", []string{"--task", direct, "--state", "todo"}},
		{"type filter", "DO-101", "skipped", "", []string{"--task", direct, "--type", "non-code"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, command := range [][]string{{"code-task"}, {"code", "task"}} {
				var stdout, stderr bytes.Buffer
				args := append(append([]string{}, command...), tc.args...)
				args = append(args, "--dry-run", "--format", "json")
				if code := Run(args, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
					t.Fatalf("exit=%d stderr=%q", code, stderr.String())
				}
				result := decodeCodeTaskTestResult(t, stdout.Bytes())
				if result.SchemaVersion != 1 || result.Task != tc.taskKey || result.Outcome != tc.expected || result.Trace == "" {
					t.Fatalf("unexpected result: %+v", result)
				}
				for _, private := range []string{description, "private-title", "private-description"} {
					if strings.Contains(stdout.String(), private) {
						t.Fatalf("output leaked task input: %s", stdout.String())
					}
				}
			}
		})
	}
}

func TestCodeTaskConfigFiltersAndDescription(t *testing.T) {
	description := writeCodeTaskTestFile(t, "private body")
	config := writeCodeTaskTestFile(t, "type: code\nstate: doing\ndelivery: local\nrepository: private-repo\nbase_branch: main\n")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"code-task", "--description", description, "--key", "DO-111", "--task-state", "doing",
		"--config", config, "--dry-run", "--format", "json"}, &stdout, &stderr)
	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	result := decodeCodeTaskTestResult(t, stdout.Bytes())
	if result.Task != "DO-111" || result.Outcome != "dry_run" {
		t.Fatalf("config defaults not applied: %+v", result)
	}
	if strings.Contains(stdout.String(), "private") {
		t.Fatalf("config or description leaked: %s", stdout.String())
	}

	for _, tc := range []struct {
		name, filter, value string
	}{
		{"bad state", "--state", "not-a-state"},
		{"bad type", "--type", "code,invalid"},
		{"bad delivery", "--delivery", "deploy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			args := []string{"code-task", "--description", description, "--dry-run", tc.filter, tc.value}
			if code := Run(args, &out, &errOut); code != 2 || out.Len() != 0 || !strings.Contains(errOut.String(), "invalid") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
			}
		})
	}
}

func TestCodeTaskWorkflowInvocationAndRedaction(t *testing.T) {
	const (
		title       = "private-title"
		description = "private-description"
		repo        = "private-repository"
	)
	task := writeCodeTaskTestFile(t, "key: DO-201\ntitle: "+title+"\ntype: code\nstate: todo\ndescription: "+description+"\nrepository: "+repo+"\n")
	capture := filepath.Join(t.TempDir(), "request.json")
	script := filepath.Join(t.TempDir(), "workflow.sh")
	content := "#!/bin/sh\ncat > \"$CODE_TASK_CAPTURE\"\nprintf '%s' '{\"status\":\"completed\",\"summary\":\"private-description\",\"trace\":\"run-1\",\"evidence\":[\"evidence/1\",\"https://example.com/pull/1\"]}'\n"
	if err := os.WriteFile(script, []byte(content), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODE_TASK_CAPTURE", capture)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"code-task", "--task", task, "--runner", script, "--format", "json"}, &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	result := decodeCodeTaskTestResult(t, stdout.Bytes())
	if result.Outcome != "completed" || result.Workflow.Status != "completed" || result.Workflow.Trace != "run-1" ||
		len(result.Workflow.Evidence) != 2 || result.Workflow.Summary != "[redacted]" {
		t.Fatalf("unexpected workflow result: %+v", result)
	}
	for _, private := range []string{title, description, repo, capture, script} {
		if strings.Contains(stdout.String(), private) {
			t.Fatalf("output leaked %q: %s", private, stdout.String())
		}
	}
	request, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	for _, wanted := range []string{description, title, repo, `"key":"DO-201"`} {
		if !bytes.Contains(request, []byte(wanted)) {
			t.Fatalf("runner did not receive verified context %q: %s", wanted, request)
		}
	}
}

func TestCodeTaskInjectedExecutorAndFailure(t *testing.T) {
	task := writeCodeTaskTestFile(t, "key: DO-202\ntype: code\nstate: todo\ndescription: private-body\n")
	var stdout, stderr bytes.Buffer
	executor := func(opts codeTaskOptions, task codeTask) (codeTaskResponse, error) {
		if opts.runner != "injected" {
			t.Fatalf("unexpected runner %q", opts.runner)
		}
		return codeTaskResponse{Status: "needs_input", Summary: "need more input", Trace: "run-2", Evidence: []string{"notes/2"}}, nil
	}
	code := runCodeTaskWithRunner([]string{"--task", task, "--runner", "injected", "--format", "json"}, &stdout, &stderr, executor)
	if code != 1 || stderr.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	result := decodeCodeTaskTestResult(t, stdout.Bytes())
	if result.Outcome != "needs_input" || result.Workflow.Trace != "run-2" || result.Workflow.Evidence[0] != "notes/2" {
		t.Fatalf("unexpected result: %+v", result)
	}

	stdout.Reset()
	stderr.Reset()
	bad := func(codeTaskOptions, codeTask) (codeTaskResponse, error) {
		return codeTaskResponse{Status: "completed", Summary: "private-body", Evidence: []string{"../secret"}}, nil
	}
	if code := runCodeTaskWithRunner([]string{"--task", task, "--runner", "injected", "--format", "json"}, &stdout, &stderr, bad); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "workflow failed") {
		t.Fatalf("unsafe workflow result: exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestCodeTaskWorkflowProcessErrorSanitized(t *testing.T) {
	const secret = "private-process-secret"
	task := writeCodeTaskTestFile(t, "key: DO-203\ntype: code\nstate: todo\ndescription: "+secret+"\n")
	script := filepath.Join(t.TempDir(), "fail.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho "+secret+" >&2\nexit 3\n"), 0700); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"code-task", "--task", task, "--runner", script}, &stdout, &stderr); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "workflow failed") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stderr.String(), secret) {
		t.Fatalf("runner stderr leaked: %q", stderr.String())
	}
}

func TestCodeTaskInvalidInputIsSanitized(t *testing.T) {
	const marker = "do-not-echo-this"
	cases := []struct{ name, content string }{
		{"unknown field", "key: DO-301\ntype: code\nstate: todo\ndescription: " + marker + "\nunknown: value\n"},
		{"wrapped unknown field", "task:\n  key: DO-301\n  type: code\n  state: todo\n  description: " + marker + "\n  unknown: value\n"},
		{"multi document", "key: DO-301\ntype: code\nstate: todo\ndescription: " + marker + "\n---\nkey: DO-302\n"},
		{"alias", "base: &base\n  key: DO-301\n  type: code\n  state: todo\n  description: " + marker + "\ntask: *base\n"},
		{"custom tag", "key: DO-301\ntype: code\nstate: todo\ndescription: !private " + marker + "\n"},
		{"bad key", "key: invalid\ntype: code\nstate: todo\ndescription: " + marker + "\n"},
		{"bad type", "key: DO-301\ntype: other\nstate: todo\ndescription: " + marker + "\n"},
		{"bad state", "key: DO-301\ntype: code\nstate: unknown\ndescription: " + marker + "\n"},
		{"no description", "key: DO-301\ntype: code\nstate: todo\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeCodeTaskTestFile(t, tc.content)
			var stdout, stderr bytes.Buffer
			if code := Run([]string{"code-task", "--task", path, "--dry-run", "--format", "json"}, &stdout, &stderr); code != 2 || stdout.Len() != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if strings.Contains(stderr.String(), marker) {
				t.Fatalf("input leaked in error: %q", stderr.String())
			}
		})
	}

	for _, args := range [][]string{
		{"code-task"},
		{"code-task", "--task", "one", "--description", "two"},
		{"code-task", "--task", "/does/not/exist", "--dry-run"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 2 || stdout.Len() != 0 {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}

	oversize := writeCodeTaskTestFile(t, strings.Repeat("x", maxCodeTaskBytes+1))
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"code-task", "--task", oversize, "--dry-run"}, &stdout, &stderr); code != 2 || stdout.Len() != 0 {
		t.Fatalf("oversize exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestCodeTaskHelp(t *testing.T) {
	for _, args := range [][]string{{"code-task", "--help"}, {"code", "task", "--help"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 0 || stdout.Len() == 0 || stderr.Len() != 0 {
			t.Fatalf("args=%v exit=%d stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
		}
	}
}

func TestCodeTaskConcurrentInvocations(t *testing.T) {
	const count = 12
	type invocation struct {
		key, path string
	}
	invocations := make([]invocation, count)
	for i := range count {
		key := fmt.Sprintf("DO-%d", 400+i)
		invocations[i] = invocation{key, writeCodeTaskTestFile(t, "key: "+key+"\ntype: code\nstate: todo\ndescription: private-"+key+"\n")}
	}
	executor := func(_ codeTaskOptions, task codeTask) (codeTaskResponse, error) {
		time.Sleep(time.Duration(task.Key[len(task.Key)-1]-'0') * time.Millisecond)
		return codeTaskResponse{Status: "completed", Summary: "done " + task.Key, Trace: "trace-" + task.Key}, nil
	}
	type result struct {
		key, trace, text string
		err              error
	}
	results := make(chan result, count)
	var wg sync.WaitGroup
	for _, invocation := range invocations {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var stdout, stderr bytes.Buffer
			if code := runCodeTaskWithRunner([]string{"--task", invocation.path, "--runner", "injected", "--format", "json"}, &stdout, &stderr, executor); code != 0 {
				results <- result{key: invocation.key, err: fmt.Errorf("exit=%d stderr=%s", code, stderr.String())}
				return
			}
			var parsed codeTaskTestResult
			if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
				results <- result{key: invocation.key, err: err}
				return
			}
			results <- result{key: invocation.key, trace: parsed.Workflow.Trace, text: stdout.String()}
		}()
	}
	wg.Wait()
	close(results)
	seen := make(map[string]bool)
	for result := range results {
		if result.err != nil {
			t.Errorf("%s: %v", result.key, result.err)
			continue
		}
		if result.trace != "trace-"+result.key || strings.Contains(result.text, "private-") {
			t.Errorf("mismatched concurrent output for %s: %s", result.key, result.text)
		}
		seen[result.trace] = true
	}
	if len(seen) != count {
		t.Fatalf("expected %d distinct traces, got %d", count, len(seen))
	}
}
