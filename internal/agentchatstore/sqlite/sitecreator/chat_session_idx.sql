CREATE INDEX IF NOT EXISTS idx_sc_chat_session_project_updated
ON sc_chat_session (project_key, updated_at DESC);