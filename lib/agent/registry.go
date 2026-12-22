package agent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Registry is an explicit, concurrency-safe registry. It performs no package init
// scanning and never discovers tools from directories or reflection.
type Registry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]Tool)}
}

func (r *Registry) Register(tool Tool) error {
	if tool == nil {
		return fmt.Errorf("agent: tool is nil")
	}
	spec := tool.Spec()
	if err := validateSpec(spec); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tools == nil {
		r.tools = make(map[string]Tool)
	}
	if _, exists := r.tools[spec.Name]; exists {
		return fmt.Errorf("agent: tool %q is already registered", spec.Name)
	}
	r.tools[spec.Name] = tool
	return nil
}

func (r *Registry) Lookup(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tool, ok := r.tools[name]
	return tool, ok
}

// List returns a stable, name-sorted snapshot without exposing registry internals.
func (r *Registry) List() []ToolSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ToolSpec, 0, len(r.tools))
	for _, tool := range r.tools {
		spec := tool.Spec()
		spec.InputSchema = append(json.RawMessage(nil), spec.InputSchema...)
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func validateSpec(spec ToolSpec) error {
	if !validName(spec.Name) {
		return fmt.Errorf("agent: invalid tool name %q; use at least two lower-case dot-separated segments", spec.Name)
	}
	if strings.TrimSpace(spec.Version) == "" {
		return fmt.Errorf("agent: tool %q has no version", spec.Name)
	}
	if strings.TrimSpace(spec.Description) == "" {
		return fmt.Errorf("agent: tool %q has no description", spec.Name)
	}
	if spec.Effect != EffectRead && spec.Effect != EffectWrite && spec.Effect != EffectExternal {
		return fmt.Errorf("agent: tool %q has invalid effect %q", spec.Name, spec.Effect)
	}
	if spec.Effect != EffectRead && strings.TrimSpace(spec.RequiredPermission) == "" {
		return fmt.Errorf("agent: mutating tool %q must declare a permission", spec.Name)
	}
	if !json.Valid(spec.InputSchema) {
		return fmt.Errorf("agent: tool %q has invalid JSON input schema", spec.Name)
	}
	var schema struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(spec.InputSchema, &schema); err != nil || schema.Type != "object" {
		return fmt.Errorf("agent: tool %q input schema must be a JSON object schema", spec.Name)
	}
	return nil
}

func validName(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
				return false
			}
		}
	}
	return true
}
