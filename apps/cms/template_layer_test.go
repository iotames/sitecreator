package cms

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/iotames/sitecreator/lib/rendering"
)

func TestThumbnailForTemplateSkipsBrandSvgAndAppliesBinding(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "templates", "mirror", "product.html")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `<html><body><img alt="Jianye Logo" src="/static/source/logo.jpg"><img src="/static/source/icon.svg"><img src="/static/source/product.jpg"><img src="/static/source/second.jpg"></body></html>`
	if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := rendering.Manifest{MirrorTemplates: map[string]string{"mirror-product": "templates/mirror/product.html"}}
	bindings := map[string]string{"/static/source/product.jpg": "/static/uploads/replaced.png"}
	got := thumbnailForTemplate(root, manifest, "mirror-product", bindings, map[string]string{})
	if got != "/static/uploads/replaced.png" {
		t.Fatalf("thumbnail = %q, want bound upload", got)
	}
}

func TestAggregateTemplateTextsExcludesEntryDataFields(t *testing.T) {
	makeMember := func(route, name string) templateMember {
		return templateMember{
			route: route,
			page: rendering.PageContent{
				Route: route,
				Title: name + " – Example",
				Mirror: &rendering.MirrorPage{Template: "mirror-product", TextBlocks: []rendering.TextBlock{
					{Key: "p:product:2222222222", Label: "SPAN · Product name", Original: name, Value: name},
					{Key: "p:product:3333333333", Label: "P · Shared copy", Original: "Free swatch", Value: "Free swatch"},
				}},
			},
		}
	}
	members := []templateMember{makeMember("/product/one", "One"), makeMember("/product/two", "Two")}
	items := aggregateTemplateTexts(members, "products", nil)
	if len(items) != 1 || items[0].Key != "3333333333" || items[0].Original != "Free swatch" {
		t.Fatalf("unexpected shared texts: %+v", items)
	}
}
