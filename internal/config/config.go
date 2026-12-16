// Package config parses local Collector YAML as structural evidence, not as
// native Collector validation. It never resolves providers or loads includes.
package config

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	MaxBytes = 1 << 20 // 1 MiB, including whitespace and comments.
	MaxDepth = 64      // Root = 1; every nested key, value or item adds one.
)

// These errors deliberately contain no input paths, keys or parser diagnostics.
var (
	errFile      = errors.New("cannot read a regular local config file")
	errSize      = errors.New("config exceeds the 1 MiB size limit")
	errDepth     = errors.New("config exceeds the YAML depth limit (64)")
	errYAML      = errors.New("config is empty or contains malformed YAML")
	errDocuments = errors.New("config must contain exactly one YAML document")
	errDuplicate = errors.New("config contains a duplicate YAML mapping key")
	errUnsafe    = errors.New("config uses an unsupported YAML key, tag, anchor, alias or merge")
	errShape     = errors.New("config has an invalid Collector YAML structure")
)

// Document contains literal declarations and references, not an active graph.
// It is internal evidence, not a report. Even identifiers are untrusted.
type Document struct {
	Receivers, Processors, Exporters, Connectors, Extensions []string
	Pipelines                                                []Pipeline
	ServiceExtensions                                        []string

	root *yaml.Node // Unknown settings are retained privately, never projected.
	gaps []scopedGap
}

// Pipeline preserves source order in each reference list. An unresolved item
// leaves an empty slot; a gap can also make an entire list or mapping unknown.
type Pipeline struct {
	ID                               string
	Receivers, Processors, Exporters []string
}

// Gap identifies a source location without disclosing paths or expression text.
type Gap struct {
	Line, Column int
	Reason       string
}

type scopedGap struct {
	path []string
	Gap
}

// CoverageGaps returns gaps relevant to the supplied YAML path (all gaps if
// empty), in source order. An unresolved ancestor or descendant makes the
// queried subtree incomplete. Sequence items use decimal zero-based indices.
func (d *Document) CoverageGaps(path ...string) []Gap {
	var gaps []Gap
	for _, g := range d.gaps {
		n := min(len(path), len(g.path))
		if slices.Equal(path[:n], g.path[:n]) {
			gaps = append(gaps, g.Gap)
		}
	}
	return gaps
}

// ReadFile opens only the supplied regular file and reads at most MaxBytes+1.
func ReadFile(path string) (*Document, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errFile
	}
	f, err := openFile(path)
	if err != nil {
		return nil, errFile
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errFile
	}
	if info.Size() > MaxBytes {
		return nil, errSize
	}
	return Parse(f)
}

// Parse reads exactly one bounded YAML document from r. All returned errors
// are safe to display to users.
func Parse(r io.Reader) (*Document, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return nil, errFile
	}
	if len(data) > MaxBytes {
		return nil, errSize
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	var first, next yaml.Node
	if err := decoder.Decode(&first); err != nil || len(first.Content) != 1 {
		return nil, errYAML
	}
	switch err := decoder.Decode(&next); err {
	case nil:
		return nil, errDocuments
	case io.EOF:
	default:
		return nil, errYAML
	}

	d := &Document{root: first.Content[0]}
	if err := d.check(d.root, 1, nil); err != nil {
		return nil, err
	}
	if !opaque(d.root) && d.root.Kind != yaml.MappingNode {
		return nil, errShape
	}
	if err := d.project(); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Document) check(n *yaml.Node, depth int, path []string) error {
	if depth > MaxDepth {
		return errDepth
	}
	// Work only with syntax nodes: never expand aliases or apply merge keys.
	if n.Anchor != "" || n.Kind == yaml.AliasNode ||
		(n.Style&yaml.TaggedStyle != 0 && n.Tag != "!include" && n.Tag != "!!str") ||
		(n.Tag == "!!str" && n.Kind != yaml.ScalarNode) {
		return errUnsafe
	}
	if reason := unresolved(n); reason != "" {
		d.addGap(n, path, reason)
	}
	switch n.Kind {
	case yaml.MappingNode:
		keys := make(map[string]struct{}, len(n.Content)/2)
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if depth == MaxDepth {
				return errDepth
			}
			if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || k.Anchor != "" {
				return errUnsafe
			}
			if _, exists := keys[k.Value]; exists {
				return errDuplicate
			}
			keys[k.Value] = struct{}{}
			childPath := path
			if isInclude(k) {
				d.addGap(k, path, "unresolved include")
			} else if reason := unresolved(k); reason != "" {
				// The key could change any setting in this mapping.
				d.addGap(k, path, reason)
			} else {
				childPath = append(path, k.Value)
			}
			if err := d.check(v, depth+1, childPath); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for i, item := range n.Content {
			if err := d.check(item, depth+1, append(path, strconv.Itoa(i))); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *Document) addGap(n *yaml.Node, path []string, reason string) {
	d.gaps = append(d.gaps, scopedGap{slices.Clone(path), Gap{n.Line, n.Column, reason}})
}

func unresolved(n *yaml.Node) string {
	if n.Tag == "!include" {
		return "unresolved include"
	}
	if n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
		return ""
	}
	if strings.Contains(n.Value, "${") {
		return "unresolved substitution"
	}
	value := strings.TrimSpace(n.Value)
	for _, prefix := range []string{"file:", "env:", "yaml:"} {
		if strings.HasPrefix(value, prefix) {
			return "unresolved provider"
		}
	}
	return ""
}

func isInclude(key *yaml.Node) bool {
	return key.Value == "include" || key.Value == "$include"
}

func opaque(n *yaml.Node) bool {
	return unresolved(n) != "" ||
		(n.Kind == yaml.MappingNode && len(n.Content) == 2 && isInclude(n.Content[0]))
}
