// Package capture 采集参考网站的前端页面与静态资源，输出可交给智能体分析的资产清单。
// 它只负责网页抓取、资源解析与落盘；站点结构分析、Blueprint 与站点重建由上层负责。
package capture

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Options 控制一次参考站点前端采集。
type Options struct {
	StartURL      string
	OutputDir     string
	AllowedHosts  []string
	MaxPages      int
	MaxDepth      int
	MaxAssets     int
	Timeout       time.Duration
	MaxPageBytes  int64
	MaxAssetBytes int64
	MaxTotalBytes int64
	UserAgent     string
	// Render 为 true 时使用无头 Chromium/Edge 渲染页面并通过 CDP 获取页面与资源。
	Render bool
	// BrowserExecutable 指定浏览器路径；为空时自动查找 Edge/Chrome。
	BrowserExecutable string
	// Proxy 指定出网代理（如 http://127.0.0.1:7897）；为空时直连。
	Proxy string
}

func (o *Options) normalize() error {
	o.StartURL = strings.TrimSpace(o.StartURL)
	o.OutputDir = strings.TrimSpace(o.OutputDir)
	if o.OutputDir == "" {
		return fmt.Errorf("capture: output directory is required")
	}
	parsed, err := url.Parse(o.StartURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("capture: start URL must be an absolute http(s) URL")
	}
	if parsed.User != nil {
		return fmt.Errorf("capture: start URL must not contain credentials")
	}
	if o.MaxPages <= 0 {
		o.MaxPages = 30
	}
	if o.MaxDepth == 0 {
		o.MaxDepth = 2
	}
	if o.MaxAssets <= 0 {
		o.MaxAssets = 500
	}
	if o.Timeout <= 0 {
		o.Timeout = 20 * time.Second
	}
	if o.MaxPageBytes <= 0 {
		o.MaxPageBytes = 8 << 20
	}
	if o.MaxAssetBytes <= 0 {
		o.MaxAssetBytes = 32 << 20
	}
	if o.MaxTotalBytes <= 0 {
		o.MaxTotalBytes = 512 << 20
	}
	if strings.TrimSpace(o.UserAgent) == "" {
		o.UserAgent = "SiteCreator-Capture/0.1"
	}
	o.Proxy = strings.TrimSpace(o.Proxy)
	if o.Proxy != "" {
		proxyURL, err := url.Parse(o.Proxy)
		if err != nil || proxyURL.Host == "" {
			return fmt.Errorf("capture: proxy must be an absolute URL such as http://127.0.0.1:7897")
		}
		switch strings.ToLower(proxyURL.Scheme) {
		case "http", "https", "socks5", "socks5h":
		default:
			return fmt.Errorf("capture: unsupported proxy scheme %q", proxyURL.Scheme)
		}
	}
	if len(o.AllowedHosts) == 0 {
		host := strings.ToLower(parsed.Hostname())
		o.AllowedHosts = []string{host, alternateHost(host)}
	}
	return nil
}

func alternateHost(host string) string {
	if strings.HasPrefix(host, "www.") {
		return strings.TrimPrefix(host, "www.")
	}
	return "www." + host
}

// Limits 记录本次采集使用的上限，写入清单便于复现。
type Limits struct {
	MaxPages      int   `json:"max_pages"`
	MaxDepth      int   `json:"max_depth"`
	MaxAssets     int   `json:"max_assets"`
	MaxPageBytes  int64 `json:"max_page_bytes"`
	MaxAssetBytes int64 `json:"max_asset_bytes"`
	MaxTotalBytes int64 `json:"max_total_bytes"`
	TimeoutMillis int64 `json:"timeout_ms"`
}

func limitsFrom(o Options) Limits {
	return Limits{
		MaxPages: o.MaxPages, MaxDepth: o.MaxDepth, MaxAssets: o.MaxAssets,
		MaxPageBytes: o.MaxPageBytes, MaxAssetBytes: o.MaxAssetBytes, MaxTotalBytes: o.MaxTotalBytes,
		TimeoutMillis: o.Timeout.Milliseconds(),
	}
}

// ResourceRef 是页面中引用的一项前端资源。
type ResourceRef struct {
	URL    string `json:"url"`
	Kind   string `json:"kind"`
	Source string `json:"source,omitempty"`
}

// Page 是一个已下载的参考页面快照及其资源引用。
type Page struct {
	URL         string        `json:"url"`
	FinalURL    string        `json:"final_url"`
	Depth       int           `json:"depth"`
	StatusCode  int           `json:"status_code"`
	ContentType string        `json:"content_type"`
	Title       string        `json:"title,omitempty"`
	LocalPath   string        `json:"local_path"`
	SHA256      string        `json:"sha256"`
	Size        int64         `json:"size"`
	Resources   []ResourceRef `json:"resources,omitempty"`
}

// Asset 是一个已尝试下载的前端静态资源（CSS、JS、图片、字体等）。
type Asset struct {
	URL         string   `json:"url"`
	Kind        string   `json:"kind"`
	StatusCode  int      `json:"status_code,omitempty"`
	ContentType string   `json:"content_type,omitempty"`
	LocalPath   string   `json:"local_path,omitempty"`
	SHA256      string   `json:"sha256,omitempty"`
	Size        int64    `json:"size,omitempty"`
	Referrers   []string `json:"referrers,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// Skipped 记录未进入采集队列的链接及原因。
type Skipped struct {
	URL    string `json:"url"`
	Reason string `json:"reason"`
}

type Stats struct {
	PageCount       int   `json:"page_count"`
	AssetCount      int   `json:"asset_count"`
	AssetErrorCount int   `json:"asset_error_count"`
	SkippedCount    int   `json:"skipped_count"`
	TotalBytes      int64 `json:"total_bytes"`
}

// Manifest 是一次采集的完整结果索引，保存于输出目录的 manifest.json。
type Manifest struct {
	GeneratedAt  time.Time `json:"generated_at"`
	StartURL     string    `json:"start_url"`
	Mode         string    `json:"mode"`
	AllowedHosts []string  `json:"allowed_hosts"`
	Limits       Limits    `json:"limits"`
	Pages        []Page    `json:"pages"`
	Assets       []Asset   `json:"assets"`
	Skipped      []Skipped `json:"skipped,omitempty"`
	Stats        Stats     `json:"stats"`
}
