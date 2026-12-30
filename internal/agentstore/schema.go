package agentstore

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/iotames/easyadmin/infra/db"
)

//go:embed sqlite/sitecreator/*.sql
var schemaFiles embed.FS

var tableSpecs = []db.TableSpec{
	{Table: "sc_agent_profile", CreateScript: "sqlite/sitecreator/agent_profile.sql", IndexScript: "sqlite/sitecreator/agent_profile_idx.sql"},
	{Table: "sc_agent_session", CreateScript: "sqlite/sitecreator/agent_session.sql", IndexScript: "sqlite/sitecreator/agent_session_idx.sql"},
	{Table: "sc_agent_event", CreateScript: "sqlite/sitecreator/agent_event.sql", IndexScript: "sqlite/sitecreator/agent_event_idx.sql"},
	{Table: "sc_agent_checkpoint", CreateScript: "sqlite/sitecreator/agent_checkpoint.sql", IndexScript: "sqlite/sitecreator/agent_checkpoint_idx.sql"},
	{Table: "sc_agent_handoff", CreateScript: "sqlite/sitecreator/agent_handoff.sql", IndexScript: "sqlite/sitecreator/agent_handoff_idx.sql"},
	{Table: "sc_tool_execution", CreateScript: "sqlite/sitecreator/tool_execution.sql", IndexScript: "sqlite/sitecreator/tool_execution_idx.sql"},
	{Table: "sc_tool_policy_decision", CreateScript: "sqlite/sitecreator/tool_policy_decision.sql", IndexScript: "sqlite/sitecreator/tool_policy_decision_idx.sql"},
	{Table: "sc_tool_approval", CreateScript: "sqlite/sitecreator/tool_approval.sql", IndexScript: "sqlite/sitecreator/tool_approval_idx.sql"},
	{Table: "sc_agent_task_link", CreateScript: "sqlite/sitecreator/task_link.sql", IndexScript: "sqlite/sitecreator/task_link_idx.sql"},
}

type embeddedSQLSource struct{}

func (embeddedSQLSource) SQL(name string) (string, error) {
	content, err := fs.ReadFile(schemaFiles, name)
	if err != nil {
		return "", fmt.Errorf("agentstore: read SQL script %q: %w", name, err)
	}
	return string(content), nil
}

// Store is the SQL-backed Agent repository. It uses EasyAdmin's managed DB and
// never opens or owns a separate connection pool.
type Store struct {
	db *db.DB
}

// New registers SiteCreator's namespaced SQL scripts and idempotently creates the
// Agent tables. The initial supported dialect is SQLite, matching the verified
// single-node EasyAdmin deployment baseline.
func New(database *db.DB) (*Store, error) {
	if database == nil {
		return nil, fmt.Errorf("agentstore: database is required")
	}
	if database.Driver() != "sqlite" {
		return nil, fmt.Errorf("agentstore: database driver %q is not supported yet; SQLite is the verified baseline", database.Driver())
	}
	if err := database.RegisterSQLSource(embeddedSQLSource{}); err != nil {
		return nil, fmt.Errorf("agentstore: register SQL source: %w", err)
	}
	if err := db.EnsureTables(database, tableSpecs); err != nil {
		return nil, fmt.Errorf("agentstore: ensure Agent schema: %w", err)
	}
	return &Store{db: database}, nil
}
