CREATE INDEX IF NOT EXISTS idx_sc_source_asset_project_capture
ON sc_source_asset (project_id, capture_id, id);

CREATE INDEX IF NOT EXISTS idx_sc_source_asset_project_object
ON sc_source_asset (project_id, object_key);

CREATE INDEX IF NOT EXISTS idx_sc_source_asset_project_sha
ON sc_source_asset (project_id, sha256);
