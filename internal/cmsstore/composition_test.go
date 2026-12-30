package cmsstore

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/iotames/sitecreator/lib/rendering"
)

func TestCompositionValidationLimits(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	site := testSiteContent()
	pages := testPageContent()
	if _, err := store.Seed(ctx, "example", site, pages, "seed"); err != nil {
		t.Fatal(err)
	}
	base := pages[0]

	nested := rendering.SectionNode{
		Key: "container", ComponentKey: "container", ComponentVersion: "1.0.0",
		Slots: map[string][]rendering.SectionNode{"items": make([]rendering.SectionNode, 400)},
	}
	sections := make([]rendering.SectionNode, 5)
	for i := range sections {
		sections[i] = nested
	}

	cases := []struct {
		name        string
		composition *rendering.PageComposition
		field       string
	}{
		{
			name:        "page key too long",
			composition: &rendering.PageComposition{PageKey: strings.Repeat("a", 301)},
			field:       "composition.page_key",
		},
		{
			name:        "too many top level sections",
			composition: &rendering.PageComposition{PageKey: "/", Sections: make([]rendering.SectionNode, 501)},
			field:       "composition.sections",
		},
		{
			name:        "too many nested nodes",
			composition: &rendering.PageComposition{PageKey: "/", Sections: sections},
			field:       "composition.sections",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := base
			page.Composition = tc.composition
			_, err := store.UpdatePage(ctx, "example", "/", 1, page, "tester")
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("UpdatePage() error = %v, want ValidationError", err)
			}
			if len(validation.Fields[tc.field]) == 0 {
				t.Fatalf("validation fields = %v, want %q", validation.Fields, tc.field)
			}
		})
	}
}
