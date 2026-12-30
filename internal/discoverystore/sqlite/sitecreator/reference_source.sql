CREATE TABLE IF NOT EXISTS sc_reference_source (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    source_key TEXT NOT NULL,
    source_type TEXT NOT NULL CHECK (source_type IN ('website', 'repository', 'document', 'api', 'upload', 'manual')),
    uri TEXT NOT NULL,
    authorization_state TEXT NOT NULL CHECK (authorization_state IN ('unknown', 'declared', 'authorized', 'restricted')),
    capture_mode TEXT NOT NULL DEFAULT '',
    allowed_hosts_json TEXT NOT NULL DEFAULT '[]',
    limits_json TEXT NOT NULL DEFAULT '{}',
    notes TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (project_id, source_key)
);