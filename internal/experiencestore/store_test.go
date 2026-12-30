package experiencestore

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/experience"
	_ "modernc.org/sqlite"
)

func openTestBlueprintStore(t *testing.T, dsn string, catalog *experience.Catalog) (*Store, *db.DB) {
	t.Helper()
	database, err := db.Open("sqlite", dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := New(database, catalog)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return store, database
}

func demoBlueprint() experience.Blueprint {
	blueprint := experience.Fixtures()[0]
	blueprint.ProjectKey = "demo"
	return blueprint
}

func TestBlueprintStorePersistsVersionsAndGovernanceAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "blueprint.db")
	catalog := experience.BuiltinCatalog()

	store, database := openTestBlueprintStore(t, dsn, catalog)
	blueprint := demoBlueprint()
	first, err := store.CreateCandidate(ctx, experience.CandidateInput{Blueprint: blueprint, CreatedBy: "alice", Note: "首个候选"})
	if err != nil {
		t.Fatalf("CreateCandidate: %v", err)
	}
	if first.Version != 1 || first.Status != experience.VersionCandidate || first.Digest == "" || first.CreatedBy != "alice" {
		t.Fatalf("unexpected candidate: %+v", first)
	}
	if _, err := store.CreateCandidate(ctx, experience.CandidateInput{Blueprint: blueprint, CreatedBy: "alice"}); !errors.Is(err, experience.ErrBlueprintDuplicate) {
		t.Fatalf("identical candidate must be rejected, got %v", err)
	}
	updated := blueprint
	updated.Name = updated.Name + " v2"
	updated.Goals = append([]experience.Goal(nil), blueprint.Goals...)
	updated.Goals[0].Description = updated.Goals[0].Description + "（修订）"
	second, err := store.CreateCandidate(ctx, experience.CandidateInput{Blueprint: updated, CreatedBy: "bob", FromVersion: 1, Note: "修订目标"})
	if err != nil {
		t.Fatalf("CreateCandidate v2: %v", err)
	}
	if second.Version != 2 || second.FromVersion != 1 {
		t.Fatalf("unexpected second candidate: %+v", second)
	}

	gov := experience.NewBlueprintGovernanceWithStore(store, store)
	humanApprover := experience.Actor{ID: "admin", Kind: experience.ActorHuman, Roles: []string{experience.RoleBlueprintApprover}}
	agentActor := experience.Actor{ID: "agent-1", Kind: experience.ActorAgent}
	if _, err := gov.Review(ctx, agentActor, "demo", first.ExperienceKey, 1, first.Digest, experience.DecisionApprove, "agent cannot approve", "1"); !errors.Is(err, experience.ErrApprovalDenied) {
		t.Fatalf("agent approval must be denied, got %v", err)
	}
	if _, err := gov.Review(ctx, humanApprover, "demo", first.ExperienceKey, 1, "wrong-digest", experience.DecisionApprove, "bad digest", "1"); !errors.Is(err, experience.ErrDigestMismatch) {
		t.Fatalf("digest mismatch must be rejected, got %v", err)
	}
	record, err := gov.Review(ctx, humanApprover, "demo", first.ExperienceKey, 1, first.Digest, experience.DecisionApprove, "批准 v1", "1")
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	if record.ID != "bg-1" || record.Actor.ID != "admin" || record.Digest != first.Digest {
		t.Fatalf("unexpected governance record: %+v", record)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	store2, database2 := openTestBlueprintStore(t, dsn, experience.BuiltinCatalog())
	defer func() { _ = database2.Close() }()
	got, err := store2.Get(ctx, "demo", first.ExperienceKey, 1)
	if err != nil {
		t.Fatalf("Get after restart: %v", err)
	}
	if got.Digest != first.Digest || got.Blueprint.Name != blueprint.Name {
		t.Fatalf("version not restored: %+v", got)
	}
	latest, err := store2.Latest(ctx, "demo", first.ExperienceKey)
	if err != nil || latest.Version != 2 || latest.Blueprint.Name != updated.Name {
		t.Fatalf("Latest after restart: %+v err=%v", latest, err)
	}
	versions, err := store2.List(ctx, "demo", first.ExperienceKey)
	if err != nil || len(versions) != 2 {
		t.Fatalf("List after restart: %v err=%v", versions, err)
	}

	gov2 := experience.NewBlueprintGovernanceWithStore(store2, store2)
	records := gov2.Records("demo", first.ExperienceKey)
	if len(records) != 1 || records[0].ID != "bg-1" || records[0].Actor.Kind != experience.ActorHuman || len(records[0].Actor.Roles) != 1 {
		t.Fatalf("governance not restored: %+v", records)
	}
	if !gov2.IsApproved("demo", first.ExperienceKey, 1, first.Digest) {
		t.Fatal("approved version must stay approved after restart")
	}
	if gov2.IsApproved("demo", first.ExperienceKey, 2, second.Digest) {
		t.Fatal("unapproved version must not be approved")
	}
	summary, err := gov2.Summary(ctx, "demo", first.ExperienceKey, 1, experience.BuiltinCatalog())
	if err != nil || !summary.Approved || len(summary.History) != 1 {
		t.Fatalf("summary after restart: %+v err=%v", summary, err)
	}
	comment, err := gov2.Review(ctx, humanApprover, "demo", first.ExperienceKey, 2, second.Digest, experience.DecisionComment, "继续完善", "")
	if err != nil {
		t.Fatalf("comment review: %v", err)
	}
	if comment.ID != "bg-2" || comment.PolicyVersion != "1" {
		t.Fatalf("unexpected second governance record: %+v", comment)
	}
}
