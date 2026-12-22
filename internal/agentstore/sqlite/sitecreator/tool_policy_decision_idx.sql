CREATE INDEX IF NOT EXISTS idx_sc_tool_policy_project_execution
ON sc_tool_policy_decision (project_id, execution_id, created_at);
CREATE INDEX IF NOT EXISTS idx_sc_tool_policy_project_actor
ON sc_tool_policy_decision (project_id, actor_id, created_at DESC);