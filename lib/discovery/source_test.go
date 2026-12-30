package discovery

import (
	"reflect"
	"testing"
)

func TestNormalizeSourceWebsiteDefaultsAndScope(t *testing.T) {
	if _, err := NormalizeSource(ReferenceSource{
		ID: "source-1", ProjectID: "demo", SourceKey: "Jianye Home",
		SourceType: SourceTypeWebsite, URI: "HTTPS://Example.COM:443/products#team",
	}); err == nil {
		t.Fatal("invalid source key should be rejected")
	}

	source, err := NormalizeSource(ReferenceSource{
		ID: "source-1", ProjectID: "demo", SourceKey: "jianye-home",
		SourceType: SourceTypeWebsite, URI: "HTTPS://Example.COM:443/products#team",
		AllowedHosts: []string{"DOCS.example.com", "example.com"},
		Limits:       Limits{MaxPages: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	if source.URI != "https://example.com/products" {
		t.Fatalf("uri = %q", source.URI)
	}
	if source.CaptureMode != CaptureHTTP || source.AuthorizationState != AuthorizationUnknown {
		t.Fatalf("defaults not applied: %#v", source)
	}
	wantHosts := []string{"docs.example.com", "example.com", "www.example.com"}
	if !reflect.DeepEqual(source.AllowedHosts, wantHosts) {
		t.Fatalf("allowed hosts = %#v, want %#v", source.AllowedHosts, wantHosts)
	}
	if source.Limits.MaxPages != 20 || source.Limits.MaxDepth != 2 || source.Limits.MaxAssets != 500 ||
		source.Limits.TimeoutMillis != 20000 {
		t.Fatalf("limits = %#v", source.Limits)
	}
}

func TestNormalizeSourceRejectsCredentialsAndNonPublicTargets(t *testing.T) {
	cases := []string{
		"https://user:pass@example.com/",
		"http://localhost/",
		"http://service.internal/",
		"http://10.0.0.1/",
		"http://127.0.0.1/",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]/",
		"ftp://example.com/",
	}
	for _, raw := range cases {
		if _, err := NormalizeSource(ReferenceSource{ProjectID: "demo", SourceKey: "site", SourceType: SourceTypeWebsite, URI: raw}); err == nil {
			t.Errorf("NormalizeSource(%q) accepted an unsafe registration", raw)
		}
	}
}

func TestNormalizeSourceAddsRootPathAndRejectsBadLimits(t *testing.T) {
	source, err := NormalizeSource(ReferenceSource{ProjectID: "demo", SourceKey: "site", SourceType: SourceTypeWebsite, URI: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if source.URI != "https://example.com/" {
		t.Fatalf("uri = %q", source.URI)
	}
	if _, err := NormalizeSource(ReferenceSource{ProjectID: "demo", SourceKey: "site", SourceType: SourceTypeWebsite, URI: "https://example.com/", Limits: Limits{MaxPages: -1}}); err == nil {
		t.Fatal("negative limit was accepted")
	}
	if _, err := NormalizeSource(ReferenceSource{ProjectID: "demo", SourceKey: "site", SourceType: SourceTypeWebsite, URI: "https://example.com/", AllowedHosts: []string{"https://other.example/path"}}); err == nil {
		t.Fatal("allowed host with path was accepted")
	}
}
