package cmsstore

import (
	"context"
	"errors"
	"testing"
)

func TestReleaseLifecycleApprovalPublishAndRollback(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	first, err := store.CreateRelease(ctx, ReleaseRecord{ProjectKey: "example", Digest: "digest-1", SiteVersion: 2, PageCount: 5, CreatedBy: "alice"})
	if err != nil {
		t.Fatalf("CreateRelease first: %v", err)
	}
	if first.ID < 1 || first.Status != ReleaseStatusPending || first.CreatedBy != "alice" {
		t.Fatalf("unexpected first release: %#v", first)
	}
	again, err := store.CreateRelease(ctx, ReleaseRecord{ProjectKey: "example", Digest: "digest-1", SiteVersion: 2, PageCount: 5, CreatedBy: "alice"})
	if err != nil || again.ID != first.ID || again.Status != ReleaseStatusPending {
		t.Fatalf("CreateRelease should be idempotent: %#v err=%v", again, err)
	}
	if _, err := store.ApproveRelease(ctx, "example", first.ID, "", ""); err == nil {
		t.Fatal("approve without human actor must fail")
	}
	if _, err := store.PublishRelease(ctx, "example", first.ID); !errors.Is(err, ErrReleaseState) {
		t.Fatalf("pending release must not publish, got %v", err)
	}
	if _, err := store.ActiveRelease(ctx, "example"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no active release expected, got %v", err)
	}

	approved, err := store.ApproveRelease(ctx, "example", first.ID, "bob", "内容已核对")
	if err != nil || approved.Status != ReleaseStatusApproved || approved.DecidedBy != "bob" || approved.DecisionNote != "内容已核对" {
		t.Fatalf("ApproveRelease: %#v err=%v", approved, err)
	}
	published, err := store.PublishRelease(ctx, "example", first.ID)
	if err != nil || published.Status != ReleaseStatusPublished || published.PublishedAt.IsZero() {
		t.Fatalf("PublishRelease first: %#v err=%v", published, err)
	}
	active, err := store.ActiveRelease(ctx, "example")
	if err != nil || active.ID != first.ID {
		t.Fatalf("ActiveRelease first: %#v err=%v", active, err)
	}

	second, err := store.CreateRelease(ctx, ReleaseRecord{ProjectKey: "example", Digest: "digest-2", SiteVersion: 3, PageCount: 6, CreatedBy: "alice"})
	if err != nil {
		t.Fatalf("CreateRelease second: %v", err)
	}
	rejected, err := store.RejectRelease(ctx, "example", second.ID, "bob", "需要补充素材权利说明")
	if err != nil || rejected.Status != ReleaseStatusRejected {
		t.Fatalf("RejectRelease: %#v err=%v", rejected, err)
	}
	if _, err := store.PublishRelease(ctx, "example", second.ID); !errors.Is(err, ErrReleaseState) {
		t.Fatalf("rejected release must not publish, got %v", err)
	}
	if _, err := store.RollbackRelease(ctx, "example", second.ID); !errors.Is(err, ErrReleaseState) {
		t.Fatalf("never-published release must not roll back, got %v", err)
	}
	resubmitted, err := store.CreateRelease(ctx, ReleaseRecord{ProjectKey: "example", Digest: "digest-2", SiteVersion: 3, PageCount: 6, CreatedBy: "alice"})
	if err != nil || resubmitted.ID != second.ID || resubmitted.Status != ReleaseStatusPending || resubmitted.DecisionNote != "" {
		t.Fatalf("rejected release should be resubmittable: %#v err=%v", resubmitted, err)
	}
	if _, err := store.ApproveRelease(ctx, "example", second.ID, "bob", ""); err != nil {
		t.Fatalf("approve second: %v", err)
	}
	if _, err := store.PublishRelease(ctx, "example", second.ID); err != nil {
		t.Fatalf("publish second: %v", err)
	}
	archivedFirst, err := store.GetRelease(ctx, "example", first.ID)
	if err != nil || archivedFirst.Status != ReleaseStatusArchived || archivedFirst.PublishedAt.IsZero() {
		t.Fatalf("first release should be archived but keep published_at: %#v err=%v", archivedFirst, err)
	}
	active, err = store.ActiveRelease(ctx, "example")
	if err != nil || active.ID != second.ID {
		t.Fatalf("ActiveRelease second: %#v err=%v", active, err)
	}

	rolledBack, err := store.RollbackRelease(ctx, "example", first.ID)
	if err != nil || rolledBack.Status != ReleaseStatusPublished {
		t.Fatalf("RollbackRelease: %#v err=%v", rolledBack, err)
	}
	active, err = store.ActiveRelease(ctx, "example")
	if err != nil || active.ID != first.ID {
		t.Fatalf("ActiveRelease after rollback: %#v err=%v", active, err)
	}
	releases, err := store.ListReleases(ctx, "example", 10)
	if err != nil || len(releases) != 2 || releases[0].ID != second.ID {
		t.Fatalf("ListReleases: %#v err=%v", releases, err)
	}
}
