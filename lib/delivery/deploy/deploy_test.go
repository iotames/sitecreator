package deploy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/delivery/release"
	"github.com/iotames/sitecreator/lib/quality/profile"
)

type fixture struct {
	registry      *release.Registry
	adapter       *MemoryAdapter
	service       *Service
	report        profile.Report
	files         map[string][]byte
	bundle        []byte
	releaseDigest string
}

func newFixture(t *testing.T, report profile.Report) *fixture {
	t.Helper()
	files := map[string][]byte{"index.html": []byte("hello")}
	manifest, err := release.BuildManifest(release.ManifestInput{
		SourceCommit: "abc1234", PackSetDigest: "pack", RuntimeVersion: "1.0.0", ContentDigest: "content",
		ConfigDigest: "config", QualityReportDigest: report.Digest(),
		Environments: []string{"production"}, Files: files,
	})
	if err != nil {
		t.Fatalf("BuildManifest: %v", err)
	}
	registry := release.NewRegistry()
	digest, err := registry.Register(manifest)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := registry.Approve(release.ApprovalRequest{
		ReleaseDigest: digest, Environment: "production", Approver: "alice", Role: release.RoleReleaseApprover,
		ActorKind: release.ActorHuman, Policy: "fail_closed", QualityReport: report,
		ApprovedAt: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	bundle, _, err := release.Package(manifest, files)
	if err != nil {
		t.Fatalf("Package: %v", err)
	}
	adapter := NewMemoryAdapter()
	service, err := NewService(registry, adapter)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return &fixture{registry: registry, adapter: adapter, service: service, report: report, files: files, bundle: bundle, releaseDigest: digest}
}

func passingReport() profile.Report {
	return profile.Report{
		ProjectKey: "jianye", ProfileKey: "base", ProfileVersion: "1.0.0", ProfileDigest: "pd",
		Policy: profile.PolicyFailClosed, SourceCommit: "abc", InputDigest: "in",
		RequiredDimensions: []string{"functional"},
		Findings: []profile.Finding{{ID: "f1", Dimension: "functional", Rule: "r", Severity: profile.SeverityHigh,
			Status: profile.StatusPass, Message: "ok", Evaluator: "e", EvaluatorVersion: "1.0.0", InputDigest: "in"}},
		Gate: profile.Gate{Passed: true},
	}
}

var operator = Authorization{Actor: "ops", Role: RoleReleaseOperator, ActorKind: ActorHuman}

func TestDeployRequiresHumanAuthorizationAndApproval(t *testing.T) {
	f := newFixture(t, passingReport())
	ctx := context.Background()
	agent := Authorization{Actor: "bot", Role: RoleReleaseOperator, ActorKind: "agent"}
	if _, err := f.service.Deploy(ctx, DeployRequest{Environment: "production", ReleaseDigest: f.releaseDigest, Bundle: f.bundle, Authorization: agent}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("agent deploy must be rejected, got %v", err)
	}
	if _, err := f.service.Deploy(ctx, DeployRequest{Environment: "staging", ReleaseDigest: f.releaseDigest, Bundle: f.bundle, Authorization: operator}); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("unapproved environment must be rejected, got %v", err)
	}
	otherManifest, err := release.BuildManifest(release.ManifestInput{
		SourceCommit: "abc1234", PackSetDigest: "pack", RuntimeVersion: "1.0.0", ContentDigest: "content-other",
		ConfigDigest: "config", QualityReportDigest: f.report.Digest(),
		Environments: []string{"production"}, Files: map[string][]byte{"index.html": []byte("evil")},
	})
	if err != nil {
		t.Fatalf("other manifest: %v", err)
	}
	otherBundle, _, err := release.Package(otherManifest, map[string][]byte{"index.html": []byte("evil")})
	if err != nil {
		t.Fatalf("other bundle: %v", err)
	}
	if _, err := f.service.Deploy(ctx, DeployRequest{Environment: "production", ReleaseDigest: f.releaseDigest, Bundle: otherBundle, Authorization: operator}); err == nil {
		t.Fatalf("bundle from another manifest must be rejected")
	}
	if _, err := f.service.Deploy(ctx, DeployRequest{Environment: "production", ReleaseDigest: f.releaseDigest, Bundle: f.bundle[:len(f.bundle)/2], Authorization: operator}); err == nil {
		t.Fatalf("truncated bundle must be rejected")
	}
	deployment, err := f.service.Deploy(ctx, DeployRequest{Environment: "production", ReleaseDigest: f.releaseDigest, Bundle: f.bundle, Authorization: operator})
	if err != nil {
		t.Fatalf("Deploy: %v", err)
	}
	if deployment.Status != "healthy" || deployment.ID == "" {
		t.Fatalf("unexpected deployment: %+v", deployment)
	}
	active, err := f.adapter.Active(ctx, "production")
	if err != nil || active.ReleaseDigest != f.releaseDigest {
		t.Fatalf("active release not switched: %+v err=%v", active, err)
	}
	if len(f.service.Deployments()) != 1 || len(f.service.Events()) != 1 {
		t.Fatalf("deployment/event history not recorded")
	}
}

func TestUnhealthyDeployThenRollback(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, passingReport())
	if _, err := f.service.Deploy(ctx, DeployRequest{Environment: "production", ReleaseDigest: f.releaseDigest, Bundle: f.bundle, Authorization: operator}); err != nil {
		t.Fatalf("deploy v1: %v", err)
	}
	// 构建第二个已审批 Release，但健康检查失败。
	report2 := passingReport()
	report2.Findings[0].Message = "v2"
	files2 := map[string][]byte{"index.html": []byte("v2")}
	manifest2, err := release.BuildManifest(release.ManifestInput{
		SourceCommit: "def5678", PackSetDigest: "pack", RuntimeVersion: "1.0.0", ContentDigest: "content2",
		ConfigDigest: "config", QualityReportDigest: report2.Digest(), Environments: []string{"production"}, Files: files2,
	})
	if err != nil {
		t.Fatalf("manifest2: %v", err)
	}
	digest2, _ := f.registry.Register(manifest2)
	if _, err := f.registry.Approve(release.ApprovalRequest{
		ReleaseDigest: digest2, Environment: "production", Approver: "alice", Role: release.RoleReleaseApprover,
		ActorKind: release.ActorHuman, Policy: "fail_closed", QualityReport: report2,
	}); err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	bundle2, _, _ := release.Package(manifest2, files2)
	f.adapter.Health = func(_ string, manifest release.Manifest) HealthResult {
		if manifest.Digest() == digest2 {
			return HealthResult{Healthy: false, Detail: "500 on /"}
		}
		return HealthResult{Healthy: true, Detail: "ok"}
	}
	deployment, err := f.service.Deploy(ctx, DeployRequest{Environment: "production", ReleaseDigest: digest2, Bundle: bundle2, Authorization: operator})
	if err == nil || deployment.Status != "unhealthy" {
		t.Fatalf("expected unhealthy deploy to fail, got %+v err=%v", deployment, err)
	}
	rollback, err := f.service.Rollback(ctx, RollbackRequest{Environment: "production", TargetReleaseDigest: f.releaseDigest, Authorization: operator})
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rollback.Action != "rollback" || rollback.Status != "healthy" || rollback.FromReleaseDigest != digest2 {
		t.Fatalf("unexpected rollback: %+v", rollback)
	}
	active, err := f.adapter.Active(ctx, "production")
	if err != nil || active.ReleaseDigest != f.releaseDigest {
		t.Fatalf("rollback did not restore v1: %+v err=%v", active, err)
	}
	events := f.service.Events()
	if len(events) != 3 {
		t.Fatalf("expected deploy healthy + deploy health_failed + rollback healthy events, got %d", len(events))
	}
}

func TestRollbackRejectsUnapprovedOrMissingBundle(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, passingReport())
	if _, err := f.service.Rollback(ctx, RollbackRequest{Environment: "production", TargetReleaseDigest: f.releaseDigest, Authorization: operator}); !errors.Is(err, ErrBundleUnavailable) {
		t.Fatalf("rollback without stored bundle must fail, got %v", err)
	}
	if _, err := f.service.Rollback(ctx, RollbackRequest{Environment: "production", TargetReleaseDigest: f.releaseDigest, Bundle: f.bundle, Authorization: Authorization{Actor: "x", Role: RoleReleaseOperator, ActorKind: "agent"}}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("agent rollback must be rejected, got %v", err)
	}
	if _, err := f.service.Rollback(ctx, RollbackRequest{Environment: "production", TargetReleaseDigest: "deadbeef", Bundle: f.bundle, Authorization: operator}); err == nil {
		t.Fatalf("unknown release rollback must fail")
	}
}
