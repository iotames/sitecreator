package toolvalidation

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestValidateAcceptsValidObjectAndRejectsInvalidShape(t *testing.T) {
	validator := New()
	schema := []byte("{\"$schema\":\"https://json-schema.org/draft/2020-12/schema\",\"type\":\"object\",\"properties\":{\"name\":{\"type\":\"string\",\"minLength\":2},\"limit\":{\"type\":\"integer\",\"minimum\":1,\"maximum\":50}},\"required\":[\"name\"],\"additionalProperties\":false}")
	if err := validator.Validate(context.Background(), "site.project.search@1/input", schema, []byte("{\"name\":\"site\",\"limit\":20}")); err != nil {
		t.Fatalf("valid instance rejected: %v", err)
	}
	for _, instance := range []string{
		"{\"name\":\"x\"}",
		"{\"name\":\"site\",\"limit\":0}",
		"{\"name\":\"site\",\"unexpected\":true}",
	} {
		if err := validator.Validate(context.Background(), "site.project.search@1/input", schema, []byte(instance)); err == nil {
			t.Fatalf("invalid instance accepted: %s", instance)
		}
	}
}

func TestValidateSupportsInternalReferences(t *testing.T) {
	validator := New()
	schema := []byte("{\"type\":\"object\",\"$defs\":{\"projectId\":{\"type\":\"string\",\"minLength\":3}},\"properties\":{\"project_id\":{\"$ref\":\"#/$defs/projectId\"}},\"required\":[\"project_id\"],\"additionalProperties\":false}")
	if err := validator.Validate(context.Background(), "site.project.get@1/input", schema, []byte("{\"project_id\":\"p-1\"}")); err != nil {
		t.Fatalf("internal reference rejected: %v", err)
	}
}

func TestValidateRejectsExternalReferences(t *testing.T) {
	validator := New()
	for _, ref := range []string{"https://example.invalid/schema.json", "file:///etc/passwd", "schemas/common.json"} {
		schema := []byte(fmt.Sprintf("{\"type\":\"object\",\"properties\":{\"value\":{\"$ref\":%q}}}", ref))
		err := validator.Validate(context.Background(), "site.ref.test@1/input", schema, []byte("{\"value\":1}"))
		if err == nil || !strings.Contains(err.Error(), "external $ref") {
			t.Fatalf("external ref %q error = %v", ref, err)
		}
	}
}

func TestStrictJSONRejectsDuplicateKeysAndTrailingDocuments(t *testing.T) {
	validator := New()
	schema := []byte("{\"type\":\"object\",\"properties\":{\"role\":{\"type\":\"string\"}}}")
	for _, instance := range []string{
		"{\"role\":\"reader\",\"role\":\"admin\"}",
		"{\"role\":\"reader\"} {\"role\":\"admin\"}",
		"[]",
	} {
		if err := validator.Validate(context.Background(), "site.security.test@1/input", schema, []byte(instance)); err == nil {
			t.Fatalf("malformed input accepted: %s", instance)
		}
	}
	duplicateSchema := []byte("{\"type\":\"object\",\"type\":\"string\"}")
	if err := validator.Validate(context.Background(), "site.security.test@1/input", duplicateSchema, []byte("{}")); err == nil {
		t.Fatal("duplicate schema keys must be rejected")
	}
}

func TestValidateRejectsMissingContextAndOversizedValues(t *testing.T) {
	validator := New()
	schema := []byte("{\"type\":\"object\"}")
	//lint:ignore SA1012 This test verifies the explicit nil-context guard.
	if err := validator.Validate(nil, "site.test@1", schema, []byte("{}")); err == nil {
		t.Fatal("nil context must be rejected")
	}
	oversized := []byte("{\"value\":\"" + strings.Repeat("x", MaxInstanceBytes) + "\"}")
	if err := validator.Validate(context.Background(), "site.test@1", schema, oversized); err == nil {
		t.Fatal("oversized instance must be rejected")
	}
	if err := validator.Validate(context.Background(), "site.test@1", []byte(strings.Repeat("x", MaxSchemaBytes+1)), []byte("{}")); err == nil {
		t.Fatal("oversized schema must be rejected")
	}
}

func TestValidateHonorsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := New().Validate(ctx, "site.test@1", []byte("{\"type\":\"object\"}"), []byte("{}"))
	if err == nil {
		t.Fatal("cancelled context must be honored")
	}
}

func TestStrictJSONRejectsExcessiveNesting(t *testing.T) {
	nested := strings.Repeat("[", MaxJSONDepth+1) + "0" + strings.Repeat("]", MaxJSONDepth+1)
	instance := []byte("{\"value\":" + nested + "}")
	err := New().Validate(context.Background(), "site.deep.test@1/input",
		[]byte("{\"type\":\"object\"}"), instance)
	if err == nil || !strings.Contains(err.Error(), "nesting depth") {
		t.Fatalf("deeply nested JSON error = %v, want nesting depth rejection", err)
	}
}
