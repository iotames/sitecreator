CREATE TABLE IF NOT EXISTS sc_evidence_finding (
    id TEXT PRIMARY KEY,
    project_id TEXT NOT NULL,
    source_key TEXT NOT NULL,
    capture_id TEXT NOT NULL,
    kind TEXT NOT NULL,
    statement TEXT NOT NULL,
    anchor_json TEXT NOT NULL,
    details_json TEXT NOT NULL DEFAULT '',
    extractor_version TEXT NOT NULL,
    rights_state TEXT NOT NULL,
    created_at TEXT NOT NULL,
    FOREIGN KEY (capture_id) REFERENCES sc_source_capture (id) ON DELETE RESTRICT
);
