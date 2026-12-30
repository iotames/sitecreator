package adapters

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/iotames/sitecreator/lib/discovery"
)

const openapiExtractorVersion = "openapi@1"

type OpenAPIAdapter struct{}

func (OpenAPIAdapter) Name() string    { return "openapi" }
func (OpenAPIAdapter) Version() string { return openapiExtractorVersion }

func (a OpenAPIAdapter) Adapt(ctx context.Context, input Input, sink EvidenceSink) (Result, error) {
	limits := input.Limits.withDefaults()
	root, err := decodeJSONBounded(input.Content, limits)
	if err != nil {
		return Result{}, err
	}
	object, ok := root.(map[string]any)
	if !ok {
		return Result{}, fmt.Errorf("%w: API contract root must be a JSON object", ErrInvalidInput)
	}
	format := ""
	version := ""
	operations, schemas := openAPIFindings(object)
	if len(operations) > 0 || object["paths"] != nil || object["openapi"] != nil || object["swagger"] != nil {
		format = "openapi"
		version = anyString(object["openapi"])
		if version == "" {
			version = anyString(object["swagger"])
		}
	} else if isJSONSchema(object) {
		format = "json_schema"
		version = anyString(object["$schema"])
		schemas = schemaFindings(object, input.Filename, input.Location)
	} else {
		return Result{}, fmt.Errorf("%w: JSON is neither OpenAPI nor JSON Schema", ErrUnsupportedFormat)
	}
	if len(operations) == 0 && len(schemas) == 0 {
		return Result{}, fmt.Errorf("%w: API contract exposes no operations or schemas", ErrInvalidInput)
	}
	mimeType := strings.ToLower(strings.TrimSpace(input.MIME))
	if mimeType == "" || mimeType == "application/octet-stream" {
		mimeType = "application/json"
	}
	for index := range operations {
		operations[index].anchor.URL = input.Location
	}
	for index := range schemas {
		schemas[index].anchor.URL = input.Location
	}
	emitter, err := newEmitter(ctx, sink, limits)
	if err != nil {
		return Result{}, err
	}
	capture, err := emitter.putCapture(CaptureDraft{
		Location: input.Location, MIME: mimeType, Content: input.Content, Snapshot: input.Snapshot,
		RightsState: input.RightsState, ExtractorVersion: openapiExtractorVersion,
		Metadata: map[string]any{
			"format": format, "spec_version": version, "operations": len(operations), "schemas": len(schemas),
		},
	})
	if err != nil {
		return Result{}, err
	}
	for _, finding := range operations {
		if err := emitter.putFinding(capture.ID, findingDraft(input, finding)); err != nil {
			return Result{}, err
		}
	}
	for _, finding := range schemas {
		if err := emitter.putFinding(capture.ID, findingDraft(input, finding)); err != nil {
			return Result{}, err
		}
	}
	return Result{
		Adapter: a.Name(), Version: a.Version(), Captures: emitter.captures, Findings: emitter.findings,
	}, nil
}

type apiFinding struct {
	kind      string
	statement string
	anchor    discovery.EvidenceAnchor
	details   map[string]any
}

func findingDraft(input Input, finding apiFinding) FindingDraft {
	return FindingDraft{
		Kind: finding.kind, Statement: finding.statement, Anchor: finding.anchor,
		Details: finding.details, RightsState: input.RightsState, ExtractorVersion: openapiExtractorVersion,
	}
}

func openAPIFindings(root map[string]any) ([]apiFinding, []apiFinding) {
	var operations []apiFinding
	var schemas []apiFinding
	paths, _ := root["paths"].(map[string]any)
	pathNames := sortedKeys(paths)
	methods := []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}
	for _, path := range pathNames {
		item, ok := paths[path].(map[string]any)
		if !ok {
			continue
		}
		for _, method := range methods {
			operation, ok := item[method].(map[string]any)
			if !ok {
				continue
			}
			operationID := anyString(operation["operationId"])
			anchorID := operationID
			if anchorID == "" {
				anchorID = strings.ToUpper(method) + " " + path
			}
			details := map[string]any{
				"method": strings.ToUpper(method), "path": path, "operation_id": operationID,
				"summary": truncateText(anyString(operation["summary"]), 500), "tags": anyStrings(operation["tags"]),
				"responses": sortedKeysFromAny(operation["responses"]),
			}
			operations = append(operations, apiFinding{
				kind: "api.operation", statement: strings.ToUpper(method) + " " + path,
				anchor:  discovery.EvidenceAnchor{Kind: discovery.AnchorAPI, OperationID: anchorID, Path: path},
				details: details,
			})
		}
	}
	for _, container := range []any{root["components"], root["definitions"]} {
		if object, ok := container.(map[string]any); ok {
			if components, ok := object["schemas"].(map[string]any); ok {
				schemas = append(schemas, schemaMapFindings(components, "api.schema", "components.schemas")...)
			} else {
				schemas = append(schemas, schemaMapFindings(object, "api.schema", "definitions")...)
			}
		}
	}
	return operations, schemas
}

func isJSONSchema(object map[string]any) bool {
	if object["$schema"] != nil || object["$id"] != nil {
		return true
	}
	for _, key := range []string{"type", "properties", "$defs", "definitions", "allOf", "anyOf", "oneOf", "items"} {
		if object[key] != nil {
			return true
		}
	}
	return false
}

func schemaFindings(root map[string]any, filename, location string) []apiFinding {
	name := anyString(root["$id"])
	if name == "" {
		name = filepath.Base(filename)
	}
	if name == "" || name == "." {
		name = "root"
	}
	rootPath := strings.TrimSpace(location)
	if rootPath == "" {
		rootPath = inputPath(filename)
	}
	out := []apiFinding{{
		kind: "schema.root", statement: "JSON Schema root", anchor: discovery.EvidenceAnchor{
			Kind: discovery.AnchorAPI, SchemaName: name, Path: rootPath,
		},
		details: schemaSummary(root),
	}}
	for _, key := range []string{"$defs", "definitions"} {
		defs, ok := root[key].(map[string]any)
		if !ok {
			continue
		}
		for _, name := range sortedKeys(defs) {
			if schema, ok := defs[name].(map[string]any); ok {
				out = append(out, apiFinding{
					kind: "schema.definition", statement: "JSON Schema definition " + name,
					anchor:  discovery.EvidenceAnchor{Kind: discovery.AnchorAPI, SchemaName: name, Path: rootPath + "#/" + key + "/" + name},
					details: schemaSummary(schema),
				})
			}
		}
	}
	return out
}

func schemaMapFindings(schemas map[string]any, kind, prefix string) []apiFinding {
	var out []apiFinding
	for _, name := range sortedKeys(schemas) {
		schema, ok := schemas[name].(map[string]any)
		if !ok {
			continue
		}
		out = append(out, apiFinding{
			kind: kind, statement: "Schema " + name,
			anchor:  discovery.EvidenceAnchor{Kind: discovery.AnchorAPI, SchemaName: name, Path: prefix + "/" + name},
			details: schemaSummary(schema),
		})
	}
	return out
}

func schemaSummary(schema map[string]any) map[string]any {
	summary := map[string]any{}
	for _, key := range []string{"type", "format", "$ref", "title"} {
		if value := anyString(schema[key]); value != "" {
			summary[key] = truncateText(value, 500)
		}
	}
	if description := anyString(schema["description"]); description != "" {
		summary["description"] = truncateText(description, 1000)
	}
	required := anyStrings(schema["required"])
	if len(required) > 0 {
		summary["required"] = required
	}
	if properties, ok := schema["properties"].(map[string]any); ok {
		names := sortedKeys(properties)
		summary["property_count"] = len(names)
		if len(names) > 100 {
			names = names[:100]
		}
		summary["properties"] = names
	}
	if enum, ok := schema["enum"].([]any); ok {
		summary["enum_count"] = len(enum)
	}
	return summary
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedKeysFromAny(value any) []string {
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	return sortedKeys(object)
}

func anyString(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func anyStrings(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

func inputPath(filename string) string {
	if strings.TrimSpace(filename) == "" {
		return "input"
	}
	return filepath.Base(filename)
}
