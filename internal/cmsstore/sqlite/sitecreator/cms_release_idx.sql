CREATE INDEX IF NOT EXISTS idx_sc_cms_release_project_status
ON sc_cms_release (project_key, status, id DESC);
