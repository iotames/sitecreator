package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const MaxAgentProfileConfigBytes = 64 * 1024

type ProfileStatus string

const (
	ProfileActive   ProfileStatus = "active"
	ProfileDisabled ProfileStatus = "disabled"
)

// AgentProfile is a project-scoped, versioned role and executor configuration.
// It stores references to policy, never an authorization grant.
type AgentProfile struct {
	ID            string          `json:"id"`
	ProjectID     string          `json:"project_id"`
	Key           string          `json:"key"`
	Role          string          `json:"role"`
	ExecutorKey   string          `json:"executor_key"`
	PolicyRef     string          `json:"policy_ref,omitempty"`
	Status        ProfileStatus   `json:"status"`
	Config        json.RawMessage `json:"config,omitempty"`
	ConfigVersion int64           `json:"config_version"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (p AgentProfile) Validate() error {
	if strings.TrimSpace(p.ID) == "" || strings.TrimSpace(p.ProjectID) == "" {
		return fmt.Errorf("agent: profile id and project id are required")
	}
	if !validStableKey(p.Key) {
		return fmt.Errorf("agent: invalid profile key %q", p.Key)
	}
	if strings.TrimSpace(p.Role) == "" || strings.TrimSpace(p.ExecutorKey) == "" {
		return fmt.Errorf("agent: profile role and executor key are required")
	}
	if p.Status != ProfileActive && p.Status != ProfileDisabled {
		return fmt.Errorf("agent: invalid profile status %q", p.Status)
	}
	if p.ConfigVersion < 1 {
		return fmt.Errorf("agent: profile config version must be positive")
	}
	if len(p.Config) > MaxAgentProfileConfigBytes {
		return fmt.Errorf("agent: profile config exceeds %d bytes", MaxAgentProfileConfigBytes)
	}
	if len(p.Config) > 0 && !json.Valid(p.Config) {
		return fmt.Errorf("agent: profile config must be valid JSON")
	}
	return nil
}

type SessionStatus string

const (
	SessionActive    SessionStatus = "active"
	SessionWaiting   SessionStatus = "waiting"
	SessionCompleted SessionStatus = "completed"
	SessionFailed    SessionStatus = "failed"
	SessionCancelled SessionStatus = "cancelled"
)

// AgentSession is the platform-owned execution identity. Provider session IDs are
// optional adapter metadata and are deliberately absent from this aggregate.
type AgentSession struct {
	ID             string        `json:"id"`
	ProjectID      string        `json:"project_id"`
	ProfileID      string        `json:"profile_id"`
	ExecutorKey    string        `json:"executor_key"`
	Status         SessionStatus `json:"status"`
	ContextVersion int64         `json:"context_version"`
	Summary        string        `json:"summary,omitempty"`
	LastSequence   int64         `json:"last_sequence"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

func (s AgentSession) Validate() error {
	if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.ProjectID) == "" || strings.TrimSpace(s.ProfileID) == "" {
		return fmt.Errorf("agent: session id, project id and profile id are required")
	}
	if strings.TrimSpace(s.ExecutorKey) == "" {
		return fmt.Errorf("agent: session executor key is required")
	}
	if s.Status != SessionActive && s.Status != SessionWaiting &&
		s.Status != SessionCompleted && s.Status != SessionFailed && s.Status != SessionCancelled {
		return fmt.Errorf("agent: invalid session status %q", s.Status)
	}
	if s.ContextVersion < 1 || s.LastSequence < 0 {
		return fmt.Errorf("agent: session context version must be positive and last sequence cannot be negative")
	}
	return nil
}

func validStableKey(value string) bool {
	if value == "" || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}
