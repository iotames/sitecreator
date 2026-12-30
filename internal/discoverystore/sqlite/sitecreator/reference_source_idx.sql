CREATE INDEX IF NOT EXISTS idx_sc_reference_source_project_type
ON sc_reference_source (project_id, source_type, source_key);