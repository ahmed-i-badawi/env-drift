package drift

import (
	"strings"

	"github.com/ahmed-i-badawi/env-drift/internal/envfile"
	"github.com/ahmed-i-badawi/env-drift/internal/k8s"
)

// TargetEntry normalizes a target key-value entry from either a dotenv file or a K8s manifest.
type TargetEntry struct {
	Key      string
	Value    string
	Line     int
	Resource string
}

// Item describes a single drifted key.
type Item struct {
	Key         string `json:"key"`
	ExampleLine int    `json:"example_line,omitempty"`
	TargetLine  int    `json:"target_line,omitempty"`
	Resource    string `json:"resource,omitempty"`
}

// Summary holds aggregate check counts.
type Summary struct {
	Checked int `json:"checked"`
	Missing int `json:"missing"`
	Empty   int `json:"empty"`
	Extra   int `json:"extra"`
}

// Report contains the full drift comparison result.
type Report struct {
	ExamplePath string  `json:"example"`
	TargetPath  string  `json:"target"`
	Mode        string  `json:"mode"`
	Strict      bool    `json:"strict"`
	HasDrift    bool    `json:"has_drift"`
	Summary     Summary `json:"summary"`
	Missing     []Item  `json:"missing"`
	Empty       []Item  `json:"empty"`
	Extra       []Item  `json:"extra"`
}

// Options configures report metadata and strictness.
type Options struct {
	ExamplePath string
	TargetPath  string
	Mode        string
	Strict      bool
	AllowEmpty  []string
}

// ParseAllowEmpty splits a comma-separated list of key names into unique trimmed entries.
func ParseAllowEmpty(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var keys []string
	seen := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		k := strings.TrimSpace(part)
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	return keys
}

// FromEnvEntries converts parsed dotenv entries into TargetEntry values.
func FromEnvEntries(entries []envfile.Entry) []TargetEntry {
	out := make([]TargetEntry, len(entries))
	for i, e := range entries {
		out[i] = TargetEntry{
			Key:   e.Key,
			Value: e.Value,
			Line:  e.Line,
		}
	}
	return out
}

// FromK8sEntries converts parsed Kubernetes manifest entries into TargetEntry values.
func FromK8sEntries(entries []k8s.Entry) []TargetEntry {
	out := make([]TargetEntry, len(entries))
	for i, e := range entries {
		out[i] = TargetEntry{
			Key:      e.Key,
			Value:    e.Value,
			Line:     e.Line,
			Resource: e.Resource,
		}
	}
	return out
}

// Compare compares example keys against target entries and returns a Report.
func Compare(example []envfile.Entry, target []TargetEntry, opts Options) Report {
	targetByKey := make(map[string]TargetEntry, len(target))
	for _, t := range target {
		targetByKey[t.Key] = t
	}

	exampleByKey := make(map[string]envfile.Entry, len(example))
	for _, e := range example {
		exampleByKey[e.Key] = e
	}

	allowEmpty := make(map[string]struct{}, len(opts.AllowEmpty))
	for _, k := range opts.AllowEmpty {
		if trimmed := strings.TrimSpace(k); trimmed != "" {
			allowEmpty[trimmed] = struct{}{}
		}
	}

	missing := make([]Item, 0)
	empty := make([]Item, 0)
	extra := make([]Item, 0)

	for _, ex := range example {
		t, ok := targetByKey[ex.Key]
		if !ok {
			if !ex.Optional {
				missing = append(missing, Item{
					Key:         ex.Key,
					ExampleLine: ex.Line,
				})
			}
			continue
		}
		if t.Value == "" && !ex.Optional {
			if _, allowed := allowEmpty[ex.Key]; allowed {
				continue
			}
			empty = append(empty, Item{
				Key:         ex.Key,
				ExampleLine: ex.Line,
				TargetLine:  t.Line,
				Resource:    t.Resource,
			})
		}
	}

	for _, t := range target {
		if _, ok := exampleByKey[t.Key]; !ok {
			extra = append(extra, Item{
				Key:        t.Key,
				TargetLine: t.Line,
				Resource:   t.Resource,
			})
		}
	}

	hasDrift := len(missing) > 0 || len(empty) > 0 || (opts.Strict && len(extra) > 0)

	return Report{
		ExamplePath: opts.ExamplePath,
		TargetPath:  opts.TargetPath,
		Mode:        opts.Mode,
		Strict:      opts.Strict,
		HasDrift:    hasDrift,
		Summary: Summary{
			Checked: len(example),
			Missing: len(missing),
			Empty:   len(empty),
			Extra:   len(extra),
		},
		Missing: missing,
		Empty:   empty,
		Extra:   extra,
	}
}
