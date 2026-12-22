CREATE INDEX IF NOT EXISTS idx_sc_agent_handoff_project_session
ON sc_agent_handoff (project_id, session_id, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS uq_sc_agent_handoff_pending
ON sc_agent_handoff (session_id) WHERE status = 'pending';