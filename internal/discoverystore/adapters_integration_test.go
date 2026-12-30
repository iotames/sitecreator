package discoverystore

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/discovery"
	"github.com/iotames/sitecreator/lib/discovery/adapters"
)

func TestAdaptersPersistThroughEvidenceServiceWithSnapshotsAndAnchors(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	env := openEvidenceEnvironment(t, filepath.Join(dir, "evidence.db"), filepath.Join(dir, "objects"))
	defer func() { _ = env.db.Close() }()
	if err := env.store.CreateSource(ctx, testSource("demo", "reference")); err != nil {
		t.Fatal(err)
	}
	sink, err := adapters.NewServiceSink("demo", "reference", env.service)
	if err != nil {
		t.Fatal(err)
	}
	openapiPath := filepath.Join("..", "..", "lib", "discovery", "adapters", "testdata", "sources", "api", "openapi.json")
	openapi, err := os.ReadFile(openapiPath)
	if err != nil {
		t.Fatal(err)
	}
	capturedAt := time.Date(2026, 12, 30, 3, 4, 5, 0, time.UTC)
	result, err := (adapters.OpenAPIAdapter{}).Adapt(ctx, adapters.Input{
		Location: "https://example.com/openapi.json", Filename: "openapi.json", MIME: "application/json",
		Content: openapi, RightsState: discovery.RightsCleared,
		Snapshot: adapters.SnapshotInfo{Version: "1.0.0", ETag: "etag-openapi", CapturedAt: capturedAt},
	}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if result.Captures != 1 || result.Findings != 3 {
		t.Fatalf("openapi integration result = %#v", result)
	}
	captures, err := env.service.ListCaptures(ctx, "demo", "reference")
	if err != nil || len(captures) != 1 {
		t.Fatalf("captures = %#v, err=%v", captures, err)
	}
	if !strings.Contains(string(captures[0].Metadata), `"etag":"etag-openapi"`) ||
		!strings.Contains(string(captures[0].Metadata), `"source_version":"1.0.0"`) ||
		!strings.Contains(string(captures[0].Metadata), `"format":"openapi"`) {
		t.Fatalf("capture metadata = %s", captures[0].Metadata)
	}
	findings, err := env.service.ListFindings(ctx, "demo", captures[0].ID)
	if err != nil || len(findings) != 3 {
		t.Fatalf("findings = %#v, err=%v", findings, err)
	}
	foundOperation := false
	for _, finding := range findings {
		if finding.Anchor.OperationID == "listProducts" && finding.Anchor.Kind == discovery.AnchorAPI {
			foundOperation = true
		}
	}
	if !foundOperation {
		t.Fatalf("operation anchor not persisted: %#v", findings)
	}

	repositoryFile, err := os.ReadFile(filepath.Join("..", "..", "lib", "discovery", "adapters", "testdata", "sources", "repository", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	repositoryResult, err := (adapters.RepositoryAdapter{}).Adapt(ctx, adapters.Input{
		Location: "https://github.com/example/catalog", RightsState: discovery.RightsCleared,
		Repository: &adapters.RepositorySnapshot{
			Commit: "0123456789abcdef", Tree: "tree-abc", CapturedAt: capturedAt,
			Files: []adapters.RepositoryFile{{Path: "src/main.go", Content: repositoryFile}},
		},
	}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if repositoryResult.Captures != 1 || repositoryResult.Findings != 3 {
		t.Fatalf("repository integration result = %#v", repositoryResult)
	}
	allCaptures, err := env.service.ListCaptures(ctx, "demo", "reference")
	if err != nil || len(allCaptures) != 2 {
		t.Fatalf("all captures = %#v, err=%v", allCaptures, err)
	}
	repositoryCapture, err := env.service.GetCapture(ctx, "demo", allCaptures[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	var repositoryFindings []discovery.EvidenceFinding
	for _, capture := range allCaptures {
		if strings.Contains(capture.Location, "@0123456789abcdef/") {
			repositoryCapture = capture
			repositoryFindings, err = env.service.ListFindings(ctx, "demo", capture.ID)
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	_ = repositoryCapture
	foundSymbol := false
	for _, finding := range repositoryFindings {
		if finding.Kind == "repository.symbol" && finding.Anchor.Path == "src/main.go" &&
			finding.Anchor.Commit == "0123456789abcdef" && finding.Anchor.Line == 7 {
			foundSymbol = true
		}
	}
	if !foundSymbol {
		t.Fatalf("repository symbol anchor not persisted: %#v", repositoryFindings)
	}
}
