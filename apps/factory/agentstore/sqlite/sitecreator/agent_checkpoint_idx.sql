CREATE INDEX IF NOT EXISTS idx_sc_agent_checkpoint_latest
ON sc_agent_checkpoint (project_id, session_id, sequence_no DESC);