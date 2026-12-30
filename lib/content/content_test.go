package content

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"
)

const productSchemaV1 = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "type": "object",
  "additionalProperties": false,
  "required": ["sku", "name"],
  "properties": {
    "sku": {"type": "string", "minLength": 1},
    "name": {"type": "string", "minLength": 1},
    "status": {"type": "string", "enum": ["draft", "active"]},
    "width": {"type": "number"}
  }
}`

func productType(version, schema string) ContentType {
	return ContentType{Key: "b2b.product", Pack: "b2b-catalog", Version: version, Lifecycle: "active", Localized: true, Schema: json.RawMessage(schema)}
}

func newRegistry(t *testing.T) *Registry {
	t.Helper()
	registry := NewRegistry()
	if err := registry.Register(productType("1.0.0", productSchemaV1)); err != nil {
		t.Fatalf("register: %v", err)
	}
	return registry
}

func TestRegistryValidatesSchemaAndPayloads(t *testing.T) {
	registry := newRegistry(t)
	if _, err := registry.Resolve("b2b.product", "1.0.0"); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if err := registry.ValidatePayload("b2b.product", "1.0.0", json.RawMessage(`{"sku":"SKU-1","name":"Linen"}`)); err != nil {
		t.Fatalf("valid payload rejected: %v", err)
	}
	if err := registry.ValidatePayload("b2b.product", "1.0.0", json.RawMessage(`{"sku":"SKU-1"}`)); err == nil {
		t.Fatal("payload missing required name must be rejected")
	}
	if err := registry.ValidatePayload("b2b.product", "1.0.0", json.RawMessage(`{"sku":"SKU-1","name":"Linen","extra":1}`)); err == nil {
		t.Fatal("payload with unexpected field must be rejected")
	}
	if err := registry.ValidatePayload("b2b.product", "9.9.9", json.RawMessage(`{}`)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown version must be not found, got %v", err)
	}
	if err := registry.Register(productType("1.0.0", productSchemaV1)); !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("duplicate content type must be rejected, got %v", err)
	}
	invalid := productType("2.0.0", `{"type": "object", "required": 12}`)
	if err := registry.Register(invalid); err == nil {
		t.Fatal("invalid schema must be rejected at registration")
	}
	if err := registry.Register(ContentType{Key: "Bad Key", Pack: "x", Version: "1.0.0", Lifecycle: "active", Schema: json.RawMessage(productSchemaV1)}); err == nil {
		t.Fatal("invalid key must be rejected")
	}
	if err := registry.Register(ContentType{Key: "b2b.other", Pack: "x", Version: "v1", Lifecycle: "active", Schema: json.RawMessage(productSchemaV1)}); err == nil {
		t.Fatal("invalid semantic version must be rejected")
	}
}

func TestClassifyChangeCoversCompatibilityCategories(t *testing.T) {
	base := productType("1.0.0", productSchemaV1)
	compatible := productType("1.1.0", `{
	  "type": "object", "additionalProperties": false, "required": ["sku", "name"],
	  "properties": {"sku": {"type":"string","minLength":1}, "name": {"type":"string","minLength":1}, "status": {"type":"string","enum":["draft","active","archived"]}, "width": {"type":"number"}, "weight": {"type":"number"}}
	}`)
	if change, err := ClassifyChange(base, compatible); err != nil || change != CompatibilityCompatible {
		t.Fatalf("expected compatible, got %q err=%v", change, err)
	}
	breakingRequired := productType("2.0.0", `{
	  "type": "object", "additionalProperties": false, "required": ["sku", "name", "category"],
	  "properties": {"sku": {"type":"string","minLength":1}, "name": {"type":"string","minLength":1}, "status": {"type":"string","enum":["draft","active"]}, "width": {"type":"number"}, "category": {"type":"string"}}
	}`)
	if change, _ := ClassifyChange(base, breakingRequired); change != CompatibilityBreaking {
		t.Fatalf("new required property must be breaking, got %q", change)
	}
	breakingEnum := productType("2.0.0", `{
	  "type": "object", "additionalProperties": false, "required": ["sku", "name"],
	  "properties": {"sku": {"type":"string","minLength":1}, "name": {"type":"string","minLength":1}, "status": {"type":"string","enum":["draft"]}, "width": {"type":"number"}}
	}`)
	if change, _ := ClassifyChange(base, breakingEnum); change != CompatibilityBreaking {
		t.Fatalf("shrinking enum must be breaking, got %q", change)
	}
	breakingType := productType("2.0.0", `{
	  "type": "object", "additionalProperties": false, "required": ["sku", "name"],
	  "properties": {"sku": {"type":"number"}, "name": {"type":"string","minLength":1}, "status": {"type":"string","enum":["draft","active"]}, "width": {"type":"number"}}
	}`)
	if change, _ := ClassifyChange(base, breakingType); change != CompatibilityBreaking {
		t.Fatalf("type change must be breaking, got %q", change)
	}
	conditional := productType("1.1.0", `{
	  "type": "object", "additionalProperties": false, "required": ["sku", "name"],
	  "properties": {"sku": {"type":"string","minLength":3}, "name": {"type":"string","minLength":1}, "status": {"type":"string","enum":["draft","active"]}, "width": {"type":"number"}}
	}`)
	if change, _ := ClassifyChange(base, conditional); change != CompatibilityConditional {
		t.Fatalf("tightened constraint must be conditionally compatible, got %q", change)
	}
	relaxed := productType("1.1.0", `{
	  "type": "object", "additionalProperties": false, "required": ["sku"],
	  "properties": {"sku": {"type":"string","minLength":1}, "name": {"type":"string","minLength":1}, "status": {"type":"string","enum":["draft","active"]}, "width": {"type":"number"}}
	}`)
	if change, _ := ClassifyChange(base, relaxed); change != CompatibilityCompatible {
		t.Fatalf("removing a required constraint must be compatible, got %q", change)
	}
}

func TestMigrationPreviewDoesNotRewriteHistory(t *testing.T) {
	registry := newRegistry(t)
	v2 := productType("1.1.0", `{
	  "type":"object","additionalProperties":false,"required":["sku","name"],
	  "properties":{"sku":{"type":"string","minLength":1},"name":{"type":"string","minLength":1},"status":{"type":"string","enum":["draft","active"]},"width":{"type":"number"},"unit":{"type":"string"}}
	}`)
	if err := registry.Register(v2); err != nil {
		t.Fatal(err)
	}
	migration := SchemaMigration{FromVersion: "1.0.0", ToVersion: "1.1.0", Category: CompatibilityCompatible, Transform: "add unit=cm", RequiresPreview: true}
	err := registry.RegisterMigration("b2b.product", migration, func(payload json.RawMessage) (json.RawMessage, error) {
		var doc map[string]any
		if err := json.Unmarshal(payload, &doc); err != nil {
			return nil, err
		}
		doc["unit"] = "cm"
		return json.Marshal(doc)
	})
	if err != nil {
		t.Fatal(err)
	}
	repo, err := NewMemoryRepository(registry)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := Scope{ProjectKey: "jianye", ExperienceKey: "buyer-catalog"}
	entry, err := repo.CreateEntry(ctx, scope, CreateEntryInput{Key: "product/linen-01", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: json.RawMessage(`{"sku":"SKU-1","name":"Linen"}`), Actor: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	migrated, err := registry.PreviewMigration(ctx, "b2b.product", "1.0.0", "1.1.0", json.RawMessage(`{"sku":"SKU-1","name":"Linen"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(migrated), `"unit":"cm"`) {
		t.Fatalf("migration preview missing unit: %s", migrated)
	}
	revisions, _ := repo.ListRevisions(ctx, scope, entry.Key)
	if len(revisions) != 1 || strings.Contains(string(revisions[0].Payload), `"unit"`) {
		t.Fatalf("migration preview must not rewrite history: %#v", revisions)
	}
	_, newRevision, err := repo.UpdateDraftVersion(ctx, scope, entry.Key, 1, "1.1.0", migrated, RevisionInput{Actor: "u2", Source: "migration"})
	if err != nil {
		t.Fatal(err)
	}
	if newRevision.ContentTypeVersion != "1.1.0" {
		t.Fatalf("migration revision must bind the target schema version, got %q", newRevision.ContentTypeVersion)
	}
	history, _ := repo.ListRevisions(ctx, scope, entry.Key)
	if history[0].ContentTypeVersion != "1.0.0" {
		t.Fatal("old revision must keep its original schema version")
	}
}

func TestEntriesRevisionsRelationsAndScope(t *testing.T) {
	registry := newRegistry(t)
	repo, err := NewMemoryRepository(registry)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := Scope{ProjectKey: "jianye", ExperienceKey: "buyer-catalog"}
	other := Scope{ProjectKey: "other", ExperienceKey: "site"}

	entry, err := repo.CreateEntry(ctx, scope, CreateEntryInput{Key: "product/linen-01", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: json.RawMessage(`{"sku":"SKU-1","name":"Linen"}`), Actor: "author-1"})
	if err != nil {
		t.Fatal(err)
	}
	if entry.CurrentRevision != 1 || entry.Status != "draft" {
		t.Fatalf("unexpected entry: %#v", entry)
	}
	if _, err := repo.CreateEntry(ctx, scope, CreateEntryInput{Key: "product/linen-01", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: json.RawMessage(`{"sku":"SKU-1","name":"Linen"}`), Actor: "author-1"}); !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("duplicate entry must be rejected, got %v", err)
	}
	_, updated, err := repo.UpdateDraft(ctx, scope, entry.Key, 1, json.RawMessage(`{"sku":"SKU-1","name":"Linen 2"}`), RevisionInput{Actor: "author-2"})
	if err != nil || updated.Number != 2 {
		t.Fatalf("update: %#v err=%v", updated, err)
	}
	if _, _, err := repo.UpdateDraft(ctx, scope, entry.Key, 1, json.RawMessage(`{"sku":"SKU-1","name":"stale"}`), RevisionInput{Actor: "author-3"}); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale revision must conflict, got %v", err)
	}
	if _, _, err := repo.UpdateDraft(ctx, scope, entry.Key, 2, json.RawMessage(`{"sku":"SKU-1"}`), RevisionInput{Actor: "author-3"}); err == nil {
		t.Fatal("invalid payload must be rejected before storing a revision")
	}
	diff, err := repo.DiffRevisions(ctx, scope, entry.Key, 1, 2)
	if err != nil || diff.Equal || len(diff.Changes) != 1 || diff.Changes[0].Path != "name" {
		t.Fatalf("unexpected diff: %#v err=%v", diff, err)
	}
	restored, revision, err := repo.RestoreRevision(ctx, scope, entry.Key, 1, "author-2")
	if err != nil || restored.CurrentRevision != 3 || revision.Provenance.Source != "restore" {
		t.Fatalf("restore: %#v %#v err=%v", restored, revision, err)
	}
	revisions, _ := repo.ListRevisions(ctx, scope, entry.Key)
	if len(revisions) != 3 || revisions[0].Number != 1 || revisions[2].Number != 3 {
		t.Fatalf("revision history broken: %#v", revisions)
	}
	if _, err := repo.GetEntry(ctx, other, entry.Key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-scope read must be not found, got %v", err)
	}
	if err := scope.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := (Scope{ProjectKey: "Bad Key", ExperienceKey: "x"}).Validate(); !errors.Is(err, ErrScopeDenied) {
		t.Fatalf("invalid scope must be denied, got %v", err)
	}
	listed, _ := repo.ListEntries(ctx, scope, ListFilter{ContentType: "b2b.product"})
	if len(listed) != 1 {
		t.Fatalf("list filter broken: %#v", listed)
	}
}

func TestRelationsAndTaxonomyEnforceOwnership(t *testing.T) {
	registry := newRegistry(t)
	repo, err := NewMemoryRepository(registry)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scope := Scope{ProjectKey: "jianye", ExperienceKey: "buyer-catalog"}
	other := Scope{ProjectKey: "other", ExperienceKey: "site"}
	payload := json.RawMessage(`{"sku":"SKU-1","name":"Linen"}`)
	if _, err := repo.CreateEntry(ctx, scope, CreateEntryInput{Key: "product/a", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: payload, Actor: "u"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateEntry(ctx, scope, CreateEntryInput{Key: "product/b", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: payload, Actor: "u"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateEntry(ctx, other, CreateEntryInput{Key: "product/c", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: payload, Actor: "u"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddRelation(ctx, scope, Relation{FromKey: "product/a", ToKey: "product/b", Type: "related"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.AddRelation(ctx, scope, Relation{FromKey: "product/a", ToKey: "product/b", Type: "related"}); !errors.Is(err, ErrDuplicateKey) {
		t.Fatalf("duplicate relation must be rejected, got %v", err)
	}
	if err := repo.AddRelation(ctx, scope, Relation{FromKey: "product/a", ToKey: "product/c", Type: "related"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-scope relation must be rejected, got %v", err)
	}
	if err := repo.AddRelation(ctx, scope, Relation{FromKey: "product/a", ToKey: "product/a", Type: "related"}); err == nil {
		t.Fatal("self relation must be rejected")
	}
	if err := repo.AddRelation(ctx, scope, Relation{FromKey: "product/a", ToKey: "product/b", Type: "unknown"}); err == nil {
		t.Fatal("unknown relation type must be rejected")
	}
	relations, _ := repo.ListRelations(ctx, scope, "product/a")
	if len(relations) != 1 {
		t.Fatalf("relation list broken: %#v", relations)
	}
	if err := repo.CreateTerm(ctx, scope, TaxonomyTerm{Key: "fabric", Label: "Fabric"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTerm(ctx, scope, TaxonomyTerm{Key: "linen", Label: "Linen", ParentKey: "fabric"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTerm(ctx, scope, TaxonomyTerm{Key: "loop", Label: "Loop", ParentKey: "loop"}); err == nil {
		t.Fatal("self-parenting term must be rejected")
	}
	if err := repo.CreateTerm(ctx, scope, TaxonomyTerm{Key: "orphan", Label: "Orphan", ParentKey: "missing"}); err == nil {
		t.Fatal("missing parent term must be rejected")
	}
	if err := repo.BindTerm(ctx, scope, "product/a", "linen"); err != nil {
		t.Fatal(err)
	}
	if err := repo.BindTerm(ctx, scope, "product/a", "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown term binding must be rejected, got %v", err)
	}
	terms, _ := repo.EntryTerms(ctx, scope, "product/a")
	if len(terms) != 1 || terms[0] != "linen" {
		t.Fatalf("entry terms broken: %#v", terms)
	}
}

func makePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 30, B: 40, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestAssetsEnforceMIMElimsRightsAndProvenance(t *testing.T) {
	ctx := context.Background()
	service := NewAssetService(nil, DefaultUploadPolicy())
	imageBytes := makePNG(t, 800, 600)

	if _, _, err := ValidateUpload(imageBytes, "photo.jpg", "image/jpeg", DefaultUploadPolicy()); err == nil {
		t.Fatal("extension that mismatches detected MIME must be rejected")
	}
	if _, _, err := ValidateUpload(imageBytes, "photo.png", "image/jpeg", DefaultUploadPolicy()); err == nil {
		t.Fatal("claimed media type that mismatches content must be rejected")
	}
	if _, _, err := ValidateUpload([]byte("<svg onload=alert(1)>"), "x.svg", "", DefaultUploadPolicy()); err == nil {
		t.Fatal("SVG/unknown content must be rejected")
	}
	limited := DefaultUploadPolicy()
	limited.MaxBytes = 10
	if _, _, err := ValidateUpload(imageBytes, "photo.png", "", limited); err == nil {
		t.Fatal("oversize upload must be rejected")
	}
	asset, err := service.Upload(ctx, "jianye", "editor-1", "photo.png", "image/png", imageBytes, "capture:jianye", Rights{Status: RightsUnknown})
	if err != nil {
		t.Fatal(err)
	}
	if asset.SHA256 == "" || asset.MediaType != "image/png" || strings.HasPrefix(asset.StorageKey, "/") {
		t.Fatalf("unexpected asset metadata: %#v", asset)
	}
	if _, err := service.ReadAuthorized(ctx, "jianye", asset.ID, "production"); !errors.Is(err, ErrRightsBlocked) {
		t.Fatalf("unknown-rights asset must not enter production, got %v", err)
	}
	if _, err := service.ReadAuthorized(ctx, "jianye", asset.ID, "preview"); err != nil {
		t.Fatalf("preview should be allowed for un-rejected asset: %v", err)
	}
	if _, err := service.Get(ctx, "other", asset.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-project asset access must be not found, got %v", err)
	}
	expired := time.Now().Add(-time.Hour)
	if err := service.SetRights(ctx, "jianye", asset.ID, "rights-1", Rights{License: "owned", AllowedUses: []string{"production"}, Status: RightsCleared, ExpiresAt: &expired}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadAuthorized(ctx, "jianye", asset.ID, "production"); !errors.Is(err, ErrRightsBlocked) {
		t.Fatalf("expired rights must block production, got %v", err)
	}
	if err := service.SetRights(ctx, "jianye", asset.ID, "rights-1", Rights{License: "owned", AllowedUses: []string{"production"}, Status: RightsCleared}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadAuthorized(ctx, "jianye", asset.ID, "production"); err != nil {
		t.Fatalf("cleared rights must allow production: %v", err)
	}
	rendition, err := service.CreateRendition(ctx, "jianye", asset.ID, "thumbnail")
	if err != nil {
		t.Fatal(err)
	}
	if rendition.Width != 320 || rendition.Height != 240 || rendition.SHA256 == "" || !strings.Contains(rendition.Transform, asset.SHA256) {
		t.Fatalf("unexpected rendition: %#v", rendition)
	}
	if _, err := service.CreateRendition(ctx, "jianye", asset.ID, "unapproved"); err == nil {
		t.Fatal("unapproved rendition kind must be rejected")
	}
	if err := service.AddReference(ctx, "jianye", asset.ID, "product/linen-01"); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, "jianye", asset.ID, "admin", false); err == nil {
		t.Fatal("referenced asset must not be deleted without force")
	}
	if err := service.Delete(ctx, "jianye", asset.ID, "admin", true); err != nil {
		t.Fatal(err)
	}
	events := service.AuditEvents(asset.ID)
	if len(events) < 4 {
		t.Fatalf("audit events must be retained after delete: %#v", events)
	}
	if _, err := service.ReadAuthorized(ctx, "jianye", asset.ID, "production"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted asset must not be readable, got %v", err)
	}
}

func TestWorkflowStateMachineAndScheduling(t *testing.T) {
	ctx := context.Background()
	registry := newRegistry(t)
	repo, _ := NewMemoryRepository(registry)
	service := NewWorkflowService(repo, DefaultWorkflow())
	scope := Scope{ProjectKey: "jianye", ExperienceKey: "buyer-catalog"}
	if _, err := repo.CreateEntry(ctx, scope, CreateEntryInput{Key: "product/a", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: json.RawMessage(`{"sku":"A","name":"A"}`), Actor: "u"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Transition(ctx, scope, "product/a", StatePublished, "u", RolePublisher, "skip"); !errors.Is(err, ErrTransitionDenied) {
		t.Fatalf("draft to published must be denied, got %v", err)
	}
	if _, err := service.Transition(ctx, scope, "product/a", StateInReview, "u", RoleAuthor, "submit"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Transition(ctx, scope, "product/a", StateApproved, "u", RoleReviewer, "ok"); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(time.Hour)
	if _, err := service.Schedule(ctx, scope, "product/a", "publisher-1", RolePublisher, at, "weekend launch"); err != nil {
		t.Fatal(err)
	}
	published, err := service.PublishDue(ctx, scope, time.Now())
	if err != nil || len(published) != 0 {
		t.Fatalf("scheduled entry must not publish before due: %#v err=%v", published, err)
	}
	published, err = service.PublishDue(ctx, scope, at.Add(time.Minute))
	if err != nil || len(published) != 1 {
		t.Fatalf("scheduled entry must publish when due: %#v err=%v", published, err)
	}
	entry, _ := repo.GetEntry(ctx, scope, "product/a")
	if entry.Status != string(StatePublished) || entry.PublishedRevision != 1 {
		t.Fatalf("entry must be published: %#v", entry)
	}
	history := service.History(scope, "product/a")
	if len(history) != 4 {
		t.Fatalf("history must be append-only and complete: %d", len(history))
	}
}

func TestLocalizationExplicitFallbackAndReview(t *testing.T) {
	ctx := context.Background()
	registry := newRegistry(t)
	repo, _ := NewMemoryRepository(registry)
	loc := NewLocalizationService(repo, registry)
	scope := Scope{ProjectKey: "jianye", ExperienceKey: "buyer-catalog"}
	payload := json.RawMessage(`{"sku":"A","name":"Linen"}`)
	entry, err := repo.CreateEntry(ctx, scope, CreateEntryInput{Key: "product/a", ContentType: "b2b.product", ContentTypeVersion: "1.0.0", Payload: payload, Actor: "u"})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateLocale("zh-cn"); err == nil {
		t.Fatal("invalid BCP 47 tag must be rejected")
	}
	if _, err := loc.SetVariant(ctx, scope, entry.Key, "en", "en", 1, payload, ""); err == nil {
		t.Fatal("variant locale equal to source locale must be rejected")
	}
	translated := json.RawMessage(`{"sku":"A","name":"亚麻"}`)
	variant, err := loc.SetVariant(ctx, scope, entry.Key, "zh-CN", "en", 1, translated, "en")
	if err != nil {
		t.Fatal(err)
	}
	if variant.Status != TranslationDraft || !variant.Translated {
		t.Fatalf("unexpected variant: %#v", variant)
	}
	if _, err := loc.ApproveLocale(ctx, scope, entry.Key, "zh-CN", "approver"); err == nil {
		t.Fatal("unreviewed variant must not be approved")
	}
	if _, err := loc.MarkReviewed(ctx, scope, entry.Key, "zh-CN", "reviewer-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := loc.ApproveLocale(ctx, scope, entry.Key, "zh-CN", "approver-1"); err != nil {
		t.Fatal(err)
	}
	resolved, err := loc.Resolve(ctx, scope, entry.Key, "zh-CN")
	if err != nil || resolved.FallbackUsed || resolved.EffectiveStatus != TranslationApproved {
		t.Fatalf("approved locale must resolve directly: %#v err=%v", resolved, err)
	}
	// 未翻译的 locale 显式回退：不得报告为已翻译或已批准。
	fallbackResolved, err := loc.Resolve(ctx, scope, entry.Key, "ja")
	if err != nil {
		t.Fatal(err)
	}
	if !fallbackResolved.FallbackUsed || fallbackResolved.EffectiveStatus != TranslationFallback {
		t.Fatalf("missing locale must fall back explicitly: %#v", fallbackResolved)
	}
	if fallbackResolved.Variant != nil && fallbackResolved.Variant.Status != TranslationFallback {
		t.Fatalf("fallback variant must not inherit approved status: %#v", fallbackResolved.Variant)
	}
	if variants := loc.ListVariants(scope, entry.Key); len(variants) != 1 {
		t.Fatalf("unexpected variants: %#v", variants)
	}
}
