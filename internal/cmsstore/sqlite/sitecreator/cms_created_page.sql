CREATE TABLE IF NOT EXISTS sc_cms_created_page (
    project_key TEXT NOT NULL,
    route TEXT NOT NULL,
    created_at TEXT NOT NULL,
    created_by TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (project_key, route)
);