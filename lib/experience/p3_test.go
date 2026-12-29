package experience

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestFixturesPassSchemaAndIntegrity(t *testing.T) {
	fixtures := Fixtures()
	if len(fixtures) != 4 {
		t.Fatalf("expected 4 fixture blueprints, got %d", len(fixtures))
	}
	kinds := make(map[Kind]bool, len(fixtures))
	for _, blueprint := range fixtures {
		if err := blueprint.ValidateSchema(); err != nil {
			t.Fatalf("%s/%s schema: %v", blueprint.ProjectKey, blueprint.ExperienceKey, err)
		}
		if err := blueprint.Validate(BuiltinCatalog()); err != nil {
			t.Fatalf("%s/%s integrity: %v", blueprint.ProjectKey, blueprint.ExperienceKey, err)
		}
		if report := blueprint.Report(BuiltinCatalog()); len(report.Errors) != 0 {
			t.Fatalf("%s/%s report errors: %v", blueprint.ProjectKey, blueprint.ExperienceKey, report.Errors)
		}
		kinds[blueprint.Kind] = true
		first, err := blueprint.Digest()
		if err != nil {
			t.Fatal(err)
		}
		second, _ := blueprint.Digest()
		if first == "" || first != second {
			t.Fatalf("digest is not stable: %q vs %q", first, second)
		}
	}
	for _, kind := range []Kind{KindProductCatalog, KindKnowledgeBase, KindCustomerPortal, KindWorkflowExperience} {
		if !kinds[kind] {
			t.Errorf("missing fixture for kind %q", kind)
		}
	}
}

func TestDigestStableAcrossRoundTripAndOrdering(t *testing.T) {
	original := catalogFixture()
	first, err := original.Digest()
	if err != nil {
		t.Fatal(err)
	}
	reordered := cloneBlueprint(original)
	reordered.Goals[0], reordered.Goals[1] = reordered.Goals[1], reordered.Goals[0]
	reordered.Channels[0], reordered.Channels[1] = reordered.Channels[1], reordered.Channels[0]
	reordered.Audiences[0].Needs = []string{"Request swatches", "Compare fabric specifications"}
	second, err := reordered.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("digest must ignore collection ordering: %s vs %s", first, second)
	}
	raw, err := CanonicalJSON(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Blueprint
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	third, _ := decoded.Digest()
	if third != first {
		t.Fatalf("digest must survive canonical round trip: %s vs %s", first, third)
	}
}

func TestSchemaRejectsStructuralViolations(t *testing.T) {
	base := catalogFixture()
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	mutate := func(key string, value any) error {
		clone := make(map[string]any, len(doc))
		for k, v := range doc {
			clone[k] = v
		}
		if value == nil {
			delete(clone, key)
		} else {
			clone[key] = value
		}
		mutated, err := json.Marshal(clone)
		if err != nil {
			return err
		}
		return ValidateBlueprintJSON(mutated)
	}
	if err := mutate("kind", "not_a_kind"); err == nil {
		t.Fatal("unknown kind must be rejected by schema")
	} else {
		var schemaErr *SchemaError
		if !errors.As(err, &schemaErr) {
			t.Fatalf("expected SchemaError, got %T", err)
		}
	}
	if err := mutate("goals", nil); err == nil {
		t.Fatal("missing goals must be rejected by schema")
	}
	if err := mutate("schema_version", "2"); err == nil {
		t.Fatal("unsupported schema_version must be rejected by schema")
	}
	if err := mutate("unexpected_field", true); err == nil {
		t.Fatal("unknown envelope field must be rejected by schema")
	}
}

func TestSecretMaterialIsRejected(t *testing.T) {
	if err := ensureNoSecretMaterial(map[string]any{"nested": []any{map[string]any{"client_secret": "x"}}}); err == nil {
		t.Fatal("secret field must be rejected")
	}
	if err := ensureNoSecretMaterialJSON(catalogFixture()); err != nil {
		t.Fatalf("valid blueprint must not contain secret material: %v", err)
	}
}

func TestInformationArchitectureRejectsCyclesDuplicatesAndMissingTargets(t *testing.T) {
	base := catalogFixture()
	withRoute := func(route Route) Blueprint {
		clone := cloneBlueprint(base)
		clone.InformationArchitecture.Routes = append(clone.InformationArchitecture.Routes, route)
		return clone
	}
	if err := withRoute(Route{Key: "duplicate-path", Path: "/products/", Channel: ChannelWeb}).Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "duplicate route path") {
		t.Fatalf("duplicate route path must be rejected, got %v", err)
	}
	cycle := cloneBlueprint(base)
	for i := range cycle.InformationArchitecture.Routes {
		if cycle.InformationArchitecture.Routes[i].Key == "catalog-index" {
			cycle.InformationArchitecture.Routes[i].ParentKey = "product-detail"
		}
	}
	if err := cycle.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("route cycle must be rejected, got %v", err)
	}
	missing := cloneBlueprint(base)
	missing.Journeys[0].StepBindings[0].RouteKeys = []string{"absent-route"}
	if err := missing.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "unknown route") {
		t.Fatalf("unknown route reference must be rejected, got %v", err)
	}
	noFailure := cloneBlueprint(base)
	noFailure.Journeys[0].FailurePaths = nil
	noFailure.Journeys[0].Alternatives = nil
	if err := noFailure.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "failure or alternative") {
		t.Fatalf("journey without failure/alternative path must be rejected, got %v", err)
	}
	orphanJourney := cloneBlueprint(base)
	orphanJourney.Acceptance = nil
	orphanJourney.Acceptance = []AcceptanceCase{}
	if err := orphanJourney.Validate(BuiltinCatalog()); err != nil {
		t.Fatalf("acceptance is optional for partial blueprints: %v", err)
	}
}

func TestDesignSystemRejectsMissingTokenAndIncompatibleComponent(t *testing.T) {
	base := catalogFixture()
	missingToken := cloneBlueprint(base)
	missingToken.DesignSystem.Components[0].TokenRefs = append(missingToken.DesignSystem.Components[0].TokenRefs, "color.missing")
	if err := missingToken.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "missing token") {
		t.Fatalf("missing token reference must be rejected, got %v", err)
	}
	incompatible := cloneBlueprint(base)
	incompatible.Components[0].Version = "2"
	if err := incompatible.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "incompatible") {
		t.Fatalf("incompatible component version must be rejected, got %v", err)
	}
	noA11y := cloneBlueprint(base)
	noA11y.DesignSystem.Components[0].Accessibility = AccessibilityContract{}
	if err := noA11y.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "accessibility") {
		t.Fatalf("component without accessibility contract must be rejected, got %v", err)
	}
	if ParseMajor("1.2.3") != 1 || ParseMajor("bad") != 0 {
		t.Fatal("ParseMajor is incorrect")
	}
	if !compatibleVersion("1", "1.4.0") || compatibleVersion("1", "2.0.0") || !compatibleVersion("1.4.0", "1.4.0") {
		t.Fatal("compatibleVersion is incorrect")
	}
}

func TestIntegrationQualityAndAcceptanceRejectInvalidModels(t *testing.T) {
	base := catalogFixture()
	badScope := cloneBlueprint(base)
	badScope.Integrations[0].AuthScopes = []string{"mail send with spaces"}
	if err := badScope.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "scope") {
		t.Fatalf("invalid auth scope must be rejected, got %v", err)
	}
	badCapability := cloneBlueprint(base)
	badCapability.Integrations[0].CapabilityKey = "unknown-capability"
	if err := badCapability.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "unknown capability") {
		t.Fatalf("unknown integration capability must be rejected, got %v", err)
	}
	missingDimension := cloneBlueprint(base)
	missingDimension.Quality.Dimensions = missingDimension.Quality.Dimensions[:len(missingDimension.Quality.Dimensions)-1]
	if err := missingDimension.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "missing required dimension") {
		t.Fatalf("missing quality dimension must be rejected, got %v", err)
	}
	unboundJourney := cloneBlueprint(base)
	unboundJourney.Acceptance[0].JourneyKeys = nil
	if err := unboundJourney.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "not bound to any acceptance case") {
		t.Fatalf("unbound journey must be rejected, got %v", err)
	}
	badEvidence := cloneBlueprint(base)
	badEvidence.Evidence[0].Confidence = "certain"
	if err := badEvidence.Validate(BuiltinCatalog()); err == nil || !strings.Contains(err.Error(), "confidence") {
		t.Fatalf("invalid evidence confidence must be rejected, got %v", err)
	}
}

func TestReportSeparatesErrorsAndWarnings(t *testing.T) {
	base := catalogFixture()
	base.Quality = nil
	report := base.Report(BuiltinCatalog())
	if len(report.Errors) != 0 {
		t.Fatalf("partial blueprint must not have schema/structural errors: %v", report.Errors)
	}
	found := false
	for _, warning := range report.Warnings {
		if warning.Code == "QUALITY_PROFILE_MISSING" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected QUALITY_PROFILE_MISSING warning, got %#v", report.Warnings)
	}
	broken := catalogFixture()
	broken.Kind = "unknown"
	report = broken.Report(BuiltinCatalog())
	if len(report.Errors) == 0 {
		t.Fatal("structural/business errors must be reported")
	}
}

func TestMemoryRepositoryVersionsAreImmutableAndConcurrentSafe(t *testing.T) {
	repo := NewMemoryRepository(BuiltinCatalog())
	base := catalogFixture()
	ctx := context.Background()
	first, err := repo.CreateCandidate(ctx, CandidateInput{Blueprint: base, CreatedBy: "designer"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Version != 1 || first.Status != VersionCandidate {
		t.Fatalf("unexpected first version: %#v", first)
	}
	if _, err := repo.CreateCandidate(ctx, CandidateInput{Blueprint: base, CreatedBy: "designer"}); !errors.Is(err, ErrBlueprintDuplicate) {
		t.Fatalf("identical candidate must be rejected as duplicate, got %v", err)
	}
	base.Name = "mutated after save"
	stored, err := repo.Get(ctx, "jianye", "buyer-catalog", 1)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Blueprint.Name == "mutated after save" {
		t.Fatal("stored candidate must be an immutable copy")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			candidate := catalogFixture()
			candidate.Name = fmt.Sprintf("Concurrent candidate %d", index)
			_, err := repo.CreateCandidate(ctx, CandidateInput{Blueprint: candidate, CreatedBy: "designer", FromVersion: 1})
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent CreateCandidate: %v", err)
		}
	}
	list, err := repo.List(ctx, "jianye", "buyer-catalog")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 9 {
		t.Fatalf("expected 9 versions, got %d", len(list))
	}
	for i, item := range list {
		if item.Version != i+1 {
			t.Fatalf("version numbering broken at %d: %#v", i, item.Version)
		}
	}
	latest, err := repo.Latest(ctx, "jianye", "buyer-catalog")
	if err != nil || latest.Version != 9 {
		t.Fatalf("unexpected latest version: %#v err=%v", latest, err)
	}
}

func TestGovernanceRequiresHumanApproverAndExactDigest(t *testing.T) {
	repo := NewMemoryRepository(BuiltinCatalog())
	governance := NewBlueprintGovernance(repo)
	ctx := context.Background()
	item, err := repo.CreateCandidate(ctx, CandidateInput{Blueprint: catalogFixture(), CreatedBy: "agent"})
	if err != nil {
		t.Fatal(err)
	}
	agent := Actor{ID: "agent-1", Kind: ActorAgent, Roles: []string{RoleBlueprintApprover}}
	if _, err := governance.Review(ctx, agent, "jianye", "buyer-catalog", item.Version, item.Digest, DecisionApprove, "self approve", "1"); !errors.Is(err, ErrApprovalDenied) {
		t.Fatalf("agent approval must be denied, got %v", err)
	}
	humanWithoutRole := Actor{ID: "user-1", Kind: ActorHuman}
	if _, err := governance.Review(ctx, humanWithoutRole, "jianye", "buyer-catalog", item.Version, item.Digest, DecisionApprove, "no role", "1"); !errors.Is(err, ErrApprovalDenied) {
		t.Fatalf("human without approver role must be denied, got %v", err)
	}
	approver := Actor{ID: "user-2", Kind: ActorHuman, Roles: []string{RoleBlueprintApprover}}
	if _, err := governance.Review(ctx, approver, "jianye", "buyer-catalog", item.Version, item.Digest[:12], DecisionApprove, "stale digest", "1"); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("digest mismatch must be rejected, got %v", err)
	}
	if _, err := governance.Review(ctx, approver, "jianye", "buyer-catalog", item.Version, item.Digest, DecisionApprove, "reviewed", "policy-2026.1"); err != nil {
		t.Fatal(err)
	}
	if !governance.IsApproved("jianye", "buyer-catalog", item.Version, item.Digest) {
		t.Fatal("exact approved version must be reported as approved")
	}
	next := catalogFixture()
	next.Name = "Jianye B2B Fabric Catalog v2"
	v2, err := repo.CreateCandidate(ctx, CandidateInput{Blueprint: next, CreatedBy: "designer", FromVersion: item.Version})
	if err != nil {
		t.Fatal(err)
	}
	if governance.IsApproved("jianye", "buyer-catalog", v2.Version, v2.Digest) {
		t.Fatal("new candidate must not inherit approval")
	}
	records := governance.Records("jianye", "buyer-catalog")
	if len(records) != 1 || records[0].Version != item.Version {
		t.Fatalf("history must be append-only, got %#v", records)
	}
	summary, err := governance.Summary(ctx, "jianye", "buyer-catalog", v2.Version, BuiltinCatalog())
	if err != nil {
		t.Fatal(err)
	}
	if summary.Approved {
		t.Fatal("summary must not mark new candidate approved")
	}
	if len(summary.UnresolvedAssumptions) == 0 {
		t.Fatal("summary must surface unresolved assumptions")
	}
	if len(summary.History) != 1 {
		t.Fatalf("summary must include governance history: %#v", summary.History)
	}
}

func TestDiffBlueprintsIsStructuredAndDeterministic(t *testing.T) {
	before := catalogFixture()
	same, err := DiffBlueprints(before, before)
	if err != nil || !same.Empty() {
		t.Fatalf("identical blueprints must have empty diff: %#v err=%v", same, err)
	}
	after := catalogFixture()
	after.Goals[0].Description = "Increase qualified inquiries by 20 percent"
	after.DesignSystem.Tokens.Color["primary"] = "#000000"
	diff, err := DiffBlueprints(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if diff.Empty() {
		t.Fatal("changed blueprints must produce a diff")
	}
	sections := map[string]bool{}
	keys := map[string]ChangeKind{}
	for _, change := range diff.Changes {
		sections[change.Section] = true
		keys[change.Section+"/"+change.Key] = change.Change
	}
	if !sections["goals"] || !sections["design_tokens"] {
		t.Fatalf("expected goals and design_tokens changes, got %#v", sections)
	}
	if keys["goals/qualified-inquiries"] != ChangeChanged {
		t.Fatalf("expected changed goal, got %#v", keys)
	}
	if keys["design_tokens/color.primary"] != ChangeChanged {
		t.Fatalf("expected changed token, got %#v", keys)
	}
}

func TestImplementationPlanIsDerivedDeterministically(t *testing.T) {
	blueprint := catalogFixture()
	first := blueprint.ImplementationPlan()
	second := blueprint.ImplementationPlan()
	if len(first) != len(second) || len(first) == 0 {
		t.Fatalf("plan must be non-empty and deterministic: %d vs %d", len(first), len(second))
	}
	areas := map[string]bool{}
	for i := range first {
		if !reflect.DeepEqual(first[i], second[i]) {
			t.Fatalf("plan item %d differs", i)
		}
		areas[first[i].Area] = true
	}
	for _, area := range []string{"design_system", "component", "route", "integration", "acceptance"} {
		if !areas[area] {
			t.Errorf("plan is missing area %q", area)
		}
	}
}
