package discoverystore

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/discovery"
	_ "modernc.org/sqlite"
)

func openTestStore(t *testing.T) (*Store, *db.DB) {
	t.Helper()
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "sources.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	store, err := New(database)
	if err != nil {
		t.Fatal(err)
	}
	return store, database
}

func testSource(projectID, key string) discovery.ReferenceSource {
	return discovery.ReferenceSource{
		ID: "source-" + key, ProjectID: projectID, SourceKey: key,
		SourceType: discovery.SourceTypeWebsite, URI: "https://example.com/",
		CaptureMode: discovery.CaptureBrowser,
		Limits:      discovery.Limits{MaxPages: 12, MaxDepth: 3, MaxAssets: 80},
		Notes:       "reference site",
	}
}

func TestCreateGetListAndConflicts(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)
	source := testSource("demo", "reference")
	if err := store.CreateSource(ctx, source); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateSource(ctx, source); !errors.Is(err, discovery.ErrConflict) {
		t.Fatalf("duplicate CreateSource error = %v, want ErrConflict", err)
	}
	loaded, err := store.GetSource(ctx, "demo", "reference")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.URI != "https://example.com/" || loaded.CaptureMode != discovery.CaptureBrowser ||
		len(loaded.AllowedHosts) != 2 || loaded.Limits.MaxPages != 12 {
		t.Fatalf("loaded source = %#v", loaded)
	}
	if _, err := store.GetSource(ctx, "other", "reference"); !errors.Is(err, discovery.ErrNotFound) {
		t.Fatalf("cross-project GetSource error = %v, want ErrNotFound", err)
	}
	if err := store.CreateSource(ctx, testSource("demo", "alpha")); err != nil {
		t.Fatal(err)
	}
	list, err := store.ListSources(ctx, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].SourceKey != "alpha" || list[1].SourceKey != "reference" {
		t.Fatalf("ListSources = %#v", list)
	}
}

func TestCreateSourceRejectsInvalidRegistration(t *testing.T) {
	ctx := context.Background()
	store, _ := openTestStore(t)
	bad := testSource("demo", "bad")
	bad.URI = "http://127.0.0.1/"
	if err := store.CreateSource(ctx, bad); err == nil {
		t.Fatal("private target was persisted")
	}
}
