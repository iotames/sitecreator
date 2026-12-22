CREATE TABLE IF NOT EXISTS sc_agent_checkpoint (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    session_id TEXT NOT NULL,
    sequence_no INTEGER NOT NULL CHECK (sequence_no >= 0),
    schema_version INTEGER NOT NULL CHECK (schema_version >= 1),
    summary TEXT NOT NULL DEFAULT '',
    state_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (session_id, sequence_no),
    FOREIGN KEY (session_id) REFERENCES sc_agent_session (id) ON DELETE RESTRICT
);