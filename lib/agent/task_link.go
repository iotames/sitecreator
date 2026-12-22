package agent

import (
	"fmt"
	"strings"
	"time"
)

type AgentTaskLinkStatus string

const (
	AgentTaskPending     AgentTaskLinkStatus = "pending"
	AgentTaskRunning     AgentTaskLinkStatus = "running"
	AgentTaskSucceeded   AgentTaskLinkStatus = "succeeded"
	AgentTaskFailed      AgentTaskLinkStatus = "failed"
	AgentTaskCancelled   AgentTaskLinkStatus = "cancelled"
	AgentTaskInterrupted AgentTaskLinkStatus = "interrupted"
)

// AgentTaskLink binds an EasyAdmin durable task to one SiteCreator run and session.
// TaskNo is issued by EasyAdmin; the business identity and lifecycle remain in SiteCreator.
type AgentTaskLink struct {
	ID        string              `json:"id"`
	TaskNo    string              `json:"task_no"`
	ProjectID string              `json:"project_id"`
	SessionID string              `json:"session_id"`
	RunID     string              `json:"run_id"`
	TaskKind  string              `json:"task_kind"`
	AttemptNo int64               `json:"attempt_no"`
	Status    AgentTaskLinkStatus `json:"status"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

func (l AgentTaskLink) Validate() error {
	if strings.TrimSpace(l.ID) == "" || strings.TrimSpace(l.TaskNo) == "" ||
		strings.TrimSpace(l.ProjectID) == "" || strings.TrimSpace(l.SessionID) == "" ||
		strings.TrimSpace(l.RunID) == "" || strings.TrimSpace(l.TaskKind) == "" {
		return fmt.Errorf("agent: task link identity fields are required")
	}
	if l.AttemptNo < 1 {
		return fmt.Errorf("agent: task link attempt number must be positive")
	}
	switch l.Status {
	case AgentTaskPending, AgentTaskRunning, AgentTaskSucceeded, AgentTaskFailed, AgentTaskCancelled, AgentTaskInterrupted:
	default:
		return fmt.Errorf("agent: invalid task link status %q", l.Status)
	}
	return nil
}

func IsActiveTaskLinkStatus(status AgentTaskLinkStatus) bool {
	return status == AgentTaskPending || status == AgentTaskRunning
}

func CanTransitionTaskLink(from, to AgentTaskLinkStatus) bool {
	switch from {
	case AgentTaskPending:
		return to == AgentTaskRunning || to == AgentTaskFailed ||
			to == AgentTaskCancelled || to == AgentTaskInterrupted
	case AgentTaskRunning:
		return to == AgentTaskSucceeded || to == AgentTaskFailed ||
			to == AgentTaskCancelled || to == AgentTaskInterrupted
	default:
		return false
	}
}
