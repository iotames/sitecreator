// Package browser 采集和对比可复现的浏览器证据：截图、DOM、布局、性能、SEO 与链接。
package browser

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Viewport 是固定视口。
type Viewport struct {
	Name              string  `json:"name"`
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	DeviceScaleFactor float64 `json:"device_scale_factor"`
	Mobile            bool    `json:"mobile"`
}

// Validate 校验视口定义。
func (v Viewport) Validate() error {
	if strings.TrimSpace(v.Name) == "" {
		return errors.New("browser: viewport name is required")
	}
	if v.Width <= 0 || v.Height <= 0 {
		return errors.New("browser: viewport width and height must be positive")
	}
	if v.DeviceScaleFactor < 1 {
		return errors.New("browser: viewport device scale factor must be >= 1")
	}
	return nil
}

// DefaultViewports 返回 Mobile/Tablet/Desktop 三档标准视口。
func DefaultViewports() []Viewport {
	return []Viewport{
		{Name: "mobile", Width: 390, Height: 844, DeviceScaleFactor: 2, Mobile: true},
		{Name: "tablet", Width: 768, Height: 1024, DeviceScaleFactor: 1},
		{Name: "desktop", Width: 1440, Height: 900, DeviceScaleFactor: 1},
	}
}

// Environment 固定一次浏览器证据采集的环境。每次运行必须填写齐全。
type Environment struct {
	BrowserVersion string   `json:"browser_version"`
	OSImage        string   `json:"os_image"`
	Fonts          []string `json:"fonts,omitempty"`
	Locale         string   `json:"locale"`
	Timezone       string   `json:"timezone"`
}

// Validate 校验环境信息完整。
func (e Environment) Validate() error {
	if strings.TrimSpace(e.BrowserVersion) == "" {
		return errors.New("browser: browser version is required")
	}
	if strings.TrimSpace(e.OSImage) == "" {
		return errors.New("browser: os image is required")
	}
	if strings.TrimSpace(e.Locale) == "" || strings.TrimSpace(e.Timezone) == "" {
		return errors.New("browser: locale and timezone are required")
	}
	return nil
}

// PerformanceTimings 是导航与渲染耗时（毫秒）。
type PerformanceTimings struct {
	TTFBMs float64 `json:"ttfb_ms"`
	FCMPs  float64 `json:"fcp_ms"`
	DCMMs  float64 `json:"dom_content_loaded_ms"`
	LoadMs float64 `json:"load_ms"`
}

// PerformanceBudget 是性能预算；0 表示不设上限。
type PerformanceBudget struct {
	MaxTTFBMs float64 `json:"max_ttfb_ms,omitempty"`
	MaxFCMPs  float64 `json:"max_fcp_ms,omitempty"`
	MaxLoadMs float64 `json:"max_load_ms,omitempty"`
}

// LinkObservation 是站内/站外链接快照。Status 为 0 表示尚未校验。
type LinkObservation struct {
	Href     string `json:"href"`
	Text     string `json:"text,omitempty"`
	Internal bool   `json:"internal"`
	Status   int    `json:"status,omitempty"`
}

// LayoutBox 是元素布局盒模型。
type LayoutBox struct {
	Selector string `json:"selector"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// PageFacts 是用于 SEO 与布局校验的页面事实。
type PageFacts struct {
	Title           string            `json:"title"`
	MetaDescription string            `json:"meta_description"`
	Canonical       string            `json:"canonical"`
	H1Count         int               `json:"h1_count"`
	Lang            string            `json:"lang,omitempty"`
	StructuredData  []string          `json:"structured_data,omitempty"`
	Links           []LinkObservation `json:"links,omitempty"`
	Layout          []LayoutBox       `json:"layout,omitempty"`
}

// ViewportCapture 是一个视口下的页面证据。
type ViewportCapture struct {
	Viewport         Viewport           `json:"viewport"`
	URL              string             `json:"url"`
	FinalURL         string             `json:"final_url,omitempty"`
	Status           int                `json:"status"`
	Facts            PageFacts          `json:"facts"`
	ScreenshotDigest string             `json:"screenshot_digest"`
	DOMDigest        string             `json:"dom_digest"`
	ConsoleErrors    []string           `json:"console_errors,omitempty"`
	NetworkFailures  []string           `json:"network_failures,omitempty"`
	Timings          PerformanceTimings `json:"timings"`
	BrowserVersion   string             `json:"browser_version"`
}

// EvidenceBundle 是一次页面证据采集的不可变结果，绑定 Source/Runtime/Content。
type EvidenceBundle struct {
	PageKey        string            `json:"page_key"`
	URL            string            `json:"url"`
	SourceCommit   string            `json:"source_commit"`
	RuntimeVersion string            `json:"runtime_version"`
	ContentDigest  string            `json:"content_digest"`
	Environment    Environment       `json:"environment"`
	Captures       []ViewportCapture `json:"captures"`
	Artifacts      []ArtifactRef     `json:"artifacts"`
	CreatedAt      time.Time         `json:"created_at"`
}

// Digest 返回证据包的规范化 SHA-256（不含 CreatedAt）。
func (b EvidenceBundle) Digest() string {
	clone := b
	clone.CreatedAt = time.Time{}
	raw, _ := json.Marshal(clone)
	return HashBytes(raw)
}

// HashBytes 返回十六进制 SHA-256。
func HashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ArtifactRef 是内容寻址的不可变证据引用。
type ArtifactRef struct {
	Kind   string `json:"kind"`
	Digest string `json:"digest"`
	Size   int    `json:"size"`
}

// ArtifactStore 保存内容寻址的不可变证据。
type ArtifactStore interface {
	Put(kind string, data []byte) (ArtifactRef, error)
	Get(digest string) ([]byte, error)
}

// MemoryStore 是进程内内容寻址证据存储。
type MemoryStore struct {
	items map[string][]byte
	kinds map[string]string
}

// NewMemoryStore 创建内存证据存储。
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{items: map[string][]byte{}, kinds: map[string]string{}}
}

// Put 写入不可变字节并返回摘要。相同内容重复写入幂等。
func (s *MemoryStore) Put(kind string, data []byte) (ArtifactRef, error) {
	if strings.TrimSpace(kind) == "" {
		return ArtifactRef{}, errors.New("browser: artifact kind is required")
	}
	digest := HashBytes(data)
	if existing, ok := s.items[digest]; ok && string(existing) != string(data) {
		return ArtifactRef{}, fmt.Errorf("browser: digest collision for %s", digest)
	}
	s.items[digest] = append([]byte(nil), data...)
	s.kinds[digest] = kind
	return ArtifactRef{Kind: kind, Digest: digest, Size: len(data)}, nil
}

// Get 读取内容寻址证据。
func (s *MemoryStore) Get(digest string) ([]byte, error) {
	value, ok := s.items[digest]
	if !ok {
		return nil, fmt.Errorf("browser: artifact %s not found", digest)
	}
	return append([]byte(nil), value...), nil
}
