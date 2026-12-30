package discoverystore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/discovery"
	_ "modernc.org/sqlite"
)

type evidenceTestEnvironment struct {
	store   *Store
	db      *db.DB
	service *discovery.EvidenceService
	objects *LocalObjectStore
}

func openEvidenceEnvironment(t *testing.T, databasePath, objectRoot string) *evidenceTestEnvironment {
	t.Helper()
	database, err := db.Open("sqlite", databasePath, nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := New(database)
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	local, err := storage.NewLocal(objectRoot, 1<<20)
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	objects, err := NewLocalObjectStore(local)
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	service, err := discovery.NewEvidenceService(store, store, objects)
	if err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	return &evidenceTestEnvironment{store: store, db: database, service: service, objects: objects}
}

func TestEvidenceServicePersistsCaptureAssetsEdgesFindingsAndRecovers(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	databasePath := filepath.Join(dir, "evidence.db")
	objectRoot := filepath.Join(dir, "objects")
	env := openEvidenceEnvironment(t, databasePath, objectRoot)
	if err := env.store.CreateSource(ctx, testSource("demo", "reference")); err != nil {
		t.Fatal(err)
	}
	page := []byte("<html><body>same reference content</body></html>")
	first, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "reference", Location: "https://example.com/", FinalLocation: "https://example.com/home",
		MIME: "text/html", ExtractorVersion: "capture/http@1", RightsState: discovery.RightsCleared,
		HTTPStatus: 200, Content: bytes.NewReader(page), Metadata: []byte(`{"title":"Home"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "reference", Location: "https://example.com/home?copy=1", MIME: "text/html",
		ExtractorVersion: "capture/http@1", RightsState: discovery.RightsRestricted,
		Content: bytes.NewReader(page),
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(page)
	wantSHA := hex.EncodeToString(sum[:])
	if first.SHA256 != wantSHA || second.SHA256 != wantSHA || first.ObjectKey != second.ObjectKey {
		t.Fatalf("content dedupe failed: first=%#v second=%#v", first, second)
	}
	if first.ID == second.ID {
		t.Fatal("distinct captures must retain distinct immutable ids")
	}
	listed, err := env.service.ListCaptures(ctx, "demo", "reference")
	if err != nil || len(listed) != 2 {
		t.Fatalf("ListCaptures = %#v, err=%v", listed, err)
	}

	image := []byte("not-a-real-image-but-stable-bytes")
	asset, err := env.service.CaptureAsset(ctx, "demo", discovery.AssetInput{
		CaptureID: first.ID, Location: "https://example.com/static/hero.png", AssetKind: "image",
		MIME: "image/png", ExtractorVersion: "capture/http@1", RightsState: discovery.RightsCleared,
		Content: bytes.NewReader(image),
	})
	if err != nil {
		t.Fatal(err)
	}
	duplicateAsset, err := env.service.CaptureAsset(ctx, "demo", discovery.AssetInput{
		CaptureID: second.ID, Location: "https://example.com/static/hero-copy.png", AssetKind: "image",
		MIME: "image/png", ExtractorVersion: "capture/http@1", RightsState: discovery.RightsCleared,
		Content: bytes.NewReader(image),
	})
	if err != nil {
		t.Fatal(err)
	}
	if asset.ObjectKey != duplicateAsset.ObjectKey || asset.ID == duplicateAsset.ID {
		t.Fatal("asset dedupe must share object bytes while keeping source relations")
	}

	edge, err := env.service.AddCrawlEdge(ctx, "demo", discovery.CrawlEdge{
		SourceKey: "reference", FromLocation: "https://example.com/", ToLocation: "https://example.com/about",
		Relation: "link", Status: "skipped", SkipReason: "max-pages", Depth: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	finding, err := env.service.AddFinding(ctx, "demo", discovery.EvidenceFinding{
		CaptureID: first.ID, Kind: "page.hero", Statement: "Home contains a hero heading",
		Anchor: discovery.EvidenceAnchor{
			Kind: discovery.AnchorDOM, URL: "https://example.com/", Selector: "main > section.hero",
		},
		Details: []byte(`{"heading":"Reference"}`), ExtractorVersion: "analysis/html@1",
		RightsState: discovery.RightsCleared,
	})
	if err != nil {
		t.Fatal(err)
	}

	capture, reader, err := env.service.OpenCapture(ctx, "demo", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(reader)
	if err != nil {
		_ = reader.Close()
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if capture.ID != first.ID || !bytes.Equal(content, page) {
		t.Fatalf("downloaded capture = %q", content)
	}

	if err := env.db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openEvidenceEnvironment(t, databasePath, objectRoot)
	defer func() { _ = reopened.db.Close() }()
	recoveredCapture, err := reopened.service.GetCapture(ctx, "demo", first.ID)
	if err != nil || recoveredCapture.SHA256 != wantSHA {
		t.Fatalf("recovered capture = %#v, err=%v", recoveredCapture, err)
	}
	recoveredFindings, err := reopened.service.ListFindings(ctx, "demo", first.ID)
	if err != nil || len(recoveredFindings) != 1 || recoveredFindings[0].ID != finding.ID ||
		recoveredFindings[0].Anchor.Selector != "main > section.hero" {
		t.Fatalf("recovered findings = %#v, err=%v", recoveredFindings, err)
	}
	recoveredAssets, err := reopened.service.ListAssets(ctx, "demo", first.ID)
	if err != nil || len(recoveredAssets) != 1 || recoveredAssets[0].ID != asset.ID {
		t.Fatalf("recovered assets = %#v, err=%v", recoveredAssets, err)
	}
	recoveredEdges, err := reopened.service.ListCrawlEdges(ctx, "demo", "reference")
	if err != nil || len(recoveredEdges) != 1 || recoveredEdges[0].ID != edge.ID {
		t.Fatalf("recovered edges = %#v, err=%v", recoveredEdges, err)
	}
	_, recoveredReader, err := reopened.service.OpenCapture(ctx, "demo", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	recoveredContent, err := io.ReadAll(recoveredReader)
	if err != nil {
		_ = recoveredReader.Close()
		t.Fatal(err)
	}
	_ = recoveredReader.Close()
	if !bytes.Equal(recoveredContent, page) {
		t.Fatal("recovered object bytes do not match capture")
	}

	other, err := reopened.service.ListCaptures(ctx, "other", "reference")
	if err != nil || len(other) != 0 {
		t.Fatalf("cross-project list = %#v, err=%v", other, err)
	}
	if _, err := reopened.service.GetCapture(ctx, "other", first.ID); !errors.Is(err, discovery.ErrNotFound) {
		t.Fatalf("cross-project capture error = %v, want ErrNotFound", err)
	}
	if _, err := reopened.service.AddFinding(ctx, "other", discovery.EvidenceFinding{
		CaptureID: first.ID, Kind: "x", Statement: "must not cross project",
		Anchor:           discovery.EvidenceAnchor{Kind: discovery.AnchorPage, URL: "https://example.com/"},
		ExtractorVersion: "analysis/html@1",
	}); !errors.Is(err, discovery.ErrNotFound) {
		t.Fatalf("cross-project finding error = %v, want ErrNotFound", err)
	}
}

func TestEvidenceRetentionLimitsRightsAndReferences(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	env := openEvidenceEnvironment(t, filepath.Join(dir, "evidence.db"), filepath.Join(dir, "objects"))
	defer func() { _ = env.db.Close() }()
	small := testSource("demo", "small")
	small.Limits = discovery.Limits{MaxPages: 1, MaxDepth: 0, MaxAssets: 1, TimeoutMillis: 1000, MaxPageBytes: 4, MaxAssetBytes: 4, MaxTotalBytes: 64}
	if err := env.store.CreateSource(ctx, small); err != nil {
		t.Fatal(err)
	}
	if err := env.store.CreateSource(ctx, testSource("demo", "reference")); err != nil {
		t.Fatal(err)
	}

	if _, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "small", Location: "https://example.com/large", MIME: "text/html",
		ExtractorVersion: "capture/http@1", Content: strings.NewReader("12345"),
	}); !errors.Is(err, discovery.ErrLimitExceeded) {
		t.Fatalf("oversized capture error = %v, want ErrLimitExceeded", err)
	}
	if items, err := env.service.ListCaptures(ctx, "demo", "small"); err != nil || len(items) != 0 {
		t.Fatalf("oversized capture was persisted: %#v, err=%v", items, err)
	}
	if _, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "reference", Location: "https://example.com/", MIME: "text/html",
		ExtractorVersion: "capture/http@1", RightsState: discovery.RightsProhibited,
		Content: strings.NewReader("prohibited"),
	}); !errors.Is(err, discovery.ErrRightsProhibited) {
		t.Fatalf("prohibited capture error = %v, want ErrRightsProhibited", err)
	}

	legal, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "reference", Location: "https://example.com/legal", MIME: "text/html",
		ExtractorVersion: "capture/http@1", LegalHold: true, Content: strings.NewReader("legal hold"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.service.DeleteCapture(ctx, "demo", legal.ID); !errors.Is(err, discovery.ErrRetentionHold) {
		t.Fatalf("legal hold delete error = %v, want ErrRetentionHold", err)
	}
	future := time.Now().UTC().Add(time.Hour)
	retained, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "reference", Location: "https://example.com/retained", MIME: "text/html",
		ExtractorVersion: "capture/http@1", RetainUntil: &future, Content: strings.NewReader("retained"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.service.DeleteCapture(ctx, "demo", retained.ID); !errors.Is(err, discovery.ErrRetentionHold) {
		t.Fatalf("unexpired retention delete error = %v, want ErrRetentionHold", err)
	}

	referenced, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "reference", Location: "https://example.com/referenced", MIME: "text/html",
		ExtractorVersion: "capture/http@1", Content: strings.NewReader("referenced"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.service.AddFinding(ctx, "demo", discovery.EvidenceFinding{
		CaptureID: referenced.ID, Kind: "page", Statement: "keeps capture alive",
		Anchor:           discovery.EvidenceAnchor{Kind: discovery.AnchorPage, URL: "https://example.com/referenced"},
		ExtractorVersion: "analysis/html@1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.service.DeleteCapture(ctx, "demo", referenced.ID); !errors.Is(err, discovery.ErrEvidenceReferenced) {
		t.Fatalf("referenced capture delete error = %v, want ErrEvidenceReferenced", err)
	}

	deletable, err := env.service.CaptureForProject(ctx, "demo", discovery.CaptureInput{
		SourceKey: "reference", Location: "https://example.com/deletable", MIME: "text/html",
		ExtractorVersion: "capture/http@1", Content: strings.NewReader("unique deletable content"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !env.objects.Exists(deletable.ObjectKey) {
		t.Fatal("capture object was not stored")
	}
	if err := env.service.DeleteCapture(ctx, "demo", deletable.ID); err != nil {
		t.Fatalf("delete eligible capture: %v", err)
	}
	if env.objects.Exists(deletable.ObjectKey) {
		t.Fatal("unreferenced object was not removed after deletion")
	}
	if _, err := env.service.GetCapture(ctx, "demo", deletable.ID); !errors.Is(err, discovery.ErrNotFound) {
		t.Fatalf("deleted capture error = %v, want ErrNotFound", err)
	}
}
