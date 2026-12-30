CREATE TABLE IF NOT EXISTS sc_crawl_edge (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    source_key TEXT NOT NULL,
    from_location TEXT NOT NULL,
    to_location TEXT NOT NULL,
    relation TEXT NOT NULL,
    status TEXT NOT NULL,
    skip_reason TEXT NOT NULL DEFAULT '',
    depth INTEGER NOT NULL DEFAULT 0 CHECK (depth >= 0),
    created_at TEXT NOT NULL,
    FOREIGN KEY (project_id, source_key) REFERENCES sc_reference_source (project_id, source_key)
);
