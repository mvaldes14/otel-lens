package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	maxCodeTaskBytes   = 1 << 20
	maxCodeTaskConfig  = 64 << 10
	maxCodeTaskResults = 1 << 20
)

var (
	errCodeTaskInput  = errors.New("invalid code task input")
	errCodeTaskConfig = errors.New("invalid code task config")
	codeTaskKey       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,31}-[1-9][0-9]{0,9}$`)
	codeTaskBranch    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)
)

type codeTask struct {
	Key         string `json:"key" yaml:"key"`
	Title       string `json:"title" yaml:"title"`
	Type        string `json:"type" yaml:"type"`
	State       string `json:"state" yaml:"state"`
	Description string `json:"description" yaml:"description"`
	Repository  string `json:"repository" yaml:"repository"`
	BaseBranch  string `json:"base_branch" yaml:"base_branch"`
	Delivery    string `json:"delivery" yaml:"delivery"`
}

type codeTaskConfig struct {
	Type       string `json:"type" yaml:"type"`
	State      string `json:"state" yaml:"state"`
	Runner     string `json:"runner" yaml:"runner"`
	Delivery   string `json:"delivery" yaml:"delivery"`
	Repository string `json:"repository" yaml:"repository"`
	BaseBranch string `json:"base_branch" yaml:"base_branch"`
}

type codeTaskRequest struct {
	Task   codeTask       `json:"task"`
	Config codeTaskConfig `json:"config,omitempty"`
}

type codeTaskResponse struct {
	Status   string   `json:"status"`
	Summary  string   `json:"summary"`
	Trace    string   `json:"trace"`
	Evidence []string `json:"evidence"`
}

type codeTaskOutput struct {
	SchemaVersion int               `json:"schema_version"`
	Trace         string            `json:"trace"`
	Task          string            `json:"task"`
	Outcome       string            `json:"outcome"`
	DurationMS    int64             `json:"duration_ms"`
	Workflow      *codeTaskResponse `json:"workflow,omitempty"`
}

type codeTaskOptions struct {
	taskFile, configFile, descriptionFile, format string
	key, title, taskType, taskState               string
	repository, baseBranch                        string
	typeFilter, runner, delivery                  string
	states                                        []string
	dryRun                                        bool
	timeout                                       time.Duration
}

type codeTaskStateFlag []string

func (s *codeTaskStateFlag) String() string { return strings.Join(*s, ",") }
func (s *codeTaskStateFlag) Set(value string) error {
	for _, v := range strings.Split(value, ",") {
		*s = append(*s, v)
	}
	return nil
}

func runCodeTask(args []string, stdout, stderr io.Writer) int {
	return runCodeTaskWithRunner(args, stdout, stderr, runCodeTaskWorkflow)
}

// runCodeTaskWithRunner has no shared mutable state, so concurrent invocations
// only share the caller-provided executor.
func runCodeTaskWithRunner(args []string, stdout, stderr io.Writer, executor codeTaskExecutor) int {
	opts, err := parseCodeTaskArgs(args, stdout)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return fail(stderr, err.Error())
	}
	started := time.Now()
	cfg := codeTaskConfig{}
	if opts.configFile != "" {
		cfg, err = readCodeTaskConfig(opts.configFile)
		if err != nil {
			return fail(stderr, err.Error())
		}
	}
	applyCodeTaskConfig(&opts, cfg)
	task, err := readCodeTaskInput(opts)
	if err != nil {
		return fail(stderr, err.Error())
	}
	normalizeCodeTask(&task)
	opts.delivery = strings.ToLower(strings.TrimSpace(opts.delivery))
	if strings.IndexFunc(opts.runner, unsafeControl) >= 0 || unsafeText(opts.typeFilter) || unsafeText(opts.delivery) {
		return fail(stderr, "invalid code task config")
	}
	if err := validateCodeTask(task); err != nil {
		return fail(stderr, err.Error())
	}
	if !validCodeTaskTypeFilter(opts.typeFilter) || !validCodeTaskStateFilter(opts.states) {
		return fail(stderr, "invalid code task filter")
	}
	if opts.delivery != "" && opts.delivery != "local" && opts.delivery != "draft-pr" && opts.delivery != "pr" {
		return fail(stderr, "invalid code task delivery")
	}
	if strings.IndexFunc(opts.runner, unsafeControl) >= 0 {
		return fail(stderr, "invalid code task runner")
	}
	result := codeTaskOutput{SchemaVersion: 1, Trace: newCodeTaskTrace(), Task: task.Key}
	switch {
	case !matchesCodeTaskFilter(task.Type, opts.typeFilter, "code"):
		result.Outcome = "skipped"
	case !matchesCodeTaskState(task.State, opts.states):
		result.Outcome = "skipped"
	case opts.dryRun:
		result.Outcome = "dry_run"
	default:
		if opts.runner == "" {
			return fail(stderr, "--runner is required unless --dry-run is set")
		}
		response, err := executor(opts, task)
		if err == nil {
			response, err = sanitizeCodeTaskResponse(response, task)
		}
		if err != nil {
			return fail(stderr, "code task workflow failed")
		}
		result.Outcome = response.Status
		result.Workflow = &response
	}
	result.DurationMS = time.Since(started).Milliseconds()
	if err := writeCodeTaskOutput(stdout, opts.format, result); err != nil {
		return fail(stderr, "cannot write code task result")
	}
	if result.Outcome == "failed" || result.Outcome == "needs_input" {
		return exitFinding
	}
	return exitOK
}

func parseCodeTaskArgs(args []string, out io.Writer) (codeTaskOptions, error) {
	opts := codeTaskOptions{format: "text", timeout: 2 * time.Minute}
	flags := flag.NewFlagSet("code-task", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.taskFile, "task", "", "code task JSON or YAML file")
	flags.StringVar(&opts.descriptionFile, "description", "", "plain-text task description file")
	flags.StringVar(&opts.configFile, "config", "", "optional code task defaults file")
	flags.StringVar(&opts.key, "key", "", "task key for a description file")
	flags.StringVar(&opts.title, "title", "", "task title for a description file")
	flags.StringVar(&opts.taskType, "task-type", "", "task type for a description file")
	flags.StringVar(&opts.taskState, "task-state", "", "task state for a description file")
	flags.StringVar(&opts.repository, "repo", "", "repository context for the workflow")
	flags.StringVar(&opts.baseBranch, "base-branch", "", "base branch context for the workflow")
	flags.StringVar(&opts.typeFilter, "type", "", "only run this task type (code or non-code)")
	flags.StringVar(&opts.runner, "runner", "", "local workflow executable")
	flags.StringVar(&opts.delivery, "delivery", "", "requested delivery mode")
	flags.StringVar(&opts.format, "format", "text", "result format: text or json")
	flags.BoolVar(&opts.dryRun, "dry-run", false, "validate and filter without invoking the workflow")
	flags.DurationVar(&opts.timeout, "timeout", opts.timeout, "workflow timeout (1s–10m)")
	var states codeTaskStateFlag
	flags.Var(&states, "state", "only run matching task state (repeatable or comma-separated)")
	flags.Usage = func() {}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(out, "Usage: otellens code-task (--task <file> | --description <file>) [--config <file>] [--state <state>] [--type code|non-code] [--runner <executable>] [--dry-run] [--format text|json]")
		flags.SetOutput(out)
		flags.PrintDefaults()
		return opts, flag.ErrHelp
	}
	if flags.NArg() != 0 || (opts.taskFile == "") == (opts.descriptionFile == "") {
		return opts, errCodeTaskInput
	}
	if opts.format != "text" && opts.format != "json" || opts.timeout < time.Second || opts.timeout > 10*time.Minute {
		return opts, errCodeTaskInput
	}
	for _, v := range []string{opts.taskFile, opts.descriptionFile, opts.configFile, opts.runner, opts.delivery,
		opts.key, opts.title, opts.taskType, opts.taskState, opts.repository, opts.baseBranch} {
		if strings.IndexFunc(v, unsafeControl) >= 0 {
			return opts, errCodeTaskInput
		}
	}
	opts.states = states
	return opts, nil
}

func applyCodeTaskConfig(opts *codeTaskOptions, cfg codeTaskConfig) {
	if opts.typeFilter == "" {
		opts.typeFilter = cfg.Type
	}
	if len(opts.states) == 0 && cfg.State != "" {
		opts.states = strings.Split(cfg.State, ",")
	}
	if opts.runner == "" {
		opts.runner = cfg.Runner
	}
	if opts.delivery == "" {
		opts.delivery = cfg.Delivery
	}
	if opts.repository == "" {
		opts.repository = cfg.Repository
	}
	if opts.baseBranch == "" {
		opts.baseBranch = cfg.BaseBranch
	}
}

func readCodeTaskInput(opts codeTaskOptions) (codeTask, error) {
	if opts.taskFile != "" {
		return readCodeTask(opts.taskFile)
	}
	data, err := readBoundedRegular(opts.descriptionFile, maxCodeTaskBytes)
	if err != nil || !utf8.Valid(data) {
		return codeTask{}, errCodeTaskInput
	}
	typeValue, state := opts.taskType, opts.taskState
	if typeValue == "" {
		typeValue = "code"
	}
	if state == "" {
		state = "todo"
	}
	key := opts.key
	if key == "" {
		key = "TASK-1"
	}
	return codeTask{Key: key, Title: opts.title, Type: typeValue, State: state,
		Description: string(data), Repository: opts.repository, BaseBranch: opts.baseBranch,
		Delivery: opts.delivery}, nil
}

func readCodeTask(path string) (codeTask, error) {
	data, err := readBoundedRegular(path, maxCodeTaskBytes)
	if err != nil {
		return codeTask{}, errCodeTaskInput
	}
	var doc codeTaskDocument
	if err := decodeCodeTaskYAML(data, &doc); err != nil {
		return codeTask{}, errCodeTaskInput
	}
	if doc.Task != nil {
		if doc.codeTaskSpec.hasValue() {
			return codeTask{}, errCodeTaskInput
		}
		return *doc.Task, nil
	}
	return doc.codeTaskSpec.codeTask, nil
}

func readCodeTaskConfig(file string) (codeTaskConfig, error) {
	data, err := readBoundedRegular(file, maxCodeTaskConfig)
	if err != nil {
		return codeTaskConfig{}, errCodeTaskConfig
	}
	var cfg codeTaskConfig
	if err := decodeCodeTaskYAML(data, &cfg); err != nil {
		return codeTaskConfig{}, errCodeTaskConfig
	}
	return cfg, nil
}

type codeTaskSpec struct {
	codeTask `yaml:",inline" json:",inline"`
}

type codeTaskDocument struct {
	codeTaskSpec `yaml:",inline" json:",inline"`
	Task         *codeTask `yaml:"task" json:"task"`
}

func (s codeTaskSpec) hasValue() bool {
	return s.Key != "" || s.Title != "" || s.Type != "" || s.State != "" || s.Description != "" ||
		s.Repository != "" || s.BaseBranch != "" || s.Delivery != ""
}

func decodeCodeTaskYAML(data []byte, target any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var root yaml.Node
	if err := dec.Decode(&root); err != nil || len(root.Content) != 1 {
		return errCodeTaskInput
	}
	if err := validateCodeTaskNode(root.Content[0], 0); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return errCodeTaskInput
	}
	dec = yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	return dec.Decode(target)
}

func validateCodeTaskNode(node *yaml.Node, depth int) error {
	if depth > 32 || node.Alias != nil || strings.HasPrefix(node.Tag, "!") && !strings.HasPrefix(node.Tag, "!!") {
		return errCodeTaskInput
	}
	for _, child := range node.Content {
		if err := validateCodeTaskNode(child, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func readBoundedRegular(name string, limit int64) ([]byte, error) {
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errCodeTaskInput
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, errCodeTaskInput
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errCodeTaskInput
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, errCodeTaskInput
	}
	return data, nil
}

func validateCodeTask(task codeTask) error {
	if !codeTaskKey.MatchString(task.Key) || strings.TrimSpace(task.Description) == "" ||
		unsafeText(task.Title) || unsafeText(task.Description) || unsafeText(task.Repository) {
		return errCodeTaskInput
	}
	if task.Type != "code" && task.Type != "non-code" || !validCodeTaskState(task.State) {
		return errCodeTaskInput
	}
	if task.BaseBranch != "" && !codeTaskBranch.MatchString(task.BaseBranch) ||
		task.Delivery != "" && task.Delivery != "local" && task.Delivery != "draft-pr" && task.Delivery != "pr" {
		return errCodeTaskInput
	}
	return nil
}

func normalizeCodeTask(task *codeTask) {
	task.Type = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(task.Type)), "_", "-")
	task.State = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(task.State)), "_", "-")
	switch task.State {
	case "to-do", "to do", "backlog":
		task.State = "todo"
	case "in-progress", "in progress":
		task.State = "doing"
	}
	task.Delivery = strings.ToLower(strings.TrimSpace(task.Delivery))
}

func validCodeTaskTypeFilter(filter string) bool {
	if filter == "" {
		return true // default is code
	}
	for _, value := range strings.Split(filter, ",") {
		value = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "_", "-")
		if value != "code" && value != "non-code" {
			return false
		}
	}
	return true
}

func validCodeTaskStateFilter(states []string) bool {
	for _, state := range states {
		state = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(state)), "_", "-")
		switch state {
		case "to-do", "backlog":
			state = "todo"
		case "in-progress":
			state = "doing"
		}
		if !validCodeTaskState(state) {
			return false
		}
	}
	return true
}

func validCodeTaskState(state string) bool {
	switch state {
	case "todo", "doing", "blocked", "done":
		return true
	}
	return false
}

func matchesCodeTaskFilter(value, requested, fallback string) bool {
	if requested == "" {
		requested = fallback
	}
	normalize := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "_", "-")
	for _, candidate := range strings.Split(requested, ",") {
		candidate = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(candidate)), "_", "-")
		if candidate == "" {
			continue
		}
		if candidate != "code" && candidate != "non-code" {
			return false
		}
		if candidate == normalize {
			return true
		}
	}
	return false
}

func matchesCodeTaskState(value string, requested []string) bool {
	if len(requested) == 0 {
		return true
	}
	normalize := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(value)), "_", "-")
	switch normalize {
	case "to-do", "backlog":
		normalize = "todo"
	case "in-progress":
		normalize = "doing"
	}
	for _, state := range requested {
		state = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(state)), "_", "-")
		switch state {
		case "to-do", "backlog":
			state = "todo"
		case "in-progress":
			state = "doing"
		}
		if state == normalize {
			return true
		}
	}
	return false
}

func unsafeText(s string) bool {
	return !utf8.ValidString(s) || strings.IndexFunc(s, unsafeControl) >= 0
}

func unsafeControl(r rune) bool {
	return r == 0 || unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r'
}

func newCodeTaskTrace() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("local-%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("code-task-%x", b)
}

func writeCodeTaskOutput(out io.Writer, format string, result codeTaskOutput) error {
	if format == "json" {
		return json.NewEncoder(out).Encode(result)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "CODE TASK / %s\n", result.Task)
	fmt.Fprintf(&b, "  Outcome: %s\n", result.Outcome)
	fmt.Fprintf(&b, "  Trace: %s\n", result.Trace)
	fmt.Fprintf(&b, "  Duration: %dms\n", result.DurationMS)
	if result.Workflow != nil {
		if result.Workflow.Summary != "" {
			fmt.Fprintf(&b, "  Summary: %s\n", result.Workflow.Summary)
		}
		if result.Workflow.Trace != "" {
			fmt.Fprintf(&b, "  Workflow trace: %s\n", result.Workflow.Trace)
		}
		for _, ref := range result.Workflow.Evidence {
			fmt.Fprintf(&b, "  Evidence: %s\n", ref)
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func safeCodeTaskReference(raw string) (string, bool) {
	if raw == "" || len(raw) > 512 || strings.TrimSpace(raw) != raw || unsafeText(raw) {
		return "", false
	}
	if u, err := url.Parse(raw); err == nil && u.Scheme != "" {
		if (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Host == "" {
			return "", false
		}
		return raw, true
	}
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, `\`) || path.Clean(raw) == ".." || strings.HasPrefix(path.Clean(raw), "../") {
		return "", false
	}
	return raw, true
}
