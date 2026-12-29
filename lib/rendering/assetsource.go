package rendering

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrAssetPathRejected 表示资源路径越界或试图逃逸批准根目录。
var ErrAssetPathRejected = errors.New("rendering: asset path rejected")

// AssetSource 是模板/静态资源的来源抽象：Workspace 与不可变 Release 两种实现。
type AssetSource interface {
	Read(relative string) ([]byte, error)
	Version(relative string) (string, error)
	Immutable() bool
}

// ReleaseAssetSource 是不可变 Release 快照（内存中的文件集合），不监听工作区。
type ReleaseAssetSource struct {
	files   map[string][]byte
	digests map[string]string
}

// NewReleaseAssetSource 把文件集合冻结为不可变快照。
func NewReleaseAssetSource(files map[string][]byte) *ReleaseAssetSource {
	copied := make(map[string][]byte, len(files))
	digests := make(map[string]string, len(files))
	for name, data := range files {
		key := normalizeAssetKey(name)
		content := append([]byte(nil), data...)
		copied[key] = content
		sum := sha256.Sum256(content)
		digests[key] = hex.EncodeToString(sum[:])
	}
	return &ReleaseAssetSource{files: copied, digests: digests}
}

// Read 返回不可变快照中的文件内容。
func (s *ReleaseAssetSource) Read(relative string) ([]byte, error) {
	key := normalizeAssetKey(relative)
	data, ok := s.files[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", fs.ErrNotExist, relative)
	}
	return append([]byte(nil), data...), nil
}

// Version 返回内容摘要（不可变）。
func (s *ReleaseAssetSource) Version(relative string) (string, error) {
	key := normalizeAssetKey(relative)
	digest, ok := s.digests[key]
	if !ok {
		return "", fmt.Errorf("%w: %s", fs.ErrNotExist, relative)
	}
	return digest, nil
}

// Immutable 恒为 true。
func (s *ReleaseAssetSource) Immutable() bool { return true }

// WorkspaceAssetSource 是受控根目录下的开发工作区来源。
type WorkspaceAssetSource struct {
	root string
}

// NewWorkspaceAssetSource 解析并固定批准根目录（跟随根目录自身符号链接）。
func NewWorkspaceAssetSource(root string) (*WorkspaceAssetSource, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	return &WorkspaceAssetSource{root: resolved}, nil
}

// Root 返回解析后的批准根目录。
func (s *WorkspaceAssetSource) Root() string { return s.root }

func normalizeAssetKey(relative string) string {
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(relative)))
}

// resolve 限定在批准根目录内：拒绝绝对路径、..、以及 Symlink 逃逸。
func (s *WorkspaceAssetSource) resolve(relative string) (string, error) {
	if strings.TrimSpace(relative) == "" {
		return "", fmt.Errorf("%w: empty path", ErrAssetPathRejected)
	}
	if filepath.IsAbs(relative) || strings.HasPrefix(relative, "/") || strings.HasPrefix(relative, `\`) {
		return "", fmt.Errorf("%w: absolute path %q", ErrAssetPathRejected, relative)
	}
	cleaned := filepath.Clean(filepath.FromSlash(relative))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: parent traversal %q", ErrAssetPathRejected, relative)
	}
	candidate := filepath.Join(s.root, cleaned)
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("%w: %s", fs.ErrNotExist, relative)
	}
	relToRoot, err := filepath.Rel(s.root, resolved)
	if err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: symlink escape %q", ErrAssetPathRejected, relative)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("%w: %q is a directory", ErrAssetPathRejected, relative)
	}
	return resolved, nil
}

// Read 读取批准根目录内的文件。
func (s *WorkspaceAssetSource) Read(relative string) ([]byte, error) {
	resolved, err := s.resolve(relative)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(resolved)
}

// Version 返回文件内容摘要，用于缓存失效判定。
func (s *WorkspaceAssetSource) Version(relative string) (string, error) {
	data, err := s.Read(relative)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// Immutable 为 false：工作区可变。
func (s *WorkspaceAssetSource) Immutable() bool { return false }

// AllowedTemplateFuncs 是 html/template 的白名单函数集合；不在白名单内的函数被忽略。
var AllowedTemplateFuncs = map[string]bool{
	"add": true, "sub": true, "tr": true, "upper": true, "lower": true, "trim": true, "default": true,
}

// FilterTemplateFuncs 只保留白名单内的模板函数。
func FilterTemplateFuncs(funcs template.FuncMap) template.FuncMap {
	filtered := template.FuncMap{}
	for name, fn := range funcs {
		if AllowedTemplateFuncs[name] {
			filtered[name] = fn
		}
	}
	return filtered
}

// DefaultTemplateFuncs 返回安全的最小函数集合。
func DefaultTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"add":   func(left, right int) int { return left + right },
		"sub":   func(left, right int) int { return left - right },
		"upper": strings.ToUpper,
		"lower": strings.ToLower,
		"trim":  strings.TrimSpace,
		"default": func(fallback, value string) string {
			if value == "" {
				return fallback
			}
			return value
		},
	}
}

type templateCacheEntry struct {
	version string
	tpl     *template.Template
}

// TemplateEngine 缓存已解析模板，并仅失效版本变化的条目。
type TemplateEngine struct {
	mu     sync.Mutex
	source AssetSource
	funcs  template.FuncMap
	cache  map[string]templateCacheEntry
}

// NewTemplateEngine 创建模板引擎；funcs 会按白名单过滤。
func NewTemplateEngine(source AssetSource, funcs template.FuncMap) *TemplateEngine {
	merged := DefaultTemplateFuncs()
	for name, fn := range FilterTemplateFuncs(funcs) {
		merged[name] = fn
	}
	return &TemplateEngine{source: source, funcs: merged, cache: make(map[string]templateCacheEntry)}
}

// Render 用缓存模板渲染命名模板；源版本变化时自动重新解析该模板。
func (e *TemplateEngine) Render(name, relative string, data any) ([]byte, error) {
	version, err := e.source.Version(relative)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	entry, ok := e.cache[relative]
	e.mu.Unlock()
	if !ok || entry.version != version {
		body, err := e.source.Read(relative)
		if err != nil {
			return nil, err
		}
		parsed, err := template.New(name).Funcs(e.funcs).Option("missingkey=error").Parse(string(body))
		if err != nil {
			return nil, fmt.Errorf("rendering: parse template %s: %w", relative, err)
		}
		e.mu.Lock()
		e.cache[relative] = templateCacheEntry{version: version, tpl: parsed}
		e.mu.Unlock()
		entry = templateCacheEntry{version: version, tpl: parsed}
	}
	var out strings.Builder
	if err := entry.tpl.Execute(&out, data); err != nil {
		return nil, fmt.Errorf("rendering: execute template %s: %w", relative, err)
	}
	return []byte(out.String()), nil
}

// Invalidate 显式失效单个模板缓存。
func (e *TemplateEngine) Invalidate(relative string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.cache, relative)
}

// InvalidateAll 清空全部模板缓存。
func (e *TemplateEngine) InvalidateAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cache = make(map[string]templateCacheEntry)
}

// WatchedVersions 返回当前缓存的相对路径→版本快照（测试与诊断用）。
func (e *TemplateEngine) WatchedVersions() map[string]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make(map[string]string, len(e.cache))
	for name, entry := range e.cache {
		out[name] = entry.version
	}
	return out
}

// Watch 轮询工作区版本变化并失效受影响模板；不可变 Release 来源拒绝监听。
func (e *TemplateEngine) Watch(ctx context.Context, interval time.Duration) error {
	if e.source.Immutable() {
		return fmt.Errorf("%w: immutable release source cannot be watched", ErrInvalidRuntimeManifest)
	}
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			e.mu.Lock()
			names := make([]string, 0, len(e.cache))
			for name := range e.cache {
				names = append(names, name)
			}
			e.mu.Unlock()
			for _, name := range names {
				version, err := e.source.Version(name)
				if err != nil {
					e.Invalidate(name)
					continue
				}
				e.mu.Lock()
				if entry, ok := e.cache[name]; ok && entry.version != version {
					delete(e.cache, name)
				}
				e.mu.Unlock()
			}
		}
	}
}

// ContentTypeFor 返回受控资源的 Content-Type 与缓存策略。
func ContentTypeFor(relative string) (contentType, cacheControl string) {
	switch strings.ToLower(filepath.Ext(relative)) {
	case ".css":
		return "text/css; charset=utf-8", "no-cache"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8", "no-cache"
	case ".json":
		return "application/json; charset=utf-8", "no-cache"
	case ".html":
		return "text/html; charset=utf-8", "no-cache"
	case ".svg":
		return "image/svg+xml", "public, max-age=3600"
	case ".png":
		return "image/png", "public, max-age=3600"
	case ".jpg", ".jpeg":
		return "image/jpeg", "public, max-age=3600"
	case ".webp":
		return "image/webp", "public, max-age=3600"
	default:
		return "application/octet-stream", "no-cache"
	}
}
