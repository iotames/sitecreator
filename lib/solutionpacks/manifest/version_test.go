package manifest

import "testing"

func TestVersionRangeMatching(t *testing.T) {
	cases := []struct {
		rng     string
		version string
		want    bool
	}{
		{"^1.2.3", "1.2.3", true},
		{"^1.2.3", "1.9.0", true},
		{"^1.2.3", "2.0.0", false},
		{"^0.2.3", "0.2.9", true},
		{"^0.2.3", "0.3.0", false},
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{">=1.0.0, <2.0.0", "1.5.0", true},
		{">=1.0.0, <2.0.0", "2.0.0", false},
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.4", false},
		{"*", "9.9.9", true},
		{"", "0.0.1", true},
	}
	for _, tc := range cases {
		rng, err := ParseRange(tc.rng)
		if err != nil {
			t.Fatalf("ParseRange(%q): %v", tc.rng, err)
		}
		got, err := rng.MatchString(tc.version)
		if err != nil {
			t.Fatalf("MatchString(%q): %v", tc.version, err)
		}
		if got != tc.want {
			t.Errorf("range %q match %q = %v, want %v", tc.rng, tc.version, got, tc.want)
		}
	}
	if _, err := ParseRange(">=1.x"); err == nil {
		t.Fatalf("expected error for invalid range")
	}
	if _, err := ParseVersion("1.2"); err == nil {
		t.Fatalf("expected error for invalid version")
	}
}
