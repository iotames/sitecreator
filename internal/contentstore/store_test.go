package contentstore

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/content"
	_ "modernc.org/sqlite"
)

const testSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","properties":{"name":{"type":"string"}},"required":["name"],"additionalProperties":false}`

func testContentType(version string) content.ContentType {
	return content.ContentType{
		Key: "fabric", Pack: "textile-fabric", Version: version, Lifecycle: "active",
		Description: "面料", Localized: true, Schema: json.RawMessage(testSchema),
	}
}

func openTestStore(t *testing.T, dsn string, registry *content.Registry) (*Store, *db.DB) {
	t.Helper()
	database, err := db.Open("sqlite", dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := New(database, registry)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return store, database
}

func TestContentStorePersistsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "content.db")
	scope := content.Scope{ProjectKey: "jianye", ExperienceKey: "site"}

	registry := content.NewRegistry()
	store, database := openTestStore(t, dsn, registry)
	if err := store.RegisterContentType(ctx, testContentType("1.0.0")); err != nil {
		t.Fatalf("RegisterContentType: %v", err)
	}
	if _, err := store.CreateEntry(ctx, scope, content.CreateEntryInput{
		Key: "fabric-a", ContentType: "fabric", ContentTypeVersion: "1.0.0",
		Payload: json.RawMessage(`{"name":"Cotton Poplin"}`), Actor: "alice",
	}); err != nil {
		t.Fatalf("CreateEntry: %v", err)
	}
	entry, revision, err := store.UpdateDraft(ctx, scope, "fabric-a", 1, json.RawMessage(`{"name":"Cotton Poplin 2"}`), content.RevisionInput{Actor: "alice"})
	if err != nil {
		t.Fatalf("UpdateDraft: %v", err)
	}
	if entry.CurrentRevision != 2 || revision.Number != 2 {
		t.Fatalf("unexpected revision state: %+v / %+v", entry, revision)
	}
	if _, err := store.CreateEntry(ctx, scope, content.CreateEntryInput{
		Key: "fabric-b", ContentType: "fabric", ContentTypeVersion: "1.0.0",
		Payload: json.RawMessage(`{"name":"Linen"}`), Actor: "alice",
	}); err != nil {
		t.Fatalf("CreateEntry b: %v", err)
	}
	if err := store.AddRelation(ctx, scope, content.Relation{FromKey: "fabric-a", ToKey: "fabric-b", Type: "related"}); err != nil {
		t.Fatalf("AddRelation: %v", err)
	}
	if err := store.CreateTerm(ctx, scope, content.TaxonomyTerm{Key: "cotton", Label: "Cotton"}); err != nil {
		t.Fatalf("CreateTerm: %v", err)
	}
	if err := store.CreateTerm(ctx, scope, content.TaxonomyTerm{Key: "knit", Label: "Knit", ParentKey: "cotton"}); err != nil {
		t.Fatalf("CreateTerm child: %v", err)
	}
	if err := store.BindTerm(ctx, scope, "fabric-a", "knit"); err != nil {
		t.Fatalf("BindTerm: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	restarted := content.NewRegistry()
	store2, database2 := openTestStore(t, dsn, restarted)
	defer func() { _ = database2.Close() }()

	types, err := store2.ListContentTypes(ctx)
	if err != nil {
		t.Fatalf("ListContentTypes: %v", err)
	}
	if len(types) != 1 || types[0].Key != "fabric" || types[0].Description != "面料" || !types[0].Localized {
		t.Fatalf("content type not restored: %+v", types)
	}
	if _, err := restarted.Resolve("fabric", "1.0.0"); err != nil {
		t.Fatalf("restored registry cannot resolve content type: %v", err)
	}
	restoredEntry, err := store2.GetEntry(ctx, scope, "fabric-a")
	if err != nil {
		t.Fatalf("GetEntry after restart: %v", err)
	}
	if restoredEntry.CurrentRevision != 2 || restoredEntry.ContentTypeVersion != "1.0.0" {
		t.Fatalf("unexpected restored entry: %+v", restoredEntry)
	}
	revisions, err := store2.ListRevisions(ctx, scope, "fabric-a")
	if err != nil {
		t.Fatalf("ListRevisions: %v", err)
	}
	if len(revisions) != 2 || string(revisions[1].Payload) != `{"name":"Cotton Poplin 2"}` {
		t.Fatalf("revisions not restored: %+v", revisions)
	}
	if revisions[0].Provenance.Source != "editorial" || revisions[0].Provenance.Actor != "alice" {
		t.Fatalf("provenance not restored: %+v", revisions[0].Provenance)
	}
	relations, err := store2.ListRelations(ctx, scope, "fabric-a")
	if err != nil {
		t.Fatalf("ListRelations: %v", err)
	}
	if len(relations) != 1 || relations[0].ToKey != "fabric-b" || relations[0].Type != "related" {
		t.Fatalf("relations not restored: %+v", relations)
	}
	terms, err := store2.ListTerms(ctx, scope)
	if err != nil {
		t.Fatalf("ListTerms: %v", err)
	}
	if len(terms) != 2 || terms[1].Key != "knit" || terms[1].ParentKey != "cotton" {
		t.Fatalf("terms not restored: %+v", terms)
	}
	bound, err := store2.EntryTerms(ctx, scope, "fabric-a")
	if err != nil || len(bound) != 1 || bound[0] != "knit" {
		t.Fatalf("bindings not restored: %v %v", bound, err)
	}
}

func TestContentStoreOptimisticConcurrencyAndScopeIsolation(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "content.db")
	scope := content.Scope{ProjectKey: "jianye", ExperienceKey: "site"}
	other := content.Scope{ProjectKey: "other", ExperienceKey: "site"}

	store, database := openTestStore(t, dsn, content.NewRegistry())
	defer func() { _ = database.Close() }()
	if err := store.RegisterContentType(ctx, testContentType("1.0.0")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateEntry(ctx, scope, content.CreateEntryInput{
		Key: "fabric-a", ContentType: "fabric", ContentTypeVersion: "1.0.0",
		Payload: json.RawMessage(`{"name":"Cotton"}`), Actor: "alice",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateEntry(ctx, scope, content.CreateEntryInput{
		Key: "fabric-a", ContentType: "fabric", ContentTypeVersion: "1.0.0",
		Payload: json.RawMessage(`{"name":"Cotton"}`), Actor: "alice",
	}); !errors.Is(err, content.ErrDuplicateKey) {
		t.Fatalf("expected duplicate key error, got %v", err)
	}
	if _, _, err := store.UpdateDraft(ctx, scope, "fabric-a", 7, json.RawMessage(`{"name":"X"}`), content.RevisionInput{Actor: "alice"}); !errors.Is(err, content.ErrRevisionConflict) {
		t.Fatalf("expected revision conflict, got %v", err)
	}
	if _, _, err := store.UpdateDraft(ctx, scope, "fabric-a", 1, json.RawMessage(`{"name":1}`), content.RevisionInput{Actor: "alice"}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("expected payload validation error, got %v", err)
	}
	if _, err := store.GetEntry(ctx, other, "fabric-a"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("expected scope isolation, got %v", err)
	}
	if entries, err := store.ListEntries(ctx, other, content.ListFilter{}); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty cross-scope list, got %v %v", entries, err)
	}
	status, err := store.SetStatus(ctx, scope, "fabric-a", 1, "published", "publisher")
	if err != nil || status.PublishedRevision != 1 {
		t.Fatalf("SetStatus: %+v %v", status, err)
	}
}

func TestContentStoreRestoreAndDiffRevisions(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "content.db")
	scope := content.Scope{ProjectKey: "jianye", ExperienceKey: "site"}

	store, database := openTestStore(t, dsn, content.NewRegistry())
	defer func() { _ = database.Close() }()
	if err := store.RegisterContentType(ctx, testContentType("1.0.0")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateEntry(ctx, scope, content.CreateEntryInput{
		Key: "fabric-a", ContentType: "fabric", ContentTypeVersion: "1.0.0",
		Payload: json.RawMessage(`{"name":"Cotton"}`), Actor: "alice",
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.UpdateDraft(ctx, scope, "fabric-a", 1, json.RawMessage(`{"name":"Linen"}`), content.RevisionInput{Actor: "alice"}); err != nil {
		t.Fatal(err)
	}
	diff, err := store.DiffRevisions(ctx, scope, "fabric-a", 1, 2)
	if err != nil {
		t.Fatalf("DiffRevisions: %v", err)
	}
	if diff.Equal || len(diff.Changes) == 0 {
		t.Fatalf("expected changes between revisions: %+v", diff)
	}
	restored, revision, err := store.RestoreRevision(ctx, scope, "fabric-a", 1, "bob")
	if err != nil {
		t.Fatalf("RestoreRevision: %v", err)
	}
	if restored.CurrentRevision != 3 || revision.Number != 3 || revision.Provenance.Source != "restore" {
		t.Fatalf("unexpected restore result: %+v %+v", restored, revision)
	}
	if string(revision.Payload) != `{"name":"Cotton"}` {
		t.Fatalf("restored payload mismatch: %s", revision.Payload)
	}
	diff, err = store.DiffRevisions(ctx, scope, "fabric-a", 1, 3)
	if err != nil {
		t.Fatalf("DiffRevisions after restore: %v", err)
	}
	if !diff.Equal {
		t.Fatalf("expected restored revision to equal revision 1: %+v", diff)
	}
}

func TestContentStoreTaxonomyValidation(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "content.db")
	scope := content.Scope{ProjectKey: "jianye", ExperienceKey: "site"}

	store, database := openTestStore(t, dsn, content.NewRegistry())
	defer func() { _ = database.Close() }()

	if err := store.CreateTerm(ctx, scope, content.TaxonomyTerm{Key: "knit", Label: "Knit", ParentKey: "missing"}); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("expected missing parent error, got %v", err)
	}
	if err := store.CreateTerm(ctx, scope, content.TaxonomyTerm{Key: "cotton", Label: ""}); !errors.Is(err, content.ErrInvalid) {
		t.Fatalf("expected invalid term error, got %v", err)
	}
}
