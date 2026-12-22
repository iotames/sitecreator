package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type testTool struct{ spec ToolSpec }

func (t testTool) Spec() ToolSpec { return t.spec }
func (t testTool) Execute(context.Context, ToolCall) (ToolResult, error) {
	return ToolResult{Data: json.RawMessage(`{"ok":true}`)}, nil
}

func validSpec(name string) ToolSpec {
	return ToolSpec{
		Name:        name,
		Version:     "1",
		Description: "Test capability",
		InputSchema: json.RawMessage(`{"type":"object","properties":{}}`),
		Effect:      EffectRead,
	}
}

func TestRegistryRegisterAndList(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(testTool{spec: validSpec("site.project.inspect")}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if _, ok := registry.Lookup("site.project.inspect"); !ok {
		t.Fatal("registered tool cannot be found")
	}
	got := registry.List()
	if len(got) != 1 || got[0].Name != "site.project.inspect" {
		t.Fatalf("List() = %#v", got)
	}
	if err := registry.Register(testTool{spec: validSpec("site.project.inspect")}); err == nil {
		t.Fatal("duplicate registration must fail")
	}
}

func TestRegistryRejectsUnsafeToolDefinitions(t *testing.T) {
	cases := []struct {
		name string
		spec ToolSpec
	}{
		{name: "single segment", spec: validSpec("inspect")},
		{name: "write without permission", spec: func() ToolSpec {
			s := validSpec("site.project.create")
			s.Effect = EffectWrite
			return s
		}()},
		{name: "non-object input", spec: func() ToolSpec {
			s := validSpec("site.project.list")
			s.InputSchema = json.RawMessage(`{"type":"string"}`)
			return s
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := NewRegistry().Register(testTool{spec: tc.spec})
			if err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestRegistryListReturnsSortedSnapshot(t *testing.T) {
	registry := NewRegistry()
	for _, name := range []string{"site.template.list", "site.project.inspect"} {
		if err := registry.Register(testTool{spec: validSpec(name)}); err != nil {
			t.Fatal(err)
		}
	}
	got := registry.List()
	if got[0].Name != "site.project.inspect" || got[1].Name != "site.template.list" {
		t.Fatalf("tools are not sorted: %#v", got)
	}
	got[0].InputSchema[0] = 'X'
	again := registry.List()
	if strings.HasPrefix(string(again[0].InputSchema), "X") {
		t.Fatal("List() leaked mutable schema storage")
	}
}
