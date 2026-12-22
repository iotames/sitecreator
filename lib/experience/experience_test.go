package experience

import "testing"

func TestBuiltinCatalogIsDeterministicAndGeneral(t *testing.T) {
	catalog := BuiltinCatalog()
	items := catalog.List()
	if len(items) < 12 {
		t.Fatalf("expected a broad experience catalog, got %d", len(items))
	}
	for i := 1; i < len(items); i++ {
		if items[i-1].Kind >= items[i].Kind {
			t.Fatalf("catalog is not sorted: %#v", items)
		}
	}
	for _, kind := range []Kind{
		KindProductCatalog,
		KindCommerceStorefront,
		KindCustomerPortal,
		KindDocumentation,
		KindWorkflowExperience,
	} {
		if _, ok := catalog.Lookup(kind); !ok {
			t.Errorf("missing experience pattern %q", kind)
		}
	}
}

func TestBlueprintValidation(t *testing.T) {
	blueprint := Blueprint{
		SchemaVersion: "1",
		ProjectKey:    "jianye",
		ExperienceKey: "buyer-experience",
		Name:          "Jianye B2B Fabric Discovery",
		Kind:          KindProductCatalog,
		Channels:      []Channel{ChannelWeb, ChannelMobileWeb},
		Goals: []Goal{{
			Key:         "qualified-inquiries",
			Description: "Increase qualified sourcing inquiries",
			Measure:     "Qualified inquiry submissions",
		}},
		Audiences: []Audience{{
			Key:  "apparel-buyers",
			Name: "Apparel sourcing buyers",
		}},
		Journeys: []Journey{{
			Key:            "discover-and-request-swatch",
			Name:           "Discover fabric and request swatch",
			Actor:          "Apparel buyer",
			Trigger:        "Buyer has a garment brief",
			Steps:          []string{"Explore application guide", "Compare fabric records", "Shortlist SKUs", "Submit swatch request"},
			SuccessOutcome: "A complete and actionable swatch inquiry is received",
		}},
		Capabilities: []Capability{{
			Key:     "b2b-catalog",
			Version: "1",
		}},
	}
	if err := blueprint.Validate(BuiltinCatalog()); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestBlueprintRejectsUnknownOrIncompleteModel(t *testing.T) {
	blueprint := Blueprint{
		SchemaVersion: "1",
		ProjectKey:    "sample",
		ExperienceKey: "sample",
		Name:          "Sample",
		Kind:          Kind("unknown"),
		Channels:      []Channel{ChannelWeb},
		Goals: []Goal{{
			Key:         "g1",
			Description: "Goal",
			Measure:     "Measurement",
		}},
		Audiences: []Audience{{
			Key:  "a1",
			Name: "Audience",
		}},
	}
	if err := blueprint.Validate(BuiltinCatalog()); err == nil {
		t.Fatal("unknown experience kind must be rejected")
	}

	blueprint.Kind = KindProductCatalog
	blueprint.Channels = []Channel{ChannelWeb, ChannelWeb}
	if err := blueprint.Validate(BuiltinCatalog()); err == nil {
		t.Fatal("duplicate channels must be rejected")
	}
}
