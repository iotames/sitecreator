CREATE TABLE IF NOT EXISTS sc_agent_session (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    profile_id TEXT NOT NULL,
    executor_key TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'waiting', 'completed', 'failed', 'cancelled')),
    context_version INTEGER NOT NULL DEFAULT 1 CHECK (context_version >= 1),
    summary TEXT NOT NULL DEFAULT '',
    last_sequence INTEGER NOT NULL DEFAULT 0 CHECK (last_sequence >= 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    FOREIGN KEY (profile_id) REFERENCES sc_agent_profile (id) ON DELETE RESTRICT
);