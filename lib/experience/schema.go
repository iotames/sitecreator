package experience

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schema/blueprint.schema.json
var blueprintSchemaFS embed.FS

const blueprintSchemaURL = "https://sitecreator.local/schema/experience/blueprint.schema.json"

// SchemaError 表示 JSON Schema 结构校验失败，和业务完整性错误分开。
type SchemaError struct {
	Violations []string
}

func (e *SchemaError) Error() string {
	return "experience: blueprint schema violation: " + strings.Join(e.Violations, "; ")
}

func compileBlueprintSchema() (*jsonschema.Schema, error) {
	raw, err := blueprintSchemaFS.ReadFile("schema/blueprint.schema.json")
	if err != nil {
		return nil, fmt.Errorf("experience: read embedded blueprint schema: %w", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("experience: parse embedded blueprint schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(blueprintSchemaURL, doc); err != nil {
		return nil, fmt.Errorf("experience: register blueprint schema: %w", err)
	}
	return compiler.Compile(blueprintSchemaURL)
}

// ValidateBlueprintJSON 用 JSON Schema 2020-12 校验 Blueprint 原始 JSON 文档。
func ValidateBlueprintJSON(raw []byte) error {
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return &SchemaError{Violations: []string{"invalid JSON: " + err.Error()}}
	}
	schema, err := compileBlueprintSchema()
	if err != nil {
		return err
	}
	if err := schema.Validate(doc); err != nil {
		if validationErr, ok := err.(*jsonschema.ValidationError); ok {
			return &SchemaError{Violations: flattenSchemaError(validationErr)}
		}
		return &SchemaError{Violations: []string{err.Error()}}
	}
	return nil
}

func flattenSchemaError(validationErr *jsonschema.ValidationError) []string {
	var out []string
	for _, cause := range validationErr.Causes {
		out = append(out, flattenSchemaError(cause)...)
	}
	if len(validationErr.Causes) == 0 {
		out = append(out, validationErr.Error())
	}
	return out
}

// ValidateSchema 校验 Blueprint 的 JSON 结构。
func (b Blueprint) ValidateSchema() error {
	raw, err := json.Marshal(b)
	if err != nil {
		return &SchemaError{Violations: []string{err.Error()}}
	}
	return ValidateBlueprintJSON(raw)
}

// Warning 是业务完整性提示，不阻止 Candidate 入库。
type Warning struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

// Report 把结构错误、业务错误与警告分开。
type Report struct {
	Errors   []string  `json:"errors,omitempty"`
	Warnings []Warning `json:"warnings,omitempty"`
}

// Report 汇总结构校验（SchemaError）、业务完整性校验与警告。
func (b Blueprint) Report(catalog *Catalog) Report {
	report := Report{}
	if err := b.ValidateSchema(); err != nil {
		report.Errors = append(report.Errors, err.Error())
	}
	if err := b.Validate(catalog); err != nil {
		report.Errors = append(report.Errors, err.Error())
	}
	coveredGoals := map[string]bool{}
	for _, item := range b.Acceptance {
		for _, key := range item.GoalKeys {
			coveredGoals[key] = true
		}
	}
	for _, goal := range b.Goals {
		if !coveredGoals[goal.Key] {
			report.Warnings = append(report.Warnings, Warning{
				Code: "GOAL_WITHOUT_ACCEPTANCE", Field: "goals." + goal.Key,
				Message: "目标没有绑定验收用例",
			})
		}
	}
	for _, audience := range b.Audiences {
		if len(audience.Evidence) == 0 {
			report.Warnings = append(report.Warnings, Warning{
				Code: "AUDIENCE_WITHOUT_EVIDENCE", Field: "audiences." + audience.Key,
				Message: "受众定义没有来源证据",
			})
		}
	}
	if b.Quality == nil {
		report.Warnings = append(report.Warnings, Warning{Code: "QUALITY_PROFILE_MISSING", Field: "quality", Message: "Blueprint 未声明质量配置"})
	}
	return report
}
