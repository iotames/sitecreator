CREATE INDEX IF NOT EXISTS idx_sc_agent_event_project_session_time
ON sc_agent_event (project_id, session_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_sc_agent_event_correlation
ON sc_agent_event (project_id, correlation_id);