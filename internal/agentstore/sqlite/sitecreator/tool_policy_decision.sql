CREATE TABLE IF NOT EXISTS sc_tool_policy_decision (
    id TEXT PRIMARY KEY,
    execution_id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    session_id TEXT NOT NULL,
    actor_kind TEXT NOT NULL CHECK (actor_kind IN ('human', 'agent')),
    actor_id TEXT NOT NULL,
    tool_name TEXT NOT NULL,
    tool_version TEXT NOT NULL,
    input_hash TEXT NOT NULL,
    action_digest TEXT NOT NULL,
    allowed INTEGER NOT NULL CHECK (allowed IN (0, 1)),
    approval_required INTEGER NOT NULL CHECK (approval_required IN (0, 1)),
    policy_version TEXT NOT NULL DEFAULT '',
    reason_code TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    FOREIGN KEY (execution_id) REFERENCES sc_tool_execution (id) ON DELETE RESTRICT
);