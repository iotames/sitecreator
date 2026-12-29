package b2bcatalog

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/solutionpacks/b2b-catalog/catalog"
	"github.com/iotames/sitecreator/lib/solutionpacks/manifest"
	"github.com/iotames/sitecreator/lib/solutionpacks/registry"
)

func TestFreshProjectRegistersAndResolvesPackWithoutJianye(t *testing.T) {
	reg := registry.New()
	if _, err := RegisterIn(reg); err != nil {
		t.Fatalf("RegisterIn: %v", err)
	}
	host := manifest.HostRequirements{ExperienceKind: "catalog", Channel: "web", SiteCreatorAPI: "1.0.0", Runtime: "1.0.0"}
	plan, err := reg.Resolve(registry.ResolveRequest{RootKey: TextilePackKey, Host: host})
	if err != nil {
		t.Fatalf("Resolve textile pack: %v", err)
	}
	if len(plan.Packs) != 2 || plan.Packs[0].Key != PackKey || plan.Packs[1].Key != TextilePackKey {
		t.Fatalf("unexpected resolved packs: %+v", plan.Packs)
	}
	generic, err := reg.Resolve(registry.ResolveRequest{RootKey: PackKey, Host: host})
	if err != nil {
		t.Fatalf("Resolve generic pack: %v", err)
	}
	if len(generic.Packs) != 1 || generic.Packs[0].Key != PackKey {
		t.Fatalf("unexpected generic plan: %+v", generic.Packs)
	}
	again, _ := reg.Resolve(registry.ResolveRequest{RootKey: TextilePackKey, Host: host})
	if again.Digest != plan.Digest {
		t.Fatalf("pack resolution must be deterministic")
	}
}

func TestPackManifestsAndSamplesContainNoJianyeData(t *testing.T) {
	raw, err := json.Marshal([]any{Manifest(), TextileManifest(), SampleCatalog().Products(), SampleInquiry("sample-poplin")})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "jianye") {
		t.Fatalf("reusable pack or sample fixture must not contain Jianye-specific data")
	}
	if err := Manifest().Validate(); err != nil {
		t.Fatalf("generic manifest invalid: %v", err)
	}
	if err := TextileManifest().Validate(); err != nil {
		t.Fatalf("textile manifest invalid: %v", err)
	}
	if len(TextileManifest().Requires) != 1 || TextileManifest().Requires[0].Key != PackKey {
		t.Fatalf("textile pack must require %s", PackKey)
	}
}

func TestFreshProjectCatalogToInquiryJourney(t *testing.T) {
	cat := SampleCatalog()
	results := cat.Search(catalog.Filter{CategoryKey: "shirting"})
	if len(results) != 1 || results[0].Key != "sample-poplin" {
		t.Fatalf("unexpected catalog search result: %+v", results)
	}
	service := catalog.NewInquiryService(cat)
	task, err := service.Submit(SampleInquiry(results[0].Key))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if task.Kind != catalog.FollowUpTaskKind || task.ProductKey != "sample-poplin" || task.Status != "open" {
		t.Fatalf("unexpected follow-up task: %+v", task)
	}
}
