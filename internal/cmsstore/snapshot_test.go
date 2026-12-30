package cmsstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/analysis"
	"github.com/iotames/sitecreator/lib/rendering"
)

func snapshotPages() []rendering.PageContent {
	return []rendering.PageContent{
		{
			SchemaVersion: rendering.SchemaVersion,
			Route:         "/",
			Template:      "mirror-home",
			Title:         "Home",
			Sections:      []analysis.Section{},
			Mirror: &rendering.MirrorPage{
				Template: "mirror-home",
				TextBlocks: []rendering.TextBlock{{
					Key: "p:home:hero", Label: "Hero", Value: "Original hero", Translations: map[string]string{"zh-CN": "原始标题"},
				}},
			},
		},
		{
			SchemaVersion: rendering.SchemaVersion,
			Route:         "/about",
			Template:      "mirror-about",
			Title:         "About",
			Sections:      []analysis.Section{},
			Composition: &rendering.PageComposition{
				PageKey: "/about",
				Sections: []rendering.SectionNode{{
					Key: "about-hero", ComponentKey: "hero", ComponentVersion: "1.1.0",
					Props: json.RawMessage(`{"heading":"About hero"}`),
				}},
			},
		},
	}
}

func TestSnapshotExportImportAndReplace(t *testing.T) {
	ctx := context.Background()
	source := openTestStore(t)
	site := testSiteContent()
	site.Name = "Edited Site"
	site.DesignTokens = analysis.DesignTokens{Colors: []analysis.TokenValue{{Name: "--brand", Value: "#123456", Count: 1}}}
	site.MirrorBlocks = []rendering.TextBlock{{Key: "g:nav-home", Value: "Home", Translations: map[string]string{"zh-CN": "首页"}}}
	pages := snapshotPages()
	if created, err := source.Seed(ctx, "example", testSiteContent(), pages, "seed"); err != nil || !created {
		t.Fatalf("Seed() created=%v err=%v", created, err)
	}
	home, err := source.GetPage(ctx, "example", "/")
	if err != nil {
		t.Fatal(err)
	}
	homeDocument := home.Document
	homeDocument.Title = "Home Edited"
	homeDocument.Mirror.TextBlocks[0].Value = "Edited hero"
	homeDocument.Mirror.TextBlocks[0].Translations["zh-CN"] = "已编辑标题"
	if _, err := source.UpdatePage(ctx, "example", "/", home.Version, homeDocument, "editor"); err != nil {
		t.Fatalf("UpdatePage(): %v", err)
	}
	if _, err := source.UpdateSite(ctx, "example", 1, site, "editor"); err != nil {
		t.Fatalf("UpdateSite(): %v", err)
	}

	snapshot, err := source.ExportSnapshot(ctx, "example")
	if err != nil {
		t.Fatalf("ExportSnapshot(): %v", err)
	}
	if snapshot.Format != SnapshotFormat || snapshot.FormatVersion != SnapshotFormatVersion || snapshot.ProjectKey != "example" || snapshot.SiteVersion != 2 || len(snapshot.Pages) != 2 {
		t.Fatalf("unexpected snapshot metadata: %#v", snapshot)
	}
	var encoded bytes.Buffer
	if err := EncodeSnapshot(&encoded, snapshot); err != nil {
		t.Fatalf("EncodeSnapshot(): %v", err)
	}
	decoded, err := DecodeSnapshot(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		t.Fatalf("DecodeSnapshot(): %v", err)
	}
	if err := ValidateSnapshot(decoded); err != nil {
		t.Fatalf("ValidateSnapshot(): %v", err)
	}

	target := openTestStore(t)
	result, err := target.ImportSnapshot(ctx, decoded, false, "restore")
	if err != nil {
		t.Fatalf("ImportSnapshot(): %v", err)
	}
	if result.ProjectKey != "example" || result.SiteVersion != 1 || result.PageCount != 2 || result.RemovedPages != 0 || result.Replaced {
		t.Fatalf("unexpected import result: %#v", result)
	}
	importedSite, err := target.GetSite(ctx, "example")
	if err != nil || importedSite.Name != "Edited Site" || len(importedSite.Document.MirrorBlocks) != 1 || importedSite.UpdatedBy != "restore" {
		t.Fatalf("imported site = %#v, err=%v", importedSite, err)
	}
	if len(importedSite.Document.DesignTokens.Colors) != 1 || importedSite.Document.DesignTokens.Colors[0].Name != "--brand" || importedSite.Document.DesignTokens.Colors[0].Value != "#123456" {
		t.Fatalf("design tokens lost in snapshot round-trip: %#v", importedSite.Document.DesignTokens)
	}
	importedHome, err := target.GetPage(ctx, "example", "/")
	if err != nil || importedHome.Title != "Home Edited" || importedHome.Version != 1 || importedHome.UpdatedBy != "restore" {
		t.Fatalf("imported home = %#v, err=%v", importedHome, err)
	}
	if importedHome.Document.Mirror == nil || importedHome.Document.Mirror.TextBlocks[0].Value != "Edited hero" || importedHome.Document.Mirror.TextBlocks[0].Translations["zh-CN"] != "已编辑标题" {
		t.Fatalf("mirror blocks lost in snapshot round-trip: %#v", importedHome.Document.Mirror)
	}
	importedAbout, err := target.GetPage(ctx, "example", "/about")
	if err != nil {
		t.Fatal(err)
	}
	if importedAbout.Document.Composition == nil || importedAbout.Document.Composition.PageKey != "/about" || len(importedAbout.Document.Composition.Sections) != 1 || importedAbout.Document.Composition.Sections[0].ComponentKey != "hero" || !strings.Contains(string(importedAbout.Document.Composition.Sections[0].Props), "About hero") {
		t.Fatalf("composition lost in snapshot round-trip: %#v", importedAbout.Document.Composition)
	}

	if _, err := target.ImportSnapshot(ctx, decoded, false, "restore-again"); !errors.Is(err, ErrSnapshotConflict) {
		t.Fatalf("second import error = %v, want ErrSnapshotConflict", err)
	}

	replacement := decoded
	replacement.Pages = append([]rendering.PageContent(nil), decoded.Pages[:1]...)
	replacement.Pages[0].Title = "Home Replaced"
	result, err = target.ImportSnapshot(ctx, replacement, true, "restore-replace")
	if err != nil {
		t.Fatalf("replace import: %v", err)
	}
	if result.SiteVersion != 2 || !result.Replaced || result.RemovedPages != 1 || result.PageCount != 1 {
		t.Fatalf("unexpected replace result: %#v", result)
	}
	currentPages, err := target.AllPages(ctx, "example")
	if err != nil || len(currentPages) != 1 || currentPages[0].Route != "/" || currentPages[0].Title != "Home Replaced" {
		t.Fatalf("pages after replace = %#v, err=%v", currentPages, err)
	}
	replacedHome, err := target.GetPage(ctx, "example", "/")
	if err != nil || replacedHome.Version != 2 || replacedHome.UpdatedBy != "restore-replace" {
		t.Fatalf("replaced home = %#v, err=%v", replacedHome, err)
	}
	aboutRevisions, err := target.ListPageRevisions(ctx, "example", "/about", 50)
	if err != nil || len(aboutRevisions) != 1 || aboutRevisions[0].Version != 1 {
		t.Fatalf("removed page revisions = %#v, err=%v", aboutRevisions, err)
	}

	restoredAbout := rendering.PageContent{
		SchemaVersion: rendering.SchemaVersion,
		Route:         "/about",
		Template:      "mirror-about",
		Title:         "About Again",
		Sections:      []analysis.Section{},
	}
	replacement.Pages = append(replacement.Pages, restoredAbout)
	result, err = target.ImportSnapshot(ctx, replacement, true, "restore-about")
	if err != nil {
		t.Fatalf("re-add removed page: %v", err)
	}
	if result.PageCount != 2 || result.RemovedPages != 0 {
		t.Fatalf("unexpected re-add result: %#v", result)
	}
	aboutAgain, err := target.GetPage(ctx, "example", "/about")
	if err != nil || aboutAgain.Version != 2 || aboutAgain.Title != "About Again" {
		t.Fatalf("re-added about = %#v, err=%v", aboutAgain, err)
	}
	aboutRevisions, err = target.ListPageRevisions(ctx, "example", "/about", 50)
	if err != nil || len(aboutRevisions) != 2 || aboutRevisions[0].Version != 2 || aboutRevisions[1].Version != 1 {
		t.Fatalf("re-added about revisions = %#v, err=%v", aboutRevisions, err)
	}
}

func TestSnapshotValidationAndDecode(t *testing.T) {
	snapshot, err := func() (ContentSnapshot, error) {
		store := openTestStore(t)
		if _, err := store.Seed(context.Background(), "example", testSiteContent(), snapshotPages(), "seed"); err != nil {
			return ContentSnapshot{}, err
		}
		return store.ExportSnapshot(context.Background(), "example")
	}()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSnapshot(snapshot); err != nil {
		t.Fatalf("valid snapshot rejected: %v", err)
	}

	badFormat := snapshot
	badFormat.Format = "other"
	if err := ValidateSnapshot(badFormat); err == nil {
		t.Fatal("unsupported format accepted")
	}
	badVersion := snapshot
	badVersion.FormatVersion = SnapshotFormatVersion + 1
	if err := ValidateSnapshot(badVersion); err == nil {
		t.Fatal("unsupported format version accepted")
	}
	duplicateRoute := snapshot
	duplicateRoute.Pages = append(append([]rendering.PageContent(nil), snapshot.Pages...), snapshot.Pages[0])
	if err := ValidateSnapshot(duplicateRoute); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("duplicate route error = %v", err)
	}
	mismatchedSite := snapshot
	mismatchedSite.Site.ProjectKey = "another"
	if err := ValidateSnapshot(mismatchedSite); err == nil {
		t.Fatal("mismatched site project_key accepted")
	}

	var encoded bytes.Buffer
	if err := EncodeSnapshot(&encoded, snapshot); err != nil {
		t.Fatal(err)
	}
	raw := encoded.String()
	unknown := strings.Replace(raw, `"project_key": "example",`, `"project_key": "example", "unexpected": true,`, 1)
	if _, err := DecodeSnapshot(strings.NewReader(unknown)); err == nil {
		t.Fatal("unknown snapshot field accepted")
	}
	if _, err := DecodeSnapshot(strings.NewReader(raw + "\n{}\n")); err == nil {
		t.Fatal("trailing JSON object accepted")
	}
}
