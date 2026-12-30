package contentstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/content"
)

func makeTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 80, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func seedEntry(t *testing.T, ctx context.Context, store *Store, scope content.Scope, key string) {
	t.Helper()
	if err := store.RegisterContentType(ctx, testContentType("1.0.0")); err != nil {
		t.Fatalf("RegisterContentType: %v", err)
	}
	if _, err := store.CreateEntry(ctx, scope, content.CreateEntryInput{
		Key: key, ContentType: "fabric", ContentTypeVersion: "1.0.0",
		Payload: json.RawMessage(`{"name":"Cotton"}`), Actor: "alice",
	}); err != nil {
		t.Fatalf("CreateEntry: %v", err)
	}
}

func TestWorkflowPersistsTransitionsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "content.db")
	scope := content.Scope{ProjectKey: "jianye", ExperienceKey: "site"}

	store, database := openTestStore(t, dsn, content.NewRegistry())
	seedEntry(t, ctx, store, scope, "fabric-a")
	workflow := content.NewWorkflowServiceWithStore(store, content.DefaultWorkflow(), store)

	if _, err := workflow.Transition(ctx, scope, "fabric-a", content.StatePublished, "u", content.RolePublisher, "skip"); !errors.Is(err, content.ErrTransitionDenied) {
		t.Fatalf("draft to published must be denied, got %v", err)
	}
	if _, err := workflow.Transition(ctx, scope, "fabric-a", content.StateInReview, "u", content.RoleAuthor, "submit"); err != nil {
		t.Fatalf("Transition in_review: %v", err)
	}
	if _, err := workflow.Transition(ctx, scope, "fabric-a", content.StateApproved, "u", content.RoleReviewer, "ok"); err != nil {
		t.Fatalf("Transition approved: %v", err)
	}
	due := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	if _, err := workflow.Schedule(ctx, scope, "fabric-a", "publisher-1", content.RolePublisher, due, "weekend launch"); err != nil {
		t.Fatalf("Schedule: %v", err)
	}
	published, err := workflow.PublishDue(ctx, scope, time.Now())
	if err != nil || len(published) != 0 {
		t.Fatalf("scheduled entry must not publish before due: %+v err=%v", published, err)
	}
	published, err = workflow.PublishDue(ctx, scope, due.Add(time.Minute))
	if err != nil || len(published) != 1 {
		t.Fatalf("scheduled entry must publish when due: %+v err=%v", published, err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	restarted := content.NewRegistry()
	store2, database2 := openTestStore(t, dsn, restarted)
	defer func() { _ = database2.Close() }()
	entry, err := store2.GetEntry(ctx, scope, "fabric-a")
	if err != nil {
		t.Fatalf("GetEntry after restart: %v", err)
	}
	if entry.Status != string(content.StatePublished) || entry.PublishedRevision != 1 {
		t.Fatalf("published state not restored: %+v", entry)
	}
	workflow2 := content.NewWorkflowServiceWithStore(store2, content.DefaultWorkflow(), store2)
	history := workflow2.History(scope, "fabric-a")
	if len(history) != 4 {
		t.Fatalf("transition history must persist append-only: %d %+v", len(history), history)
	}
	if history[0].From != content.StateDraft || history[0].To != content.StateInReview || history[3].To != content.StatePublished {
		t.Fatalf("unexpected transition order: %+v", history)
	}
	if history[2].ScheduledFor == nil || !history[2].ScheduledFor.Equal(due) {
		t.Fatalf("scheduled_for not restored: %+v", history[2])
	}
}

func TestLocalizationPersistsVariantsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "content.db")
	scope := content.Scope{ProjectKey: "jianye", ExperienceKey: "site"}

	registry := content.NewRegistry()
	store, database := openTestStore(t, dsn, registry)
	seedEntry(t, ctx, store, scope, "fabric-a")
	loc := content.NewLocalizationServiceWithStore(store, registry, store)

	translated := json.RawMessage(`{"name":"棉"}`)
	if _, err := loc.SetVariant(ctx, scope, "fabric-a", "zh-CN", "en", 1, translated, "en"); err != nil {
		t.Fatalf("SetVariant: %v", err)
	}
	if _, err := loc.ApproveLocale(ctx, scope, "fabric-a", "zh-CN", "approver"); err == nil {
		t.Fatal("unreviewed variant must not be approved")
	}
	if _, err := loc.MarkReviewed(ctx, scope, "fabric-a", "zh-CN", "reviewer-1"); err != nil {
		t.Fatalf("MarkReviewed: %v", err)
	}
	if _, err := loc.ApproveLocale(ctx, scope, "fabric-a", "zh-CN", "approver-1"); err != nil {
		t.Fatalf("ApproveLocale: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	registry2 := content.NewRegistry()
	store2, database2 := openTestStore(t, dsn, registry2)
	defer func() { _ = database2.Close() }()
	loc2 := content.NewLocalizationServiceWithStore(store2, registry2, store2)

	resolved, err := loc2.Resolve(ctx, scope, "fabric-a", "zh-CN")
	if err != nil || resolved.FallbackUsed || resolved.EffectiveStatus != content.TranslationApproved {
		t.Fatalf("approved locale must resolve directly after restart: %+v err=%v", resolved, err)
	}
	if resolved.Variant == nil || resolved.Variant.Reviewer != "reviewer-1" || resolved.Variant.ReviewedAt == nil {
		t.Fatalf("review metadata not restored: %+v", resolved.Variant)
	}
	if string(resolved.Variant.Payload) != string(translated) {
		t.Fatalf("payload not restored: %s", resolved.Variant.Payload)
	}
	fallback, err := loc2.Resolve(ctx, scope, "fabric-a", "ja")
	if err != nil {
		t.Fatalf("Resolve fallback: %v", err)
	}
	if !fallback.FallbackUsed || fallback.EffectiveStatus != content.TranslationFallback {
		t.Fatalf("missing locale must fall back explicitly: %+v", fallback)
	}
	if fallback.Variant != nil && fallback.Variant.Status != content.TranslationFallback {
		t.Fatalf("fallback variant must not inherit approved status: %+v", fallback.Variant)
	}
	if variants := loc2.ListVariants(scope, "fabric-a"); len(variants) != 1 {
		t.Fatalf("unexpected variants after restart: %+v", variants)
	}
}

func TestAssetServicePersistsMetadataAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "content.db")
	project := "jianye"
	blobs := content.NewMemoryBlobStore()

	store, database := openTestStore(t, dsn, content.NewRegistry())
	service := content.NewAssetServiceWithStore(blobs, content.DefaultUploadPolicy(), store)
	imageBytes := makeTestPNG(t, 800, 600)
	asset, err := service.Upload(ctx, project, "editor-1", "photo.png", "image/png", imageBytes, "capture:jianye", content.Rights{Status: content.RightsUnknown})
	if err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if err := service.SetRights(ctx, project, asset.ID, "rights-1", content.Rights{
		License: "owned", AllowedUses: []string{"production"}, Status: content.RightsCleared,
	}); err != nil {
		t.Fatalf("SetRights: %v", err)
	}
	if err := service.AddReference(ctx, project, asset.ID, "product/linen-01"); err != nil {
		t.Fatalf("AddReference: %v", err)
	}
	if _, err := service.CreateRendition(ctx, project, asset.ID, "thumbnail"); err != nil {
		t.Fatalf("CreateRendition: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	store2, database2 := openTestStore(t, dsn, content.NewRegistry())
	defer func() { _ = database2.Close() }()
	service2 := content.NewAssetServiceWithStore(blobs, content.DefaultUploadPolicy(), store2)

	restored, err := service2.Get(ctx, project, asset.ID)
	if err != nil {
		t.Fatalf("Get after restart: %v", err)
	}
	if restored.Status != "active" || restored.Rights.Status != content.RightsCleared || restored.Rights.Reviewer != "rights-1" {
		t.Fatalf("asset metadata not restored: %+v", restored)
	}
	if restored.Rights.ReviewedAt == nil {
		t.Fatal("reviewed_at not restored")
	}
	if _, err := service2.ReadAuthorized(ctx, project, asset.ID, "production"); err != nil {
		t.Fatalf("cleared rights must allow production after restart: %v", err)
	}
	if refs := service2.References(asset.ID); len(refs) != 1 || refs[0] != "product/linen-01" {
		t.Fatalf("references not restored: %+v", refs)
	}
	if renditions := service2.ListRenditions(asset.ID); len(renditions) != 1 || renditions[0].Width != 320 || renditions[0].Height != 240 {
		t.Fatalf("renditions not restored: %+v", renditions)
	}
	if err := service2.Delete(ctx, project, asset.ID, "admin", false); err == nil {
		t.Fatal("referenced asset must not be deleted without force")
	}
	service2.RemoveReference(project, asset.ID, "product/linen-01")
	if err := service2.Delete(ctx, project, asset.ID, "admin", true); err != nil {
		t.Fatalf("Delete force: %v", err)
	}
	if err := database2.Close(); err != nil {
		t.Fatal(err)
	}

	store3, database3 := openTestStore(t, dsn, content.NewRegistry())
	defer func() { _ = database3.Close() }()
	service3 := content.NewAssetServiceWithStore(blobs, content.DefaultUploadPolicy(), store3)
	deleted, err := service3.Get(ctx, project, asset.ID)
	if err != nil {
		t.Fatalf("Get deleted asset: %v", err)
	}
	if deleted.Status != "deleted" {
		t.Fatalf("soft delete not persisted: %+v", deleted)
	}
	if _, err := service3.ReadAuthorized(ctx, project, asset.ID, "preview"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("deleted asset must not be readable, got %v", err)
	}
	events := service3.AuditEvents(asset.ID)
	if len(events) < 3 {
		t.Fatalf("audit events must persist after delete: %+v", events)
	}
	if events[0].Action != "upload" || events[len(events)-1].Action != "delete" {
		t.Fatalf("unexpected audit order: %+v", events)
	}
	next, err := service3.Upload(ctx, project, "editor-2", "photo2.png", "image/png", imageBytes, "capture:jianye", content.Rights{Status: content.RightsUnknown})
	if err != nil {
		t.Fatalf("second Upload: %v", err)
	}
	if next.ID == asset.ID {
		t.Fatalf("asset sequence must not collide after restart: %s", next.ID)
	}
}
