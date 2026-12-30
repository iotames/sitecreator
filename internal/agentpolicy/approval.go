package agentpolicy

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/iotames/sitecreator/lib/agent"
)

// DefaultApprovalTTL bounds how long a human decision stays usable.
const DefaultApprovalTTL = 30 * time.Minute

// ApprovalRequest describes one exact action a human is asked to authorize.
type ApprovalRequest struct {
	Scope        agent.ToolScope
	Spec         agent.ToolSpec
	InputHash    string
	ActionDigest string
	RequestedBy  string
	TTL          time.Duration
}

// ApprovalService issues action-bound approvals and verifies single-use tokens.
// It implements agent.ToolApprovalVerifier for the central tool dispatcher.
type ApprovalService struct {
	repo  agent.ToolApprovalRepository
	now   func() time.Time
	newID func() (string, error)
}

func NewApprovalService(repo agent.ToolApprovalRepository) (*ApprovalService, error) {
	if repo == nil {
		return nil, fmt.Errorf("agentpolicy: approval repository is required")
	}
	return &ApprovalService{repo: repo, now: func() time.Time { return time.Now().UTC() }, newID: randomID}, nil
}

// RequestApproval creates a pending approval bound to the exact action digest. The
// returned token is shown once; only its SHA-256 digest is persisted.
func (s *ApprovalService) RequestApproval(ctx context.Context, request ApprovalRequest) (agent.ToolApproval, string, error) {
	if s == nil || s.repo == nil {
		return agent.ToolApproval{}, "", fmt.Errorf("agentpolicy: approval service is not initialized")
	}
	if ctx == nil {
		return agent.ToolApproval{}, "", fmt.Errorf("agentpolicy: approval request requires context")
	}
	if request.Scope.ProjectID == "" || request.Scope.SessionID == "" || request.Scope.RunID == "" {
		return agent.ToolApproval{}, "", fmt.Errorf("agentpolicy: approval requires trusted project, session and run scope")
	}
	if request.Scope.ActorKind != agent.EventActorHuman || strings.TrimSpace(request.Scope.ActorID) == "" {
		return agent.ToolApproval{}, "", fmt.Errorf("agentpolicy: approval binds a human actor")
	}
	if request.Spec.Name == "" || request.Spec.Version == "" || request.ActionDigest == "" || request.InputHash == "" {
		return agent.ToolApproval{}, "", fmt.Errorf("agentpolicy: approval requires tool identity, input hash and action digest")
	}
	if strings.TrimSpace(request.RequestedBy) == "" {
		return agent.ToolApproval{}, "", fmt.Errorf("agentpolicy: approval requires a requester")
	}
	ttl := request.TTL
	if ttl <= 0 {
		ttl = DefaultApprovalTTL
	}
	id, err := s.newID()
	if err != nil {
		return agent.ToolApproval{}, "", err
	}
	token, err := randomToken()
	if err != nil {
		return agent.ToolApproval{}, "", err
	}
	now := s.now()
	approval := agent.ToolApproval{
		ID: id, ProjectID: request.Scope.ProjectID, SessionID: request.Scope.SessionID, RunID: request.Scope.RunID,
		ActorKind: request.Scope.ActorKind, ActorID: request.Scope.ActorID,
		ToolName: request.Spec.Name, ToolVersion: request.Spec.Version,
		InputHash: request.InputHash, ActionDigest: request.ActionDigest,
		TokenHash: tokenDigest(token), Status: agent.ToolApprovalPending,
		RequestedBy: request.RequestedBy, ExpiresAt: now.Add(ttl), CreatedAt: now,
	}
	if err := s.repo.CreateToolApproval(ctx, approval); err != nil {
		return agent.ToolApproval{}, "", err
	}
	return approval, token, nil
}

// DecideApproval records a human decision. Only a human approver is accepted; the
// persisted fact is bound to the approval's exact action digest.
func (s *ApprovalService) DecideApproval(ctx context.Context, projectID, approvalID string, approver agent.EventActorKind, approverID string, approve bool) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("agentpolicy: approval service is not initialized")
	}
	if approver != agent.EventActorHuman {
		return fmt.Errorf("agentpolicy: only a human approver can decide a tool approval")
	}
	if strings.TrimSpace(approverID) == "" {
		return fmt.Errorf("agentpolicy: approver id is required")
	}
	status := agent.ToolApprovalRejected
	if approve {
		status = agent.ToolApprovalApproved
	}
	changed, err := s.repo.DecideToolApproval(ctx, projectID, approvalID, status, approverID, s.now())
	if err != nil {
		return fmt.Errorf("agentpolicy: record approval decision: %w", err)
	}
	if !changed {
		return fmt.Errorf("agentpolicy: approval %q is not pending", approvalID)
	}
	return nil
}

// Verify checks the presented token against the run scope, tool identity and exact
// action digest, then atomically spends it. Replay and expiry fail closed.
func (s *ApprovalService) Verify(ctx context.Context, scope agent.ToolScope, spec agent.ToolSpec, actionDigest, token string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("agentpolicy: approval service is not initialized")
	}
	if ctx == nil {
		return fmt.Errorf("agentpolicy: approval verification requires context")
	}
	if strings.TrimSpace(token) == "" || actionDigest == "" {
		return fmt.Errorf("%w: token and action digest are required", agent.ErrToolApprovalInvalid)
	}
	approval, err := s.repo.GetToolApprovalByTokenHash(ctx, tokenDigest(token))
	if errors.Is(err, agent.ErrNotFound) {
		return fmt.Errorf("%w: unknown token", agent.ErrToolApprovalInvalid)
	}
	if err != nil {
		return err
	}
	if approval.ProjectID != scope.ProjectID || approval.SessionID != scope.SessionID ||
		approval.RunID != scope.RunID || approval.ActorKind != scope.ActorKind ||
		approval.ActorID != scope.ActorID || approval.ToolName != spec.Name ||
		approval.ToolVersion != spec.Version || approval.ActionDigest != actionDigest {
		return fmt.Errorf("%w: approval does not match this action", agent.ErrToolApprovalInvalid)
	}
	if approval.Status != agent.ToolApprovalApproved {
		return fmt.Errorf("%w: approval is %s", agent.ErrToolApprovalInvalid, approval.Status)
	}
	consumed, err := s.repo.ConsumeToolApproval(ctx, scope.ProjectID, approval.ID, s.now())
	if err != nil {
		return fmt.Errorf("agentpolicy: consume approval: %w", err)
	}
	if !consumed {
		return fmt.Errorf("%w: approval expired or already used", agent.ErrToolApprovalInvalid)
	}
	return nil
}

func tokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("agentpolicy: generate approval token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

func randomID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("agentpolicy: generate approval id: %w", err)
	}
	return "appr_" + hex.EncodeToString(raw[:]), nil
}

var _ agent.ToolApprovalVerifier = (*ApprovalService)(nil)
