package release

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/iotames/sitecreator/lib/quality/profile"
)

func testReport(passed bool) profile.Report {
	return profile.Report{
		ProjectKey: "jianye", ProfileKey: "base", ProfileVersion: "1.0.0", ProfileDigest: "pd",
		Policy: profile.PolicyFailClosed, SourceCommit: "abc", InputDigest: "in",
		RequiredDimensions: []string{"functional"},
		Findings: []profile.Finding{{ID: "f1", Dimension: "functional", Rule: "r", Severity: profile.SeverityHigh,
			Status: profile.StatusPass, Message: "ok", Evaluator: "e", EvaluatorVersion: "1.0.0", InputDigest: "in"}},
		Gate: profile.Gate{Passed: passed},
	}
}

func testManifest(t *testing.T, report profile.Report, files map[string][]byte) Manifest {
	t.Helper()
	manifest, err := BuildManifest(ManifestInput{
		SourceCommit: "abc1234", PackSetDigest: "pack", RuntimeVersion: "1.0.0",
		ComponentVersions: map[string]string{"hero": "1.0.0"}, ContentDigest: "content", ConfigDigest: "config",
		QualityReportDigest: report.Digest(), Environments: []string{"staging", "production"}, Files: files,
	})
	if err != nil {
		t.Fatalf("BuildManifest: %v", err)
	}
	return manifest
}

func TestBuildManifestIsDeterministicAndRejectsUnsafePaths(t *testing.T) {
	report := testReport(true)
	filesA := map[string][]byte{"index.html": []byte("a"), "static/app.js": []byte("b")}
	filesB := map[string][]byte{"static/app.js": []byte("b"), "index.html": []byte("a")}
	first := testManifest(t, report, filesA)
	second := testManifest(t, report, filesB)
	if first.Digest() != second.Digest() {
		t.Fatalf("manifest digest depends on map order")
	}
	if _, err := BuildManifest(ManifestInput{
		SourceCommit: "abc", PackSetDigest: "p", RuntimeVersion: "1.0.0", ContentDigest: "c", ConfigDigest: "cfg",
		QualityReportDigest: "q", Environments: []string{"production"}, Files: map[string][]byte{"../evil.txt": []byte("x")},
	}); err == nil {
		t.Fatalf("expected unsafe path rejection")
	}
}

func TestPackageIsReproducibleAndVerifiable(t *testing.T) {
	report := testReport(true)
	files := map[string][]byte{"index.html": []byte("a"), "static/app.js": []byte("b")}
	manifest := testManifest(t, report, files)
	first, firstDigest, err := Package(manifest, files)
	if err != nil {
		t.Fatalf("Package: %v", err)
	}
	second, secondDigest, err := Package(manifest, files)
	if err != nil {
		t.Fatalf("Package second: %v", err)
	}
	if firstDigest != secondDigest || !bytes.Equal(first, second) {
		t.Fatalf("bundle is not reproducible")
	}
	if err := VerifyPackage(manifest, first); err != nil {
		t.Fatalf("VerifyPackage: %v", err)
	}
	// 篡改 bundle 中一个字节后校验必须失败。
	tampered := append([]byte(nil), first...)
	tampered[len(tampered)-1] ^= 0xff
	if err := VerifyPackage(manifest, tampered); err == nil {
		t.Fatalf("tampered bundle must fail verification")
	}
	other := testManifest(t, report, map[string][]byte{"index.html": []byte("changed"), "static/app.js": []byte("b")})
	if err := VerifyPackage(other, first); !errors.Is(err, ErrPackageMismatch) && err == nil {
		t.Fatalf("bundle from different manifest must be rejected, got %v", err)
	}
	if _, _, err := Package(manifest, map[string][]byte{"index.html": []byte("tampered")}); !errors.Is(err, ErrArtifactMismatch) {
		t.Fatalf("artifact mismatch must be rejected, got %v", err)
	}
}

func TestApprovalRequiresHumanAndPassingQualityGate(t *testing.T) {
	passed := testReport(true)
	blocked := testReport(false)
	files := map[string][]byte{"index.html": []byte("a")}
	manifest := testManifest(t, passed, files)
	registry := NewRegistry()
	digest, err := registry.Register(manifest)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	base := ApprovalRequest{
		ReleaseDigest: digest, Environment: "production", Approver: "alice", Role: RoleReleaseApprover,
		ActorKind: ActorHuman, Policy: "fail_closed", QualityReport: passed,
		ApprovedAt: time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC),
	}
	agent := base
	agent.ActorKind = ActorAgent
	if _, err := registry.Approve(agent); !errors.Is(err, ErrAgentCannotApprove) {
		t.Fatalf("agent approval must be rejected, got %v", err)
	}
	otherPassed := testReport(true)
	otherPassed.Findings[0].Message = "different"
	mismatched := base
	mismatched.QualityReport = otherPassed
	if _, err := registry.Approve(mismatched); !errors.Is(err, ErrQualityDigestMismatch) {
		t.Fatalf("different quality report must be rejected, got %v", err)
	}
	_ = blocked
	wrongDigest := base
	wrongDigest.ReleaseDigest = "deadbeef"
	if _, err := registry.Approve(wrongDigest); err == nil {
		t.Fatalf("unknown release must be rejected")
	}
	unknownEnv := base
	unknownEnv.Environment = "preview"
	if _, err := registry.Approve(unknownEnv); !errors.Is(err, ErrEnvironmentNotDeclared) {
		t.Fatalf("undeclared environment must be rejected, got %v", err)
	}
	approval, err := registry.Approve(base)
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if approval.Digest() == "" || approval.QualityReportDigest != passed.Digest() {
		t.Fatalf("approval incomplete: %+v", approval)
	}
	if len(registry.Events()) != 2 {
		t.Fatalf("expected register + approve events, got %d", len(registry.Events()))
	}
}

func TestApprovalRejectsBlockedGate(t *testing.T) {
	blocked := testReport(false)
	files := map[string][]byte{"index.html": []byte("a")}
	manifest := testManifest(t, blocked, files)
	registry := NewRegistry()
	digest, _ := registry.Register(manifest)
	_, err := registry.Approve(ApprovalRequest{
		ReleaseDigest: digest, Environment: "production", Approver: "alice", Role: RoleReleaseApprover,
		ActorKind: ActorHuman, Policy: "fail_closed", QualityReport: blocked,
	})
	if !errors.Is(err, ErrQualityGateBlocked) {
		t.Fatalf("blocked gate must reject approval, got %v", err)
	}
}
