package releasestore

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/delivery/deploy"
	"github.com/iotames/sitecreator/lib/delivery/release"
	"github.com/iotames/sitecreator/lib/quality/profile"
	"github.com/iotames/sitecreator/lib/quality/runner"
	_ "modernc.org/sqlite"
)

func openTestStore(t *testing.T, dsn string) (*Store, *db.DB) {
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

func passingQualityReport(projectKey string) profile.Report {
	base := profile.BaseProfile("base")
	report := profile.Report{
		ProjectKey: projectKey, ProfileKey: base.Key, ProfileVersion: base.Version,
		ProfileDigest: base.Digest(), Policy: base.Policy, SourceCommit: "abc1234",
		InputDigest: "input-1", RequiredDimensions: base.RequiredDimensions(),
	}
	for index, dimension := range report.RequiredDimensions {
		report.Findings = append(report.Findings, profile.Finding{
			ID: fmt.Sprintf("f-%d", index), Dimension: dimension, Rule: "ok", Severity: profile.SeverityHigh,
			Status: profile.StatusPass, Message: "ok", Evaluator: "fixture", EvaluatorVersion: "1.0.0",
			InputDigest: "input-1",
		})
	}
	report.Gate = profile.ComputeGate(report, false)
	return report
}

func TestQualityReportReviewAndFindingsPersistAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.ToSlash(filepath.Join(t.TempDir(), "quality.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	store, database := openTestStore(t, dsn)

	service, err := runner.NewService(store, nil)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	evaluated, err := service.Evaluate(ctx, profile.BaseProfile("base"), runner.Input{ProjectKey: "demo", SourceCommit: "abc1234"})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	digest := evaluated.Digest()
	if digest == "" || len(evaluated.Findings) == 0 {
		t.Fatalf("unexpected evaluated report: digest=%q findings=%d", digest, len(evaluated.Findings))
	}
	stored, err := service.Get(ctx, digest)
	if err != nil || stored.Digest() != digest {
		t.Fatalf("Get evaluated report: %+v err=%v", stored, err)
	}
	findings, err := service.Findings(ctx, digest)
	if err != nil || len(findings) != len(evaluated.Findings) {
		t.Fatalf("Findings: %d err=%v", len(findings), err)
	}
	// 同一摘要重复保存幂等。
	if _, err := store.SaveReport(ctx, evaluated); err != nil {
		t.Fatalf("SaveReport idempotent: %v", err)
	}

	passing := passingQualityReport("demo")
	if !passing.Gate.Passed {
		t.Fatal("fixture quality gate must pass")
	}
	saved, err := store.SaveReport(ctx, passing)
	if err != nil {
		t.Fatalf("SaveReport passing: %v", err)
	}
	if saved.Digest() != passing.Digest() {
		t.Fatalf("saved digest mismatch")
	}
	reviewedAt := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	review := profile.HumanReview{
		ReportDigest: passing.Digest(), Reviewer: "admin", Role: profile.RoleQualityReviewer,
		ActorKind: profile.ActorHuman, Decision: "approved", Comment: "人工审查通过", ReviewedAt: reviewedAt,
	}
	updated, err := service.Review(ctx, passing.Digest(), review)
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	if updated.HumanReview == nil || updated.HumanReview.Reviewer != "admin" || !updated.Gate.Passed {
		t.Fatalf("unexpected reviewed report: %+v", updated)
	}
	agentReview := review
	agentReview.Reviewer = "agent-1"
	agentReview.ActorKind = profile.ActorAgent
	agentReview.ReviewedAt = reviewedAt.Add(time.Minute)
	if _, err := service.Review(ctx, passing.Digest(), agentReview); !errors.Is(err, profile.ErrAgentCannotApprove) {
		t.Fatalf("agent review must be rejected, got %v", err)
	}
	mismatch := review
	mismatch.ReportDigest = "wrong-digest"
	mismatch.ReviewedAt = reviewedAt.Add(2 * time.Minute)
	if _, err := service.Review(ctx, passing.Digest(), mismatch); !errors.Is(err, profile.ErrDigestMismatch) {
		t.Fatalf("digest mismatch must be rejected, got %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	store2, database2 := openTestStore(t, dsn)
	defer func() { _ = database2.Close() }()
	service2, err := runner.NewService(store2, nil)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := service2.Get(ctx, passing.Digest())
	if err != nil {
		t.Fatalf("Get after restart: %v", err)
	}
	if restored.HumanReview == nil || restored.HumanReview.Decision != "approved" || !restored.Gate.Passed {
		t.Fatalf("review not restored: %+v", restored)
	}
	if _, err := store2.GetReport(ctx, "missing-digest"); !errors.Is(err, profile.ErrReportNotFound) {
		t.Fatalf("missing report must be ErrReportNotFound, got %v", err)
	}
	listed, err := store2.ListReports(ctx, "demo", "abc1234", 10)
	if err != nil || len(listed) == 0 {
		t.Fatalf("ListReports: %d err=%v", len(listed), err)
	}
}

func TestReleaseApprovalDeploymentAndBundlePersistAcrossRestart(t *testing.T) {
	ctx := context.Background()
	dsn := filepath.ToSlash(filepath.Join(t.TempDir(), "delivery.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	store, database := openTestStore(t, dsn)
	report := passingQualityReport("demo")
	if _, err := store.SaveReport(ctx, report); err != nil {
		t.Fatalf("SaveReport: %v", err)
	}

	blobs, err := storage.NewLocal(filepath.Join(t.TempDir(), "bundles"), 8<<20)
	if err != nil {
		t.Fatal(err)
	}
	bundles, err := NewLocalBundleStore(blobs)
	if err != nil {
		t.Fatal(err)
	}

	registry, err := release.NewRegistryWithStore(ctx, store)
	if err != nil {
		t.Fatalf("NewRegistryWithStore: %v", err)
	}
	filesA := map[string][]byte{"index.html": []byte("release A")}
	filesB := map[string][]byte{"index.html": []byte("release B")}
	releaseA, bundleA := createRelease(t, ctx, store, bundles, registry, report, filesA, "content-a")
	releaseB, _ := createRelease(t, ctx, store, bundles, registry, report, filesB, "content-b")

	adapter, err := NewEnvironmentAdapter(store)
	if err != nil {
		t.Fatal(err)
	}
	service, err := deploy.NewService(registry, adapter)
	if err != nil {
		t.Fatal(err)
	}
	service.Repository = store
	operator := deploy.Authorization{Actor: "ops", Role: deploy.RoleReleaseOperator, ActorKind: deploy.ActorHuman}
	first, err := service.Deploy(ctx, deploy.DeployRequest{Environment: "staging", ReleaseDigest: releaseA, Bundle: bundleA, Authorization: operator})
	if err != nil || first.Status != "healthy" {
		t.Fatalf("deploy A: %+v err=%v", first, err)
	}
	if _, err := service.Deploy(ctx, deploy.DeployRequest{Environment: "staging", ReleaseDigest: releaseB, Bundle: loadBundle(t, ctx, store, bundles, releaseB), Authorization: operator}); err != nil {
		t.Fatalf("deploy B: %v", err)
	}
	if _, err := service.Deploy(ctx, deploy.DeployRequest{Environment: "production", ReleaseDigest: releaseA, Bundle: bundleA, Authorization: operator}); !errors.Is(err, deploy.ErrNotApproved) {
		t.Fatalf("unapproved production deploy must be rejected, got %v", err)
	}
	rollback, err := service.Rollback(ctx, deploy.RollbackRequest{Environment: "staging", TargetReleaseDigest: releaseA, Bundle: bundleA, Authorization: operator})
	if err != nil || rollback.Status != "healthy" || rollback.Action != "rollback" {
		t.Fatalf("rollback: %+v err=%v", rollback, err)
	}
	active, err := adapter.Active(ctx, "staging")
	if err != nil || active.ReleaseDigest != releaseA {
		t.Fatalf("active after rollback: %+v err=%v", active, err)
	}
	if err := database.Close(); err != nil {
		t.Fatal(err)
	}

	store2, database2 := openTestStore(t, dsn)
	defer func() { _ = database2.Close() }()
	registry2, err := release.NewRegistryWithStore(ctx, store2)
	if err != nil {
		t.Fatalf("registry after restart: %v", err)
	}
	if len(registry2.Manifests()) != 2 {
		t.Fatalf("manifests after restart = %d", len(registry2.Manifests()))
	}
	approval, err := registry2.Approval(releaseA, "staging")
	if err != nil || approval.Approver != "alice" || approval.Role != release.RoleReleaseApprover {
		t.Fatalf("approval after restart: %+v err=%v", approval, err)
	}
	if len(registry2.Approvals(releaseA)) != 1 || len(registry2.EventsFor(releaseA)) < 2 {
		t.Fatalf("approvals/events after restart: %d/%d", len(registry2.Approvals(releaseA)), len(registry2.EventsFor(releaseA)))
	}
	adapter2, err := NewEnvironmentAdapter(store2)
	if err != nil {
		t.Fatal(err)
	}
	restoredActive, err := adapter2.Active(ctx, "staging")
	if err != nil || restoredActive.ReleaseDigest != releaseA {
		t.Fatalf("active after restart: %+v err=%v", restoredActive, err)
	}
	service2, err := deploy.NewService(registry2, adapter2)
	if err != nil {
		t.Fatal(err)
	}
	service2.Repository = store2
	deployments, err := service2.DeploymentsFor(ctx, "staging")
	if err != nil || len(deployments) != 3 {
		t.Fatalf("deployments after restart = %d err=%v", len(deployments), err)
	}
	events, err := service2.EventsFor(ctx, "staging")
	if err != nil || len(events) != 3 {
		t.Fatalf("deployment events after restart = %d err=%v", len(events), err)
	}
	digest, err := store2.BundleDigest(ctx, releaseA)
	if err != nil || digest != hashBytes(bundleA) {
		t.Fatalf("bundle digest after restart: %q err=%v", digest, err)
	}
	loaded, err := bundles.LoadBundle(ctx, digest)
	if err != nil || string(loaded) != string(bundleA) {
		t.Fatalf("bundle content after restart err=%v", err)
	}
}

func createRelease(t *testing.T, ctx context.Context, store *Store, bundles *LocalBundleStore, registry *release.Registry, report profile.Report, files map[string][]byte, contentDigest string) (string, []byte) {
	t.Helper()
	manifest, err := release.BuildManifest(release.ManifestInput{
		SourceCommit: "abc1234", PackSetDigest: "pack", RuntimeVersion: "1.0.0",
		ComponentVersions: map[string]string{"hero": "1.0.0"}, ContentDigest: contentDigest,
		ConfigDigest: "config", QualityReportDigest: report.Digest(),
		Environments: []string{"staging", "production"}, Files: files,
	})
	if err != nil {
		t.Fatalf("BuildManifest: %v", err)
	}
	bundle, bundleDigest, err := release.Package(manifest, files)
	if err != nil {
		t.Fatalf("Package: %v", err)
	}
	digest, err := registry.Register(manifest)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := bundles.SaveBundle(ctx, bundleDigest, bundle); err != nil {
		t.Fatalf("SaveBundle: %v", err)
	}
	if err := store.SaveBundle(ctx, digest, bundleDigest, len(bundle)); err != nil {
		t.Fatalf("SaveBundle mapping: %v", err)
	}
	if _, err := registry.Approve(release.ApprovalRequest{
		ReleaseDigest: digest, Environment: "staging", Approver: "alice", Role: release.RoleReleaseApprover,
		ActorKind: release.ActorHuman, Policy: string(report.Policy), QualityReport: report,
		ApprovedAt: time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	return digest, bundle
}

func loadBundle(t *testing.T, ctx context.Context, store *Store, bundles *LocalBundleStore, releaseDigest string) []byte {
	t.Helper()
	digest, err := store.BundleDigest(ctx, releaseDigest)
	if err != nil {
		t.Fatalf("BundleDigest: %v", err)
	}
	bundle, err := bundles.LoadBundle(ctx, digest)
	if err != nil {
		t.Fatalf("LoadBundle: %v", err)
	}
	return bundle
}
