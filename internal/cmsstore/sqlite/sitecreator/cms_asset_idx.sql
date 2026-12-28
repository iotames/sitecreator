CREATE INDEX IF NOT EXISTS idx_sc_cms_asset_project
ON sc_cms_asset (project_key, created_at DESC);
