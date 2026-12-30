package agentpolicy

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/iotames/sitecreator/lib/agent"
)

type fakeDirectory struct {
	perms map[string][]string
	err   error
}

func (f fakeDirectory) PermissionsForActor(_ context.Context, actorID string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.perms[actorID], nil
}

func readTool() agent.ToolSpec {
	return agent.ToolSpec{
		Name: "cms.page.read", Version: "1.0.0", Effect: agent.EffectRead,
		Scope: agent.ToolScopeProject, RequiredPermission: "sitecreator.cms.read",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}
}

func writeTool() agent.ToolSpec {
	return agent.ToolSpec{
		Name: "cms.page.write", Version: "1.0.0", Effect: agent.EffectWrite,
		Scope: agent.ToolScopeProject, RequiredPermission: "sitecreator.cms.write",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	}
}

func humanScope() agent.ToolScope {
	return agent.ToolScope{
		ProjectID: "jianye", SessionID: "session-1", RunID: "run-1",
		ActorKind: agent.EventActorHuman, ActorID: "editor",
	}
}

func evaluate(t *testing.T, policy *Policy, scope agent.ToolScope, spec agent.ToolSpec) (agent.ToolPolicyDecision, error) {
	t.Helper()
	return policy.Evaluate(context.Background(), agent.ToolPolicyRequest{
		Scope: scope, Spec: spec, InputHash: "input-hash", ActionDigest: "action-digest",
	})
}

func TestPolicyAllowsHumanWithRequiredPermission(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{perms: map[string][]string{
		"editor": {"sitecreator.cms.read"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	decision, err := evaluate(t, policy, humanScope(), readTool())
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Allowed || decision.ApprovalRequired || decision.PolicyVersion != PolicyVersion {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestPolicyDeniesMissingPermission(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{perms: map[string][]string{"editor": {"sitecreator.cms.read"}}})
	if err != nil {
		t.Fatal(err)
	}
	decision, err := evaluate(t, policy, humanScope(), writeTool())
	if err != nil {
		t.Fatal(err)
	}
	if decision.Allowed || decision.ReasonCode != "MISSING_PERMISSION" {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestPolicyAcceptsWildcardPermission(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{perms: map[string][]string{"editor": {"*"}}})
	if err != nil {
		t.Fatal(err)
	}
	decision, err := evaluate(t, policy, humanScope(), writeTool())
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Allowed {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestPolicyDeniesMutatingToolWithoutPermissionMetadata(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{perms: map[string][]string{"editor": {"*"}}})
	if err != nil {
		t.Fatal(err)
	}
	spec := writeTool()
	spec.RequiredPermission = ""
	decision, err := evaluate(t, policy, humanScope(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Allowed || decision.ReasonCode != "TOOL_METADATA_INVALID" {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestPolicyRequiresApprovalForDestructiveEffect(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{perms: map[string][]string{"editor": {"*"}}})
	if err != nil {
		t.Fatal(err)
	}
	spec := writeTool()
	spec.Effect = agent.EffectDestructive
	spec.RequiresApproval = false
	decision, err := evaluate(t, policy, humanScope(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if !decision.Allowed || !decision.ApprovalRequired {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestPolicyDeniesNonHumanActor(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{perms: map[string][]string{"editor": {"*"}}})
	if err != nil {
		t.Fatal(err)
	}
	scope := humanScope()
	scope.ActorKind = agent.EventActorAgent
	decision, err := evaluate(t, policy, scope, readTool())
	if err != nil {
		t.Fatal(err)
	}
	if decision.Allowed || decision.ReasonCode != "ACTOR_NOT_AUTHORIZED" {
		t.Fatalf("decision = %+v", decision)
	}
}

func TestPolicyFailsClosedWhenDirectoryFails(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{err: errors.New("identity store unavailable")})
	if err != nil {
		t.Fatal(err)
	}
	decision, err := evaluate(t, policy, humanScope(), readTool())
	if err == nil {
		t.Fatal("expected directory failure to surface as an error")
	}
	if decision.Allowed {
		t.Fatalf("decision must not allow on backend failure: %+v", decision)
	}
}

func TestPolicyDeniesMissingProjectScope(t *testing.T) {
	policy, err := NewPolicy(fakeDirectory{perms: map[string][]string{"editor": {"*"}}})
	if err != nil {
		t.Fatal(err)
	}
	scope := humanScope()
	scope.ProjectID = ""
	decision, err := evaluate(t, policy, scope, readTool())
	if err != nil {
		t.Fatal(err)
	}
	if decision.Allowed || decision.ReasonCode != "PROJECT_SCOPE_MISSING" {
		t.Fatalf("decision = %+v", decision)
	}
}
