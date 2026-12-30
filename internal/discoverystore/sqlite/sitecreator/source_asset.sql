CREATE TABLE IF NOT EXISTS sc_source_asset (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    source_key TEXT NOT NULL,
    capture_id TEXT NOT NULL,
    location TEXT NOT NULL,
    asset_kind TEXT NOT NULL,
    mime TEXT NOT NULL,
    object_key TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    size INTEGER NOT NULL CHECK (size >= 0),
    extractor_version TEXT NOT NULL,
    rights_state TEXT NOT NULL,
    captured_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (capture_id) REFERENCES sc_source_capture (id) ON DELETE RESTRICT
);
