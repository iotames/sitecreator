CREATE INDEX IF NOT EXISTS idx_sc_source_capture_project_source
ON sc_source_capture (project_id, source_key, captured_at DESC, id);

CREATE INDEX IF NOT EXISTS idx_sc_source_capture_project_sha
ON sc_source_capture (project_id, sha256);

CREATE INDEX IF NOT EXISTS idx_sc_source_capture_project_object
ON sc_source_capture (project_id, object_key);
