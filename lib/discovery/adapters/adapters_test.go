package adapters

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/iotames/sitecreator/lib/discovery"
)

type memorySink struct {
	captures []discovery.SourceCapture
	findings []discovery.EvidenceFinding
}

func (s *memorySink) PutCapture(_ context.Context, draft CaptureDraft) (discovery.SourceCapture, error) {
	sum := sha256.Sum256(draft.Content)
	sha := hex.EncodeToString(sum[:])
	metadata := draft.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	encodedMetadata, err := json.Marshal(metadata)
	if err != nil {
		return discovery.SourceCapture{}, err
	}
	capturedAt := draft.Snapshot.CapturedAt
	if capturedAt.IsZero() {
		capturedAt = time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	}
	capture, err := discovery.NormalizeSourceCapture(discovery.SourceCapture{
		ID: fmt.Sprintf("capture_%d", len(s.captures)+1), ProjectID: "demo", SourceKey: "reference",
		SourceType: discovery.SourceTypeDocument, Location: draft.Location, FinalLocation: draft.FinalLocation,
		MIME: draft.MIME, ObjectKey: sha[:2] + "/" + sha, SHA256: sha, Size: int64(len(draft.Content)),
		ExtractorVersion: draft.ExtractorVersion, RightsState: draft.RightsState, Metadata: encodedMetadata,
		CapturedAt: capturedAt, CreatedAt: capturedAt,
	})
	if err != nil {
		return discovery.SourceCapture{}, err
	}
	s.captures = append(s.captures, capture)
	return capture, nil
}

func (s *memorySink) PutFinding(_ context.Context, captureID string, draft FindingDraft) (discovery.EvidenceFinding, error) {
	var details json.RawMessage
	if draft.Details != nil {
		encoded, err := json.Marshal(draft.Details)
		if err != nil {
			return discovery.EvidenceFinding{}, err
		}
		details = encoded
	}
	finding, err := discovery.NormalizeFinding(discovery.EvidenceFinding{
		ID: fmt.Sprintf("finding_%d", len(s.findings)+1), ProjectID: "demo", SourceKey: "reference",
		CaptureID: captureID, Kind: draft.Kind, Statement: draft.Statement, Anchor: draft.Anchor,
		Details: details, ExtractorVersion: draft.ExtractorVersion, RightsState: draft.RightsState,
		CreatedAt: time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		return discovery.EvidenceFinding{}, err
	}
	s.findings = append(s.findings, finding)
	return finding, nil
}

func readSourceFixture(t *testing.T, relative string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "sources", relative))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func buildZipFixture(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range entries {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func utf16LEBytes(text string) []byte {
	var buffer bytes.Buffer
	buffer.Write([]byte{0xff, 0xfe})
	for _, unit := range utf16.Encode([]rune(text)) {
		var raw [2]byte
		binary.LittleEndian.PutUint16(raw[:], unit)
		buffer.Write(raw[:])
	}
	return buffer.Bytes()
}

func TestDocumentAdapterTextPDFOfficeAndLimits(t *testing.T) {
	ctx := context.Background()
	md := readSourceFixture(t, "document/notes.md")
	sink := &memorySink{}
	result, err := (DocumentAdapter{}).Adapt(ctx, Input{
		Location: "file:///notes.md", Filename: "notes.md", MIME: "text/markdown", Content: md,
		RightsState: discovery.RightsCleared,
		Snapshot:    SnapshotInfo{Version: "v1", ETag: "etag-1", CapturedAt: time.Date(2026, 12, 30, 1, 2, 3, 0, time.UTC)},
	}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if result.Pages != 1 || result.Captures != 1 || result.Findings != 4 || len(sink.findings) != 4 {
		t.Fatalf("text result=%#v findings=%d", result, len(sink.findings))
	}
	if sink.findings[0].Kind != "document.page" || sink.findings[0].Anchor.Kind != discovery.AnchorDocumentPage ||
		sink.findings[1].Anchor.Paragraph != 1 || sink.findings[1].Anchor.Encoding != "utf-8" {
		t.Fatalf("text anchors = %#v", sink.findings)
	}
	if !strings.Contains(string(sink.captures[0].Metadata), `"source_version":"v1"`) &&
		!strings.Contains(string(sink.captures[0].Metadata), `"format":"text"`) {
		t.Fatalf("capture metadata = %s", sink.captures[0].Metadata)
	}

	pdf := readSourceFixture(t, "document/simple.pdf")
	pdfSink := &memorySink{}
	pdfResult, err := (DocumentAdapter{}).Adapt(ctx, Input{
		Location: "file:///simple.pdf", Filename: "simple.pdf", MIME: "application/pdf", Content: pdf,
	}, pdfSink)
	if err != nil {
		t.Fatal(err)
	}
	if pdfResult.Pages != 1 || len(pdfSink.findings) < 3 {
		t.Fatalf("pdf result=%#v findings=%#v", pdfResult, pdfSink.findings)
	}
	foundPDFText := false
	for _, finding := range pdfSink.findings {
		if finding.Kind == "document.paragraph" && strings.Contains(string(finding.Details), "Hello PDF") &&
			finding.Anchor.Page == 1 {
			foundPDFText = true
		}
	}
	if !foundPDFText {
		t.Fatalf("PDF text anchor not found: %#v", pdfSink.findings)
	}

	utf16Text := utf16LEBytes("第一页\r\n\r\n内容\f第二页")
	utf16Sink := &memorySink{}
	utf16Result, err := (DocumentAdapter{}).Adapt(ctx, Input{
		Location: "file:///utf16.txt", Filename: "utf16.txt", MIME: "text/plain", Content: utf16Text,
	}, utf16Sink)
	if err != nil {
		t.Fatal(err)
	}
	if utf16Result.Pages != 2 || utf16Sink.findings[2].Anchor.Encoding != "utf-16le" {
		t.Fatalf("utf16 result=%#v findings=%#v", utf16Result, utf16Sink.findings)
	}

	docx := buildZipFixture(t, map[string][]byte{
		"word/document.xml": readSourceFixture(t, "document/docx/document.xml"),
	})
	docxSink := &memorySink{}
	docxResult, err := (DocumentAdapter{}).Adapt(ctx, Input{
		Location: "file:///doc.docx", Filename: "doc.docx",
		MIME: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Content: docx,
	}, docxSink)
	if err != nil {
		t.Fatal(err)
	}
	if docxResult.Pages != 2 {
		t.Fatalf("docx pages = %d", docxResult.Pages)
	}
	foundThird := false
	for _, finding := range docxSink.findings {
		if finding.Kind == "document.paragraph" && finding.Anchor.Page == 2 && strings.Contains(string(finding.Details), "Third paragraph") {
			foundThird = true
		}
	}
	if !foundThird {
		t.Fatalf("DOCX page break anchor missing: %#v", docxSink.findings)
	}

	pptx := buildZipFixture(t, map[string][]byte{
		"ppt/slides/slide1.xml": readSourceFixture(t, "document/pptx/slide1.xml"),
	})
	pptxSink := &memorySink{}
	pptxResult, err := (DocumentAdapter{}).Adapt(ctx, Input{
		Location: "file:///slides.pptx", Filename: "slides.pptx",
		MIME: "application/vnd.openxmlformats-officedocument.presentationml.presentation", Content: pptx,
	}, pptxSink)
	if err != nil {
		t.Fatal(err)
	}
	if pptxResult.Pages != 1 || len(pptxSink.findings) != 2 {
		t.Fatalf("pptx result=%#v findings=%#v", pptxResult, pptxSink.findings)
	}

	if _, err := (DocumentAdapter{}).Adapt(ctx, Input{
		Location: "file:///large.md", Filename: "large.md", MIME: "text/markdown", Content: md,
		Limits: Limits{MaxInputBytes: 4},
	}, &memorySink{}); !errors.Is(err, ErrInputTooLarge) {
		t.Fatalf("input limit error = %v, want ErrInputTooLarge", err)
	}
	if _, err := (DocumentAdapter{}).Adapt(ctx, Input{
		Location: "file:///utf16.txt", Filename: "utf16.txt", MIME: "text/plain", Content: utf16Text,
		Limits: Limits{MaxPages: 1},
	}, &memorySink{}); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("page limit error = %v, want ErrLimitExceeded", err)
	}
}

func TestRepositoryAdapterCommitTreePathLineAndLimits(t *testing.T) {
	ctx := context.Background()
	mainGo := readSourceFixture(t, "repository/main.go")
	sink := &memorySink{}
	result, err := (RepositoryAdapter{}).Adapt(ctx, Input{
		Location: "https://github.com/example/catalog", RightsState: discovery.RightsCleared,
		Repository: &RepositorySnapshot{
			Commit: "0123456789abcdef", Tree: "tree-abc", ETag: "etag-repo",
			CapturedAt: time.Date(2026, 12, 30, 2, 0, 0, 0, time.UTC),
			Files:      []RepositoryFile{{Path: "src/main.go", Content: mainGo}},
		},
	}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if result.Files != 1 || result.Captures != 1 || len(sink.findings) != 3 {
		t.Fatalf("repository result=%#v findings=%#v", result, sink.findings)
	}
	foundOrder, foundTotal := false, false
	for _, finding := range sink.findings {
		if finding.Anchor.Kind != discovery.AnchorRepository || finding.Anchor.Commit != "0123456789abcdef" ||
			finding.Anchor.Path != "src/main.go" || finding.Anchor.Tree != "tree-abc" {
			t.Fatalf("repository anchor = %#v", finding.Anchor)
		}
		if finding.Kind == "repository.symbol" && strings.Contains(finding.Statement, "Order") && finding.Anchor.Line == 3 {
			foundOrder = true
		}
		if finding.Kind == "repository.symbol" && strings.Contains(finding.Statement, "Total") && finding.Anchor.Line == 7 {
			foundTotal = true
		}
	}
	if !foundOrder || !foundTotal {
		t.Fatalf("symbol anchors = %#v", sink.findings)
	}
	if _, err := (RepositoryAdapter{}).Adapt(ctx, Input{
		Location: "https://github.com/example/catalog", Repository: &RepositorySnapshot{
			Commit: "abc", Files: []RepositoryFile{{Path: "../secret", Content: []byte("x")}},
		},
	}, &memorySink{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("path traversal error = %v, want ErrInvalidInput", err)
	}
	if _, err := (RepositoryAdapter{}).Adapt(ctx, Input{
		Location: "https://github.com/example/catalog", Limits: Limits{MaxFiles: 1},
		Repository: &RepositorySnapshot{Commit: "abc", Files: []RepositoryFile{
			{Path: "a.txt", Content: []byte("a")}, {Path: "b.txt", Content: []byte("b")},
		}},
	}, &memorySink{}); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("file limit error = %v, want ErrLimitExceeded", err)
	}
}

func TestOpenAPIAndJSONSchemaAdapter(t *testing.T) {
	ctx := context.Background()
	openapi := readSourceFixture(t, "api/openapi.json")
	sink := &memorySink{}
	result, err := (OpenAPIAdapter{}).Adapt(ctx, Input{
		Location: "https://example.com/openapi.json", Filename: "openapi.json", MIME: "application/json",
		Content: openapi, RightsState: discovery.RightsCleared,
	}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if result.Captures != 1 || len(sink.findings) != 3 {
		t.Fatalf("openapi result=%#v findings=%#v", result, sink.findings)
	}
	operations, schemas := 0, 0
	for _, finding := range sink.findings {
		switch finding.Kind {
		case "api.operation":
			operations++
			if finding.Anchor.OperationID == "listProducts" || finding.Anchor.OperationID == "POST /inquiries" {
				continue
			}
			t.Fatalf("unexpected operation anchor = %#v", finding.Anchor)
		case "api.schema":
			schemas++
			if finding.Anchor.SchemaName != "Product" {
				t.Fatalf("schema anchor = %#v", finding.Anchor)
			}
		}
	}
	if operations != 2 || schemas != 1 {
		t.Fatalf("openapi operation/schema findings = %d/%d", operations, schemas)
	}

	schema := readSourceFixture(t, "api/schema.json")
	schemaSink := &memorySink{}
	schemaResult, err := (OpenAPIAdapter{}).Adapt(ctx, Input{
		Location: "https://example.com/schema.json", Filename: "order.json", MIME: "application/schema+json",
		Content: schema,
	}, schemaSink)
	if err != nil {
		t.Fatal(err)
	}
	if schemaResult.Captures != 1 || len(schemaSink.findings) != 2 {
		t.Fatalf("schema result=%#v findings=%#v", schemaResult, schemaSink.findings)
	}
	if schemaSink.findings[0].Kind != "schema.root" || !strings.Contains(schemaSink.findings[0].Anchor.SchemaName, "order.json") ||
		schemaSink.findings[1].Kind != "schema.definition" || schemaSink.findings[1].Anchor.SchemaName != "Money" {
		t.Fatalf("schema findings = %#v", schemaSink.findings)
	}
	if _, err := (OpenAPIAdapter{}).Adapt(ctx, Input{Location: "x", MIME: "application/json", Content: []byte(`{"hello":"world"}`)}, &memorySink{}); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("unrelated JSON error = %v, want ErrUnsupportedFormat", err)
	}
	if _, err := (OpenAPIAdapter{}).Adapt(ctx, Input{Location: "x", MIME: "application/json", Content: []byte(`{bad`)}, &memorySink{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid JSON error = %v, want ErrInvalidInput", err)
	}
	deep := strings.Repeat("[", 30) + "1" + strings.Repeat("]", 30)
	if _, err := (OpenAPIAdapter{}).Adapt(ctx, Input{
		Location: "x", MIME: "application/json", Content: []byte(deep), Limits: Limits{MaxJSONDepth: 10},
	}, &memorySink{}); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("JSON depth limit error = %v, want ErrLimitExceeded", err)
	}
}

func TestDatasetAdapterCSVJSONJSONLTypesExceptionsAndEncoding(t *testing.T) {
	ctx := context.Background()
	csvData := readSourceFixture(t, "dataset/orders.csv")
	sink := &memorySink{}
	result, err := (DatasetAdapter{}).Adapt(ctx, Input{
		Location: "file:///orders.csv", Filename: "orders.csv", MIME: "text/csv", Content: csvData,
		RightsState: discovery.RightsCleared,
	}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if result.Rows != 3 || result.Captures != 1 || result.Exceptions == 0 {
		t.Fatalf("csv result=%#v findings=%#v", result, sink.findings)
	}
	columnTypes := map[string]string{}
	exceptions := map[string]bool{}
	for _, finding := range sink.findings {
		switch finding.Kind {
		case "dataset.column":
			columnTypes[finding.Anchor.Column] = extractDetailString(finding.Details, "type")
		case "dataset.exception":
			exceptions[extractDetailString(finding.Details, "kind")] = true
		}
	}
	if columnTypes["id"] != "integer" || columnTypes["ordered_at"] != "date" || columnTypes["active"] != "boolean" {
		t.Fatalf("csv column types = %#v", columnTypes)
	}
	if !exceptions["row_length_mismatch"] || !exceptions["mixed_types"] {
		t.Fatalf("csv exceptions = %#v findings=%#v", exceptions, sink.findings)
	}
	if !strings.Contains(string(sink.captures[0].Metadata), `"encoding":"utf-8"`) {
		t.Fatalf("csv metadata = %s", sink.captures[0].Metadata)
	}

	jsonSink := &memorySink{}
	jsonData := readSourceFixture(t, "dataset/records.json")
	jsonResult, err := (DatasetAdapter{}).Adapt(ctx, Input{
		Location: "file:///records.json", Filename: "records.json", MIME: "application/json", Content: jsonData,
	}, jsonSink)
	if err != nil {
		t.Fatal(err)
	}
	if jsonResult.Rows != 3 || len(jsonSink.findings) < 5 {
		t.Fatalf("json result=%#v findings=%#v", jsonResult, jsonSink.findings)
	}
	jsonTypes := map[string]string{}
	for _, finding := range jsonSink.findings {
		if finding.Kind == "dataset.column" {
			jsonTypes[finding.Anchor.Column] = extractDetailString(finding.Details, "type")
		}
	}
	if jsonTypes["id"] != "integer" || jsonTypes["active"] != "boolean" || jsonTypes["tags"] != "json" {
		t.Fatalf("json column types = %#v", jsonTypes)
	}

	jsonlSink := &memorySink{}
	jsonlData := readSourceFixture(t, "dataset/events.jsonl")
	jsonlResult, err := (DatasetAdapter{}).Adapt(ctx, Input{
		Location: "file:///events.jsonl", Filename: "events.jsonl", MIME: "application/x-ndjson", Content: jsonlData,
	}, jsonlSink)
	if err != nil {
		t.Fatal(err)
	}
	if jsonlResult.Rows != 3 || jsonlResult.Exceptions != 1 {
		t.Fatalf("jsonl result=%#v", jsonlResult)
	}
	foundMalformed := false
	for _, finding := range jsonlSink.findings {
		if finding.Kind == "dataset.exception" && extractDetailString(finding.Details, "kind") == "malformed_row" && finding.Anchor.Row == 3 {
			foundMalformed = true
		}
	}
	if !foundMalformed {
		t.Fatalf("jsonl malformed exception missing: %#v", jsonlSink.findings)
	}

	utf16CSV := utf16LEBytes("id,name\n1,测试\n")
	encodingSink := &memorySink{}
	if _, err := (DatasetAdapter{}).Adapt(ctx, Input{
		Location: "file:///utf16.csv", Filename: "utf16.csv", MIME: "text/csv", Content: utf16CSV,
	}, encodingSink); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encodingSink.captures[0].Metadata), `"encoding":"utf-16le"`) {
		t.Fatalf("utf16 csv metadata = %s", encodingSink.captures[0].Metadata)
	}
	if _, err := (DatasetAdapter{}).Adapt(ctx, Input{
		Location: "file:///orders.csv", Filename: "orders.csv", MIME: "text/csv", Content: csvData,
		Limits: Limits{MaxRows: 1},
	}, &memorySink{}); !errors.Is(err, ErrLimitExceeded) {
		t.Fatalf("row limit error = %v, want ErrLimitExceeded", err)
	}
	limitedSink := &memorySink{}
	if _, err := (DatasetAdapter{}).Adapt(ctx, Input{
		Location: "file:///orders.csv", Filename: "orders.csv", MIME: "text/csv", Content: csvData,
		Limits: Limits{MaxExceptions: 1},
	}, limitedSink); err != nil {
		t.Fatal(err)
	}
	exceptionFindings := 0
	for _, finding := range limitedSink.findings {
		if finding.Kind == "dataset.exception" {
			exceptionFindings++
		}
	}
	if exceptionFindings != 1 {
		t.Fatalf("max exception findings = %d, want 1", exceptionFindings)
	}
}

func extractDetailString(details json.RawMessage, key string) string {
	var value map[string]any
	if err := json.Unmarshal(details, &value); err != nil {
		return ""
	}
	text, _ := value[key].(string)
	return text
}
