package cmsstore

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/rendering"
)

func TestAssetLifecycleAndSlotBinding(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if _, err := store.Seed(ctx, "example", testSiteContent(), testPageContent(), "seed"); err != nil {
		t.Fatalf("Seed: %v", err)
	}
	sha := strings.Repeat("a", 64)
	asset := AssetRecord{
		ProjectKey: "example", SHA256: sha, Filename: "logo.png", Mime: "image/png",
		Size: 2048, Width: 320, Height: 80, URL: "/static/uploads/" + sha + ".png", CreatedBy: "admin",
	}
	created, isNew, err := store.CreateAsset(ctx, asset)
	if err != nil || !isNew || created.ID == 0 || created.CreatedAt.IsZero() {
		t.Fatalf("CreateAsset() new=%v record=%+v err=%v", isNew, created, err)
	}
	again, isNew, err := store.CreateAsset(ctx, asset)
	if err != nil || isNew || again.ID != created.ID {
		t.Fatalf("duplicate CreateAsset() should reuse existing: new=%v record=%+v err=%v", isNew, again, err)
	}
	items, err := store.ListAssets(ctx, "example")
	if err != nil || len(items) != 1 || items[0].ID != created.ID {
		t.Fatalf("ListAssets() = %+v, err=%v", items, err)
	}
	invalid := asset
	invalid.SHA256 = strings.Repeat("b", 64)
	invalid.Mime = "image/svg+xml"
	invalid.URL = "/static/uploads/" + invalid.SHA256 + ".svg"
	if _, _, err := store.CreateAsset(ctx, invalid); err == nil {
		t.Fatal("CreateAsset() should reject SVG uploads")
	}

	site, err := store.SetAssetSlot(ctx, "example", rendering.BrandSlotLogo, created.URL, "admin")
	if err != nil {
		t.Fatalf("SetAssetSlot: %v", err)
	}
	if site.Version != 2 || site.Document.AssetSlots[rendering.BrandSlotLogo] != created.URL {
		t.Fatalf("slot binding mismatch: version=%d slots=%v", site.Version, site.Document.AssetSlots)
	}
	if _, err := store.SetAssetSlot(ctx, "example", "javascript:alert(1)", created.URL, "admin"); err == nil {
		t.Fatal("SetAssetSlot() should reject non-static slot key")
	}
	if _, err := store.SetAssetSlot(ctx, "example", rendering.BrandSlotLogo, "https://evil.example/x.png", "admin"); err == nil {
		t.Fatal("SetAssetSlot() should reject external asset URL")
	}
	site, err = store.SetAssetSlot(ctx, "example", rendering.BrandSlotLogo, "", "admin")
	if err != nil {
		t.Fatalf("clear slot: %v", err)
	}
	if site.Version != 3 {
		t.Fatalf("clear slot should bump site version, got %d", site.Version)
	}
	if _, exists := site.Document.AssetSlots[rendering.BrandSlotLogo]; exists {
		t.Fatalf("slot should be removed after clear: %v", site.Document.AssetSlots)
	}

	deleted, err := store.DeleteAsset(ctx, "example", created.ID)
	if err != nil || deleted.ID != created.ID {
		t.Fatalf("DeleteAsset() = %+v, err=%v", deleted, err)
	}
	if _, err := store.GetAsset(ctx, "example", created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetAsset() after delete err=%v", err)
	}
	if _, err := store.DeleteAsset(ctx, "example", created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DeleteAsset() err=%v", err)
	}
}
