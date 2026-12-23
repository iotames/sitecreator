package rendering

import (
	"fmt"
	"path/filepath"
	"strings"
)

// ExportContent 将 CMS 中的站点与页面内容原子写回站点实例目录，供静态预览和导出复用。
// 模板与静态资产保持不变，运行时清单会同步更新页面标题与路由表。
func ExportContent(siteDir string, site SiteContent, pages []PageContent) error {
	manifest, err := LoadManifest(siteDir)
	if err != nil {
		return err
	}
	site.ProjectKey = strings.TrimSpace(site.ProjectKey)
	if site.ProjectKey == "" {
		site.ProjectKey = manifest.ProjectKey
	}
	if site.SchemaVersion == "" {
		site.SchemaVersion = SchemaVersion
	}
	site = NormalizeSiteContent(site)
	normalizedPages := make([]PageContent, len(pages))
	routes := make([]RouteRecord, 0, len(pages))
	for index, page := range pages {
		page.Route = normalizeRoute(page.Route)
		if page.SchemaVersion == "" {
			page.SchemaVersion = SchemaVersion
		}
		normalizedPages[index] = page
		routes = append(routes, RouteRecord{Path: page.Route, Template: page.Template, Title: page.Title})
	}
	if manifest.ContentFiles == nil {
		manifest.ContentFiles = make(map[string]string)
	}
	manifest.ContentFiles["site"] = "content/site.json"
	manifest.ContentFiles["pages"] = "content/pages.json"
	manifest.GeneratedAt = site.GeneratedAt
	manifest.Name = site.Name
	manifest.Routes = routes
	outputs := map[string]any{
		filepath.Join(siteDir, "runtime-manifest.json"):                            manifest,
		filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["site"])):  site,
		filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["pages"])): normalizedPages,
	}
	if _, ok := manifest.ContentFiles["collections"]; ok {
		outputs[filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["collections"]))] = deriveCollections(normalizedPages)
	}
	if _, ok := manifest.ContentFiles["catalog_items"]; ok {
		outputs[filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["catalog_items"]))] = deriveCatalogItems(normalizedPages)
	}
	if _, ok := manifest.ContentFiles["articles"]; ok {
		outputs[filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["articles"]))] = deriveArticles(normalizedPages)
	}
	for path, value := range outputs {
		if err := writeJSON(path, value); err != nil {
			return fmt.Errorf("rendering: export %s: %w", path, err)
		}
	}
	return nil
}
