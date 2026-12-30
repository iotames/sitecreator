package agentstore

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/lib/agent"
)

const toolApprovalColumns = "id, project_id, session_id, run_id, actor_kind, actor_id, tool_name, tool_version, " +
	"input_hash, action_digest, token_hash, status, requested_by, decided_by, decided_at, expires_at, consumed_at, created_at"

// CreateToolApproval stores one pending approval bound to an exact action digest.
func (s *Store) CreateToolApproval(ctx context.Context, approval agent.ToolApproval) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: CreateToolApproval requires context")
	}
	if approval.ID == "" || approval.ProjectID == "" || approval.SessionID == "" || approval.RunID == "" ||
		approval.ActorID == "" || approval.ToolName == "" || approval.ToolVersion == "" ||
		approval.InputHash == "" || approval.ActionDigest == "" || approval.TokenHash == "" || approval.RequestedBy == "" {
		return fmt.Errorf("agentstore: tool approval identity, digests and requester are required")
	}
	if approval.Status != agent.ToolApprovalPending {
		return fmt.Errorf("agentstore: new tool approval must be pending")
	}
	switch approval.ActorKind {
	case agent.EventActorHuman, agent.EventActorAgent, agent.EventActorSystem:
	default:
		return fmt.Errorf("agentstore: invalid tool approval actor kind %q", approval.ActorKind)
	}
	if approval.CreatedAt.IsZero() {
		approval.CreatedAt = time.Now().UTC()
	}
	if !approval.ExpiresAt.After(approval.CreatedAt) {
		return fmt.Errorf("agentstore: tool approval must expire after creation")
	}
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO sc_tool_approval ("+toolApprovalColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, NULL, ?)",
		approval.ID, approval.ProjectID, approval.SessionID, approval.RunID,
		approval.ActorKind, approval.ActorID, approval.ToolName, approval.ToolVersion,
		approval.InputHash, approval.ActionDigest, approval.TokenHash, approval.Status,
		approval.RequestedBy, "", db.FormatTime(approval.ExpiresAt), db.FormatTime(approval.CreatedAt))
	if err != nil {
		return fmt.Errorf("agentstore: create tool approval: %w", err)
	}
	return nil
}

// GetToolApprovalByTokenHash loads the approval that owns a presented token digest.
func (s *Store) GetToolApprovalByTokenHash(ctx context.Context, tokenHash string) (agent.ToolApproval, error) {
	if ctx == nil {
		return agent.ToolApproval{}, fmt.Errorf("agentstore: GetToolApprovalByTokenHash requires context")
	}
	if tokenHash == "" {
		return agent.ToolApproval{}, fmt.Errorf("agentstore: token hash is required")
	}
	row, err := s.db.QueryRowContext(ctx, "SELECT "+toolApprovalColumns+" FROM sc_tool_approval WHERE token_hash = ?", tokenHash)
	if err != nil {
		return agent.ToolApproval{}, fmt.Errorf("agentstore: query tool approval: %w", err)
	}
	approval, err := scanToolApproval(row)
	if err != nil {
		return agent.ToolApproval{}, fmt.Errorf("agentstore: load tool approval: %w", err)
	}
	return approval, nil
}

// DecideToolApproval records one human decision. The transition only succeeds while
// the approval is still pending; a repeated or concurrent decision returns false.
func (s *Store) DecideToolApproval(ctx context.Context, projectID, approvalID string, status agent.ToolApprovalStatus, decidedBy string, decidedAt time.Time) (bool, error) {
	if ctx == nil {
		return false, fmt.Errorf("agentstore: DecideToolApproval requires context")
	}
	if projectID == "" || approvalID == "" || decidedBy == "" {
		return false, fmt.Errorf("agentstore: approval decision requires project, approval and decider")
	}
	if status != agent.ToolApprovalApproved && status != agent.ToolApprovalRejected {
		return false, fmt.Errorf("agentstore: approval decision must approve or reject")
	}
	if decidedAt.IsZero() {
		decidedAt = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx,
		"UPDATE sc_tool_approval SET status = ?, decided_by = ?, decided_at = ? WHERE project_id = ? AND id = ? AND status = ?",
		status, decidedBy, db.FormatTime(decidedAt), projectID, approvalID, agent.ToolApprovalPending)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// ConsumeToolApproval atomically spends an approved, unexpired approval. It returns
// false when another verifier consumed it first or the expiry boundary has passed.
func (s *Store) ConsumeToolApproval(ctx context.Context, projectID, approvalID string, consumedAt time.Time) (bool, error) {
	if ctx == nil {
		return false, fmt.Errorf("agentstore: ConsumeToolApproval requires context")
	}
	if projectID == "" || approvalID == "" {
		return false, fmt.Errorf("agentstore: approval consumption requires project and approval")
	}
	if consumedAt.IsZero() {
		consumedAt = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx,
		"UPDATE sc_tool_approval SET status = ?, consumed_at = ? "+
			"WHERE project_id = ? AND id = ? AND status = ? AND expires_at > ?",
		agent.ToolApprovalConsumed, db.FormatTime(consumedAt), projectID, approvalID,
		agent.ToolApprovalApproved, db.FormatTime(consumedAt))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func scanToolApproval(row scanner) (agent.ToolApproval, error) {
	var a agent.ToolApproval
	var actorKind, status, expiresAt, createdAt string
	var decidedBy, decidedAt, consumedAt sql.NullString
	if err := row.Scan(
		&a.ID, &a.ProjectID, &a.SessionID, &a.RunID, &actorKind, &a.ActorID,
		&a.ToolName, &a.ToolVersion, &a.InputHash, &a.ActionDigest, &a.TokenHash,
		&status, &a.RequestedBy, &decidedBy, &decidedAt, &expiresAt, &consumedAt, &createdAt,
	); err != nil {
		return a, classifyNoRows(err)
	}
	a.ActorKind = agent.EventActorKind(actorKind)
	a.Status = agent.ToolApprovalStatus(status)
	a.DecidedBy = decidedBy.String
	var err error
	if a.DecidedAt, err = optionalTimestamp(decidedAt.String); err != nil {
		return a, err
	}
	if a.ExpiresAt, err = timestamp(expiresAt); err != nil {
		return a, err
	}
	if a.ConsumedAt, err = optionalTimestamp(consumedAt.String); err != nil {
		return a, err
	}
	if a.CreatedAt, err = timestamp(createdAt); err != nil {
		return a, err
	}
	return a, nil
}

func optionalTimestamp(value string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	t, err := timestamp(value)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

var _ agent.ToolApprovalRepository = (*Store)(nil)
