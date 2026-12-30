// Package agentpolicy adapts SiteCreator's platform identity, permission and approval
// facts to the provider-neutral Agent tool policy and approval contracts.
package agentpolicy

import (
	"context"
	"fmt"
	"strings"

	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/sitecreator/lib/agent"
)

// PolicyVersion identifies the deployed evaluation rules recorded with every decision.
const PolicyVersion = "sitecreator.agentpolicy/1"

// ActorDirectory resolves an authenticated platform actor's effective permissions.
type ActorDirectory interface {
	PermissionsForActor(ctx context.Context, actorID string) ([]string, error)
}

// Policy evaluates one proposed tool invocation against the trusted run scope and the
// initiating human actor's platform permissions. Unknown actors, missing permission
// metadata and directory errors fail closed.
type Policy struct {
	actors ActorDirectory
}

func NewPolicy(actors ActorDirectory) (*Policy, error) {
	if actors == nil {
		return nil, fmt.Errorf("agentpolicy: actor directory is required")
	}
	return &Policy{actors: actors}, nil
}

// Evaluate never grants a mutating tool that lacks permission metadata.
func (p *Policy) Evaluate(ctx context.Context, request agent.ToolPolicyRequest) (agent.ToolPolicyDecision, error) {
	if ctx == nil {
		return agent.ToolPolicyDecision{}, fmt.Errorf("agentpolicy: evaluate requires context")
	}
	if err := ctx.Err(); err != nil {
		return agent.ToolPolicyDecision{}, err
	}
	if strings.TrimSpace(request.Scope.ProjectID) == "" {
		return deny("PROJECT_SCOPE_MISSING", "tool scope does not bind a project"), nil
	}
	if err := validateSpecMetadata(request.Spec); err != nil {
		return deny("TOOL_METADATA_INVALID", err.Error()), nil
	}
	// Only authenticated human actors have a platform permission identity today.
	// Agent and system actors need a profile-to-permission mapping that does not
	// exist yet, so they are denied instead of being granted implicitly.
	if request.Scope.ActorKind != agent.EventActorHuman {
		return deny("ACTOR_NOT_AUTHORIZED", "actor kind has no permission identity"), nil
	}
	perms, err := p.actors.PermissionsForActor(ctx, request.Scope.ActorID)
	if err != nil {
		return agent.ToolPolicyDecision{}, fmt.Errorf("agentpolicy: resolve actor permission: %w", err)
	}
	if !auth.Has(perms, request.Spec.RequiredPermission) {
		return deny("MISSING_PERMISSION", "actor lacks "+request.Spec.RequiredPermission), nil
	}
	approvalRequired := request.Spec.RequiresApproval || request.Spec.Effect == agent.EffectDestructive
	return agent.ToolPolicyDecision{
		Allowed:          true,
		ApprovalRequired: approvalRequired,
		PolicyVersion:    PolicyVersion,
		ReasonCode:       "ALLOWED",
		Reason:           "actor permission satisfied",
	}, nil
}

func deny(code, reason string) agent.ToolPolicyDecision {
	return agent.ToolPolicyDecision{
		Allowed:       false,
		PolicyVersion: PolicyVersion,
		ReasonCode:    code,
		Reason:        reason,
	}
}

func validateSpecMetadata(spec agent.ToolSpec) error {
	switch spec.Effect {
	case agent.EffectRead, agent.EffectWrite, agent.EffectExternal, agent.EffectDestructive:
	default:
		return fmt.Errorf("unknown tool effect %q", spec.Effect)
	}
	if spec.Effect != agent.EffectRead && strings.TrimSpace(spec.RequiredPermission) == "" {
		return fmt.Errorf("mutating tool %q must declare a required permission", spec.Name)
	}
	return nil
}

var _ agent.ToolPolicy = (*Policy)(nil)
