package cms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"

	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

// siteRuntime 是公开站点与预览共用的解析与渲染单元。
// 生产环境的 siteRuntime 来自不可变 Release 快照，开发态来自工作区内容。
type siteRuntime struct {
	renderer      *rendering.Renderer
	resolver      *rendering.RouteResolver
	environment   string
	releaseDigest string
	defaultLocale string
	staticRoot    string
}

// workspaceRuntime 从 CMS 当前工作区内容构建动态运行时；内容或模板变化时按签名重建。
func (m *Module) workspaceRuntime(ctx context.Context, projectKey string) (*siteRuntime, error) {
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	site.Document = m.applyLocalePolicy(site.Document)
	pages, err := m.store.AllPages(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	m.annotateCollections(ctx, projectKey, pages)
	summaries, err := m.store.ListPages(ctx, projectKey)
	if err != nil {
		return nil, err
	}
	signature, err := m.rendererSignature(projectKey, site.Version, summaries)
	if err != nil {
		return nil, err
	}
	m.renderMu.RLock()
	if m.workspaceRuntimeCache != nil && m.renderSignature == signature {
		runtime := m.workspaceRuntimeCache
		m.renderMu.RUnlock()
		return runtime, nil
	}
	m.renderMu.RUnlock()

	renderer, err := rendering.LoadWithComponents(m.siteDirValue(), site.Document, pages, m.components)
	if err != nil {
		return nil, err
	}
	resolver, err := m.buildRouteResolver(projectKey, site.Document, pages, rendering.EnvironmentPreview, "")
	if err != nil {
		return nil, err
	}
	runtime := &siteRuntime{
		renderer:      renderer,
		resolver:      resolver,
		environment:   rendering.EnvironmentPreview,
		defaultLocale: normalizedDefaultLocale(site.Document),
		staticRoot:    filepath.Join(m.siteDirValue(), "static"),
	}
	m.renderMu.Lock()
	m.workspaceRuntimeCache = runtime
	m.renderSignature = signature
	m.renderMu.Unlock()
	return runtime, nil
}

// publicRuntime 返回公开站点运行时：存在已发布 Release 时使用不可变快照，否则开发态直出工作区。
func (m *Module) publicRuntime(ctx context.Context) (*siteRuntime, error) {
	projectKey := m.siteKeyValue()
	if !m.releaseApprovalEnabled() {
		return m.workspaceRuntime(ctx, projectKey)
	}
	release, err := m.store.ActiveRelease(ctx, projectKey)
	if err == nil {
		return m.releaseRuntime(projectKey, release)
	}
	if errors.Is(err, cmsstore.ErrNotFound) {
		return m.workspaceRuntime(ctx, projectKey)
	}
	return nil, err
}

// releaseRuntime 从不可变 Release 快照构建运行时，并缓存到进程内。
func (m *Module) releaseRuntime(projectKey string, release cmsstore.ReleaseRecord) (*siteRuntime, error) {
	cacheKey := release.Digest + "|" + m.localePolicySignature()
	m.releaseMu.RLock()
	cached := m.releaseRuntimes[cacheKey]
	m.releaseMu.RUnlock()
	if cached != nil {
		return cached, nil
	}
	dir, err := m.releaseSnapshotDir(release.Digest)
	if err != nil {
		return nil, err
	}
	site, pages, err := rendering.LoadContent(dir)
	if err != nil {
		return nil, fmt.Errorf("cms: 加载 Release 快照 %s: %w", release.Digest, err)
	}
	site = m.applyLocalePolicy(site)
	renderer, err := rendering.LoadWithComponents(dir, site, pages, m.components)
	if err != nil {
		return nil, fmt.Errorf("cms: 编译 Release 快照 %s: %w", release.Digest, err)
	}
	resolver, err := m.buildRouteResolver(projectKey, site, pages, rendering.EnvironmentProduction, "sha256:"+release.Digest)
	if err != nil {
		return nil, err
	}
	runtime := &siteRuntime{
		renderer:      renderer,
		resolver:      resolver,
		environment:   rendering.EnvironmentProduction,
		releaseDigest: "sha256:" + release.Digest,
		defaultLocale: normalizedDefaultLocale(site),
		staticRoot:    filepath.Join(dir, "static"),
	}
	m.releaseMu.Lock()
	if m.releaseRuntimes == nil {
		m.releaseRuntimes = make(map[string]*siteRuntime)
	}
	m.releaseRuntimes[cacheKey] = runtime
	m.releaseMu.Unlock()
	return runtime, nil
}

// buildRouteResolver 用页面路由、组件契约与站点语言配置构建确定性 RouteResolver。
// production 环境必须绑定不可变 Release 摘要；preview/工作区绑定允许动态内容。
func (m *Module) buildRouteResolver(projectKey string, site rendering.SiteContent, pages []rendering.PageContent, environment, releaseDigest string) (*rendering.RouteResolver, error) {
	site = rendering.NormalizeSiteContent(site)
	contracts, packDigest := m.componentContractSummary()
	runtimeManifest := rendering.RuntimeManifest{
		SchemaVersion:        "1",
		RuntimeVersion:       rendering.RuntimeVersion,
		Channels:             []string{"web"},
		ComponentContracts:   contracts,
		TemplateCapabilities: []string{"html/template", "mirror-templates", "static-files"},
	}
	routes := make([]rendering.RouteRecord, 0, len(pages))
	for _, page := range pages {
		route := rendering.NormalizeRoute(page.Route)
		if route == "" {
			continue
		}
		routes = append(routes, rendering.RouteRecord{
			Path: route, Template: page.Template, Title: page.Title, Channel: "web",
		})
	}
	locales := make([]string, 0, 8)
	seen := make(map[string]bool, 8)
	for _, locale := range rendering.EnabledLocales(site) {
		code := rendering.NormalizeLocaleCode(locale.Code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		locales = append(locales, code)
		if prefix := rendering.LocalePathPrefix(code); prefix != "" && !seen[prefix] {
			seen[prefix] = true
			locales = append(locales, prefix)
		}
	}
	defaultLocale := normalizedDefaultLocale(site)
	binding := rendering.EnvironmentBinding{
		Environment:           environment,
		Hosts:                 []string{"*"},
		Locales:               locales,
		DefaultLocale:         defaultLocale,
		PackSetDigest:         packDigest,
		RuntimeVersion:        rendering.RuntimeVersion,
		ContentSnapshotPolicy: rendering.SnapshotPolicyWorkspace,
	}
	if environment == rendering.EnvironmentProduction {
		binding.ContentSnapshotPolicy = rendering.SnapshotPolicyImmutableRelease
		binding.ReleaseDigest = releaseDigest
		binding.Immutable = true
	}
	registration := rendering.ExperienceRegistration{
		ProjectKey:    projectKey,
		ExperienceKey: projectKey,
		Bindings:      []rendering.EnvironmentBinding{binding},
		Routes:        routes,
	}
	return rendering.NewRouteResolver(runtimeManifest, []rendering.ExperienceRegistration{registration})
}

// componentContractSummary 返回确定性排序的组件契约与摘要，用于绑定 Release 的组件版本。
func (m *Module) componentContractSummary() ([]rendering.ComponentContractRef, string) {
	catalog := m.components.Catalog()
	contracts := make([]rendering.ComponentContractRef, 0, len(catalog.Components))
	for _, item := range catalog.Components {
		contracts = append(contracts, rendering.ComponentContractRef{Key: item.Key, Version: item.Version})
	}
	sort.Slice(contracts, func(i, j int) bool {
		if contracts[i].Key != contracts[j].Key {
			return contracts[i].Key < contracts[j].Key
		}
		return contracts[i].Version < contracts[j].Version
	})
	raw, _ := json.Marshal(struct {
		Components []rendering.ComponentContractRef `json:"components"`
	}{Components: contracts})
	sum := sha256.Sum256(raw)
	return contracts, "sha256:" + hex.EncodeToString(sum[:])
}

func normalizedDefaultLocale(site rendering.SiteContent) string {
	locale := rendering.NormalizeLocaleCode(site.DefaultLocale)
	if locale == "" {
		locale = rendering.NormalizeLocaleCode(site.Language)
	}
	if !rendering.SupportedLocale(locale) {
		return rendering.LocaleEnglish
	}
	return locale
}
