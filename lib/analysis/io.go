package analysis

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	reportFileName    = "analysis.json"
	blueprintFileName = "blueprint.json"
)

// Result 描述一次分析流水线产物及落盘位置。
type Result struct {
	Report        Report
	Blueprint     Blueprint
	AnalysisPath  string
	BlueprintPath string
}

// Run 执行分析、生成 Blueprint，并写出 analysis.json 与 blueprint.json。
func Run(ctx context.Context, opts Options) (Result, error) {
	report, blueprint, err := Build(ctx, opts)
	if err != nil {
		return Result{}, err
	}
	outDir := strings.TrimSpace(opts.OutputDir)
	if outDir == "" {
		outDir = strings.TrimSpace(opts.CaptureDir)
	}
	if outDir == "" {
		return Result{}, fmt.Errorf("analysis: output directory is required")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("analysis: create output directory: %w", err)
	}
	analysisPath := filepath.Join(outDir, reportFileName)
	blueprintPath := filepath.Join(outDir, blueprintFileName)
	if err := writeJSONFile(analysisPath, report); err != nil {
		return Result{}, err
	}
	if err := writeJSONFile(blueprintPath, blueprint); err != nil {
		return Result{}, err
	}
	return Result{Report: report, Blueprint: blueprint, AnalysisPath: analysisPath, BlueprintPath: blueprintPath}, nil
}

func writeJSONFile(path string, value any) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return fmt.Errorf("analysis: encode %s: %w", path, err)
	}
	if err := os.WriteFile(path, buffer.Bytes(), 0o644); err != nil {
		return fmt.Errorf("analysis: write %s: %w", path, err)
	}
	return nil
}

// LoadReport 读取 analysis.json。
func LoadReport(path string) (Report, error) {
	var report Report
	if err := readJSONFile(path, &report); err != nil {
		return Report{}, err
	}
	if report.SchemaVersion == "" {
		return Report{}, fmt.Errorf("analysis: %s has no schema version", path)
	}
	return report, nil
}

// LoadBlueprint 读取 blueprint.json。
func LoadBlueprint(path string) (Blueprint, error) {
	var blueprint Blueprint
	if err := readJSONFile(path, &blueprint); err != nil {
		return Blueprint{}, err
	}
	if blueprint.SchemaVersion == "" {
		return Blueprint{}, fmt.Errorf("analysis: %s has no schema version", path)
	}
	return blueprint, nil
}

func readJSONFile(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("analysis: read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("analysis: decode %s: %w", path, err)
	}
	return nil
}
