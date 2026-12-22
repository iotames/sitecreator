CREATE INDEX IF NOT EXISTS idx_sc_agent_session_project_updated
ON sc_agent_session (project_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_sc_agent_session_profile
ON sc_agent_session (project_id, profile_id, created_at DESC);