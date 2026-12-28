package cmsstore

import (
	"context"
	"errors"
	"testing"

	"github.com/iotames/sitecreator/lib/rendering"
)

func TestCreateDeletePageAndCreatedMarker(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if _, err := store.Seed(ctx, "example", testSiteContent(), testPageContent(), "seed"); err != nil {
		t.Fatal(err)
	}
	page := rendering.PageContent{
		SchemaVersion: rendering.SchemaVersion,
		Route:         "/product/demo",
		Template:      "mirror-product-demo",
		Title:         "Demo – Example",
		Mirror: &rendering.MirrorPage{Template: "mirror-product-demo", TextBlocks: []rendering.TextBlock{
			{Key: "p:product-demo:name", Value: "Demo"},
		}},
	}
	created, err := store.CreatePage(ctx, "example", page, "admin")
	if err != nil || created.Version != 1 || created.Route != "/product/demo" {
		t.Fatalf("CreatePage() record=%+v err=%v", created, err)
	}
	loaded, err := store.GetPage(ctx, "example", "/product/demo")
	if err != nil || loaded.Title != "Demo – Example" || loaded.Document.Mirror == nil {
		t.Fatalf("GetPage() record=%+v err=%v", loaded, err)
	}
	revisions, err := store.ListPageRevisions(ctx, "example", "/product/demo", 10)
	if err != nil || len(revisions) != 1 || revisions[0].Version != 1 {
		t.Fatalf("revisions=%+v err=%v", revisions, err)
	}
	_, err = store.CreatePage(ctx, "example", page, "admin")
	var conflict *ConflictError
	if !errors.As(err, &conflict) || conflict.CurrentVersion != 1 {
		t.Fatalf("duplicate CreatePage() err=%v, want conflict version 1", err)
	}
	if err := store.RecordCreatedPage(ctx, "example", "/product/demo", "admin"); err != nil {
		t.Fatal(err)
	}
	createdPages, err := store.ListCreatedPages(ctx, "example")
	if err != nil || !createdPages["/product/demo"] {
		t.Fatalf("ListCreatedPages()=%v err=%v", createdPages, err)
	}
	if err := store.ForgetCreatedPage(ctx, "example", "/product/demo"); err != nil {
		t.Fatal(err)
	}
	createdPages, _ = store.ListCreatedPages(ctx, "example")
	if createdPages["/product/demo"] {
		t.Fatalf("ForgetCreatedPage did not clear marker")
	}
	if err := store.DeletePage(ctx, "example", "/product/demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetPage(ctx, "example", "/product/demo"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted page still readable: %v", err)
	}
	revisions, _ = store.ListPageRevisions(ctx, "example", "/product/demo", 10)
	if len(revisions) != 0 {
		t.Fatalf("revisions not deleted: %+v", revisions)
	}
	if err := store.DeletePage(ctx, "example", "/product/demo"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeletePage() err=%v want ErrNotFound", err)
	}
}
