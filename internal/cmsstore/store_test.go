package cmsstore

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/analysis"
	"github.com/iotames/sitecreator/lib/rendering"
	_ "modernc.org/sqlite"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "cms.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	store, err := New(database)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func testSiteContent() rendering.SiteContent {
	return rendering.SiteContent{
		SchemaVersion: rendering.SchemaVersion,
		ProjectKey:    "example",
		Name:          "Example",
		Language:      "en",
		Navigation:    []analysis.NavItem{{Text: "Home", URL: "/", Region: "header", Internal: true}},
	}
}

func testPageContent() []rendering.PageContent {
	return []rendering.PageContent{{
		SchemaVersion: rendering.SchemaVersion,
		Route:         "/",
		Template:      "home",
		Title:         "Example",
		Description:   "Initial summary",
		Sections: []analysis.Section{{
			Key: "hero", Kind: "hero", Heading: "Initial heading", Text: []string{"Initial body"},
		}},
	}}
}

func TestSeedQueryUpdateConflictAndRestore(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	site := testSiteContent()
	pages := testPageContent()

	created, err := store.Seed(ctx, "example", site, pages, "seed")
	if err != nil || !created {
		t.Fatalf("Seed() created=%v err=%v", created, err)
	}
	created, err = store.Seed(ctx, "example", site, pages, "seed-again")
	if err != nil || created {
		t.Fatalf("second Seed() created=%v err=%v", created, err)
	}
	sites, err := store.ListSites(ctx)
	if err != nil || len(sites) != 1 || sites[0].PageCount != 1 {
		t.Fatalf("ListSites() = %#v, err=%v", sites, err)
	}
	current, err := store.GetPage(ctx, "example", "/")
	if err != nil || current.Version != 1 || current.Title != "Example" {
		t.Fatalf("GetPage() = %#v, err=%v", current, err)
	}

	updatedDocument := current.Document
	updatedDocument.Title = "Example Updated"
	updatedDocument.Sections[0].Heading = "Updated heading"
	updated, err := store.UpdatePage(ctx, "example", "/", 1, updatedDocument, "editor")
	if err != nil || updated.Version != 2 || updated.Document.Sections[0].Heading != "Updated heading" {
		t.Fatalf("UpdatePage() = %#v, err=%v", updated, err)
	}
	if _, err := store.UpdatePage(ctx, "example", "/", 1, updatedDocument, "stale-editor"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale UpdatePage() error = %v, want ErrConflict", err)
	} else {
		var conflict *ConflictError
		if !errors.As(err, &conflict) || conflict.CurrentVersion != 2 {
			t.Fatalf("conflict details = %#v", conflict)
		}
	}

	revisions, err := store.ListPageRevisions(ctx, "example", "/", 50)
	if err != nil || len(revisions) != 2 || revisions[0].Version != 2 || revisions[1].Version != 1 {
		t.Fatalf("ListPageRevisions() = %#v, err=%v", revisions, err)
	}
	first, err := store.GetPageRevision(ctx, "example", "/", 1)
	if err != nil || first.Document.Sections[0].Heading != "Initial heading" {
		t.Fatalf("GetPageRevision() = %#v, err=%v", first, err)
	}
	restored, err := store.RestorePageRevision(ctx, "example", "/", 2, 1, "editor")
	if err != nil || restored.Version != 3 || restored.Document.Sections[0].Heading != "Initial heading" {
		t.Fatalf("RestorePageRevision() = %#v, err=%v", restored, err)
	}
	revisions, err = store.ListPageRevisions(ctx, "example", "/", 50)
	if err != nil || len(revisions) != 3 || revisions[0].Version != 3 {
		t.Fatalf("revisions after restore = %#v, err=%v", revisions, err)
	}

	updatedSite := currentSite(t, store)
	updatedSite.Name = "Example Updated"
	updatedSiteRecord, err := store.UpdateSite(ctx, "example", 1, updatedSite, "editor")
	if err != nil || updatedSiteRecord.Version != 2 || updatedSiteRecord.Name != "Example Updated" {
		t.Fatalf("UpdateSite() = %#v, err=%v", updatedSiteRecord, err)
	}
	if _, err := store.UpdateSite(ctx, "example", 1, updatedSite, "stale-editor"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale UpdateSite() error = %v, want ErrConflict", err)
	}
	invalidSite := updatedSite
	invalidSite.Name = ""
	if _, err := store.UpdateSite(ctx, "example", 2, invalidSite, "editor"); err == nil {
		t.Fatal("UpdateSite() accepted an empty name")
	}
}

func currentSite(t *testing.T, store *Store) rendering.SiteContent {
	t.Helper()
	site, err := store.GetSite(context.Background(), "example")
	if err != nil {
		t.Fatal(err)
	}
	return site.Document
}

func TestMirrorPageTextBlocksAndGlobalBlocksPersist(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	site := testSiteContent()
	site.MirrorBlocks = []rendering.TextBlock{{
		Key: "g:nav-home", Value: "Home", Translations: map[string]string{"zh-CN": "首页"},
	}}
	pages := []rendering.PageContent{{
		SchemaVersion: rendering.SchemaVersion,
		Route:         "/",
		Template:      "mirror-home",
		Title:         "Example",
		Sections:      []analysis.Section{},
		Mirror: &rendering.MirrorPage{
			Template: "mirror-home",
			TextBlocks: []rendering.TextBlock{{
				Key: "p:home:hero", Value: "Original hero", Translations: map[string]string{"zh-CN": "Original hero"},
			}},
		},
	}}
	if created, err := store.Seed(ctx, "example", site, pages, "seed"); err != nil || !created {
		t.Fatalf("Seed() created=%v err=%v", created, err)
	}
	current, err := store.GetPage(ctx, "example", "/")
	if err != nil {
		t.Fatalf("GetPage(): %v", err)
	}
	if current.Document.Mirror == nil || len(current.Document.Mirror.TextBlocks) != 1 {
		t.Fatalf("mirror text blocks not persisted: %#v", current.Document.Mirror)
	}
	edited := current.Document
	edited.Mirror.TextBlocks[0].Value = "Updated hero"
	edited.Mirror.TextBlocks[0].Translations["zh-CN"] = "更新后的标题"
	updated, err := store.UpdatePage(ctx, "example", "/", current.Version, edited, "editor")
	if err != nil {
		t.Fatalf("UpdatePage(): %v", err)
	}
	if updated.Document.Mirror.TextBlocks[0].Value != "Updated hero" || updated.Document.Mirror.TextBlocks[0].Translations["zh-CN"] != "更新后的标题" {
		t.Fatalf("updated text block mismatch: %#v", updated.Document.Mirror.TextBlocks[0])
	}
	restored, err := store.RestorePageRevision(ctx, "example", "/", updated.Version, current.Version, "editor")
	if err != nil {
		t.Fatalf("RestorePageRevision(): %v", err)
	}
	if restored.Document.Mirror.TextBlocks[0].Value != "Original hero" {
		t.Fatalf("restore did not recover mirror text block: %#v", restored.Document.Mirror.TextBlocks[0])
	}

	siteRecord, err := store.GetSite(ctx, "example")
	if err != nil {
		t.Fatal(err)
	}
	nextSite := siteRecord.Document
	nextSite.MirrorBlocks[0].Translations["zh-CN"] = "主页"
	if _, err := store.UpdateSite(ctx, "example", siteRecord.Version, nextSite, "editor"); err != nil {
		t.Fatalf("UpdateSite(): %v", err)
	}
	reloaded, err := store.GetSite(ctx, "example")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Document.MirrorBlocks[0].Translations["zh-CN"] != "主页" {
		t.Fatalf("global mirror blocks not persisted: %#v", reloaded.Document.MirrorBlocks)
	}

	bad := edited
	bad.Mirror = &rendering.MirrorPage{Template: "mirror-home", TextBlocks: []rendering.TextBlock{{Key: "dup", Value: "a"}, {Key: "dup", Value: "b"}}}
	if _, err := store.UpdatePage(ctx, "example", "/", restored.Version, bad, "editor"); err == nil {
		t.Fatal("duplicate text block key should be rejected")
	}
}
