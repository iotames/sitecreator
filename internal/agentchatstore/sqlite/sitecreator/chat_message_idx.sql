CREATE UNIQUE INDEX IF NOT EXISTS idx_sc_chat_message_session_seq
ON sc_chat_message (session_id, seq);