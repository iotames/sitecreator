package content

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// Compatibility 是 Schema 变更类别。
type Compatibility string

const (
	CompatibilityCompatible  Compatibility = "compatible"
	CompatibilityConditional Compatibility = "conditionally_compatible"
	CompatibilityBreaking    Compatibility = "breaking"
)

// ContentType 是带版本的不可变内容类型 Manifest（JSON Schema 2020-12 支撑）。
type ContentType struct {
	Key         string          `json:"key"`
	Pack        string          `json:"pack"`
	Version     string          `json:"version"`
	Lifecycle   string          `json:"lifecycle"`
	Description string          `json:"description,omitempty"`
	Localized   bool            `json:"localized,omitempty"`
	Schema      json.RawMessage `json:"schema"`
}

var (
	contentKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*$`)
	semverPattern     = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)
)

// Semver 是语义版本。
type Semver struct {
	Major int
	Minor int
	Patch int
}

// ParseSemver 解析 "major.minor.patch"。
func ParseSemver(version string) (Semver, error) {
	match := semverPattern.FindStringSubmatch(version)
	if match == nil {
		return Semver{}, fmt.Errorf("content: invalid semantic version %q", version)
	}
	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	patch, _ := strconv.Atoi(match[3])
	return Semver{Major: major, Minor: minor, Patch: patch}, nil
}

// String 返回规范版本字符串。
func (v Semver) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare 比较两个版本：-1 小于、0 相等、1 大于。
func (v Semver) Compare(other Semver) int {
	if v.Major != other.Major {
		if v.Major < other.Major {
			return -1
		}
		return 1
	}
	if v.Minor != other.Minor {
		if v.Minor < other.Minor {
			return -1
		}
		return 1
	}
	if v.Patch != other.Patch {
		if v.Patch < other.Patch {
			return -1
		}
		return 1
	}
	return 0
}

// Registry 是显式的 Content Type 版本注册表，注册前校验 Schema 本身。
type Registry struct {
	mu             sync.Mutex
	types          map[string]map[string]ContentType
	schemas        map[string]*jsonschema.Schema
	migrations     map[string][]SchemaMigration
	migrationFuncs map[string]func(json.RawMessage) (json.RawMessage, error)
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{
		types:          make(map[string]map[string]ContentType),
		schemas:        make(map[string]*jsonschema.Schema),
		migrations:     make(map[string][]SchemaMigration),
		migrationFuncs: make(map[string]func(json.RawMessage) (json.RawMessage, error)),
	}
}

func schemaURL(key, version string) string {
	return "https://sitecreator.local/schema/content/" + key + "/" + version + ".json"
}

// Register 校验并注册一个 ContentType 版本；相同 key+version 不可重复注册。
func (r *Registry) Register(contentType ContentType) error {
	if !contentKeyPattern.MatchString(contentType.Key) {
		return fmt.Errorf("%w: invalid content type key %q", ErrInvalid, contentType.Key)
	}
	if strings.TrimSpace(contentType.Pack) == "" {
		return fmt.Errorf("%w: content type %q requires a pack", ErrInvalid, contentType.Key)
	}
	if _, err := ParseSemver(contentType.Version); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	switch contentType.Lifecycle {
	case "draft", "active", "deprecated", "retired":
	default:
		return fmt.Errorf("%w: content type %q has unsupported lifecycle %q", ErrInvalid, contentType.Key, contentType.Lifecycle)
	}
	if len(bytes.TrimSpace(contentType.Schema)) == 0 || string(bytes.TrimSpace(contentType.Schema)) == "null" {
		return fmt.Errorf("%w: content type %q requires a JSON Schema", ErrInvalid, contentType.Key)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(contentType.Schema))
	if err != nil {
		return fmt.Errorf("%w: content type %q schema is not valid JSON: %v", ErrInvalid, contentType.Key, err)
	}
	compiler := jsonschema.NewCompiler()
	url := schemaURL(contentType.Key, contentType.Version)
	if err := compiler.AddResource(url, doc); err != nil {
		return fmt.Errorf("%w: content type %q schema resource: %v", ErrInvalid, contentType.Key, err)
	}
	compiled, err := compiler.Compile(url)
	if err != nil {
		return fmt.Errorf("%w: content type %q schema is invalid: %v", ErrInvalid, contentType.Key, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	versions := r.types[contentType.Key]
	if versions == nil {
		versions = make(map[string]ContentType)
		r.types[contentType.Key] = versions
	}
	if _, exists := versions[contentType.Version]; exists {
		return fmt.Errorf("%w: content type %s@%s is already registered", ErrDuplicateKey, contentType.Key, contentType.Version)
	}
	versions[contentType.Version] = contentType
	r.schemas[url] = compiled
	return nil
}

// Resolve 返回精确版本的 ContentType。
func (r *Registry) Resolve(key, version string) (ContentType, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	contentType, ok := r.types[key][version]
	if !ok {
		return ContentType{}, fmt.Errorf("%w: content type %s@%s", ErrNotFound, key, version)
	}
	return contentType, nil
}

// ValidatePayload 按精确 ContentType 版本校验内容 Payload。
func (r *Registry) ValidatePayload(key, version string, payload json.RawMessage) error {
	r.mu.Lock()
	compiled, ok := r.schemas[schemaURL(key, version)]
	r.mu.Unlock()
	if !ok {
		return fmt.Errorf("%w: content type %s@%s", ErrNotFound, key, version)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("%w: payload for %s@%s is not valid JSON: %v", ErrInvalid, key, version, err)
	}
	if err := compiled.Validate(doc); err != nil {
		return fmt.Errorf("%w: payload for %s@%s violates schema: %v", ErrInvalid, key, version, err)
	}
	return nil
}

// SchemaMigration 描述 Schema 迁移契约；不得静默重写历史 Revision。
type SchemaMigration struct {
	FromVersion     string        `json:"from_version"`
	ToVersion       string        `json:"to_version"`
	Category        Compatibility `json:"category"`
	Transform       string        `json:"transform"`
	RequiresPreview bool          `json:"requires_preview"`
}

// RegisterMigration 登记一次仅用于新 Revision 的迁移；要求两端版本存在。
func (r *Registry) RegisterMigration(key string, migration SchemaMigration, transform func(json.RawMessage) (json.RawMessage, error)) error {
	if _, err := r.Resolve(key, migration.FromVersion); err != nil {
		return err
	}
	if _, err := r.Resolve(key, migration.ToVersion); err != nil {
		return err
	}
	if migration.FromVersion == migration.ToVersion {
		return fmt.Errorf("%w: migration requires distinct versions", ErrInvalid)
	}
	switch migration.Category {
	case CompatibilityCompatible, CompatibilityConditional, CompatibilityBreaking:
	default:
		return fmt.Errorf("%w: unsupported migration category %q", ErrInvalid, migration.Category)
	}
	if strings.TrimSpace(migration.Transform) == "" {
		return fmt.Errorf("%w: migration requires a transform description", ErrInvalid)
	}
	if transform == nil {
		return fmt.Errorf("%w: migration requires a transform function", ErrInvalid)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.migrations[key] {
		if existing.FromVersion == migration.FromVersion && existing.ToVersion == migration.ToVersion {
			return fmt.Errorf("%w: duplicate migration %s -> %s", ErrDuplicateKey, migration.FromVersion, migration.ToVersion)
		}
	}
	r.migrations[key] = append(r.migrations[key], migration)
	r.migrationFuncs[key+"|"+migration.FromVersion+"|"+migration.ToVersion] = transform
	return nil
}

// PreviewMigration 在内存中预览迁移结果，不写入任何 Revision。
func (r *Registry) PreviewMigration(ctx context.Context, key, fromVersion, toVersion string, payload json.RawMessage) (json.RawMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	transform := r.migrationFuncs[key+"|"+fromVersion+"|"+toVersion]
	r.mu.Unlock()
	if transform == nil {
		return nil, fmt.Errorf("%w: migration %s %s -> %s", ErrNotFound, key, fromVersion, toVersion)
	}
	migrated, err := transform(append(json.RawMessage(nil), payload...))
	if err != nil {
		return nil, fmt.Errorf("content: migration %s %s -> %s failed: %w", key, fromVersion, toVersion, err)
	}
	if err := r.ValidatePayload(key, toVersion, migrated); err != nil {
		return nil, err
	}
	return migrated, nil
}

// ApplyMigration 校验并返回目标版本的 Payload；调用方必须把它写成新的 Revision。
func (r *Registry) ApplyMigration(ctx context.Context, key, fromVersion, toVersion string, payload json.RawMessage) (json.RawMessage, error) {
	return r.PreviewMigration(ctx, key, fromVersion, toVersion, payload)
}

// ClassifyChange 对同 Key 的两个 ContentType 版本做兼容性分类。
func ClassifyChange(previous, next ContentType) (Compatibility, error) {
	if previous.Key != next.Key {
		return "", fmt.Errorf("%w: cannot compare different content types %q and %q", ErrInvalid, previous.Key, next.Key)
	}
	if _, err := ParseSemver(previous.Version); err != nil {
		return "", err
	}
	if _, err := ParseSemver(next.Version); err != nil {
		return "", err
	}
	left, err := schemaObject(previous.Schema)
	if err != nil {
		return "", err
	}
	right, err := schemaObject(next.Schema)
	if err != nil {
		return "", err
	}
	return classifyObjects(left, right), nil
}

func schemaObject(raw json.RawMessage) (map[string]any, error) {
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("%w: schema must be a JSON object: %v", ErrInvalid, err)
	}
	return out, nil
}

func classifyObjects(prev, next map[string]any) Compatibility {
	if reflect.DeepEqual(prev, next) {
		return CompatibilityCompatible
	}
	out := CompatibilityCompatible
	bump := func(change Compatibility) {
		if change == CompatibilityBreaking || (change == CompatibilityConditional && out == CompatibilityCompatible) {
			out = change
		}
	}
	prevProps, _ := prev["properties"].(map[string]any)
	nextProps, _ := next["properties"].(map[string]any)
	prevRequired := stringSet(prev["required"])
	nextRequired := stringSet(next["required"])
	prevAdditionalFalse := isFalse(prev["additionalProperties"])
	nextAdditionalFalse := isFalse(next["additionalProperties"])

	for name := range nextRequired {
		if !prevRequired[name] {
			bump(CompatibilityBreaking)
		}
	}
	for name, prevProperty := range prevProps {
		nextProperty, ok := nextProps[name]
		if !ok {
			if prevAdditionalFalse || nextAdditionalFalse {
				bump(CompatibilityBreaking)
			} else {
				bump(CompatibilityConditional)
			}
			continue
		}
		bump(classifyProperty(prevProperty, nextProperty))
	}
	for name := range nextProps {
		if _, ok := prevProps[name]; !ok {
			if nextRequired[name] {
				bump(CompatibilityBreaking)
			}
		}
	}
	if !reflect.DeepEqual(prev["type"], next["type"]) {
		bump(CompatibilityBreaking)
	}
	for _, keyword := range []string{"oneOf", "anyOf", "allOf", "not", "patternProperties", "if", "then", "else", "dependentRequired", "dependentSchemas", "additionalProperties"} {
		if !reflect.DeepEqual(prev[keyword], next[keyword]) {
			bump(CompatibilityConditional)
		}
	}
	return out
}

func classifyProperty(prev, next any) Compatibility {
	prevObject, prevOK := prev.(map[string]any)
	nextObject, nextOK := next.(map[string]any)
	if !prevOK || !nextOK {
		if reflect.DeepEqual(prev, next) {
			return CompatibilityCompatible
		}
		return CompatibilityBreaking
	}
	if reflect.DeepEqual(prevObject, nextObject) {
		return CompatibilityCompatible
	}
	out := CompatibilityCompatible
	bump := func(change Compatibility) {
		if change == CompatibilityBreaking || (change == CompatibilityConditional && out == CompatibilityCompatible) {
			out = change
		}
	}
	if !reflect.DeepEqual(prevObject["type"], nextObject["type"]) {
		bump(CompatibilityBreaking)
	}
	prevEnum, prevHasEnum := prevObject["enum"].([]any)
	nextEnum, nextHasEnum := nextObject["enum"].([]any)
	if prevHasEnum || nextHasEnum {
		switch {
		case prevHasEnum && nextHasEnum:
			for _, value := range prevEnum {
				if !containsAny(nextEnum, value) {
					bump(CompatibilityBreaking)
				}
			}
		case nextHasEnum:
			bump(CompatibilityBreaking)
		}
	}
	if prevProperties, ok := prevObject["properties"].(map[string]any); ok {
		if nextProperties, ok := nextObject["properties"].(map[string]any); ok {
			bump(classifyObjects(prevObject, nextObject))
			_ = prevProperties
			_ = nextProperties
		} else {
			bump(CompatibilityBreaking)
		}
	} else if _, ok := nextObject["properties"].(map[string]any); ok {
		bump(CompatibilityConditional)
	}
	for _, keyword := range []string{"pattern", "minLength", "maxLength", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "minItems", "maxItems", "uniqueItems", "format", "multipleOf"} {
		if !reflect.DeepEqual(prevObject[keyword], nextObject[keyword]) {
			bump(CompatibilityConditional)
		}
	}
	if !reflect.DeepEqual(prevObject["items"], nextObject["items"]) {
		prevItems, prevOK := prevObject["items"].(map[string]any)
		nextItems, nextOK := nextObject["items"].(map[string]any)
		if prevOK && nextOK {
			bump(classifyProperty(prevItems, nextItems))
		} else {
			bump(CompatibilityConditional)
		}
	}
	return out
}

func stringSet(value any) map[string]bool {
	out := map[string]bool{}
	if items, ok := value.([]any); ok {
		for _, item := range items {
			if text, ok := item.(string); ok {
				out[text] = true
			}
		}
	}
	return out
}

func isFalse(value any) bool {
	flag, ok := value.(bool)
	return ok && !flag
}

func containsAny(items []any, target any) bool {
	for _, item := range items {
		if reflect.DeepEqual(item, target) {
			return true
		}
	}
	return false
}

func sortedStringKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
