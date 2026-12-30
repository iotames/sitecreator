package rendering

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func p5Manifest() RuntimeManifest {
	return RuntimeManifest{
		SchemaVersion: "1", RuntimeVersion: "1.0.0", Channels: []string{"web", "api"},
		ComponentContracts:   []ComponentContractRef{{Key: "hero", Version: "1.0.0"}},
		TemplateCapabilities: []string{"html/template", "static-files"},
	}
}

func p5Registrations() []ExperienceRegistration {
	return []ExperienceRegistration{{
		ProjectKey: "jianye", ExperienceKey: "buyer-catalog",
		Bindings: []EnvironmentBinding{
			{Environment: EnvironmentPreview, Hosts: []string{"preview.jianye.test"}, Locales: []string{"en", "zh-CN"}, DefaultLocale: "en", PackSetDigest: "pack-1", RuntimeVersion: "1.0.0", ContentSnapshotPolicy: SnapshotPolicyWorkspace},
			{Environment: EnvironmentProduction, Hosts: []string{"www.jianye.test"}, Locales: []string{"en", "zh-CN"}, DefaultLocale: "en", PackSetDigest: "pack-1", RuntimeVersion: "1.0.0", ContentSnapshotPolicy: SnapshotPolicyImmutableRelease, ReleaseDigest: "sha256:abc", Immutable: true},
		},
		Routes: []RouteRecord{
			{Path: "/", Template: "home", Title: "Home", Channel: "web"},
			{Path: "/products/{slug}/", Template: "product", Title: "Product", Channel: "web"},
			{Path: "/api/search", Template: "api-search", Title: "Search API", Channel: "api"},
		},
	}}
}

func TestRouteResolverResolvesDeterministically(t *testing.T) {
	resolver, err := NewRouteResolver(p5Manifest(), p5Registrations())
	if err != nil {
		t.Fatalf("NewRouteResolver: %v", err)
	}
	resolved, err := resolver.Resolve(ResolveRequest{Host: "www.jianye.test", Path: "/products/linen-01/", Environment: EnvironmentProduction})
	if err != nil {
		t.Fatalf("resolve production: %v", err)
	}
	if resolved.Route != "/products/{slug}/" || resolved.Params["slug"] != "linen-01" || resolved.Template != "product" {
		t.Fatalf("unexpected resolution: %#v", resolved)
	}
	if !resolved.Immutable || resolved.ReleaseDigest != "sha256:abc" || resolved.Locale != "en" {
		t.Fatalf("production resolution must bind immutable release: %#v", resolved)
	}
	localized, err := resolver.Resolve(ResolveRequest{Host: "www.jianye.test", Path: "/zh-CN/products/linen-01/", Environment: EnvironmentProduction})
	if err != nil || localized.Locale != "zh-CN" || localized.Params["slug"] != "linen-01" {
		t.Fatalf("locale prefix resolution failed: %#v err=%v", localized, err)
	}
	preview, err := resolver.Resolve(ResolveRequest{Host: "preview.jianye.test", Path: "/", Environment: EnvironmentPreview})
	if err != nil || preview.Immutable {
		t.Fatalf("preview should resolve mutable workspace: %#v err=%v", preview, err)
	}
	if _, err := resolver.Resolve(ResolveRequest{Host: "unknown.test", Path: "/"}); !errors.Is(err, ErrRouteNotFound) {
		t.Fatalf("unknown host must fail, got %v", err)
	}
	if _, err := resolver.Resolve(ResolveRequest{Host: "www.jianye.test", Path: "/", Channel: "api"}); !errors.Is(err, ErrRouteNotFound) {
		t.Fatalf("channel mismatch must fail, got %v", err)
	}
	if _, err := resolver.Resolve(ResolveRequest{Host: "www.jianye.test", Path: "/", Locale: "fr"}); !errors.Is(err, ErrRouteNotFound) {
		t.Fatalf("unsupported locale must fail, got %v", err)
	}
	if _, err := resolver.Resolve(ResolveRequest{Host: "www.jianye.test", Path: "/api/search", Channel: "api"}); err != nil {
		t.Fatalf("api channel resolution failed: %v", err)
	}
}

func TestRouteResolverRejectsAmbiguityAndMutableProduction(t *testing.T) {
	manifest := p5Manifest()
	registrations := p5Registrations()
	registrations[0].Routes = append(registrations[0].Routes, RouteRecord{Path: "/products/{id}/", Template: "other", Channel: "web"})
	if _, err := NewRouteResolver(manifest, registrations); !errors.Is(err, ErrAmbiguousRoute) {
		t.Fatalf("ambiguous route patterns must be rejected at activation, got %v", err)
	}
	mutable := p5Registrations()
	mutable[0].Bindings[1].Immutable = false
	if _, err := NewRouteResolver(manifest, mutable); !errors.Is(err, ErrMutableProductionRead) {
		t.Fatalf("mutable production binding must be rejected, got %v", err)
	}
	wrongRuntime := p5Registrations()
	wrongRuntime[0].Bindings[0].RuntimeVersion = "2.0.0"
	if _, err := NewRouteResolver(manifest, wrongRuntime); !errors.Is(err, ErrRuntimeIncompatible) {
		t.Fatalf("runtime mismatch must be rejected, got %v", err)
	}
	if err := (RuntimeManifest{SchemaVersion: "2"}).Validate(); err == nil {
		t.Fatal("invalid manifest must fail validation")
	}
}

func TestRouteResolverSupportsWildcardHostBinding(t *testing.T) {
	manifest := p5Manifest()
	registrations := p5Registrations()
	for index := range registrations[0].Bindings {
		registrations[0].Bindings[index].Hosts = []string{"*"}
	}
	resolver, err := NewRouteResolver(manifest, registrations)
	if err != nil {
		t.Fatalf("NewRouteResolver wildcard host: %v", err)
	}
	resolved, err := resolver.Resolve(ResolveRequest{Host: "any.example.test", Path: "/", Environment: EnvironmentProduction})
	if err != nil {
		t.Fatalf("resolve wildcard host: %v", err)
	}
	if resolved.Route != "/" || !resolved.Immutable || resolved.ReleaseDigest != "sha256:abc" {
		t.Fatalf("unexpected wildcard resolution: %#v", resolved)
	}
	if _, err := resolver.Resolve(ResolveRequest{Host: "any.example.test", Path: "/missing", Environment: EnvironmentProduction}); !errors.Is(err, ErrRouteNotFound) {
		t.Fatalf("unknown route on wildcard host must fail, got %v", err)
	}
}

func TestWorkspaceAssetSourceRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "page.html"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	source, err := NewWorkspaceAssetSource(root)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := source.Read("page.html"); err != nil || string(data) != "hello" {
		t.Fatalf("read inside root: %q err=%v", data, err)
	}
	for _, candidate := range []string{"../secret.txt", outside, "/etc/passwd", ""} {
		if _, err := source.Read(candidate); err == nil {
			t.Errorf("path %q must be rejected", candidate)
		}
	}
	link := filepath.Join(root, "escape.html")
	if err := os.Symlink(outside, link); err == nil {
		if _, err := source.Read("escape.html"); !errors.Is(err, ErrAssetPathRejected) {
			t.Errorf("symlink escape must be rejected, got %v", err)
		}
	}
}

func TestTemplateEngineReloadsChangedWorkspaceWithoutRestart(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "card.html")
	if err := os.WriteFile(path, []byte(`<p>{{.Name}}</p>`), 0o644); err != nil {
		t.Fatal(err)
	}
	source, err := NewWorkspaceAssetSource(root)
	if err != nil {
		t.Fatal(err)
	}
	engine := NewTemplateEngine(source, nil)
	first, err := engine.Render("card", "card.html", map[string]string{"Name": "v1"})
	if err != nil || string(first) != "<p>v1</p>" {
		t.Fatalf("first render: %q err=%v", first, err)
	}
	versions := engine.WatchedVersions()
	if len(versions) != 1 || versions["card.html"] == "" {
		t.Fatalf("cache must track version: %#v", versions)
	}
	if err := os.WriteFile(path, []byte(`<article>{{.Name}}</article>`), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := engine.Render("card", "card.html", map[string]string{"Name": "v2"})
	if err != nil || string(second) != "<article>v2</article>" {
		t.Fatalf("render after save must show new output without restart: %q err=%v", second, err)
	}
	if engine.WatchedVersions()["card.html"] == versions["card.html"] {
		t.Fatal("template cache version must change after edit")
	}
	release := NewReleaseAssetSource(map[string][]byte{"card.html": []byte(`<b>fixed</b>`)})
	releaseEngine := NewTemplateEngine(release, nil)
	if _, err := releaseEngine.Render("card", "card.html", nil); err != nil {
		t.Fatal(err)
	}
	if err := releaseEngine.Watch(context.Background(), time.Millisecond); err == nil {
		t.Fatal("immutable release source must not be watched")
	}
	if _, err := NewTemplateEngine(source, nil).Render("bad", "missing.html", nil); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing template must report not exist, got %v", err)
	}
}

func p5Components(t *testing.T) *ComponentRegistry {
	t.Helper()
	registry := NewComponentRegistry()
	if err := registry.RegisterComponent(ComponentManifest{
		Key: "heading", Version: "1.0.0", Description: "Section heading",
		PropertySchema: json.RawMessage(`{"type":"object","required":["text"],"properties":{"text":{"type":"string"},"level":{"type":"integer","enum":[1,2,3]}},"additionalProperties":false}`),
		Accessibility:  ComponentAccessibility{Name: "Heading", Role: "heading", Focus: "none"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterComponent(ComponentManifest{
		Key: "hero", Version: "1.2.0", Description: "Hero section",
		Slots:          []ComponentSlot{{Name: "body", AllowedComponents: []string{"heading"}}},
		PropertySchema: json.RawMessage(`{"type":"object","properties":{"theme":{"type":"string"}}}`),
		Accessibility:  ComponentAccessibility{Name: "Hero", Role: "region", Keyboard: []string{"Tab to CTA"}, Focus: "first interactive element"},
		Responsive:     []ResponsiveBehavior{{Breakpoint: "md", Behavior: "stack columns"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterComponent(ComponentManifest{
		Key: "footer", Version: "1.0.0", Description: "Footer",
		Accessibility: ComponentAccessibility{Name: "Footer", Role: "contentinfo"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterSection(SectionSchema{Key: "page-section", AllowedComponents: []string{"hero", "heading", "footer"}, MaxDepth: 3}); err != nil {
		t.Fatal(err)
	}
	return registry
}

func TestComponentRegistryValidatesComposition(t *testing.T) {
	registry := p5Components(t)
	composition := PageComposition{PageKey: "home", Sections: []SectionNode{{
		Key: "page-section", ComponentKey: "hero", ComponentVersion: "1", Props: json.RawMessage(`{"theme":"dark"}`),
		Slots: map[string][]SectionNode{"body": {{Key: "page-section", ComponentKey: "heading", ComponentVersion: "1.0.0", Props: json.RawMessage(`{"text":"Hello","level":1}`)}}},
	}}}
	if err := registry.ValidateComposition(composition); err != nil {
		t.Fatalf("valid composition rejected: %v", err)
	}
	renderer := NewFixtureRenderer(registry)
	first, err := renderer.Render(composition)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := renderer.Render(composition)
	if first != second || !strings.Contains(first, `data-component="hero@1"`) || !strings.Contains(first, `data-slot="body"`) {
		t.Fatalf("fixture renderer is not deterministic: %q", first)
	}
	unknown := PageComposition{PageKey: "home", Sections: []SectionNode{{Key: "page-section", ComponentKey: "unknown", ComponentVersion: "1"}}}
	if err := registry.ValidateComposition(unknown); !errors.Is(err, ErrComponentNotAllowed) && !errors.Is(err, ErrComponentNotFound) {
		t.Fatalf("unknown component must be rejected, got %v", err)
	}
	incompatible := PageComposition{PageKey: "home", Sections: []SectionNode{{Key: "page-section", ComponentKey: "hero", ComponentVersion: "2", Props: json.RawMessage(`{}`)}}}
	if err := registry.ValidateComposition(incompatible); !errors.Is(err, ErrComponentNotFound) {
		t.Fatalf("incompatible version must be rejected, got %v", err)
	}
	badProps := PageComposition{PageKey: "home", Sections: []SectionNode{{Key: "page-section", ComponentKey: "heading", ComponentVersion: "1", Props: json.RawMessage(`{"text":"Hi","extra":1}`)}}}
	if err := registry.ValidateComposition(badProps); !errors.Is(err, ErrCompositionInvalid) {
		t.Fatalf("invalid props must be rejected, got %v", err)
	}
	badSlot := PageComposition{PageKey: "home", Sections: []SectionNode{{
		Key: "page-section", ComponentKey: "hero", ComponentVersion: "1", Props: json.RawMessage(`{}`),
		Slots: map[string][]SectionNode{"body": {{Key: "page-section", ComponentKey: "footer", ComponentVersion: "1"}}},
	}}}
	if err := registry.ValidateComposition(badSlot); !errors.Is(err, ErrComponentNotAllowed) {
		t.Fatalf("component not allowed in slot must be rejected, got %v", err)
	}
	a11y, err := registry.AccessibilityContract("hero", "1")
	if err != nil || a11y.Role != "region" || len(a11y.Keyboard) == 0 {
		t.Fatalf("accessibility contract missing: %#v err=%v", a11y, err)
	}
	if got := registry.ComponentKeys(); len(got) != 3 || got[0] != "footer" {
		t.Fatalf("component keys must be deterministic: %#v", got)
	}
}

func TestSharedRendererSEOAndSitemap(t *testing.T) {
	site := NormalizeSiteContent(SiteContent{Name: "Jianye", Language: "en", DefaultLocale: "en", Locales: DefaultLocaleConfigs(), AssetSlots: map[string]string{"brand:logo": "/static/logo.png"}})
	page := PageContent{Route: "/products/", Template: "page", Title: "Fabrics", Description: "Fabric catalog"}
	meta := BuildSEOMetadata(site, page, "en", "https://www.jianye.test")
	if meta.CanonicalURL != "https://www.jianye.test"+RouteForLocale("/products/", "en", "en") || meta.StructuredData == nil {
		t.Fatalf("unexpected seo metadata: %#v", meta)
	}
	tags := meta.HeadTags()
	for _, needle := range []string{`rel="canonical"`, `property="og:title"`, `application/ld+json`, `"@type":"WebPage"`, `name="description"`} {
		if !strings.Contains(tags, needle) {
			t.Errorf("head tags missing %q: %s", needle, tags)
		}
	}
	empty := BuildSEOMetadata(site, PageContent{Route: "/blank/", Template: "page"}, "en", "https://www.jianye.test")
	if strings.Contains(empty.HeadTags(), "application/ld+json") || strings.Contains(empty.HeadTags(), `name="description"`) {
		t.Fatalf("missing data must not produce fabricated structured data: %s", empty.HeadTags())
	}
	document := "<!doctype html><html><head><title>x</title></head><body></body></html>"
	injected := InjectSEOHead(document, meta)
	if !strings.Contains(injected, `rel="canonical"`) || strings.Index(injected, "canonical") > strings.Index(injected, "</head>") {
		t.Fatalf("SEO tags must be injected before </head>: %s", injected)
	}
	if InjectSEOHead(injected, meta) != injected {
		t.Fatal("SEO injection must be idempotent when canonical already exists")
	}
	sitemap := SitemapXML("https://www.jianye.test", []RouteRecord{{Path: "/", Template: "home"}, {Path: "/products/", Template: "page"}}, []LocaleConfig{{Code: "en"}, {Code: "zh-CN"}}, "en")
	if !strings.Contains(sitemap, "hreflang=\"zh-CN\"") || !strings.Contains(sitemap, "https://www.jianye.test"+RouteForLocale("/products/", "zh-CN", "en")) {
		t.Fatalf("sitemap must include localized alternates: %s", sitemap)
	}
	if !strings.Contains(RobotsTxt("https://www.jianye.test/"), "Sitemap: https://www.jianye.test/sitemap.xml") {
		t.Fatal("robots.txt must point to sitemap")
	}
}
