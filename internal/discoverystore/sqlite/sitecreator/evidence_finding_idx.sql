CREATE INDEX IF NOT EXISTS idx_sc_evidence_finding_project_capture
ON sc_evidence_finding (project_id, capture_id, created_at DESC, id);

CREATE INDEX IF NOT EXISTS idx_sc_evidence_finding_project_source
ON sc_evidence_finding (project_id, source_key, created_at DESC);
