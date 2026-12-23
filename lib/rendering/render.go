package rendering

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/iotames/sitecreator/lib/analysis"
)

var ErrRouteNotFound = errors.New("rendering: route not found")

// Renderer 使用同一套 Go 模板和 JSON 内容渲染所有页面。
type Renderer struct {
	manifest  Manifest
	site      SiteContent
	pages     []PageContent
	templates *template.Template
}

type renderData struct {
	Site SiteContent
	Page PageContent
}

// Load 从站点实例目录加载运行时清单、内容与模板。
func Load(siteDir string) (*Renderer, error) {
	manifest, err := loadJSON[Manifest](filepath.Join(siteDir, "runtime-manifest.json"))
	if err != nil {
		return nil, err
	}
	site, err := loadJSON[SiteContent](filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["site"])))
	if err != nil {
		return nil, err
	}
	pages, err := loadJSON[[]PageContent](filepath.Join(siteDir, filepath.FromSlash(manifest.ContentFiles["pages"])))
	if err != nil {
		return nil, err
	}
	funcs := template.FuncMap{
		"siteLang": func(site SiteContent) string {
			if strings.TrimSpace(site.Language) != "" {
				return site.Language
			}
			return "en"
		},
		"isExternal": func(raw string) bool {
			parsed, err := url.Parse(strings.TrimSpace(raw))
			return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
		},
		"inputType": func(fieldType string) string {
			switch strings.ToLower(strings.TrimSpace(fieldType)) {
			case "email", "tel", "url", "number", "date", "checkbox", "radio", "password", "search", "time":
				return strings.ToLower(fieldType)
			default:
				return "text"
			}
		},
		"formContext": func(section analysis.Section) map[string]any {
			fields := []analysis.FormField(nil)
			if section.Form != nil {
				fields = section.Form.Fields
			}
			return map[string]any{"Key": section.Key, "Method": "POST", "Fields": fields}
		},
	}
	root := template.New("site").Funcs(funcs)
	for _, relative := range manifest.Partials {
		body, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(relative)))
		if err != nil {
			return nil, fmt.Errorf("rendering: read partial %s: %w", relative, err)
		}
		if _, err := root.Parse(string(body)); err != nil {
			return nil, fmt.Errorf("rendering: parse partial %s: %w", relative, err)
		}
	}
	for name, relative := range manifest.Templates {
		body, err := os.ReadFile(filepath.Join(siteDir, filepath.FromSlash(relative)))
		if err != nil {
			return nil, fmt.Errorf("rendering: read template %s: %w", relative, err)
		}
		if _, err := root.New(name).Parse(string(body)); err != nil {
			return nil, fmt.Errorf("rendering: parse template %s: %w", relative, err)
		}
	}
	return &Renderer{manifest: manifest, site: site, pages: pages, templates: root}, nil
}

// RenderRoute 渲染指定路由到 w。
func (r *Renderer) RenderRoute(w io.Writer, route string) error {
	route = normalizeRoute(route)
	for _, page := range r.pages {
		if normalizeRoute(page.Route) != route {
			continue
		}
		var buffer bytes.Buffer
		if err := r.templates.ExecuteTemplate(&buffer, page.Template, renderData{Site: r.site, Page: page}); err != nil {
			return fmt.Errorf("rendering: execute route %s: %w", route, err)
		}
		_, err := w.Write(buffer.Bytes())
		return err
	}
	return fmt.Errorf("%w: %s", ErrRouteNotFound, route)
}

// Routes 返回实例中的全部路由。
func (r *Renderer) Routes() []RouteRecord {
	return append([]RouteRecord(nil), r.manifest.Routes...)
}

// RenderStatic 将站点全部路由渲染为静态 HTML，并复制静态资源到输出目录。
func RenderStatic(ctx context.Context, siteDir, outDir string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	renderer, err := Load(siteDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("rendering: create static output: %w", err)
	}
	if err := copyDirectory(filepath.Join(siteDir, "static"), filepath.Join(outDir, "static")); err != nil {
		return fmt.Errorf("rendering: copy static assets: %w", err)
	}
	for _, page := range renderer.pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		targetRel := "index.html"
		if route := normalizeRoute(page.Route); route != "/" {
			targetRel = filepath.ToSlash(filepath.Join(strings.TrimPrefix(route, "/"), "index.html"))
		}
		target, err := safePath(outDir, targetRel)
		if err != nil {
			return fmt.Errorf("rendering: output route %s: %w", page.Route, err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		file, err := os.Create(target)
		if err != nil {
			return err
		}
		renderErr := renderer.RenderRoute(file, page.Route)
		closeErr := file.Close()
		if renderErr != nil {
			return renderErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func copyDirectory(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", source)
	}
	return filepath.WalkDir(source, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, current)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		input, err := os.Open(current)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			_ = input.Close()
			return err
		}
		output, err := os.Create(target)
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		inputCloseErr := input.Close()
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if inputCloseErr != nil {
			return inputCloseErr
		}
		return closeErr
	})
}

func loadJSON[T any](path string) (T, error) {
	var value T
	data, err := os.ReadFile(path)
	if err != nil {
		return value, fmt.Errorf("rendering: read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return value, fmt.Errorf("rendering: decode %s: %w", path, err)
	}
	return value, nil
}
