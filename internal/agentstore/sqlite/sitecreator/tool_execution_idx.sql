CREATE INDEX IF NOT EXISTS idx_sc_tool_execution_project_session_time
ON sc_tool_execution (project_id, session_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_sc_tool_execution_run
ON sc_tool_execution (project_id, run_id);
CREATE UNIQUE INDEX IF NOT EXISTS uq_sc_tool_execution_idempotency
ON sc_tool_execution (project_id, actor_id, tool_name, idempotency_key)
WHERE idempotency_key <> '';