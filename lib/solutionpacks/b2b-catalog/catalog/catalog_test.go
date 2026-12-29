package catalog

import (
	"strings"
	"testing"
)

func validProduct(key string) Product {
	return Product{
		Key: key, SKU: "SKU-" + key, Title: "Product " + key, CategoryKeys: []string{"shirting"},
		Attributes: map[string]string{"weave": "plain"},
		Measurements: []Measurement{
			{Key: "weight", Name: "Weight", Value: "120", Unit: "gsm", Basis: BasisMeasured, Verification: VerificationVerified,
				Evidence: []Evidence{{Source: "lab", Reference: "R1", Confidence: "high", Status: "verified"}}},
		},
		SampleAvailable: true,
	}
}

func TestMeasurementValidationFailClosed(t *testing.T) {
	ok := Measurement{Key: "width", Name: "Width", Value: "150", Unit: "cm", Basis: BasisSupplierDeclared, Verification: VerificationUnverified}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid measurement rejected: %v", err)
	}
	noUnit := ok
	noUnit.Unit = ""
	if err := noUnit.Validate(); err == nil {
		t.Fatalf("missing unit must be rejected")
	}
	verifiedNoEvidence := ok
	verifiedNoEvidence.Verification = VerificationVerified
	if err := verifiedNoEvidence.Validate(); err == nil {
		t.Fatalf("verified without evidence must be rejected")
	}
	verifiedUnknown := ok
	verifiedUnknown.Basis = BasisUnknown
	verifiedUnknown.Verification = VerificationVerified
	verifiedUnknown.Evidence = []Evidence{{Source: "s", Reference: "r", Confidence: "low", Status: "assumed"}}
	if err := verifiedUnknown.Validate(); err == nil {
		t.Fatalf("unknown basis cannot be verified")
	}
}

func TestCatalogValidationAndSearch(t *testing.T) {
	first := validProduct("poplin")
	second := validProduct("linen")
	second.CategoryKeys = []string{"dress"}
	second.Attributes = map[string]string{"weave": "twill"}
	second.SampleAvailable = false
	cat, err := NewCatalog([]Product{first, second})
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	if got := cat.Search(Filter{CategoryKey: "shirting"}); len(got) != 1 || got[0].Key != "poplin" {
		t.Fatalf("category filter failed: %+v", got)
	}
	if got := cat.Search(Filter{AttributeKey: "weave", AttributeValue: "twill"}); len(got) != 1 || got[0].Key != "linen" {
		t.Fatalf("attribute filter failed: %+v", got)
	}
	if got := cat.Search(Filter{SampleOnly: true}); len(got) != 1 || got[0].Key != "poplin" {
		t.Fatalf("sample filter failed: %+v", got)
	}
	if got := cat.Search(Filter{Query: "LINEN"}); len(got) != 1 || got[0].Key != "linen" {
		t.Fatalf("query filter failed: %+v", got)
	}
	if _, err := NewCatalog([]Product{first, first}); err == nil {
		t.Fatalf("duplicate product must be rejected")
	}
	dupSKU := validProduct("other")
	dupSKU.SKU = first.SKU
	if _, err := NewCatalog([]Product{first, dupSKU}); err == nil || !strings.Contains(err.Error(), "duplicate sku") {
		t.Fatalf("duplicate sku must be rejected, got %v", err)
	}
}

func TestInquiryCreatesManualFollowUpTask(t *testing.T) {
	cat, err := NewCatalog([]Product{validProduct("poplin")})
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	service := NewInquiryService(cat)
	inquiry := Inquiry{ID: "inq-1", ProductKey: "poplin", Contact: Contact{Name: "Buyer", Email: "buyer@example.com"}, Message: "MOQ?"}
	task, err := service.Submit(inquiry)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if task.Kind != FollowUpTaskKind || task.AssigneeRole != "sales" || task.Status != "open" {
		t.Fatalf("unexpected follow-up task: %+v", task)
	}
	if len(service.FollowUpTasks()) != 1 {
		t.Fatalf("task not recorded")
	}
	badEmail := inquiry
	badEmail.ID = "inq-2"
	badEmail.Contact.Email = "not-an-email"
	if _, err := service.Submit(badEmail); err == nil {
		t.Fatalf("invalid email must be rejected")
	}
	unknown := inquiry
	unknown.ID = "inq-3"
	unknown.ProductKey = "missing"
	if _, err := service.Submit(unknown); err == nil {
		t.Fatalf("unknown product must be rejected")
	}
}
