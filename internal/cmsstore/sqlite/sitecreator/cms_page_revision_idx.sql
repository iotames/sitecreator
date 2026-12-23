CREATE INDEX IF NOT EXISTS idx_sc_cms_page_revision_lookup
ON sc_cms_page_revision (project_key, route, version DESC);
