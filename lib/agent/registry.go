package agent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

const maxToolTimeoutMillis int64 = 24 * 60 * 60 * 1000

type toolEntry struct {
	tool Tool
	spec ToolSpec
}

// Registry is an explicit, concurrency-safe registry. It performs no package init
// scanning and never discovers tools from directories or reflection. Registration
// freezes at application startup and the registry serves immutable spec snapshots.
type Registry struct {
	mu     sync.RWMutex
	tools  map[string]toolEntry
	frozen bool
}

func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]toolEntry)}
}

func (r *Registry) Register(tool Tool) error {
	if tool == nil {
		return fmt.Errorf("agent: tool is nil")
	}
	spec := cloneToolSpec(tool.Spec())
	if err := validateSpec(spec); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.frozen {
		return fmt.Errorf("agent: tool registry is frozen")
	}
	if r.tools == nil {
		r.tools = make(map[string]toolEntry)
	}
	if _, exists := r.tools[spec.Name]; exists {
		return fmt.Errorf("agent: tool %q is already registered", spec.Name)
	}
	r.tools[spec.Name] = toolEntry{tool: tool, spec: spec}
	return nil
}

// Freeze prevents tool registration after the application runtime starts.
func (r *Registry) Freeze() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frozen = true
}

func (r *Registry) IsFrozen() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.frozen
}

func (r *Registry) Lookup(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.tools[name]
	if !ok {
		return nil, false
	}
	return entry.tool, true
}

// Spec returns the immutable registration-time tool manifest.
func (r *Registry) Spec(name string) (ToolSpec, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.tools[name]
	if !ok {
		return ToolSpec{}, false
	}
	return cloneToolSpec(entry.spec), true
}

// List returns a stable, name-sorted snapshot without exposing registry internals.
func (r *Registry) List() []ToolSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ToolSpec, 0, len(r.tools))
	for _, entry := range r.tools {
		out = append(out, cloneToolSpec(entry.spec))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func cloneToolSpec(spec ToolSpec) ToolSpec {
	spec.InputSchema = append(json.RawMessage(nil), spec.InputSchema...)
	spec.OutputSchema = append(json.RawMessage(nil), spec.OutputSchema...)
	return spec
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
	switch spec.Effect {
	case EffectRead:
	case EffectWrite, EffectExternal, EffectDestructive:
		if strings.TrimSpace(spec.RequiredPermission) == "" {
			return fmt.Errorf("agent: mutating tool %q must declare a permission", spec.Name)
		}
	default:
		return fmt.Errorf("agent: tool %q has invalid effect %q", spec.Name, spec.Effect)
	}
	switch spec.Scope {
	case ToolScopeProject, ToolScopeWorkspace, ToolScopeExperience, ToolScopeResource:
	default:
		return fmt.Errorf("agent: tool %q has invalid scope %q", spec.Name, spec.Scope)
	}
	if spec.Effect == EffectDestructive && !spec.RequiresApproval {
		return fmt.Errorf("agent: destructive tool %q must require explicit approval", spec.Name)
	}
	if spec.TimeoutMillis < 0 || spec.TimeoutMillis > maxToolTimeoutMillis {
		return fmt.Errorf("agent: tool %q timeout must be between 0 and 24h", spec.Name)
	}
	if !validExecutorCapability(spec.AuditCategory) {
		return fmt.Errorf("agent: tool %q has invalid audit category %q", spec.Name, spec.AuditCategory)
	}
	if !validSensitivity(spec.InputSensitivity) || !validSensitivity(spec.OutputSensitivity) {
		return fmt.Errorf("agent: tool %q has invalid data sensitivity", spec.Name)
	}
	if !isObjectSchema(spec.InputSchema) {
		return fmt.Errorf("agent: tool %q input schema must be a valid JSON object schema", spec.Name)
	}
	if len(spec.OutputSchema) > 0 && !isObjectSchema(spec.OutputSchema) {
		return fmt.Errorf("agent: tool %q output schema must be a valid JSON object schema", spec.Name)
	}
	return nil
}

func isObjectSchema(raw json.RawMessage) bool {
	if len(raw) == 0 || !json.Valid(raw) {
		return false
	}
	var schema struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil || schema.Type != "object" {
		return false
	}
	return true
}

func validSensitivity(value DataSensitivity) bool {
	switch value {
	case SensitivityPublic, SensitivityInternal, SensitivityConfidential, SensitivitySecret:
		return true
	default:
		return false
	}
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
