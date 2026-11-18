// Package aigwpolicy is the deterministic policy runtime (master plan §9).
//
// Policies are authored as YAML (human source) and distributed as compiled,
// signed JSON bundles (§11.1, §12.3). This package loads the compiled JSON
// form; the YAML→JSON compilation and signing live in aigw-distribution.
package aigwpolicy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// Policy mirrors the canonical schema (docs/policies/policy.schema.json, §9.5).
type Policy struct {
	APIVersion string   `json:"apiVersion"`
	Kind       string   `json:"kind"`
	Metadata   Metadata `json:"metadata"`
	Spec       Spec     `json:"spec"`
	// Scope level for precedence (org > bu > dept > project > repo > lang).
	// 0 = organization (highest authority), larger = more specific.
	ScopeLevel int `json:"scope_level,omitempty"`
}

type Metadata struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Owner       string `json:"owner"`
	Description string `json:"description,omitempty"`
}

type Spec struct {
	Scope       Scope  `json:"scope"`
	Enforcement string `json:"enforcement,omitempty"`
	Rules       []Rule `json:"rules"`
}

type Scope struct {
	Languages  []string `json:"languages,omitempty"`
	Frameworks []string `json:"frameworks,omitempty"`
}

type Rule struct {
	ID        string                      `json:"id"`
	Trigger   aigwcore.Trigger            `json:"trigger"`
	Operation aigwcore.CanonicalOperation `json:"operation,omitempty"`
	Severity  aigwcore.Severity           `json:"severity"`
	Validator ValidatorSpec               `json:"validator"`
	Action    Action                      `json:"action"`
}

type ValidatorSpec struct {
	Type   string         `json:"type"`
	Engine string         `json:"engine,omitempty"`
	Rule   string         `json:"rule,omitempty"`
	Params map[string]any `json:"params,omitempty"`
}

type Action struct {
	Decision    aigwcore.Decision        `json:"decision,omitempty"`
	Mode        aigwcore.EnforcementMode `json:"mode,omitempty"`
	MaxAttempts int                      `json:"max_attempts,omitempty"`
	Feedback    string                   `json:"feedback,omitempty"`
}

// Validate performs lightweight schema validation (master plan §18.1 validate).
func (p *Policy) Validate() error {
	if p.APIVersion != "aigateway.io/v1" {
		return fmt.Errorf("unsupported apiVersion %q", p.APIVersion)
	}
	if p.Kind != "Policy" {
		return fmt.Errorf("unsupported kind %q", p.Kind)
	}
	if p.Metadata.ID == "" || p.Metadata.Version == "" {
		return fmt.Errorf("metadata.id and metadata.version are required")
	}
	if len(p.Spec.Rules) == 0 {
		return fmt.Errorf("policy %s has no rules", p.Metadata.ID)
	}
	for _, r := range p.Spec.Rules {
		if r.ID == "" || r.Trigger == "" || r.Validator.Type == "" {
			return fmt.Errorf("rule in %s missing id/trigger/validator.type", p.Metadata.ID)
		}
	}
	return nil
}

// LoadPolicy parses a compiled JSON policy.
func LoadPolicy(data []byte) (*Policy, error) {
	var p Policy
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}

// LoadDir loads every *.json policy in dir (sorted for determinism).
func LoadDir(dir string) ([]*Policy, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	var out []*Policy
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		p, err := LoadPolicy(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		out = append(out, p)
	}
	return out, nil
}
