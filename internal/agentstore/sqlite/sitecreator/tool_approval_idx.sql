CREATE INDEX IF NOT EXISTS idx_sc_tool_approval_project_run
ON sc_tool_approval (project_id, run_id);
CREATE INDEX IF NOT EXISTS idx_sc_tool_approval_project_status
ON sc_tool_approval (project_id, status, expires_at);
