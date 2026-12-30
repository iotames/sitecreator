CREATE INDEX IF NOT EXISTS idx_sc_crawl_edge_project_source
ON sc_crawl_edge (project_id, source_key, created_at DESC, id);
