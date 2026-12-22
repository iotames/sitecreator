CREATE TABLE IF NOT EXISTS sc_agent_event (
    event_id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    session_id TEXT NOT NULL,
    sequence_no INTEGER NOT NULL CHECK (sequence_no > 0),
    event_type TEXT NOT NULL,
    schema_version INTEGER NOT NULL CHECK (schema_version >= 1),
    actor_kind TEXT NOT NULL CHECK (actor_kind IN ('human', 'agent', 'system', 'tool')),
    actor_id TEXT NOT NULL,
    correlation_id TEXT NOT NULL DEFAULT '',
    causation_id TEXT NOT NULL DEFAULT '',
    payload_json TEXT NOT NULL DEFAULT '{}',
    occurred_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (session_id, sequence_no),
    FOREIGN KEY (session_id) REFERENCES sc_agent_session (id) ON DELETE RESTRICT
);