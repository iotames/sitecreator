CREATE INDEX IF NOT EXISTS idx_sc_agent_task_link_project_session
ON sc_agent_task_link (project_id, session_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS uq_sc_agent_task_link_active_session
ON sc_agent_task_link (session_id)
WHERE status IN ('pending', 'running');