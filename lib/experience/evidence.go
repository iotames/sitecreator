package experience

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Confidence levels 用于来源声明的置信度。
const (
	ConfidenceLow    = "low"
	ConfidenceMedium = "medium"
	ConfidenceHigh   = "high"
)

// EvidenceStatus 区分假设、提案、已验证事实与已拒绝来源。
const (
	EvidenceAssumed  = "assumed"
	EvidenceProposed = "proposed"
	EvidenceVerified = "verified"
	EvidenceRejected = "rejected"
)

// Evidence 记录来源、置信度和状态；所有来源声明都必须可追溯。
type Evidence struct {
	Source     string `json:"source"`
	Reference  string `json:"reference"`
	Confidence string `json:"confidence"`
	Status     string `json:"status"`
	Note       string `json:"note,omitempty"`
}

// ValidateEvidence 校验单条证据声明。
func (e Evidence) Validate() error {
	if strings.TrimSpace(e.Source) == "" || strings.TrimSpace(e.Reference) == "" {
		return fmt.Errorf("experience: evidence requires a source and reference")
	}
	switch e.Confidence {
	case ConfidenceLow, ConfidenceMedium, ConfidenceHigh:
	default:
		return fmt.Errorf("experience: evidence confidence %q is not supported", e.Confidence)
	}
	switch e.Status {
	case EvidenceAssumed, EvidenceProposed, EvidenceVerified, EvidenceRejected:
	default:
		return fmt.Errorf("experience: evidence status %q is not supported", e.Status)
	}
	return nil
}

func validateEvidence(items []Evidence) error {
	for _, item := range items {
		if err := item.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Assumptions 返回 Blueprint 及其嵌套章节中尚未验证的假设。
func (b Blueprint) Assumptions() []Evidence {
	out := filterAssumptions(b.Evidence)
	for _, audience := range b.Audiences {
		out = append(out, filterAssumptions(audience.Evidence)...)
	}
	for _, journey := range b.Journeys {
		out = append(out, filterAssumptions(journey.Evidence)...)
	}
	if b.DesignSystem != nil {
		out = append(out, filterAssumptions(b.DesignSystem.Evidence)...)
	}
	return out
}

func filterAssumptions(items []Evidence) []Evidence {
	out := make([]Evidence, 0, len(items))
	for _, item := range items {
		if item.Status == EvidenceAssumed {
			out = append(out, item)
		}
	}
	return out
}

func isSecretKey(key string) bool {
	switch strings.ToLower(key) {
	case "secret", "client_secret", "password", "api_key", "apikey", "private_key",
		"access_token", "refresh_token", "auth_token", "credential", "credentials", "token":
		return true
	}
	return false
}

// ensureNoSecretMaterial 保证 Blueprint 不嵌入秘密或凭证明文。
func ensureNoSecretMaterial(value any) error {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if isSecretKey(key) {
				return fmt.Errorf("experience: blueprint must not embed secret material (field %q)", key)
			}
			if err := ensureNoSecretMaterial(item); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range typed {
			if err := ensureNoSecretMaterial(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// ensureNoSecretMaterialJSON 先把对象序列化为通用 JSON 结构，再递归检查字段名。
func ensureNoSecretMaterialJSON(value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return err
	}
	return ensureNoSecretMaterial(doc)
}
