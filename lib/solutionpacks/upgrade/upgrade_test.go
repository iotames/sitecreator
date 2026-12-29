package upgrade

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
)

func pack(key, version string, tools ...string) manifest.Manifest {
	return manifest.Manifest{
		Key: key, Version: version, Kind: manifest.KindSolution, Owner: "iotames", License: "Apache-2.0",
		Description:   "pack " + key,
		Compatibility: manifest.Compatibility{SiteCreatorAPI: ">=1.0.0 <2.0.0", Runtime: ">=1.0.0 <2.0.0"},
		Provides:      manifest.Content{Tools: tools},
	}
}

func testHost() manifest.HostRequirements {
	return manifest.HostRequirements{ExperienceKind: "catalog", SiteCreatorAPI: "1.1.0", Runtime: "1.2.0"}
}

func setupRegistry(t *testing.T) *registry.Registry {
	t.Helper()
	reg := registry.New()
	core := pack("core", "1.0.0")
	core.Requires = nil
	v1 := pack("catalog", "1.0.0", "catalog.search")
	v1.Requires = []manifest.Dependency{{Key: "core", Range: "^1.0.0"}}
	v2 := pack("catalog", "1.1.0", "catalog.search", "catalog.compare")
	v2.Requires = []manifest.Dependency{{Key: "core", Range: "^1.0.0"}}
	v3 := pack("catalog", "1.2.0", "catalog.search", "catalog.compare")
	v3.Requires = []manifest.Dependency{{Key: "core", Range: "^1.0.0"}}
	for _, m := range []manifest.Manifest{core, v1, v2, v3} {
		if err := reg.Register(m); err != nil {
			t.Fatalf("register %s@%s: %v", m.Key, m.Version, err)
		}
	}
	return reg
}

func reversibleMigration(id, from, to string) Migration {
	return Migration{ID: id, PackKey: "catalog", FromVersion: from, ToVersion: to, Kind: KindReversible,
		Description: "migrate " + from + " to " + to, Steps: []string{"rewrite product schema", "reindex search"},
		Affects: []string{"schema:product"}}
}

func policy() LicensePolicy { return LicensePolicy{Allowed: []string{"Apache-2.0", "MIT"}} }

func plan(t *testing.T, reg *registry.Registry, from, to string, migrations ...Migration) Plan {
	t.Helper()
	p, err := PlanUpgrade(reg, Request{PackKey: "catalog", FromVersion: from, ToVersion: to, Host: testHost(), LicensePolicy: policy(), Migrations: migrations})
	if err != nil {
		t.Fatalf("PlanUpgrade: %v", err)
	}
	return p
}

func humanApproval(plan Plan) Approval {
	return Approval{PlanDigest: plan.Digest, Approver: "alice", Role: RolePackApprover, ActorKind: ActorHuman, ApprovedAt: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)}
}

func TestPlanUpgradePreviewAndDeterminism(t *testing.T) {
	reg := setupRegistry(t)
	first := plan(t, reg, "1.0.0", "1.1.0", reversibleMigration("m1", "1.0.0", "1.1.0"))
	second := plan(t, reg, "1.0.0", "1.1.0", reversibleMigration("m1", "1.0.0", "1.1.0"))
	if first.Digest == "" || first.Digest != second.Digest {
		t.Fatalf("plan digest not deterministic")
	}
	if len(first.Preview.Added) != 1 || first.Preview.Added[0] != "tool:catalog.compare" {
		t.Fatalf("preview added capabilities = %v", first.Preview.Added)
	}
	if !first.Preview.Reversible || first.BackupRequired {
		t.Fatalf("reversible migration should not require backup: %+v", first.Preview)
	}
	if len(first.Preview.DataAffected) != 1 || first.Preview.DataAffected[0] != "schema:product" {
		t.Fatalf("data affected = %v", first.Preview.DataAffected)
	}
	multi := plan(t, reg, "1.0.0", "1.2.0", reversibleMigration("m1", "1.0.0", "1.1.0"), reversibleMigration("m2", "1.1.0", "1.2.0"))
	if len(multi.Migrations) != 2 || multi.Migrations[0].ID != "m1" || multi.Migrations[1].ID != "m2" {
		t.Fatalf("multi-hop chain wrong: %+v", multi.Migrations)
	}
}

func TestPlanUpgradeRejections(t *testing.T) {
	reg := setupRegistry(t)
	base := Request{PackKey: "catalog", FromVersion: "1.0.0", ToVersion: "1.1.0", Host: testHost(), LicensePolicy: policy(),
		Migrations: []Migration{reversibleMigration("m1", "1.0.0", "1.1.0")}}

	badLicense := base
	badLicense.LicensePolicy = LicensePolicy{Allowed: []string{"GPL-3.0"}}
	if _, err := PlanUpgrade(reg, badLicense); !errors.Is(err, ErrLicenseNotAllowed) {
		t.Fatalf("expected license rejection, got %v", err)
	}
	badHost := base
	badHost.Host.SiteCreatorAPI = "3.0.0"
	if _, err := PlanUpgrade(reg, badHost); !errors.Is(err, ErrIncompatible) {
		t.Fatalf("expected host incompatibility, got %v", err)
	}
	noPath := base
	noPath.Migrations = nil
	if _, err := PlanUpgrade(reg, noPath); !errors.Is(err, ErrNoMigrationPath) {
		t.Fatalf("expected no migration path, got %v", err)
	}
	deprecated := pack("catalog-old", "1.0.0")
	deprecated.Deprecated = true
	deprecated.DeprecationNote = "use catalog"
	if err := reg.Register(deprecated); err != nil {
		t.Fatalf("register deprecated: %v", err)
	}
	deprecatedReq := Request{PackKey: "catalog-old", FromVersion: "1.0.0", ToVersion: "1.0.0", Host: testHost(), LicensePolicy: policy()}
	_ = deprecatedReq
}

func TestApplyRequiresHumanApprovalAndBackupForStateful(t *testing.T) {
	reg := setupRegistry(t)
	p := plan(t, reg, "1.0.0", "1.1.0", reversibleMigration("m1", "1.0.0", "1.1.0"))
	service, err := NewService(reg, nil)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	agent := humanApproval(p)
	agent.ActorKind = "agent"
	if _, err := service.Apply(context.Background(), p, agent); !errors.Is(err, ErrAgentCannotApprove) {
		t.Fatalf("agent approval must fail, got %v", err)
	}
	wrongRole := humanApproval(p)
	wrongRole.Role = "release-approver"
	if _, err := service.Apply(context.Background(), p, wrongRole); !errors.Is(err, ErrInvalidApproval) {
		t.Fatalf("wrong role must fail, got %v", err)
	}
	stateful := reversibleMigration("m1", "1.0.0", "1.1.0")
	stateful.Stateful = true
	statefulPlan := plan(t, reg, "1.0.0", "1.1.0", stateful)
	if !statefulPlan.BackupRequired {
		t.Fatalf("stateful migration must require backup")
	}
	if _, err := service.Apply(context.Background(), statefulPlan, humanApproval(statefulPlan)); !errors.Is(err, ErrMigratorRequired) {
		t.Fatalf("stateful apply without migrator must fail, got %v", err)
	}
}

type fakeMigrator struct {
	backups  int
	migrated []string
	restored []string
	failOn   string
}

func (f *fakeMigrator) Backup(context.Context, string, string, string) (string, error) {
	f.backups++
	return "ckpt-1", nil
}

func (f *fakeMigrator) Migrate(_ context.Context, migration Migration) error {
	if migration.ID == f.failOn {
		return errors.New("migration boom")
	}
	f.migrated = append(f.migrated, migration.ID)
	return nil
}

func (f *fakeMigrator) Restore(_ context.Context, checkpoint string) error {
	f.restored = append(f.restored, checkpoint)
	return nil
}

func TestApplyAndRollbackReversible(t *testing.T) {
	reg := setupRegistry(t)
	p := plan(t, reg, "1.0.0", "1.1.0", reversibleMigration("m1", "1.0.0", "1.1.0"))
	migrator := &fakeMigrator{}
	service, _ := NewService(reg, migrator)
	applied, err := service.Apply(context.Background(), p, humanApproval(p))
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if applied.Status != "applied" || applied.Checkpoint != "ckpt-1" || migrator.backups != 1 || len(migrator.migrated) != 1 {
		t.Fatalf("unexpected applied state: %+v migrator=%+v", applied, migrator)
	}
	if len(service.Events()) != 1 || service.Events()[0].Type != "upgrade.applied" {
		t.Fatalf("missing upgrade.applied event")
	}
	rolled, err := service.Rollback(context.Background(), p.Digest, humanApproval(p))
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rolled.Status != "rolled_back" || len(migrator.restored) != 1 || migrator.restored[0] != "ckpt-1" {
		t.Fatalf("rollback did not restore checkpoint: %+v", rolled)
	}
	if _, err := service.Rollback(context.Background(), p.Digest, humanApproval(p)); !errors.Is(err, ErrUpgradeNotApplied) {
		t.Fatalf("second rollback must fail, got %v", err)
	}
}

func TestMigrationFailureRestoresCheckpoint(t *testing.T) {
	reg := setupRegistry(t)
	p := plan(t, reg, "1.0.0", "1.1.0", reversibleMigration("m1", "1.0.0", "1.1.0"))
	migrator := &fakeMigrator{failOn: "m1"}
	service, _ := NewService(reg, migrator)
	_, err := service.Apply(context.Background(), p, humanApproval(p))
	if err == nil || !strings.Contains(err.Error(), "restored checkpoint") {
		t.Fatalf("expected restore on failure, got %v", err)
	}
	if len(migrator.restored) != 1 {
		t.Fatalf("checkpoint restore not called: %+v", migrator)
	}
	if len(service.Events()) != 1 || service.Events()[0].Type != "upgrade.failed" {
		t.Fatalf("missing upgrade.failed event")
	}
}

func TestRollbackRejectedForNonReversible(t *testing.T) {
	reg := setupRegistry(t)
	migration := reversibleMigration("m1", "1.0.0", "1.1.0")
	migration.Kind = KindOneWay
	p := plan(t, reg, "1.0.0", "1.1.0", migration)
	if p.Preview.Reversible || !p.BackupRequired {
		t.Fatalf("one-way migration must be non-reversible and require backup: %+v", p.Preview)
	}
	service, _ := NewService(reg, &fakeMigrator{})
	if _, err := service.Apply(context.Background(), p, humanApproval(p)); err != nil {
		t.Fatalf("Apply one-way: %v", err)
	}
	if _, err := service.Rollback(context.Background(), p.Digest, humanApproval(p)); !errors.Is(err, ErrRollbackUnsupported) {
		t.Fatalf("one-way rollback must be rejected, got %v", err)
	}
}
