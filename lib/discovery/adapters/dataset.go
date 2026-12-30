package adapters

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/iotames/sitecreator/lib/discovery"
)

const datasetExtractorVersion = "dataset@1"

type DatasetAdapter struct{}

func (DatasetAdapter) Name() string    { return "dataset" }
func (DatasetAdapter) Version() string { return datasetExtractorVersion }

type datasetTable struct {
	Format         string
	MIME           string
	Encoding       string
	Rows           int
	Columns        []datasetColumn
	Exceptions     []datasetException
	ExceptionTotal int
}

type datasetColumn struct {
	Name     string
	Index    int
	Type     string
	NonEmpty int
	Missing  int
}

type datasetException struct {
	Row    int
	Column string
	Kind   string
	Detail string
}

type exceptionCollector struct {
	limits Limits
	items  []datasetException
	total  int
}

func (c *exceptionCollector) add(row int, column, kind, detail string) {
	c.total++
	if len(c.items) >= c.limits.MaxExceptions {
		return
	}
	c.items = append(c.items, datasetException{Row: row, Column: column, Kind: kind, Detail: truncateText(detail, 500)})
}

type rawCell struct {
	Text    string
	Missing bool
	Complex bool
}

type tableRow struct {
	Number int
	Cells  []rawCell
}

func (a DatasetAdapter) Adapt(ctx context.Context, input Input, sink EvidenceSink) (Result, error) {
	limits := input.Limits.withDefaults()
	if int64(len(input.Content)) > limits.MaxInputBytes {
		return Result{}, ErrInputTooLarge
	}
	if strings.TrimSpace(input.Location) == "" {
		return Result{}, fmt.Errorf("%w: dataset location is required", ErrInvalidInput)
	}
	format, err := datasetFormat(input)
	if err != nil {
		return Result{}, err
	}
	collector := &exceptionCollector{limits: limits}
	var headers []string
	var rows []tableRow
	var encoding string
	switch format {
	case "csv", "tsv":
		delimiter := ','
		if format == "tsv" {
			delimiter = '\t'
		}
		text, detectedEncoding, err := decodeText(input.Content, limits.MaxTextBytes)
		if err != nil {
			return Result{}, err
		}
		encoding = detectedEncoding
		headers, rows, err = parseCSVDataset(text, delimiter, limits, collector)
		if err != nil {
			return Result{}, err
		}
	case "json":
		text, detectedEncoding, err := decodeText(input.Content, limits.MaxTextBytes)
		if err != nil {
			return Result{}, err
		}
		encoding = detectedEncoding
		headers, rows, err = parseJSONDataset([]byte(text), limits, collector)
		if err != nil {
			return Result{}, err
		}
	case "jsonl":
		text, detectedEncoding, err := decodeText(input.Content, limits.MaxTextBytes)
		if err != nil {
			return Result{}, err
		}
		encoding = detectedEncoding
		headers, rows, err = parseJSONLinesDataset(text, limits, collector)
		if err != nil {
			return Result{}, err
		}
	default:
		return Result{}, fmt.Errorf("%w: %s", ErrUnsupportedFormat, format)
	}
	columns := inferDatasetColumns(headers, rows, collector)
	table := datasetTable{
		Format: format, MIME: datasetMIME(format, input.MIME), Encoding: encoding, Rows: len(rows),
		Columns: columns, Exceptions: collector.items, ExceptionTotal: collector.total,
	}
	emitter, err := newEmitter(ctx, sink, limits)
	if err != nil {
		return Result{}, err
	}
	capture, err := emitter.putCapture(CaptureDraft{
		Location: input.Location, MIME: table.MIME, Content: input.Content, Snapshot: input.Snapshot,
		RightsState: input.RightsState, ExtractorVersion: datasetExtractorVersion,
		Metadata: map[string]any{
			"format": table.Format, "encoding": table.Encoding, "rows": table.Rows,
			"columns": len(table.Columns), "exceptions": table.ExceptionTotal,
		},
	})
	if err != nil {
		return Result{}, err
	}
	if err := emitter.putFinding(capture.ID, FindingDraft{
		Kind: "dataset.summary", Statement: fmt.Sprintf("%s dataset: %d rows, %d columns", strings.ToUpper(format), table.Rows, len(table.Columns)),
		Anchor: discovery.EvidenceAnchor{Kind: discovery.AnchorDataset, Path: input.Location, Sheet: format, Encoding: encoding},
		Details: map[string]any{
			"format": format, "encoding": encoding, "rows": table.Rows, "columns": len(table.Columns),
			"exception_total": table.ExceptionTotal,
		},
		RightsState: input.RightsState, ExtractorVersion: datasetExtractorVersion,
	}); err != nil {
		return Result{}, err
	}
	for _, column := range table.Columns {
		if err := emitter.putFinding(capture.ID, FindingDraft{
			Kind: "dataset.column", Statement: fmt.Sprintf("Column %s is %s", column.Name, column.Type),
			Anchor: discovery.EvidenceAnchor{
				Kind: discovery.AnchorDataset, Path: input.Location, Sheet: format, Column: column.Name,
			},
			Details: map[string]any{
				"name": column.Name, "index": column.Index, "type": column.Type,
				"non_empty": column.NonEmpty, "missing": column.Missing,
			},
			RightsState: input.RightsState, ExtractorVersion: datasetExtractorVersion,
		}); err != nil {
			return Result{}, err
		}
	}
	for _, exception := range table.Exceptions {
		if err := emitter.putFinding(capture.ID, FindingDraft{
			Kind: "dataset.exception", Statement: exception.Kind,
			Anchor: discovery.EvidenceAnchor{
				Kind: discovery.AnchorDataset, Path: input.Location, Sheet: format,
				Row: exception.Row, Column: exception.Column,
			},
			Details: map[string]any{
				"kind": exception.Kind, "detail": exception.Detail, "row": exception.Row, "column": exception.Column,
			},
			RightsState: input.RightsState, ExtractorVersion: datasetExtractorVersion,
		}); err != nil {
			return Result{}, err
		}
	}
	return Result{
		Adapter: a.Name(), Version: a.Version(), Captures: emitter.captures, Findings: emitter.findings,
		Rows: table.Rows, Exceptions: table.ExceptionTotal,
	}, nil
}

func datasetFormat(input Input) (string, error) {
	mime := strings.ToLower(strings.TrimSpace(input.MIME))
	if index := strings.IndexByte(mime, ';'); index >= 0 {
		mime = strings.TrimSpace(mime[:index])
	}
	extension := strings.ToLower(filepath.Ext(input.Filename))
	switch {
	case strings.Contains(mime, "csv") || extension == ".csv":
		return "csv", nil
	case strings.Contains(mime, "tab-separated") || extension == ".tsv":
		return "tsv", nil
	case strings.Contains(mime, "ndjson") || strings.Contains(mime, "jsonl") || extension == ".jsonl" || extension == ".ndjson":
		return "jsonl", nil
	case mime == "application/json" || strings.HasSuffix(mime, "+json") || extension == ".json":
		return "json", nil
	default:
		return "", fmt.Errorf("%w: dataset MIME %q or extension %q", ErrUnsupportedFormat, mime, extension)
	}
}

func datasetMIME(format, provided string) string {
	provided = strings.ToLower(strings.TrimSpace(provided))
	if index := strings.IndexByte(provided, ';'); index >= 0 {
		provided = strings.TrimSpace(provided[:index])
	}
	if provided != "" && provided != "application/octet-stream" {
		return provided
	}
	switch format {
	case "csv":
		return "text/csv"
	case "tsv":
		return "text/tab-separated-values"
	case "jsonl":
		return "application/x-ndjson"
	default:
		return "application/json"
	}
}

func parseCSVDataset(text string, delimiter rune, limits Limits, collector *exceptionCollector) ([]string, []tableRow, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	var records [][]string
	var rowNumbers []int
	rowNumber := 0
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		rowNumber++
		if err != nil {
			collector.add(rowNumber, "", "malformed_row", err.Error())
			if len(record) == 0 {
				continue
			}
		}
		if len(records) >= limits.MaxRows+1 {
			return nil, nil, ErrLimitExceeded
		}
		if len(record) > limits.MaxColumns {
			return nil, nil, ErrLimitExceeded
		}
		records = append(records, record)
		rowNumbers = append(rowNumbers, rowNumber)
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("%w: CSV dataset is empty", ErrInvalidInput)
	}
	headers := normalizeHeaders(records[0], collector)
	rows := make([]tableRow, 0, len(records)-1)
	for index := 1; index < len(records); index++ {
		record := records[index]
		rowNo := rowNumbers[index]
		if len(record) != len(headers) {
			collector.add(rowNo, "", "row_length_mismatch", fmt.Sprintf("expected %d columns, got %d", len(headers), len(record)))
		}
		cells := make([]rawCell, len(headers))
		for column := range headers {
			value := ""
			if column < len(record) {
				value = record[column]
			}
			cells[column] = rawCell{Text: value, Missing: isMissingValue(value)}
		}
		rows = append(rows, tableRow{Number: rowNo, Cells: cells})
	}
	return headers, rows, nil
}

func parseJSONDataset(content []byte, limits Limits, collector *exceptionCollector) ([]string, []tableRow, error) {
	root, err := decodeJSONBounded(content, limits)
	if err != nil {
		return nil, nil, err
	}
	var objects []struct {
		row    int
		object map[string]any
	}
	switch typed := root.(type) {
	case []any:
		if len(typed) > limits.MaxRows {
			return nil, nil, ErrLimitExceeded
		}
		for index, value := range typed {
			object, ok := value.(map[string]any)
			if !ok {
				collector.add(index+1, "", "non_object_row", "JSON array item is not an object")
				continue
			}
			objects = append(objects, struct {
				row    int
				object map[string]any
			}{row: index + 1, object: object})
		}
	case map[string]any:
		objects = append(objects, struct {
			row    int
			object map[string]any
		}{row: 1, object: typed})
	default:
		return nil, nil, fmt.Errorf("%w: JSON dataset must be an array of objects or an object", ErrInvalidInput)
	}
	return buildTableFromObjects(objects, limits, collector)
}

func parseJSONLinesDataset(text string, limits Limits, collector *exceptionCollector) ([]string, []tableRow, error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var objects []struct {
		row    int
		object map[string]any
	}
	nonEmpty := 0
	for index, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		nonEmpty++
		if nonEmpty > limits.MaxRows {
			return nil, nil, ErrLimitExceeded
		}
		value, err := decodeJSONBounded([]byte(line), limits)
		if err != nil {
			collector.add(index+1, "", "malformed_row", err.Error())
			continue
		}
		object, ok := value.(map[string]any)
		if !ok {
			collector.add(index+1, "", "non_object_row", "JSONL line is not an object")
			continue
		}
		objects = append(objects, struct {
			row    int
			object map[string]any
		}{row: index + 1, object: object})
	}
	return buildTableFromObjects(objects, limits, collector)
}

func buildTableFromObjects(objects []struct {
	row    int
	object map[string]any
}, limits Limits, collector *exceptionCollector) ([]string, []tableRow, error) {
	keySet := make(map[string]bool)
	for _, item := range objects {
		for key := range item.object {
			keySet[key] = true
			if len(keySet) > limits.MaxColumns {
				return nil, nil, ErrLimitExceeded
			}
		}
	}
	headers := make([]string, 0, len(keySet))
	for key := range keySet {
		headers = append(headers, key)
	}
	sort.Strings(headers)
	headers = normalizeHeaders(headers, collector)
	rows := make([]tableRow, 0, len(objects))
	for _, item := range objects {
		cells := make([]rawCell, len(headers))
		for index, header := range headers {
			value, exists := item.object[header]
			if !exists || value == nil {
				cells[index] = rawCell{Missing: true}
				continue
			}
			cells[index] = jsonCell(value)
		}
		rows = append(rows, tableRow{Number: item.row, Cells: cells})
	}
	return headers, rows, nil
}

func jsonCell(value any) rawCell {
	switch typed := value.(type) {
	case string:
		return rawCell{Text: typed, Missing: isMissingValue(typed)}
	case json.Number:
		return rawCell{Text: typed.String()}
	case bool:
		return rawCell{Text: strconv.FormatBool(typed)}
	case map[string]any, []any:
		return rawCell{Complex: true}
	default:
		return rawCell{Text: fmt.Sprint(typed)}
	}
}

func normalizeHeaders(raw []string, collector *exceptionCollector) []string {
	headers := make([]string, len(raw))
	seen := make(map[string]int)
	for index, value := range raw {
		original := strings.TrimSpace(value)
		name := original
		if name == "" {
			name = fmt.Sprintf("column_%d", index+1)
			collector.add(1, name, "empty_header", fmt.Sprintf("column %d has an empty header", index+1))
		}
		seen[name]++
		if seen[name] > 1 {
			collector.add(1, name, "duplicate_header", fmt.Sprintf("duplicate header %q", original))
			name = fmt.Sprintf("%s_%d", name, seen[name])
		}
		headers[index] = name
	}
	return headers
}

func inferDatasetColumns(headers []string, rows []tableRow, collector *exceptionCollector) []datasetColumn {
	columns := make([]datasetColumn, len(headers))
	typeSets := make([]map[string]bool, len(headers))
	for index, header := range headers {
		columns[index] = datasetColumn{Name: header, Index: index}
		typeSets[index] = make(map[string]bool)
	}
	for _, row := range rows {
		for index := range headers {
			if index >= len(row.Cells) {
				columns[index].Missing++
				continue
			}
			cell := row.Cells[index]
			if cell.Missing {
				columns[index].Missing++
				continue
			}
			columns[index].NonEmpty++
			if cell.Complex {
				typeSets[index]["json"] = true
				continue
			}
			typeSets[index][inferScalarType(cell.Text)] = true
		}
	}
	for index := range columns {
		kind, mixed := resolveColumnType(typeSets[index])
		columns[index].Type = kind
		if mixed {
			collector.add(0, columns[index].Name, "mixed_types", "column contains multiple incompatible types")
		}
		if kind == "integer" || kind == "number" || kind == "boolean" || kind == "date" {
			for _, row := range rows {
				if index >= len(row.Cells) {
					continue
				}
				cell := row.Cells[index]
				if cell.Missing || cell.Complex {
					continue
				}
				cellType := inferScalarType(cell.Text)
				if cellType == kind || (kind == "number" && cellType == "integer") {
					continue
				}
				collector.add(row.Number, columns[index].Name, "type_mismatch", fmt.Sprintf("value %q is %s, expected %s", truncateText(cell.Text, 80), cellType, kind))
			}
		}
	}
	return columns
}

func resolveColumnType(types map[string]bool) (string, bool) {
	if len(types) == 0 {
		return "empty", false
	}
	if len(types) == 1 {
		for kind := range types {
			return kind, false
		}
	}
	if len(types) == 2 && types["integer"] && types["number"] {
		return "number", false
	}
	return "string", true
}

func inferScalarType(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "empty"
	}
	if strings.EqualFold(trimmed, "true") || strings.EqualFold(trimmed, "false") {
		return "boolean"
	}
	if _, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return "integer"
	}
	if _, err := strconv.ParseFloat(trimmed, 64); err == nil {
		return "number"
	}
	if _, err := time.Parse("2006-01-02", trimmed); err == nil {
		return "date"
	}
	if _, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return "date"
	}
	if utf8.ValidString(trimmed) {
		return "string"
	}
	return "binary"
}

func isMissingValue(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed == "" || strings.EqualFold(trimmed, "null")
}
