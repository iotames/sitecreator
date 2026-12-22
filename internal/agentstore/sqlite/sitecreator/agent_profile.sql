CREATE TABLE IF NOT EXISTS sc_agent_profile (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    profile_key TEXT NOT NULL,
    role TEXT NOT NULL,
    executor_key TEXT NOT NULL,
    policy_ref TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('active', 'disabled')),
    config_json TEXT NOT NULL DEFAULT '{}',
    config_version INTEGER NOT NULL DEFAULT 1 CHECK (config_version >= 1),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (project_id, profile_key)
);