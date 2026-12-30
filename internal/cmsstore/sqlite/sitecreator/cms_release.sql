CREATE TABLE IF NOT EXISTS sc_cms_release (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_key TEXT NOT NULL,
    digest TEXT NOT NULL,
    status TEXT NOT NULL,
    site_version INTEGER NOT NULL,
    page_count INTEGER NOT NULL,
    created_by TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    decided_by TEXT NOT NULL DEFAULT '',
    decided_at TEXT NOT NULL DEFAULT '',
    decision_note TEXT NOT NULL DEFAULT '',
    published_at TEXT NOT NULL DEFAULT '',
    UNIQUE (project_key, digest)
);
