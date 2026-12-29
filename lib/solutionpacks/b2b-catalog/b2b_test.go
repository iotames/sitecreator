package b2bcatalog

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func sampleProduct(key, sku string) FabricProduct {
	return FabricProduct{
		Key: key, SKU: sku, Name: "Washed Linen", CollectionKey: "linen-series", Status: "active",
		Composition: []FiberComposition{
			{Fiber: "linen", Percent: "55", Order: 1},
			{Fiber: "cotton", Percent: "45", Order: 2},
		},
		Construction: FabricConstruction{Weave: "plain", Weight: "180", WeightUnit: "g/m2", Finish: "washed"},
		Measurements: []FabricMeasurement{
			{Key: WidthTotalKey, Name: "Total width", Value: "150", Unit: "cm", Basis: BasisMeasured, Scope: "fabric", Verification: VerificationVerified, Evidence: []Evidence{{Source: "lab-test", Reference: "lab:2026-001", Confidence: "high", Status: "verified"}}},
			{Key: WidthUsableKey, Name: "Usable width", Value: "145", Unit: "cm", Basis: BasisSupplierDeclared, Scope: "fabric", Verification: VerificationUnverified},
			{Key: "fabric.weight", Name: "Weight", Value: "", Unit: "", Basis: BasisUnknown, Scope: "fabric", Verification: VerificationUnverified},
		},
		Applications: []GarmentApplication{{Key: "shirt", Name: "Shirt"}},
		BuyingGuides: []BuyingGuide{{Key: "linen-care", Title: "Linen care", Body: "Wash cold."}},
		Claims:       []CompanyClaim{{Key: "mill-direct", Statement: "Mill-direct supply", Verification: VerificationUnverified}},
		Sampling: SamplingPolicy{
			SampleTypes: []string{"swatch", "hanger"}, Fee: "Free swatch, freight collect", CourierResponsibility: "Buyer",
			DispatchWindow: "2 business days", EstimatedDelivery: "5-10 days", MOQMinimum: "50", MOQMaximum: "500",
			ValidUntil: "2027-12-31", Evidence: []Evidence{{Source: "sales-policy", Reference: "policy:sampling-2026", Confidence: "high", Status: "verified"}},
		},
	}
}

func sampleCatalog(t *testing.T) *Catalog {
	t.Helper()
	collections := []FabricCollection{{Key: "linen-series", Name: "Linen Series"}}
	products := []FabricProduct{sampleProduct("linen-01", "JY-LN-001"), sampleProduct("linen-02", "JY-LN-002")}
	catalog, err := NewCatalog(collections, products)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return catalog
}

func TestCatalogValidationRules(t *testing.T) {
	catalog := sampleCatalog(t)
	if len(catalog.Products()) != 2 {
		t.Fatalf("unexpected products: %#v", catalog.Products())
	}
	if product, ok := catalog.BySKU("JY-LN-001"); !ok || product.Key != "linen-01" {
		t.Fatalf("BySKU failed: %#v %v", product, ok)
	}
	if _, err := NewCatalog([]FabricCollection{{Key: "linen-series", Name: "Linen Series"}}, []FabricProduct{sampleProduct("a", "SKU-1"), sampleProduct("b", "SKU-1")}); err == nil || !strings.Contains(err.Error(), "duplicate SKU") {
		t.Fatalf("duplicate SKU must be rejected, got %v", err)
	}
	if _, err := NewCatalog(nil, []FabricProduct{sampleProduct("a", "SKU-1")}); err == nil || !strings.Contains(err.Error(), "unknown collection") {
		t.Fatalf("unknown collection must be rejected, got %v", err)
	}
	over := sampleProduct("a", "SKU-1")
	over.Composition = []FiberComposition{{Fiber: "linen", Percent: "60", Order: 1}, {Fiber: "cotton", Percent: "50", Order: 2}}
	if err := over.Validate(); err == nil || !strings.Contains(err.Error(), ">100") {
		t.Fatalf("composition over 100 percent must be rejected, got %v", err)
	}
	unverified := sampleProduct("a", "SKU-1")
	unverified.Measurements[2].Verification = VerificationVerified
	if err := unverified.Validate(); err == nil || !strings.Contains(err.Error(), "must remain unverified") {
		t.Fatalf("unknown measurement basis with verified status must be rejected, got %v", err)
	}
	if unverified.Measurements[0].Key == unverified.Measurements[1].Key {
		t.Fatal("total and usable width must be separate measurement keys")
	}
	missingEvidence := sampleProduct("a", "SKU-1")
	missingEvidence.Measurements[0].Evidence = nil
	if err := missingEvidence.Validate(); err == nil || !strings.Contains(err.Error(), "requires evidence") {
		t.Fatalf("verified measurement without evidence must be rejected, got %v", err)
	}
	noSampling := sampleProduct("a", "SKU-1")
	noSampling.Sampling = SamplingPolicy{}
	if err := noSampling.Validate(); err == nil || !strings.Contains(err.Error(), "sampling policy") {
		t.Fatalf("active product without sampling policy must be rejected, got %v", err)
	}
	claim := sampleProduct("a", "SKU-1")
	claim.Claims[0].Verification = VerificationVerified
	if err := claim.Validate(); err == nil || !strings.Contains(err.Error(), "requires evidence") {
		t.Fatalf("verified claim without evidence must be rejected, got %v", err)
	}
	cert := sampleProduct("a", "SKU-1")
	cert.Certifications = []CertificationEvidence{{
		Key: "oeko-tex", Standard: "OEKO-TEX Standard 100", CertificateNumber: "OT-1", Issuer: "TESTEX",
		ValidUntil: "2026-01-01", Verification: VerificationVerified,
		Evidence: []Evidence{{Source: "certificate", Reference: "cert:OT-1", Confidence: "high", Status: "verified"}},
	}}
	if err := cert.ValidateAt(time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC)); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expired certification must not be verified, got %v", err)
	}
}

func TestProductAndInquiryJSONSchema(t *testing.T) {
	catalog := sampleCatalog(t)
	product, _ := catalog.Product("linen-01")
	if err := product.ValidateProductSchema(); err != nil {
		t.Fatalf("product fixture must pass JSON schema: %v", err)
	}
	raw, _ := json.Marshal(product)
	var doc map[string]any
	_ = json.Unmarshal(raw, &doc)
	doc["status"] = "online"
	mutated, _ := json.Marshal(doc)
	if err := ValidateProductJSON(mutated); err == nil {
		t.Fatal("invalid product status must fail JSON schema")
	}
	doc["status"] = "active"
	doc["unexpected"] = true
	mutated, _ = json.Marshal(doc)
	if err := ValidateProductJSON(mutated); err == nil {
		t.Fatal("unknown product field must fail JSON schema")
	}
	validInquiry := Inquiry{
		Key: "inq-001", ProjectKey: "jianye", ProductKeys: []string{"linen-01"}, Color: "natural",
		Quantity: "120", Destination: "Shanghai", RequiredDate: "2027-02-01", SampleType: "swatch", Consent: true,
		Contact: InquiryContact{Name: "Buyer", Email: "buyer@example.com", Company: "Apparel Co"},
	}
	if err := validInquiry.ValidateInquirySchema(); err != nil {
		t.Fatalf("valid inquiry must pass JSON schema: %v", err)
	}
	if err := validInquiry.Validate(catalog); err != nil {
		t.Fatalf("valid inquiry must pass validation: %v", err)
	}
	noConsent := validInquiry
	noConsent.Consent = false
	if err := noConsent.ValidateInquirySchema(); err == nil {
		t.Fatal("inquiry without consent must fail JSON schema")
	}
	if err := noConsent.Validate(catalog); err == nil {
		t.Fatal("inquiry without consent must fail validation")
	}
}

func TestInquiryServiceCreatesManualFollowUpTask(t *testing.T) {
	catalog := sampleCatalog(t)
	service := NewInquiryService(catalog)
	inquiry := Inquiry{
		Key: "inq-001", ProjectKey: "jianye", ProductKeys: []string{"linen-01", "linen-02"}, Color: "natural",
		GarmentRequirement: "Summer shirt", Quantity: "120", Destination: "Shanghai", RequiredDate: "2027-02-01",
		SampleType: "swatch", Consent: true,
		Contact: InquiryContact{Name: "Buyer", Email: "buyer@example.com", Phone: "+86-21-0000", Company: "Apparel Co"},
	}
	task, err := service.SubmitSwatchRequest(inquiry)
	if err != nil {
		t.Fatalf("SubmitSwatchRequest: %v", err)
	}
	if task.Queue != "sales-manual-followup" || task.Status != "open" || task.InquiryKey != "inq-001" {
		t.Fatalf("unexpected follow-up task: %#v", task)
	}
	if len(service.FollowUpTasks()) != 1 {
		t.Fatalf("follow-up task must be recorded: %#v", service.FollowUpTasks())
	}
	cases := []struct {
		name   string
		mutate func(*Inquiry)
		want   string
	}{
		{"unknown product", func(i *Inquiry) { i.ProductKeys = []string{"absent"} }, "unknown product"},
		{"bad quantity", func(i *Inquiry) { i.Quantity = "0" }, "quantity"},
		{"no contact", func(i *Inquiry) { i.Contact = InquiryContact{} }, "contact"},
		{"unoffered sample", func(i *Inquiry) { i.SampleType = "bulk" }, "does not offer sample type"},
		{"no requirement", func(i *Inquiry) { i.Color = ""; i.GarmentRequirement = "" }, "color or garment requirement"},
	}
	for _, testCase := range cases {
		invalid := inquiry
		invalid.Key = "inq-invalid"
		testCase.mutate(&invalid)
		if _, err := service.SubmitSwatchRequest(invalid); err == nil || !strings.Contains(err.Error(), testCase.want) {
			t.Errorf("%s: expected error containing %q, got %v", testCase.name, testCase.want, err)
		}
	}
}

func TestCatalogSearchAndCompare(t *testing.T) {
	catalog := sampleCatalog(t)
	found := catalog.Search("shirt", "linen-series")
	if len(found) != 2 {
		t.Fatalf("expected 2 matches, got %d", len(found))
	}
	if matches := catalog.Search("shirt", "other-series"); len(matches) != 0 {
		t.Fatalf("expected 0 matches for unknown collection, got %d", len(matches))
	}
	compared, err := catalog.Compare("linen-01", "linen-02")
	if err != nil || len(compared) != 2 {
		t.Fatalf("compare failed: %#v err=%v", compared, err)
	}
	if _, err := catalog.Compare("linen-01", "absent"); err == nil {
		t.Fatal("compare with unknown product must fail")
	}
}
