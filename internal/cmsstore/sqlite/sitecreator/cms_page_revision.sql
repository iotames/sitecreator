CREATE TABLE IF NOT EXISTS sc_cms_page_revision (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_key TEXT NOT NULL,
    route TEXT NOT NULL,
    version INTEGER NOT NULL,
    document_json TEXT NOT NULL,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL DEFAULT '',
    UNIQUE (project_key, route, version)
);
