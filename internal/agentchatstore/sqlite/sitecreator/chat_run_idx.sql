CREATE INDEX IF NOT EXISTS idx_sc_chat_run_session_started
ON sc_chat_run (session_id, started_at DESC);