// Package toolvalidation validates tool arguments and results against bounded,
// explicitly registered JSON Schema documents. It never resolves remote or file refs.
package toolvalidation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	MaxSchemaBytes   = 256 * 1024
	MaxInstanceBytes = 256 * 1024
	MaxJSONDepth     = 64
)

type Validator struct {
	mu       sync.RWMutex
	compiled map[string]*jsonschema.Schema
}

func New() *Validator {
	return &Validator{compiled: make(map[string]*jsonschema.Schema)}
}

type denyLoader struct{}

func (denyLoader) Load(location string) (any, error) {
	return nil, fmt.Errorf("toolvalidation: external schema reference %q is disabled", location)
}

// Validate strictly parses an object instance, compiles the immutable schema once,
// and validates using JSON Schema 2020-12. Duplicate object keys and trailing JSON
// documents are rejected before schema validation.
func (v *Validator) Validate(ctx context.Context, schemaKey string, schemaJSON, instanceJSON []byte) error {
	if ctx == nil {
		return fmt.Errorf("toolvalidation: context is required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(schemaKey) == "" {
		return fmt.Errorf("toolvalidation: schema key is required")
	}
	if len(schemaJSON) == 0 || len(schemaJSON) > MaxSchemaBytes {
		return fmt.Errorf("toolvalidation: schema size must be between 1 and %d bytes", MaxSchemaBytes)
	}
	if len(instanceJSON) == 0 || len(instanceJSON) > MaxInstanceBytes {
		return fmt.Errorf("toolvalidation: instance size must be between 1 and %d bytes", MaxInstanceBytes)
	}

	instance, err := decodeStrict(instanceJSON, MaxInstanceBytes, true)
	if err != nil {
		return fmt.Errorf("toolvalidation: invalid instance JSON: %w", err)
	}
	compiled, err := v.compile(schemaKey, schemaJSON)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := compiled.Validate(instance); err != nil {
		return fmt.Errorf("toolvalidation: instance does not satisfy schema %q: %w", schemaKey, err)
	}
	return nil
}

func (v *Validator) compile(schemaKey string, schemaJSON []byte) (*jsonschema.Schema, error) {
	sum := sha256.Sum256(schemaJSON)
	cacheKey := schemaKey + ":" + hex.EncodeToString(sum[:])

	v.mu.RLock()
	compiled := v.compiled[cacheKey]
	v.mu.RUnlock()
	if compiled != nil {
		return compiled, nil
	}

	document, err := decodeStrict(schemaJSON, MaxSchemaBytes, true)
	if err != nil {
		return nil, fmt.Errorf("toolvalidation: invalid schema JSON: %w", err)
	}
	if err := rejectExternalRefs(document); err != nil {
		return nil, err
	}

	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.UseLoader(denyLoader{})
	compiler.AssertFormat()
	location := "urn:sitecreator:tool-schema:" + hex.EncodeToString(sum[:])
	if err := compiler.AddResource(location, document); err != nil {
		return nil, fmt.Errorf("toolvalidation: register schema %q: %w", schemaKey, err)
	}
	compiled, err = compiler.Compile(location)
	if err != nil {
		return nil, fmt.Errorf("toolvalidation: compile schema %q: %w", schemaKey, err)
	}

	v.mu.Lock()
	if v.compiled == nil {
		v.compiled = make(map[string]*jsonschema.Schema)
	}
	if existing := v.compiled[cacheKey]; existing != nil {
		compiled = existing
	} else {
		v.compiled[cacheKey] = compiled
	}
	v.mu.Unlock()
	return compiled, nil
}

func rejectExternalRefs(value any) error {
	switch current := value.(type) {
	case map[string]any:
		for key, child := range current {
			if key == "$ref" || key == "$dynamicRef" {
				ref, ok := child.(string)
				if !ok || !strings.HasPrefix(ref, "#") {
					return fmt.Errorf("toolvalidation: external %s %q is not allowed", key, child)
				}
			}
			if err := rejectExternalRefs(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range current {
			if err := rejectExternalRefs(child); err != nil {
				return err
			}
		}
	}
	return nil
}

// CanonicalObjectJSON rejects duplicate keys, non-object roots, trailing documents
// and oversized payloads, then emits deterministic JSON for hashing and policy binding.
func CanonicalObjectJSON(data []byte) ([]byte, error) {
	value, err := decodeStrict(data, MaxInstanceBytes, true)
	if err != nil {
		return nil, err
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical, nil
}

func decodeStrict(data []byte, maxBytes int, requireObject bool) (any, error) {
	if len(data) == 0 || len(data) > maxBytes {
		return nil, fmt.Errorf("JSON size must be between 1 and %d bytes", maxBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := decodeValue(decoder, 0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("multiple JSON values are not allowed")
		}
		return nil, fmt.Errorf("invalid trailing JSON: %w", err)
	}
	if requireObject {
		if _, ok := value.(map[string]any); !ok {
			return nil, fmt.Errorf("top-level JSON value must be an object")
		}
	}
	return value, nil
}

func decodeValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > MaxJSONDepth {
		return nil, fmt.Errorf("maximum JSON nesting depth %d exceeded", MaxJSONDepth)
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return token, nil
	}

	switch delimiter {
	case '{':
		object := make(map[string]any)
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("object key is not a string")
			}
			if _, duplicate := object[key]; duplicate {
				return nil, fmt.Errorf("duplicate object key %q", key)
			}
			value, err := decodeValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			object[key] = value
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return nil, fmt.Errorf("unterminated JSON object")
		}
		return object, nil
	case '[':
		var array []any
		for decoder.More() {
			value, err := decodeValue(decoder, depth+1)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return nil, fmt.Errorf("unterminated JSON array")
		}
		return array, nil
	default:
		return nil, fmt.Errorf("unexpected JSON delimiter %q", delimiter)
	}
}
