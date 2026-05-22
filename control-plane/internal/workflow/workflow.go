// Package workflow defines the workflow DSL.
package workflow

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"gopkg.in/yaml.v3"
)

// Step is a single agent invocation in a workflow.
type Step struct {
	ID        string         `yaml:"id"`
	Agent     string         `yaml:"agent"`
	Input     map[string]any `yaml:"input,omitempty"`
	DependsOn []string       `yaml:"depends_on,omitempty"`
	Timeout   time.Duration  `yaml:"timeout,omitempty"`
	OnError   string         `yaml:"on_error,omitempty"` // "fail" | "continue" | "retry"
	Retries   int            `yaml:"retries,omitempty"`
}

// Workflow is a DAG of agent steps.
type Workflow struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
	Steps       []Step `yaml:"steps"`
	Output      string `yaml:"output,omitempty"`
}

// Parse loads a workflow from YAML bytes.
func Parse(data []byte) (*Workflow, error) {
	wf := &Workflow{}
	if err := yaml.Unmarshal(data, wf); err != nil {
		return nil, err
	}
	if err := wf.Validate(); err != nil {
		return nil, err
	}
	return wf, nil
}

// Validate checks that the workflow is well-formed.
func (w *Workflow) Validate() error {
	if w.Name == "" {
		return errors.New("workflow name required")
	}
	if len(w.Steps) == 0 {
		return errors.New("workflow has no steps")
	}
	seen := map[string]bool{}
	for _, s := range w.Steps {
		if s.ID == "" {
			return errors.New("step id required")
		}
		if s.Agent == "" {
			return errors.New("step agent required")
		}
		if seen[s.ID] {
			return errors.New("duplicate step id: " + s.ID)
		}
		seen[s.ID] = true
		for _, dep := range s.DependsOn {
			if !seen[dep] {
				return errors.New("step " + s.ID + " depends on unknown step: " + dep)
			}
		}
	}
	return nil
}

// NewRunID returns a 16-char run identifier.
func NewRunID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
