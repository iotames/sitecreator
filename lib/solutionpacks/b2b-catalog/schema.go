package b2bcatalog

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schema/fabric-product.schema.json schema/inquiry.schema.json
var schemaFS embed.FS

func validateJSON(schemaFile, schemaURL string, raw []byte) error {
	schemaBytes, err := schemaFS.ReadFile(schemaFile)
	if err != nil {
		return fmt.Errorf("b2bcatalog: read schema %s: %w", schemaFile, err)
	}
	schemaDoc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaBytes))
	if err != nil {
		return fmt.Errorf("b2bcatalog: parse schema %s: %w", schemaFile, err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("b2bcatalog: payload is not valid JSON: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(schemaURL, schemaDoc); err != nil {
		return fmt.Errorf("b2bcatalog: register schema %s: %w", schemaFile, err)
	}
	compiled, err := compiler.Compile(schemaURL)
	if err != nil {
		return fmt.Errorf("b2bcatalog: compile schema %s: %w", schemaFile, err)
	}
	if err := compiled.Validate(document); err != nil {
		return fmt.Errorf("b2bcatalog: payload violates %s: %w", schemaFile, err)
	}
	return nil
}

// ValidateProductJSON 用 JSON Schema 2020-12 校验产品文档。
func ValidateProductJSON(raw []byte) error {
	return validateJSON("schema/fabric-product.schema.json", "https://sitecreator.local/schema/solutionpacks/b2b-catalog/fabric-product.schema.json", raw)
}

// ValidateInquiryJSON 用 JSON Schema 2020-12 校验询盘文档。
func ValidateInquiryJSON(raw []byte) error {
	return validateJSON("schema/inquiry.schema.json", "https://sitecreator.local/schema/solutionpacks/b2b-catalog/inquiry.schema.json", raw)
}

// ValidateProductSchema 对产品结构序列化后做 Schema 校验。
func (p FabricProduct) ValidateProductSchema() error {
	raw, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return ValidateProductJSON(raw)
}

// ValidateInquirySchema 对询盘结构序列化后做 Schema 校验。
func (i Inquiry) ValidateInquirySchema() error {
	raw, err := json.Marshal(i)
	if err != nil {
		return err
	}
	return ValidateInquiryJSON(raw)
}
