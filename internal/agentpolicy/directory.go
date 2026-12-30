package agentpolicy

import (
	"context"
	"fmt"
	"strings"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/db"
)

// EasyAdminDirectory resolves actor permissions from EasyAdmin's own users, roles and
// permissions. It never invents a second identity store.
type EasyAdminDirectory struct {
	store *system.Store
}

func NewEasyAdminDirectory(database *db.DB) (*EasyAdminDirectory, error) {
	if database == nil {
		return nil, fmt.Errorf("agentpolicy: database is required")
	}
	return &EasyAdminDirectory{store: system.NewStore(database)}, nil
}

// PermissionsForActor treats actorID as the EasyAdmin username. Unknown or disabled
// users return an error so the dispatcher fails closed.
func (d *EasyAdminDirectory) PermissionsForActor(ctx context.Context, actorID string) ([]string, error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentpolicy: permission lookup requires context")
	}
	username := strings.TrimSpace(actorID)
	if username == "" {
		return nil, fmt.Errorf("agentpolicy: actor id is required")
	}
	user, err := d.store.GetUserByUsername(ctx, username)
	if err != nil {
		return nil, fmt.Errorf("agentpolicy: load actor %q: %w", username, err)
	}
	if !user.Active() {
		return nil, fmt.Errorf("agentpolicy: actor %q is disabled", username)
	}
	return d.store.GetUserPermissions(ctx, user.ID)
}

var _ ActorDirectory = (*EasyAdminDirectory)(nil)
