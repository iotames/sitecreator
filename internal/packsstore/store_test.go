package packsstore

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
	"github.com/iotames/sitecreator/lib/solutionpacks/upgrade"
	_ "modernc.org/sqlite"
)

func openPacksStore(t *testing.T, dsn string) (*Store, *db.DB) {
	t.Helper()
	database, err := db.Open("sqlite", dsn, nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := New(database)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return store, database
}

func closePacksDB(t *testing.T, database *db.DB) {
	t.Helper()
	if err := database.Close(); err != nil {
		t.Errorf("close database: %v", err)
	}
}

func packManifest(key, version, description string, requires ...manifest.Dependency) manifest.Manifest {
	return manifest.Manifest{
		Key: key, Version: version, Kind: manifest.KindSolution, Owner: "iotames", License: "Apache-2.0",
		Description: description,
		Compatibility: manifest.Compatibility{
			ExperienceKinds: []string{"catalog"}, Channels: []string{"web"},
			SiteCreatorAPI: ">=1.0.0 <2.0.0", Runtime: ">=1.0.0 <2.0.0",
		},
		Requires: requires,
		Provides: manifest.Content{Tools: []string{key + ".use"}},
	}
}

func packHost() manifest.HostRequirements {
	return manifest.HostRequirements{
		ExperienceKind: "catalog", Channel: "web", SiteCreatorAPI: "1.1.0", Runtime: "1.2.0",
	}
}

func humanPackApproval(plan upgrade.Plan) upgrade.Approval {
	return upgrade.Approval{
		PlanDigest: plan.Digest, Approver: "admin", Role: upgrade.RolePackApprover,
		ActorKind: upgrade.ActorHuman, ApprovedAt: time.Now().UTC(),
	}
}

func TestPackRegistryActivationPersistsAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.ToSlash(filepath.Join(t.TempDir(), "packs.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	store, database := openPacksStore(t, dsn)
	reg, err := registry.NewWithRepository(ctx, store)
	if err != nil {
		t.Fatalf("NewWithRepository: %v", err)
	}
	base := packManifest("b2b-base", "1.0.0", "base catalog capabilities")
	root := packManifest("textile-pack", "1.0.0", "textile catalog extension", manifest.Dependency{Key: "b2b-base", Range: "^1.0.0"})
	for _, item := range []manifest.Manifest{base, root, root} {
		if err := reg.RegisterContext(ctx, item); err != nil {
			t.Fatalf("RegisterContext: %v", err)
		}
	}
	conflict := root
	conflict.Description = "same version different content"
	if err := reg.RegisterContext(ctx, conflict); !errors.Is(err, registry.ErrPackConflict) {
		t.Fatalf("conflicting RegisterContext error = %v, want ErrPackConflict", err)
	}
	if err := store.SavePack(ctx, conflict); !errors.Is(err, registry.ErrPackConflict) {
		t.Fatalf("conflicting SavePack error = %v, want ErrPackConflict", err)
	}

	first, err := reg.Activate(ctx, registry.ResolveRequest{RootKey: "textile-pack", RootVersion: "1.0.0", Host: packHost()})
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if first.Plan.Digest == "" || len(first.Plan.Packs) != 2 || first.Plan.Packs[0].Key != "b2b-base" {
		t.Fatalf("unexpected activation plan: %+v", first)
	}
	again, err := reg.Activate(ctx, registry.ResolveRequest{RootKey: "textile-pack", RootVersion: "1.0.0", Host: packHost()})
	if err != nil {
		t.Fatalf("idempotent Activate: %v", err)
	}
	if again.Plan.Digest != first.Plan.Digest || !again.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("activation not idempotent: first=%+v again=%+v", first, again)
	}
	if _, err := reg.Get("missing", "1.0.0"); !errors.Is(err, registry.ErrPackNotFound) {
		t.Fatalf("missing pack error = %v, want ErrPackNotFound", err)
	}

	if err := database.Close(); err != nil {
		t.Fatal(err)
	}
	store, database = openPacksStore(t, dsn)
	defer closePacksDB(t, database)
	restored, err := registry.NewWithRepository(ctx, store)
	if err != nil {
		t.Fatalf("restart NewWithRepository: %v", err)
	}
	if got := restored.Manifests(); len(got) != 2 {
		t.Fatalf("restored pack manifests = %d, want 2", len(got))
	}
	activation, err := restored.Activation(ctx, first.Plan.Digest)
	if err != nil || activation.Plan.RootKey != "textile-pack" || len(activation.Plan.Packs) != 2 {
		t.Fatalf("restored activation = %+v err=%v", activation, err)
	}
	activations, err := restored.Activations(ctx)
	if err != nil || len(activations) != 1 {
		t.Fatalf("restored activations = %+v err=%v", activations, err)
	}
}

func TestUpgradeStorePersistsAndRestoresCheckpoint(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.ToSlash(filepath.Join(t.TempDir(), "upgrade.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	store, database := openPacksStore(t, dsn)
	defer closePacksDB(t, database)
	reg, err := registry.NewWithRepository(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	v1 := packManifest("catalog", "1.0.0", "catalog v1")
	v2 := packManifest("catalog", "1.1.0", "catalog v2")
	for _, item := range []manifest.Manifest{v1, v2} {
		if err := reg.RegisterContext(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	activation, err := reg.Activate(ctx, registry.ResolveRequest{RootKey: "catalog", RootVersion: "1.0.0", Host: packHost()})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := upgrade.PlanUpgrade(reg, upgrade.Request{
		PackKey: "catalog", FromVersion: "1.0.0", ToVersion: "1.1.0", Host: packHost(),
		LicensePolicy: upgrade.LicensePolicy{Allowed: []string{"Apache-2.0"}},
		Migrations: []upgrade.Migration{{
			ID: "catalog-1.0-to-1.1", PackKey: "catalog", FromVersion: "1.0.0", ToVersion: "1.1.0",
			Kind: upgrade.KindReversible, Description: "upgrade catalog", Affects: []string{"schema:catalog"},
		}},
	})
	if err != nil {
		t.Fatalf("PlanUpgrade: %v", err)
	}
	local, err := storage.NewLocal(filepath.Join(t.TempDir(), "packs-files"), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	migrator, err := NewSnapshotMigrator(store, local)
	if err != nil {
		t.Fatal(err)
	}
	service, err := upgrade.NewServiceWithStore(ctx, reg, migrator, store)
	if err != nil {
		t.Fatalf("NewServiceWithStore: %v", err)
	}
	applied, err := service.Apply(ctx, plan, humanPackApproval(plan))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if applied.Status != "applied" || applied.Checkpoint == "" {
		t.Fatalf("applied = %+v", applied)
	}
	persisted, err := store.ListApplied(ctx)
	if err != nil || len(persisted) != 1 || persisted[0].Status != "applied" {
		t.Fatalf("ListApplied = %+v err=%v", persisted, err)
	}
	events, err := store.ListEvents(ctx)
	if err != nil || len(events) != 1 || events[0].Type != "upgrade.applied" || events[0].FromVersion != "1.0.0" || events[0].ToVersion != "1.1.0" {
		t.Fatalf("ListEvents = %+v err=%v", events, err)
	}

	restarted, err := upgrade.NewServiceWithStore(ctx, reg, migrator, store)
	if err != nil {
		t.Fatalf("restart NewServiceWithStore: %v", err)
	}
	restored, err := restarted.Applied(plan.Digest)
	if err != nil || restored.Status != "applied" || restored.Approval.Approver != "admin" {
		t.Fatalf("restored applied = %+v err=%v", restored, err)
	}

	if _, err := reg.Activate(ctx, registry.ResolveRequest{RootKey: "catalog", RootVersion: "1.1.0", Host: packHost()}); err != nil {
		t.Fatalf("activate v1.1: %v", err)
	}
	if got, _ := store.ListActivations(ctx); len(got) != 2 {
		t.Fatalf("activation count before rollback = %d, want 2", len(got))
	}
	rolled, err := restarted.Rollback(ctx, plan.Digest, humanPackApproval(plan))
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rolled.Status != "rolled_back" || rolled.RolledBackAt == nil {
		t.Fatalf("rolled = %+v", rolled)
	}
	restoredActivations, err := store.ListActivations(ctx)
	if err != nil || len(restoredActivations) != 1 || restoredActivations[0].Plan.Digest != activation.Plan.Digest {
		t.Fatalf("snapshot restore activations = %+v err=%v", restoredActivations, err)
	}
	events, err = store.ListEvents(ctx)
	if err != nil || len(events) != 2 || events[1].Type != "upgrade.rolled_back" {
		t.Fatalf("events after rollback = %+v err=%v", events, err)
	}
}

type failingMigrator struct{}

func (failingMigrator) Backup(context.Context, string, string, string) (string, error) {
	return "pack-checkpoint:failed", nil
}

func (failingMigrator) Migrate(context.Context, upgrade.Migration) error {
	return errors.New("simulated migration failure")
}

func (failingMigrator) Restore(context.Context, string) error { return nil }

func TestFailedUpgradePersistsStatusAndEvent(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.ToSlash(filepath.Join(t.TempDir(), "failed.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	store, database := openPacksStore(t, dsn)
	defer closePacksDB(t, database)
	reg, err := registry.NewWithRepository(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []manifest.Manifest{
		packManifest("catalog", "1.0.0", "catalog v1"), packManifest("catalog", "1.1.0", "catalog v2"),
	} {
		if err := reg.RegisterContext(ctx, item); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := upgrade.PlanUpgrade(reg, upgrade.Request{
		PackKey: "catalog", FromVersion: "1.0.0", ToVersion: "1.1.0", Host: packHost(),
		LicensePolicy: upgrade.LicensePolicy{Allowed: []string{"Apache-2.0"}},
		Migrations: []upgrade.Migration{{
			ID: "m1", PackKey: "catalog", FromVersion: "1.0.0", ToVersion: "1.1.0",
			Kind: upgrade.KindReversible, Description: "upgrade",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	service, err := upgrade.NewServiceWithStore(ctx, reg, failingMigrator{}, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Apply(ctx, plan, humanPackApproval(plan)); err == nil {
		t.Fatal("Apply error = nil, want migration failure")
	}
	applied, err := store.ListApplied(ctx)
	if err != nil || len(applied) != 1 || applied[0].Status != "failed" {
		t.Fatalf("failed applied = %+v err=%v", applied, err)
	}
	events, err := store.ListEvents(ctx)
	if err != nil || len(events) != 1 || events[0].Type != "upgrade.failed" || events[0].FromVersion != "1.0.0" {
		t.Fatalf("failed events = %+v err=%v", events, err)
	}
}
