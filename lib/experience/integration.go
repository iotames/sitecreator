package experience

import (
	"fmt"
	"strings"
)

// 集成方向。
const (
	IntegrationInbound       = "inbound"
	IntegrationOutbound      = "outbound"
	IntegrationBidirectional = "bidirectional"
)

// 信任级别。
const (
	TrustInternal = "internal"
	TrustPartner  = "partner"
	TrustPublic   = "public"
)

// IntegrationRequirement 把集成需求作为设计输入；只声明 Scope 名称，不含凭证。
type IntegrationRequirement struct {
	Key            string   `json:"key"`
	Direction      string   `json:"direction"`
	ExternalSystem string   `json:"external_system"`
	Operations     []string `json:"operations"`
	DataCategories []string `json:"data_categories"`
	AuthScopes     []string `json:"auth_scopes,omitempty"`
	TrustLevel     string   `json:"trust_level"`
	RateLimit      string   `json:"rate_limit,omitempty"`
	FailureMode    string   `json:"failure_mode"`
	CapabilityKey  string   `json:"capability_key,omitempty"`
}

// Validate 校验集成需求，并拒绝疑似凭证内容。
func (r IntegrationRequirement) Validate(capabilitySet map[string]bool) error {
	if !validToken(r.Key) {
		return fmt.Errorf("experience: invalid integration key %q", r.Key)
	}
	switch r.Direction {
	case IntegrationInbound, IntegrationOutbound, IntegrationBidirectional:
	default:
		return fmt.Errorf("experience: integration %q has unsupported direction %q", r.Key, r.Direction)
	}
	if strings.TrimSpace(r.ExternalSystem) == "" {
		return fmt.Errorf("experience: integration %q requires an external_system", r.Key)
	}
	if len(r.Operations) == 0 || len(r.DataCategories) == 0 {
		return fmt.Errorf("experience: integration %q requires operations and data_categories", r.Key)
	}
	for _, scope := range r.AuthScopes {
		if !validScope(scope) {
			return fmt.Errorf("experience: integration %q has invalid auth scope %q", r.Key, scope)
		}
	}
	switch r.TrustLevel {
	case TrustInternal, TrustPartner, TrustPublic:
	default:
		return fmt.Errorf("experience: integration %q has unsupported trust_level %q", r.Key, r.TrustLevel)
	}
	if strings.TrimSpace(r.FailureMode) == "" {
		return fmt.Errorf("experience: integration %q requires a failure_mode", r.Key)
	}
	if r.CapabilityKey != "" && !capabilitySet[r.CapabilityKey] {
		return fmt.Errorf("experience: integration %q references unknown capability %q", r.Key, r.CapabilityKey)
	}
	return nil
}

func validScope(scope string) bool {
	if scope == "" || strings.TrimSpace(scope) != scope {
		return false
	}
	for _, r := range scope {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-' && r != '.' && r != ':' && r != '/' {
			return false
		}
	}
	return true
}
