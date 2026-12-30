package toolvalidation

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func FuzzCanonicalObjectJSON(f *testing.F) {
	seeds := []string{
		`{"a":1,"b":[true,null],"c":{"d":"x"}}`,
		`{"a":1,"a":2}`,
		`{"a":1} {"b":2}`,
		`[1,2,3]`,
		`{"n":9007199254740993,"u":"\u4e2d\u6587"}`,
		`{"nested":` + strings.Repeat(`{"x":`, 70) + `1` + strings.Repeat(`}`, 70) + `}`,
	}
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		canonical, err := CanonicalObjectJSON(data)
		if err != nil {
			return
		}
		again, err := CanonicalObjectJSON(canonical)
		if err != nil {
			t.Fatalf("canonical output must be accepted again: %v", err)
		}
		if !bytes.Equal(canonical, again) {
			t.Fatalf("canonical output is not idempotent: %s", canonical)
		}
	})
}

func FuzzValidatorSchemaBoundaries(f *testing.F) {
	schema := []byte(`{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"type": "object",
		"properties": {"title": {"type": "string", "maxLength": 32}, "count": {"type": "integer", "minimum": 1}},
		"required": ["title"],
		"additionalProperties": false
	}`)
	for _, seed := range []string{`{"title":"ok"}`, `{"title":"ok","count":2}`, `{"title":1}`, `{}`, `{"title":"ok","extra":true}`} {
		f.Add([]byte(seed))
	}
	validator := New()
	f.Fuzz(func(t *testing.T, instance []byte) {
		err := validator.Validate(context.Background(), "fuzz", schema, instance)
		if err != nil {
			return
		}
		canonical, canonicalErr := CanonicalObjectJSON(instance)
		if canonicalErr != nil {
			t.Fatalf("accepted instance is not a canonical object: %v", canonicalErr)
		}
		if err := validator.Validate(context.Background(), "fuzz", schema, canonical); err != nil {
			t.Fatalf("accepted canonical instance must validate again: %v", err)
		}
	})
}

func TestCanonicalObjectJSONRejectsAmbiguousDefinitions(t *testing.T) {
	cases := map[string]string{
		"duplicate key":   `{"a":1,"a":2}`,
		"trailing values": `{"a":1}{"b":2}`,
		"trailing text":   `{"a":1} trailing`,
		"array root":      `[1,2]`,
		"string root":     `"text"`,
		"empty":           ``,
		"too deep":        `{"nested":` + strings.Repeat(`{"x":`, MaxJSONDepth+1) + `1` + strings.Repeat(`}`, MaxJSONDepth+1) + `}`,
	}
	for name, input := range cases {
		if _, err := CanonicalObjectJSON([]byte(input)); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
}

func TestCanonicalObjectJSONIsKeyOrderIndependent(t *testing.T) {
	first, err := CanonicalObjectJSON([]byte(`{"b":{"z":1,"a":2},"a":[1,2]}`))
	if err != nil {
		t.Fatal(err)
	}
	second, err := CanonicalObjectJSON([]byte(`{"a":[1,2],"b":{"a":2,"z":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("canonical JSON depends on key order: %s vs %s", first, second)
	}
}
