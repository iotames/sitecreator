package agentpolicy

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/db"
	_ "modernc.org/sqlite"
)

func openSystemDB(t *testing.T) *db.DB {
	t.Helper()
	database, err := db.Open("sqlite", filepath.Join(t.TempDir(), "system.db"), system.CoreSource())
	if err != nil {
		t.Fatal(err)
	}
	database.EasyDB().GetSqlDB().SetMaxOpenConns(1)
	if err := system.EnsureSchema(database); err != nil {
		_ = database.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func seedUser(t *testing.T, database *db.DB, username, status string, permissionCodes ...string) {
	t.Helper()
	ctx := context.Background()
	now := db.NowText()
	if _, err := database.ExecContext(ctx,
		"INSERT INTO sys_user (username, display_name, password_hash, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		username, username, "hash", status, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx,
		"INSERT INTO sys_role (code, name, description, is_system, created_at, updated_at) VALUES (?, ?, '', 0, ?, ?)",
		"role_"+username, "Role "+username, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := database.ExecContext(ctx,
		"INSERT INTO sys_user_role (user_id, role_id) SELECT u.id, r.id FROM sys_user u, sys_role r WHERE u.username = ? AND r.code = ?",
		username, "role_"+username); err != nil {
		t.Fatal(err)
	}
	for _, code := range permissionCodes {
		if _, err := database.ExecContext(ctx,
			"INSERT INTO sys_permission (code, name, module, status, created_at) VALUES (?, ?, 'sitecreator', 'active', ?)",
			code, code, now); err != nil {
			t.Fatal(err)
		}
		if _, err := database.ExecContext(ctx,
			"INSERT INTO sys_role_permission (role_id, permission_id) SELECT r.id, p.id FROM sys_role r, sys_permission p WHERE r.code = ? AND p.code = ?",
			"role_"+username, code); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEasyAdminDirectoryResolvesActiveUserPermissions(t *testing.T) {
	database := openSystemDB(t)
	seedUser(t, database, "editor", "active", "sitecreator.cms.read", "sitecreator.cms.write")
	directory, err := NewEasyAdminDirectory(database)
	if err != nil {
		t.Fatal(err)
	}
	perms, err := directory.PermissionsForActor(context.Background(), "editor")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"sitecreator.cms.read": true, "sitecreator.cms.write": true}
	if len(perms) != len(want) {
		t.Fatalf("perms = %v", perms)
	}
	for _, code := range perms {
		if !want[code] {
			t.Fatalf("unexpected permission %q", code)
		}
	}
}

func TestEasyAdminDirectoryRejectsDisabledAndUnknownActors(t *testing.T) {
	database := openSystemDB(t)
	seedUser(t, database, "disabled", "disabled", "sitecreator.cms.read")
	directory, err := NewEasyAdminDirectory(database)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := directory.PermissionsForActor(context.Background(), "disabled"); err == nil {
		t.Fatal("disabled user must be rejected")
	}
	if _, err := directory.PermissionsForActor(context.Background(), "ghost"); err == nil {
		t.Fatal("unknown user must be rejected")
	}
	if _, err := directory.PermissionsForActor(context.Background(), "  "); err == nil {
		t.Fatal("blank actor must be rejected")
	}
}
