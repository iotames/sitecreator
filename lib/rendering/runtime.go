package rendering

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Runtime 解析错误。
var (
	ErrNoMatchingHost         = errors.New("rendering: no experience instance bound to host")
	ErrMutableProductionRead  = errors.New("rendering: production resolution requires an immutable release")
	ErrRuntimeIncompatible    = errors.New("rendering: runtime version is incompatible")
	ErrAmbiguousRoute         = errors.New("rendering: ambiguous route pattern")
	ErrInvalidRuntimeManifest = errors.New("rendering: invalid runtime manifest")
	ErrChannelUnsupported     = errors.New("rendering: channel is not supported")
)

// 运行环境与内容快照策略。
const (
	EnvironmentPreview    = "preview"
	EnvironmentStaging    = "staging"
	EnvironmentProduction = "production"

	SnapshotPolicyImmutableRelease = "immutable_release"
	SnapshotPolicyWorkspace        = "workspace"

	// RuntimeVersion 是当前内置 Runtime 的契约版本，供 RuntimeManifest 与 CMS 发布绑定复用。
	RuntimeVersion = "1.0.0"
)

// ComponentContractRef 是 Runtime 支持的组件契约版本。
type ComponentContractRef struct {
	Key     string `json:"key"`
	Version string `json:"version"`
}

// RuntimeManifest 定义 Runtime 兼容性：版本、支持的组件契约、Channel 与模板能力。
type RuntimeManifest struct {
	SchemaVersion        string                 `json:"schema_version"`
	RuntimeVersion       string                 `json:"runtime_version"`
	Channels             []string               `json:"channels"`
	ComponentContracts   []ComponentContractRef `json:"component_contracts,omitempty"`
	TemplateCapabilities []string               `json:"template_capabilities,omitempty"`
}

var runtimeVersionPattern = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// Validate 校验 RuntimeManifest。
func (m RuntimeManifest) Validate() error {
	if m.SchemaVersion != "1" {
		return fmt.Errorf("%w: unsupported schema version %q", ErrInvalidRuntimeManifest, m.SchemaVersion)
	}
	if !runtimeVersionPattern.MatchString(m.RuntimeVersion) {
		return fmt.Errorf("%w: invalid runtime_version %q", ErrInvalidRuntimeManifest, m.RuntimeVersion)
	}
	if len(m.Channels) == 0 {
		return fmt.Errorf("%w: at least one channel is required", ErrInvalidRuntimeManifest)
	}
	seenChannels := map[string]bool{}
	for _, channel := range m.Channels {
		if !validChannelName(channel) {
			return fmt.Errorf("%w: invalid channel %q", ErrInvalidRuntimeManifest, channel)
		}
		if seenChannels[channel] {
			return fmt.Errorf("%w: duplicate channel %q", ErrInvalidRuntimeManifest, channel)
		}
		seenChannels[channel] = true
	}
	seenComponents := map[string]bool{}
	for _, contract := range m.ComponentContracts {
		if contract.Key == "" || contract.Version == "" {
			return fmt.Errorf("%w: component contract requires key and version", ErrInvalidRuntimeManifest)
		}
		key := contract.Key + "@" + contract.Version
		if seenComponents[key] {
			return fmt.Errorf("%w: duplicate component contract %q", ErrInvalidRuntimeManifest, key)
		}
		seenComponents[key] = true
	}
	return nil
}

func validChannelName(channel string) bool {
	switch channel {
	case "web", "mobile_web", "native_mobile", "email", "messaging", "kiosk", "embedded", "api":
		return true
	}
	return false
}

// EnvironmentBinding 把 ExperienceInstance 绑定到 Environment、Host、Locale、
// Pack Set Digest、Runtime Version 与 Content Snapshot 策略。
type EnvironmentBinding struct {
	Environment           string   `json:"environment"`
	Hosts                 []string `json:"hosts"`
	Locales               []string `json:"locales,omitempty"`
	DefaultLocale         string   `json:"default_locale,omitempty"`
	PackSetDigest         string   `json:"pack_set_digest"`
	RuntimeVersion        string   `json:"runtime_version"`
	ContentSnapshotPolicy string   `json:"content_snapshot_policy"`
	ReleaseDigest         string   `json:"release_digest,omitempty"`
	Immutable             bool     `json:"immutable,omitempty"`
}

// ExperienceRegistration 是激活一个 Experience 所需的实例、环境绑定与路由。
type ExperienceRegistration struct {
	ProjectKey    string               `json:"project_key"`
	ExperienceKey string               `json:"experience_key"`
	Bindings      []EnvironmentBinding `json:"bindings"`
	Routes        []RouteRecord        `json:"routes"`
}

// ResolveRequest 是一个公开/预览请求的解析输入。
type ResolveRequest struct {
	Host        string
	Path        string
	Channel     string
	Environment string
	Locale      string
}

// ResolvedRoute 是确定性解析结果。
type ResolvedRoute struct {
	ProjectKey    string            `json:"project_key"`
	ExperienceKey string            `json:"experience_key"`
	Environment   string            `json:"environment"`
	Channel       string            `json:"channel"`
	Locale        string            `json:"locale"`
	Route         string            `json:"route"`
	Params        map[string]string `json:"params,omitempty"`
	Template      string            `json:"template"`
	ReleaseDigest string            `json:"release_digest"`
	Immutable     bool              `json:"immutable"`
}

type compiledRegistration struct {
	registration ExperienceRegistration
	bindings     []compiledBinding
	routes       []compiledRoute
}

type compiledBinding struct {
	binding  EnvironmentBinding
	hosts    map[string]bool
	locales  map[string]bool
	language string
	region   string
}

func (b compiledBinding) localeSupported(locale string) bool {
	if len(b.locales) == 0 {
		return locale == b.binding.DefaultLocale
	}
	return b.locales[locale]
}

type compiledRoute struct {
	pattern  RouteRecord
	segments []routeSegment
	static   int
}

type routeSegment struct {
	literal  string
	param    string
	wildcard bool
}

// RouteResolver 按 Environment → Host → Channel → Locale → Route 顺序确定性解析请求。
type RouteResolver struct {
	manifest      RuntimeManifest
	registrations []compiledRegistration
}

// NewRouteResolver 校验 Runtime 兼容性、环境绑定与 Route Pattern，并在激活前拒绝歧义。
func NewRouteResolver(manifest RuntimeManifest, registrations []ExperienceRegistration) (*RouteResolver, error) {
	if err := manifest.Validate(); err != nil {
		return nil, err
	}
	resolver := &RouteResolver{manifest: manifest}
	for _, registration := range registrations {
		if registration.ProjectKey == "" || registration.ExperienceKey == "" {
			return nil, fmt.Errorf("%w: project_key and experience_key are required", ErrInvalidRuntimeManifest)
		}
		compiled := compiledRegistration{registration: registration}
		for _, binding := range registration.Bindings {
			switch binding.Environment {
			case EnvironmentPreview, EnvironmentStaging, EnvironmentProduction:
			default:
				return nil, fmt.Errorf("%w: unsupported environment %q", ErrInvalidRuntimeManifest, binding.Environment)
			}
			if strings.TrimSpace(binding.PackSetDigest) == "" || strings.TrimSpace(binding.RuntimeVersion) == "" {
				return nil, fmt.Errorf("%w: binding %s requires pack_set_digest and runtime_version", ErrInvalidRuntimeManifest, binding.Environment)
			}
			if binding.RuntimeVersion != manifest.RuntimeVersion {
				return nil, fmt.Errorf("%w: binding runtime %q != manifest runtime %q", ErrRuntimeIncompatible, binding.RuntimeVersion, manifest.RuntimeVersion)
			}
			if binding.Environment == EnvironmentProduction {
				if binding.ContentSnapshotPolicy != SnapshotPolicyImmutableRelease || !binding.Immutable || strings.TrimSpace(binding.ReleaseDigest) == "" {
					return nil, fmt.Errorf("%w: production binding must use immutable_release snapshot with release_digest", ErrMutableProductionRead)
				}
			}
			if len(binding.Hosts) == 0 {
				return nil, fmt.Errorf("%w: binding %s requires at least one host", ErrInvalidRuntimeManifest, binding.Environment)
			}
			compiledBinding := compiledBinding{binding: binding, hosts: map[string]bool{}, locales: map[string]bool{}}
			for _, host := range binding.Hosts {
				normalized := normalizeHost(host)
				if normalized == "" {
					return nil, fmt.Errorf("%w: invalid host %q", ErrInvalidRuntimeManifest, host)
				}
				if compiledBinding.hosts[normalized] {
					return nil, fmt.Errorf("%w: duplicate host %q", ErrInvalidRuntimeManifest, normalized)
				}
				compiledBinding.hosts[normalized] = true
			}
			for _, locale := range binding.Locales {
				if !validLocaleTag(locale) {
					return nil, fmt.Errorf("%w: invalid locale %q", ErrInvalidRuntimeManifest, locale)
				}
				compiledBinding.locales[locale] = true
			}
			if binding.DefaultLocale != "" {
				if !validLocaleTag(binding.DefaultLocale) {
					return nil, fmt.Errorf("%w: invalid default locale %q", ErrInvalidRuntimeManifest, binding.DefaultLocale)
				}
				language, region, _ := strings.Cut(binding.DefaultLocale, "-")
				compiledBinding.language, compiledBinding.region = language, region
			}
			compiled.bindings = append(compiled.bindings, compiledBinding)
		}
		for _, route := range registration.Routes {
			segments, staticCount, err := parseRoutePattern(route.Path)
			if err != nil {
				return nil, err
			}
			compiled.routes = append(compiled.routes, compiledRoute{pattern: route, segments: segments, static: staticCount})
		}
		if err := detectAmbiguousRoutes(registration.ExperienceKey, compiled.routes); err != nil {
			return nil, err
		}
		sort.Slice(compiled.routes, func(i, j int) bool {
			if compiled.routes[i].static != compiled.routes[j].static {
				return compiled.routes[i].static > compiled.routes[j].static
			}
			return compiled.routes[i].pattern.Path < compiled.routes[j].pattern.Path
		})
		resolver.registrations = append(resolver.registrations, compiled)
	}
	return resolver, nil
}

// Resolve 按 Environment → Host → Channel → Locale → Route 顺序解析。
func (r *RouteResolver) Resolve(request ResolveRequest) (ResolvedRoute, error) {
	environment := request.Environment
	if environment == "" {
		environment = EnvironmentProduction
	}
	host := normalizeHost(request.Host)
	channel := request.Channel
	if channel == "" {
		channel = "web"
	}
	path := request.Path
	if path == "" {
		path = "/"
	}
	requestedLocale := request.Locale
	pathLocale := ""
	if locale, rest, ok := splitLocalePrefix(path); ok {
		pathLocale = locale
		path = rest
	}
	for _, registration := range r.registrations {
		for _, binding := range registration.bindings {
			if binding.binding.Environment != environment || (!binding.hosts[host] && !binding.hosts["*"]) {
				continue
			}
			if environment == EnvironmentProduction && (!binding.binding.Immutable || binding.binding.ContentSnapshotPolicy != SnapshotPolicyImmutableRelease) {
				return ResolvedRoute{}, fmt.Errorf("%w: %s/%s", ErrMutableProductionRead, registration.registration.ProjectKey, registration.registration.ExperienceKey)
			}
			locale := binding.binding.DefaultLocale
			if pathLocale != "" {
				locale = pathLocale
			}
			if requestedLocale != "" {
				locale = requestedLocale
			}
			if !binding.localeSupported(locale) {
				if locale != "" {
					return ResolvedRoute{}, fmt.Errorf("%w: locale %q is not enabled for %s", ErrRouteNotFound, locale, host)
				}
			}
			for _, route := range registration.routes {
				params, ok := matchRoute(route.segments, path)
				if !ok {
					continue
				}
				if route.pattern.Channel != "" && route.pattern.Channel != channel {
					continue
				}
				return ResolvedRoute{
					ProjectKey: registration.registration.ProjectKey, ExperienceKey: registration.registration.ExperienceKey,
					Environment: environment, Channel: channel, Locale: locale, Route: route.pattern.Path,
					Params: params, Template: route.pattern.Template, ReleaseDigest: binding.binding.ReleaseDigest, Immutable: binding.binding.Immutable,
				}, nil
			}
		}
	}
	return ResolvedRoute{}, fmt.Errorf("%w: host=%s path=%s env=%s", ErrRouteNotFound, host, request.Path, environment)
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	if name, _, err := splitHostPort(host); err == nil {
		host = name
	}
	return strings.TrimSuffix(host, ".")
}

func splitHostPort(host string) (string, string, error) {
	if index := strings.LastIndex(host, ":"); index > 0 && !strings.Contains(host[index:], "]") {
		return host[:index], host[index+1:], nil
	}
	return host, "", nil
}

var localeTagPattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$`)

func validLocaleTag(tag string) bool { return localeTagPattern.MatchString(tag) }

func splitLocalePrefix(path string) (locale, rest string, ok bool) {
	if !strings.HasPrefix(path, "/") {
		return "", "", false
	}
	trimmed := strings.TrimPrefix(path, "/")
	first, remaining, found := strings.Cut(trimmed, "/")
	candidate := first
	if len(candidate) == 2 || len(candidate) == 5 || len(candidate) == 7 {
		if validLocaleTag(candidate) && candidate != "web" {
			if !found {
				return candidate, "/", true
			}
			return candidate, "/" + remaining, true
		}
	}
	return "", "", false
}

func parseRoutePattern(path string) ([]routeSegment, int, error) {
	if !strings.HasPrefix(path, "/") {
		return nil, 0, fmt.Errorf("%w: route %q must start with /", ErrInvalidRuntimeManifest, path)
	}
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return nil, 0, nil
	}
	parts := strings.Split(trimmed, "/")
	segments := make([]routeSegment, 0, len(parts))
	static := 0
	for _, part := range parts {
		switch {
		case strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}"):
			name := strings.TrimSuffix(strings.TrimPrefix(part, "{"), "}")
			if name == "" {
				return nil, 0, fmt.Errorf("%w: empty route parameter in %q", ErrInvalidRuntimeManifest, path)
			}
			segments = append(segments, routeSegment{param: name})
		case part == "*":
			segments = append(segments, routeSegment{wildcard: true})
		default:
			static++
			segments = append(segments, routeSegment{literal: part})
		}
	}
	return segments, static, nil
}

func matchRoute(segments []routeSegment, path string) (map[string]string, bool) {
	trimmed := strings.Trim(path, "/")
	var parts []string
	if trimmed != "" {
		parts = strings.Split(trimmed, "/")
	}
	params := map[string]string{}
	index := 0
	for segmentIndex, segment := range segments {
		if segment.wildcard {
			params["*"] = strings.Join(parts[index:], "/")
			index = len(parts)
			break
		}
		if index >= len(parts) {
			return nil, false
		}
		if segment.param != "" {
			params[segment.param] = parts[index]
			index++
			continue
		}
		if segment.literal != parts[index] {
			return nil, false
		}
		index++
		_ = segmentIndex
	}
	if index != len(parts) {
		return nil, false
	}
	return params, true
}

func detectAmbiguousRoutes(experienceKey string, routes []compiledRoute) error {
	for i := 0; i < len(routes); i++ {
		for j := i + 1; j < len(routes); j++ {
			left, right := routes[i], routes[j]
			if left.pattern.Channel != right.pattern.Channel {
				continue
			}
			if left.pattern.Path == right.pattern.Path {
				return fmt.Errorf("%w: %s duplicate route %q", ErrAmbiguousRoute, experienceKey, left.pattern.Path)
			}
			if len(left.segments) != len(right.segments) {
				continue
			}
			equivalent := true
			for index := range left.segments {
				leftSegment, rightSegment := left.segments[index], right.segments[index]
				if leftSegment.wildcard != rightSegment.wildcard {
					equivalent = false
					break
				}
				if leftSegment.literal != "" || rightSegment.literal != "" {
					if leftSegment.literal != rightSegment.literal {
						equivalent = false
						break
					}
				}
			}
			if equivalent {
				return fmt.Errorf("%w: %s routes %q and %q match the same paths", ErrAmbiguousRoute, experienceKey, left.pattern.Path, right.pattern.Path)
			}
		}
	}
	return nil
}

// ParseVersionParts 把 "major.minor.patch" 拆成数字；非法返回 false。
func ParseVersionParts(version string) (int, int, int, bool) {
	match := runtimeVersionPattern.FindStringSubmatch(version)
	if match == nil {
		return 0, 0, 0, false
	}
	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	patch, _ := strconv.Atoi(match[3])
	return major, minor, patch, true
}
