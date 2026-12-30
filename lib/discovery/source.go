package discovery

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("discovery: record not found")
	ErrConflict = errors.New("discovery: record conflict")
)

type SourceType string

const (
	SourceTypeWebsite    SourceType = "website"
	SourceTypeRepository SourceType = "repository"
	SourceTypeDocument   SourceType = "document"
	SourceTypeAPI        SourceType = "api"
	SourceTypeUpload     SourceType = "upload"
	SourceTypeManual     SourceType = "manual"
)

type AuthorizationState string

const (
	AuthorizationUnknown    AuthorizationState = "unknown"
	AuthorizationDeclared   AuthorizationState = "declared"
	AuthorizationAuthorized AuthorizationState = "authorized"
	AuthorizationRestricted AuthorizationState = "restricted"
)

type CaptureMode string

const (
	CaptureHTTP    CaptureMode = "http"
	CaptureBrowser CaptureMode = "browser"
)

type Limits struct {
	MaxPages      int   `json:"max_pages,omitempty"`
	MaxDepth      int   `json:"max_depth,omitempty"`
	MaxAssets     int   `json:"max_assets,omitempty"`
	TimeoutMillis int64 `json:"timeout_ms,omitempty"`
	MaxPageBytes  int64 `json:"max_page_bytes,omitempty"`
	MaxAssetBytes int64 `json:"max_asset_bytes,omitempty"`
	MaxTotalBytes int64 `json:"max_total_bytes,omitempty"`
}

// ReferenceSource 是项目级参考来源登记。采集参数写入登记，保证采集可复现。
type ReferenceSource struct {
	ID                 string             `json:"id"`
	ProjectID          string             `json:"project_id"`
	SourceKey          string             `json:"source_key"`
	SourceType         SourceType         `json:"source_type"`
	URI                string             `json:"uri"`
	AuthorizationState AuthorizationState `json:"authorization_state"`
	CaptureMode        CaptureMode        `json:"capture_mode,omitempty"`
	AllowedHosts       []string           `json:"allowed_hosts,omitempty"`
	Limits             Limits             `json:"limits"`
	Notes              string             `json:"notes,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
}

// SourceTypeRepository 是来源登记的持久化端口；仓储实现不得由领域包依赖。
type SourceRepository interface {
	CreateSource(context.Context, ReferenceSource) error
	GetSource(ctx context.Context, projectID, sourceKey string) (ReferenceSource, error)
	ListSources(ctx context.Context, projectID string) ([]ReferenceSource, error)
}

var (
	stableKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	hostPattern      = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$`)
)

// NormalizeSource 规范化来源键、URL、域名范围与采集限额；不发起 DNS 查询。
// 目标执行采集时仍由 capture 在建立连接前解析并拒绝私网地址，避免 DNS 变化绕过。
func NormalizeSource(source ReferenceSource) (ReferenceSource, error) {
	source.ID = strings.TrimSpace(source.ID)
	source.ProjectID = strings.TrimSpace(source.ProjectID)
	source.SourceKey = strings.TrimSpace(source.SourceKey)
	source.URI = strings.TrimSpace(source.URI)
	source.Notes = strings.TrimSpace(source.Notes)
	if source.ProjectID == "" {
		return ReferenceSource{}, fmt.Errorf("discovery: project id is required")
	}
	if !stableKeyPattern.MatchString(source.SourceKey) {
		return ReferenceSource{}, fmt.Errorf("discovery: invalid source key %q", source.SourceKey)
	}
	if source.SourceType == "" {
		source.SourceType = SourceTypeWebsite
	}
	if !source.SourceType.valid() {
		return ReferenceSource{}, fmt.Errorf("discovery: unsupported source type %q", source.SourceType)
	}
	if source.AuthorizationState == "" {
		source.AuthorizationState = AuthorizationUnknown
	}
	if !source.AuthorizationState.valid() {
		return ReferenceSource{}, fmt.Errorf("discovery: unsupported authorization state %q", source.AuthorizationState)
	}
	if len(source.Notes) > 4096 {
		return ReferenceSource{}, fmt.Errorf("discovery: notes exceed 4096 bytes")
	}
	normalizedURI, startHost, err := normalizeSourceURI(source.SourceType, source.URI)
	if err != nil {
		return ReferenceSource{}, err
	}
	source.URI = normalizedURI
	if source.SourceType == SourceTypeWebsite {
		if source.CaptureMode == "" {
			source.CaptureMode = CaptureHTTP
		}
		if source.CaptureMode != CaptureHTTP && source.CaptureMode != CaptureBrowser {
			return ReferenceSource{}, fmt.Errorf("discovery: unsupported capture mode %q", source.CaptureMode)
		}
	} else {
		source.CaptureMode = ""
	}
	limits, err := normalizeLimits(source.Limits)
	if err != nil {
		return ReferenceSource{}, err
	}
	source.Limits = limits
	hosts, err := normalizeAllowedHosts(startHost, source.AllowedHosts)
	if err != nil {
		return ReferenceSource{}, err
	}
	source.AllowedHosts = hosts
	return source, nil
}

func (t SourceType) valid() bool {
	switch t {
	case SourceTypeWebsite, SourceTypeRepository, SourceTypeDocument, SourceTypeAPI, SourceTypeUpload, SourceTypeManual:
		return true
	default:
		return false
	}
}

func (s AuthorizationState) valid() bool {
	switch s {
	case AuthorizationUnknown, AuthorizationDeclared, AuthorizationAuthorized, AuthorizationRestricted:
		return true
	default:
		return false
	}
}

func normalizeLimits(limits Limits) (Limits, error) {
	if limits.MaxPages == 0 {
		limits.MaxPages = 30
	}
	if limits.MaxDepth == 0 {
		limits.MaxDepth = 2
	}
	if limits.MaxAssets == 0 {
		limits.MaxAssets = 500
	}
	if limits.TimeoutMillis == 0 {
		limits.TimeoutMillis = 20000
	}
	if limits.MaxPageBytes == 0 {
		limits.MaxPageBytes = 8 << 20
	}
	if limits.MaxAssetBytes == 0 {
		limits.MaxAssetBytes = 32 << 20
	}
	if limits.MaxTotalBytes == 0 {
		limits.MaxTotalBytes = 512 << 20
	}
	if limits.MaxPages < 1 || limits.MaxDepth < 0 || limits.MaxAssets < 1 ||
		limits.TimeoutMillis < 1 || limits.MaxPageBytes < 1 ||
		limits.MaxAssetBytes < 1 || limits.MaxTotalBytes < 1 {
		return Limits{}, fmt.Errorf("discovery: capture limits must be positive (max_depth may be zero)")
	}
	return limits, nil
}

func normalizeSourceURI(sourceType SourceType, raw string) (string, string, error) {
	if raw == "" {
		return "", "", fmt.Errorf("discovery: source uri is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" {
		return "", "", fmt.Errorf("discovery: source uri must be an absolute URI")
	}
	if parsed.User != nil {
		return "", "", fmt.Errorf("discovery: source uri must not contain credentials")
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	if sourceType != SourceTypeWebsite {
		parsed.Fragment = ""
		return parsed.String(), "", nil
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", "", fmt.Errorf("discovery: website source uri must use http or https")
	}
	host := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if host == "" {
		return "", "", fmt.Errorf("discovery: source uri requires a host")
	}
	if err := validatePublicHost(host); err != nil {
		return "", "", err
	}
	port := parsed.Port()
	if (parsed.Scheme == "http" && port == "80") || (parsed.Scheme == "https" && port == "443") {
		port = ""
	}
	if port != "" {
		parsed.Host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		parsed.Host = "[" + host + "]"
	} else {
		parsed.Host = host
	}
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	parsed.Fragment = ""
	return parsed.String(), host, nil
}

func validatePublicHost(host string) error {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" {
		return fmt.Errorf("discovery: host is required")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		strings.HasSuffix(host, ".home.arpa") {
		return fmt.Errorf("discovery: non-public host %q is not allowed", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		addr, ok := netip.AddrFromSlice(ip)
		if !ok || !isPublicAddr(addr) {
			return fmt.Errorf("discovery: non-public address %q is not allowed", host)
		}
		return nil
	}
	if !hostPattern.MatchString(host) {
		return fmt.Errorf("discovery: invalid host %q", host)
	}
	return nil
}

func isPublicAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() || addr.IsUnspecified() ||
		addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsInterfaceLocalMulticast() {
		return false
	}
	if addr.Is4() {
		ip := addr.As4()
		if ip[0] == 0 || ip[0] >= 240 {
			return false
		}
		if ip[0] == 100 && ip[1]&0xc0 == 64 {
			return false
		}
		if ip[0] == 192 && ip[1] == 0 && ip[2] == 0 {
			return false
		}
		if ip[0] == 198 && (ip[1] == 18 || ip[1] == 19) {
			return false
		}
	}
	return true
}

func normalizeAllowedHosts(startHost string, provided []string) ([]string, error) {
	if startHost == "" && len(provided) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool)
	add := func(host string) {
		if host != "" {
			seen[host] = true
		}
	}
	if startHost != "" {
		add(startHost)
		if net.ParseIP(startHost) == nil {
			if strings.HasPrefix(startHost, "www.") {
				add(strings.TrimPrefix(startHost, "www."))
			} else {
				add("www." + startHost)
			}
		}
	}
	for _, raw := range provided {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "://") {
			return nil, fmt.Errorf("discovery: allowed host %q must be a hostname, not a URL", raw)
		}
		if host, _, err := net.SplitHostPort(raw); err == nil {
			raw = host
		}
		if strings.ContainsAny(raw, "/?#@") {
			return nil, fmt.Errorf("discovery: allowed host %q must not contain path or credentials", raw)
		}
		raw = strings.ToLower(strings.TrimSuffix(raw, "."))
		if err := validatePublicHost(raw); err != nil {
			return nil, fmt.Errorf("discovery: allowed host %q: %w", raw, err)
		}
		add(raw)
	}
	hosts := make([]string, 0, len(seen))
	for host := range seen {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	return hosts, nil
}
