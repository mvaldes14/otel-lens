package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type codeTaskExecutor func(opts codeTaskOptions, task codeTask) (codeTaskResponse, error)

// runCodeTaskWorkflow invokes an explicitly selected local executable without
// a shell. The task description is passed on stdin, never on argv or in output.
func runCodeTaskWorkflow(opts codeTaskOptions, task codeTask) (codeTaskResponse, error) {
	if opts.runner == "" || !filepath.IsAbs(opts.runner) && !strings.ContainsRune(opts.runner, os.PathSeparator) {
		return codeTaskResponse{}, errCodeTaskInput
	}
	info, err := os.Stat(opts.runner)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return codeTaskResponse{}, errCodeTaskInput
	}
	normalizeCodeTask(&task)
	request := codeTaskRequest{Task: task, Config: codeTaskConfig{
		Type: opts.typeFilter, Runner: opts.runner, Delivery: opts.delivery,
	}}
	if len(opts.states) > 0 {
		request.Config.State = opts.states[0]
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return codeTaskResponse{}, errCodeTaskInput
	}
	ctx, cancel := context.WithTimeout(context.Background(), opts.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, opts.runner)
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr limitedCodeTaskBuffer
	stdout.limit = maxCodeTaskResults
	stderr.limit = 64 << 10
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return codeTaskResponse{}, errCodeTaskWorkflow
	}
	var response codeTaskResponse
	decoder := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil || decoder.Decode(new(any)) != io.EOF {
		return codeTaskResponse{}, errCodeTaskWorkflow
	}
	response, err = sanitizeCodeTaskResponse(response, task)
	if err != nil {
		return codeTaskResponse{}, errCodeTaskWorkflow
	}
	return response, nil
}

var errCodeTaskWorkflow = errors.New("code task workflow failed")

type limitedCodeTaskBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedCodeTaskBuffer) Write(p []byte) (int, error) {
	if b.Buffer.Len()+len(p) > b.limit {
		return 0, errors.New("workflow output exceeds limit")
	}
	return b.Buffer.Write(p)
}

func sanitizeCodeTaskResponse(response codeTaskResponse, task codeTask) (codeTaskResponse, error) {
	switch response.Status {
	case "completed", "needs_input", "failed":
	default:
		return codeTaskResponse{}, errCodeTaskWorkflow
	}
	response.Summary = sanitizeCodeTaskText(response.Summary, task)
	response.Trace = sanitizeCodeTaskText(response.Trace, task)
	if len(response.Trace) > 128 || strings.IndexFunc(response.Trace, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_-.:/", r))
	}) >= 0 {
		return codeTaskResponse{}, errCodeTaskWorkflow
	}
	if len(response.Evidence) > 256 {
		return codeTaskResponse{}, errCodeTaskWorkflow
	}
	for i, ref := range response.Evidence {
		clean, ok := safeCodeTaskReference(ref)
		if !ok || sanitizeCodeTaskText(clean, task) != clean {
			return codeTaskResponse{}, errCodeTaskWorkflow
		}
		response.Evidence[i] = clean
	}
	return response, nil
}

func sanitizeCodeTaskText(s string, task codeTask) string {
	s = strings.Join(strings.Fields(s), " ")
	for _, raw := range []string{task.Description, task.Title, task.Repository} {
		if raw != "" {
			s = strings.ReplaceAll(s, raw, "[redacted]")
			if collapsed := strings.Join(strings.Fields(raw), " "); collapsed != "" {
				s = strings.ReplaceAll(s, collapsed, "[redacted]")
			}
		}
	}
	runes := []rune(s)
	if len(runes) > 500 {
		s = string(runes[:500])
	}
	return s
}
