package registry

import (
	"errors"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
)

func pack(key, version string) manifest.Manifest {
	return manifest.Manifest{
		Key: key, Version: version, Kind: manifest.KindSolution, Owner: "iotames", License: "Apache-2.0",
		Description:   "test pack " + key,
		Compatibility: manifest.Compatibility{SiteCreatorAPI: ">=1.0.0 <2.0.0", Runtime: ">=1.0.0 <2.0.0"},
		Provides:      manifest.Content{Tools: []string{key + ".tool"}},
	}
}

func host() manifest.HostRequirements {
	return manifest.HostRequirements{ExperienceKind: "catalog", SiteCreatorAPI: "1.1.0", Runtime: "1.2.0"}
}

func mustRegister(t *testing.T, r *Registry, m manifest.Manifest) {
	t.Helper()
	if err := r.Register(m); err != nil {
		t.Fatalf("Register %s@%s: %v", m.Key, m.Version, err)
	}
}

func TestRegisterIsIdempotentAndRejectsConflictingContent(t *testing.T) {
	r := New()
	m := pack("core", "1.0.0")
	mustRegister(t, r, m)
	mustRegister(t, r, m)
	changed := m
	changed.Description = "different content"
	if err := r.Register(changed); err == nil {
		t.Fatalf("expected conflict on different content for same version")
	}
	if err := r.Register(manifest.Manifest{Key: "bad", Version: "1.0.0"}); err == nil {
		t.Fatalf("expected validation error")
	}
}

func TestResolveDependenciesOptionalAndDeterministicOrder(t *testing.T) {
	r := New()
	core100 := pack("core", "1.0.0")
	core120 := pack("core", "1.2.0")
	widget := pack("widget", "2.1.0")
	app := pack("app", "1.0.0")
	app.Requires = []manifest.Dependency{{Key: "core", Range: "^1.0.0"}}
	app.Optional = []manifest.Dependency{{Key: "widget", Range: "~2.1.0"}}
	for _, m := range []manifest.Manifest{core100, core120, widget, app} {
		mustRegister(t, r, m)
	}
	plan, err := r.Resolve(ResolveRequest{RootKey: "app", Host: host()})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(plan.Packs) != 3 {
		t.Fatalf("expected app + core + widget, got %+v", plan.Packs)
	}
	order := []string{plan.Packs[0].Key, plan.Packs[1].Key, plan.Packs[2].Key}
	if order[0] != "core" || order[1] != "widget" || order[2] != "app" {
		t.Fatalf("unexpected topological order: %v", order)
	}
	for _, p := range plan.Packs {
		if p.Key == "core" && p.Version != "1.2.0" {
			t.Fatalf("expected highest compatible core 1.2.0, got %s", p.Version)
		}
	}
	again, err := r.Resolve(ResolveRequest{RootKey: "app", Host: host()})
	if err != nil || again.Digest != plan.Digest {
		t.Fatalf("resolution not deterministic: %v", err)
	}
	exact, err := r.Resolve(ResolveRequest{RootKey: "app", RootVersion: "1.0.0", Host: host()})
	if err != nil || exact.Digest != plan.Digest {
		t.Fatalf("exact root version should resolve same plan: %v", err)
	}
}

func TestResolveMissingDependencyDiagnostics(t *testing.T) {
	r := New()
	app := pack("app", "1.0.0")
	app.Requires = []manifest.Dependency{{Key: "missing-core", Range: "^1.0.0"}}
	mustRegister(t, r, app)
	_, err := r.Resolve(ResolveRequest{RootKey: "app", Host: host()})
	var resolution *ResolutionError
	if !errors.As(err, &resolution) {
		t.Fatalf("expected ResolutionError, got %v", err)
	}
	if !strings.Contains(err.Error(), "missing-core") || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("diagnostic not actionable: %v", err)
	}
}

func TestResolveConflictingConstraints(t *testing.T) {
	r := New()
	core := pack("core", "1.6.0")
	left := pack("left", "1.0.0")
	left.Requires = []manifest.Dependency{{Key: "core", Range: "<1.0.0"}}
	right := pack("right", "1.0.0")
	right.Requires = []manifest.Dependency{{Key: "core", Range: ">=1.5.0"}}
	app := pack("app", "1.0.0")
	app.Requires = []manifest.Dependency{{Key: "left", Range: "1.0.0"}, {Key: "right", Range: "1.0.0"}}
	for _, m := range []manifest.Manifest{core, left, right, app} {
		mustRegister(t, r, m)
	}
	_, err := r.Resolve(ResolveRequest{RootKey: "app", Host: host()})
	if err == nil || !strings.Contains(err.Error(), "no version of \"core\" satisfies constraints") {
		t.Fatalf("expected constraint diagnostic, got %v", err)
	}
}

func TestResolveHostIncompatibility(t *testing.T) {
	r := New()
	app := pack("app", "1.0.0")
	app.Compatibility.ExperienceKinds = []string{"commerce"}
	mustRegister(t, r, app)
	badHost := host()
	badHost.ExperienceKind = "knowledge"
	_, err := r.Resolve(ResolveRequest{RootKey: "app", Host: badHost})
	if err == nil || !strings.Contains(err.Error(), "does not support experience kind") {
		t.Fatalf("expected experience kind diagnostic, got %v", err)
	}
	badAPI := host()
	badAPI.SiteCreatorAPI = "3.0.0"
	_, err = r.Resolve(ResolveRequest{RootKey: "app", Host: badAPI})
	if err == nil || !strings.Contains(err.Error(), "sitecreator_api") {
		t.Fatalf("expected api range diagnostic, got %v", err)
	}
}

func TestResolveConflictsWithSelectedAndActive(t *testing.T) {
	r := New()
	legacy := pack("legacy", "1.0.0")
	app := pack("app", "1.0.0")
	app.Conflicts = []manifest.Dependency{{Key: "legacy", Range: "^1.0.0"}}
	mustRegister(t, r, legacy)
	mustRegister(t, r, app)
	hostWithActive := host()
	hostWithActive.Active = map[string]string{"legacy": "1.0.0"}
	_, err := r.Resolve(ResolveRequest{RootKey: "app", Host: hostWithActive})
	if err == nil || !strings.Contains(err.Error(), "conflicts with active legacy@1.0.0") {
		t.Fatalf("expected active conflict, got %v", err)
	}
	conflicting := pack("app", "1.0.0")
	conflicting.Requires = []manifest.Dependency{{Key: "legacy", Range: "1.0.0"}}
	conflicting.Conflicts = []manifest.Dependency{{Key: "legacy", Range: "^1.0.0"}}
	r3 := New()
	mustRegister(t, r3, legacy)
	mustRegister(t, r3, conflicting)
	_, err = r3.Resolve(ResolveRequest{RootKey: "app", Host: host()})
	if err == nil || !strings.Contains(err.Error(), "conflicts with legacy") {
		t.Fatalf("expected selected conflict, got %v", err)
	}
}

func TestResolveDetectsCycle(t *testing.T) {
	r := New()
	a := pack("a", "1.0.0")
	a.Requires = []manifest.Dependency{{Key: "b", Range: "1.0.0"}}
	b := pack("b", "1.0.0")
	b.Requires = []manifest.Dependency{{Key: "a", Range: "1.0.0"}}
	mustRegister(t, r, a)
	mustRegister(t, r, b)
	_, err := r.Resolve(ResolveRequest{RootKey: "a", Host: host()})
	if err == nil || !strings.Contains(err.Error(), "dependency cycle") {
		t.Fatalf("expected cycle diagnostic, got %v", err)
	}
}
