CREATE INDEX IF NOT EXISTS idx_sc_agent_profile_project_status
ON sc_agent_profile (project_id, status, profile_key);