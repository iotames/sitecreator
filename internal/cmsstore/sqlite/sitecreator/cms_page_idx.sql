CREATE INDEX IF NOT EXISTS idx_sc_cms_page_project_title
ON sc_cms_page (project_key, title);
