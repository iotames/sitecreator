CREATE TABLE IF NOT EXISTS sc_cms_page (
    project_key TEXT NOT NULL,
    route TEXT NOT NULL,
    title TEXT NOT NULL,
    template TEXT NOT NULL,
    version INTEGER NOT NULL CHECK (version >= 1),
    document_json TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    updated_by TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (project_key, route),
    FOREIGN KEY (project_key) REFERENCES sc_cms_site(project_key) ON DELETE CASCADE
);
