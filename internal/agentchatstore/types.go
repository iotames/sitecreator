package agentchatstore

import (
	"encoding/json"
	"time"
)

const (
	RoleUser      = "user"
	RoleAssistant = "assistant"

	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	RunCancelled = "cancelled"
)

// Session 是一次智能助手对话会话。
type Session struct {
	ID           string    `json:"id"`
	ProjectKey   string    `json:"project_key"`
	Title        string    `json:"title"`
	CreatedBy    string    `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	MessageCount int       `json:"message_count,omitempty"`
	LastMessage  string    `json:"last_message,omitempty"`
	LastRole     string    `json:"last_role,omitempty"`
}

// Message 是会话中的一条消息（用户输入或助手最终回复）。
type Message struct {
	ID        string    `json:"id"`
	SessionID string    `json:"session_id"`
	Seq       int64     `json:"seq"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	RunID     string    `json:"run_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// RunEvent 是运行过程中展示给用户的事件时间线条目。
type RunEvent struct {
	Kind     string `json:"kind"`
	Text     string `json:"text,omitempty"`
	Command  string `json:"command,omitempty"`
	Output   string `json:"output,omitempty"`
	Status   string `json:"status,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
}

// FileChange 描述一次运行对站点文件的改动；Action 为 add / modify / delete。
type FileChange struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Size   int64  `json:"size,omitempty"`
	Backup string `json:"backup,omitempty"`
}

// Run 是一次 Codex 执行记录，包含事件时间线、变更清单与回滚元数据。
type Run struct {
	ID               string          `json:"id"`
	SessionID        string          `json:"session_id"`
	Status           string          `json:"status"`
	Prompt           string          `json:"prompt"`
	Context          json.RawMessage `json:"context"`
	ThreadID         string          `json:"thread_id,omitempty"`
	Events           []RunEvent      `json:"events"`
	Changes          []FileChange    `json:"changes"`
	Reply            string          `json:"reply,omitempty"`
	Error            string          `json:"error,omitempty"`
	SnapshotDir      string          `json:"snapshot_dir,omitempty"`
	RollbackReady    bool            `json:"rollback_ready"`
	RollbackReason   string          `json:"rollback_reason,omitempty"`
	CMSRollbackReady bool            `json:"cms_rollback_ready,omitempty"`
	CreatedBy        string          `json:"created_by"`
	StartedAt        time.Time       `json:"started_at"`
	FinishedAt       time.Time       `json:"finished_at,omitempty"`
}
