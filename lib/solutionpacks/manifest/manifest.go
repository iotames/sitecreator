// Package manifest 定义 Solution/Capability Pack 的显式、可校验 Manifest 契约。
package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Kind 是 Pack 类型。
type Kind string

const (
	KindCapability Kind = "capability"
	KindSolution   Kind = "solution"
)

// Content 声明 Pack 提供的平台能力。填充即显式注册，不依赖 init 或目录扫描。
type Content struct {
	Services         []string `json:"services,omitempty"`
	Tools            []string `json:"tools,omitempty"`
	Events           []string `json:"events,omitempty"`
	Routes           []string `json:"routes,omitempty"`
	Schemas          []string `json:"schemas,omitempty"`
	Migrations       []string `json:"migrations,omitempty"`
	Components       []string `json:"components,omitempty"`
	Permissions      []string `json:"permissions,omitempty"`
	AcceptanceSuites []string `json:"acceptance_suites,omitempty"`
}

// Compatibility 声明 Pack 与宿主/体验的兼容范围。
type Compatibility struct {
	ExperienceKinds []string `json:"experience_kinds,omitempty"`
	Channels        []string `json:"channels,omitempty"`
	SiteCreatorAPI  string   `json:"sitecreator_api"`
	Runtime         string   `json:"runtime"`
}

// Dependency 是 Pack 依赖或冲突声明。
type Dependency struct {
	Key      string `json:"key"`
	Range    string `json:"range"`
	Optional bool   `json:"optional,omitempty"`
}

// Manifest 是版本化的 Pack 描述。
type Manifest struct {
	Key             string        `json:"key"`
	Version         string        `json:"version"`
	Kind            Kind          `json:"kind"`
	Owner           string        `json:"owner"`
	License         string        `json:"license"`
	Description     string        `json:"description"`
	Deprecated      bool          `json:"deprecated,omitempty"`
	DeprecationNote string        `json:"deprecation_note,omitempty"`
	Compatibility   Compatibility `json:"compatibility"`
	Requires        []Dependency  `json:"requires,omitempty"`
	Optional        []Dependency  `json:"optional,omitempty"`
	Conflicts       []Dependency  `json:"conflicts,omitempty"`
	Provides        Content       `json:"provides"`
}

var (
	keyPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	versionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

// HostRequirements 是激活 Pack 时的宿主约束。
type HostRequirements struct {
	ExperienceKind string            `json:"experience_kind,omitempty"`
	Channel        string            `json:"channel,omitempty"`
	SiteCreatorAPI string            `json:"sitecreator_api"`
	Runtime        string            `json:"runtime"`
	Active         map[string]string `json:"active,omitempty"`
}

// Validate 校验 Manifest 全部字段与版本范围。
func (m Manifest) Validate() error {
	if !keyPattern.MatchString(m.Key) {
		return fmt.Errorf("manifest: pack key %q is invalid", m.Key)
	}
	if !versionPattern.MatchString(m.Version) {
		return fmt.Errorf("manifest: pack version %q must be semver", m.Version)
	}
	if _, err := ParseVersion(m.Version); err != nil {
		return err
	}
	switch m.Kind {
	case KindCapability, KindSolution:
	default:
		return fmt.Errorf("manifest: kind %q must be capability or solution", m.Kind)
	}
	if strings.TrimSpace(m.Owner) == "" || strings.TrimSpace(m.License) == "" || strings.TrimSpace(m.Description) == "" {
		return errors.New("manifest: owner, license and description are required")
	}
	if strings.TrimSpace(m.Compatibility.SiteCreatorAPI) == "" || strings.TrimSpace(m.Compatibility.Runtime) == "" {
		return errors.New("manifest: compatibility requires sitecreator_api and runtime ranges")
	}
	if _, err := ParseRange(m.Compatibility.SiteCreatorAPI); err != nil {
		return err
	}
	if _, err := ParseRange(m.Compatibility.Runtime); err != nil {
		return err
	}
	seen := map[string]bool{}
	checkDeps := func(label string, deps []Dependency) error {
		for _, dep := range deps {
			if !keyPattern.MatchString(dep.Key) {
				return fmt.Errorf("manifest: %s dependency key %q is invalid", label, dep.Key)
			}
			if dep.Key == m.Key {
				return fmt.Errorf("manifest: pack %q cannot depend on itself", m.Key)
			}
			if seen[label+":"+dep.Key] {
				return fmt.Errorf("manifest: duplicate %s dependency %q", label, dep.Key)
			}
			seen[label+":"+dep.Key] = true
			if _, err := ParseRange(dep.Range); err != nil {
				return fmt.Errorf("manifest: %s dependency %q: %w", label, dep.Key, err)
			}
		}
		return nil
	}
	if err := checkDeps("requires", m.Requires); err != nil {
		return err
	}
	if err := checkDeps("optional", m.Optional); err != nil {
		return err
	}
	if err := checkDeps("conflicts", m.Conflicts); err != nil {
		return err
	}
	return nil
}

// Digest 返回规范化 Manifest 摘要。
func (m Manifest) Digest() string {
	clone := m
	sort.Slice(clone.Requires, func(i, j int) bool { return clone.Requires[i].Key < clone.Requires[j].Key })
	sort.Slice(clone.Optional, func(i, j int) bool { return clone.Optional[i].Key < clone.Optional[j].Key })
	sort.Slice(clone.Conflicts, func(i, j int) bool { return clone.Conflicts[i].Key < clone.Conflicts[j].Key })
	raw, _ := json.Marshal(clone)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// SupportsExperience 判断 Pack 是否支持指定体验类型；未声明 ExperienceKinds 的能力包视为通用。
func (m Manifest) SupportsExperience(kind string) bool {
	if len(m.Compatibility.ExperienceKinds) == 0 || kind == "" {
		return true
	}
	for _, candidate := range m.Compatibility.ExperienceKinds {
		if candidate == kind {
			return true
		}
	}
	return false
}

// SupportsChannel 判断 Pack 是否支持指定渠道；未声明 Channels 的视为通用。
func (m Manifest) SupportsChannel(channel string) bool {
	if len(m.Compatibility.Channels) == 0 || channel == "" {
		return true
	}
	for _, candidate := range m.Compatibility.Channels {
		if candidate == channel {
			return true
		}
	}
	return false
}
