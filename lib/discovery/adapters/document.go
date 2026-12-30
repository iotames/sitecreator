package adapters

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/iotames/sitecreator/lib/discovery"
)

const documentExtractorVersion = "document@1"

var pdfPageToken = regexp.MustCompile(`/Type\s*/Page\b`)
var pptxSlideFile = regexp.MustCompile(`^ppt/slides/slide([0-9]+)\.xml$`)

type DocumentAdapter struct{}

func (DocumentAdapter) Name() string    { return "document" }
func (DocumentAdapter) Version() string { return documentExtractorVersion }

type extractedDocument struct {
	Format   string
	MIME     string
	Encoding string
	Pages    []extractedPage
}

type extractedPage struct {
	Number     int
	Paragraphs []extractedParagraph
}

type extractedParagraph struct {
	Text      string
	LineStart int
	LineEnd   int
}

func (a DocumentAdapter) Adapt(ctx context.Context, input Input, sink EvidenceSink) (Result, error) {
	limits := input.Limits.withDefaults()
	if int64(len(input.Content)) > limits.MaxInputBytes {
		return Result{}, ErrInputTooLarge
	}
	if strings.TrimSpace(input.Location) == "" {
		return Result{}, fmt.Errorf("%w: document location is required", ErrInvalidInput)
	}
	mime := documentMIME(input)
	var document extractedDocument
	var err error
	switch mime {
	case "text/plain", "text/markdown", "text/x-markdown":
		document, err = extractPlainDocument(input.Content, mime, limits)
	case "application/pdf":
		document, err = extractPDFDocument(input.Content, limits)
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		document, err = extractDOCXDocument(input.Content, limits)
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		document, err = extractPPTXDocument(input.Content, limits)
	default:
		return Result{}, fmt.Errorf("%w: %s", ErrUnsupportedFormat, mime)
	}
	if err != nil {
		return Result{}, err
	}
	if len(document.Pages) > limits.MaxPages {
		return Result{}, ErrLimitExceeded
	}
	emitter, err := newEmitter(ctx, sink, limits)
	if err != nil {
		return Result{}, err
	}
	capture, err := emitter.putCapture(CaptureDraft{
		Location: input.Location, MIME: mime, Content: input.Content, Snapshot: input.Snapshot,
		RightsState: input.RightsState, ExtractorVersion: documentExtractorVersion,
		Metadata: map[string]any{
			"format": document.Format, "encoding": document.Encoding, "pages": len(document.Pages),
			"filename": filepath.Base(input.Filename),
		},
	})
	if err != nil {
		return Result{}, err
	}
	for _, page := range document.Pages {
		if err := emitter.putFinding(capture.ID, FindingDraft{
			Kind: "document.page", Statement: fmt.Sprintf("Document page %d", page.Number),
			Anchor: discoveryAnchorDocumentPage(page.Number, 0, document.Encoding),
			Details: map[string]any{
				"format": document.Format, "encoding": document.Encoding, "page": page.Number,
				"paragraphs": len(page.Paragraphs), "characters": pageCharacters(page),
			},
			RightsState: input.RightsState, ExtractorVersion: documentExtractorVersion,
		}); err != nil {
			return Result{}, err
		}
		for index, paragraph := range page.Paragraphs {
			if err := emitter.putFinding(capture.ID, FindingDraft{
				Kind: "document.paragraph", Statement: summarizeText(paragraph.Text, 200),
				Anchor: discoveryAnchorDocumentPage(page.Number, index+1, document.Encoding),
				Details: map[string]any{
					"text": truncateText(paragraph.Text, 16000), "truncated": len(paragraph.Text) > 16000,
					"line_start": paragraph.LineStart, "line_end": paragraph.LineEnd, "characters": len([]rune(paragraph.Text)),
				},
				RightsState: input.RightsState, ExtractorVersion: documentExtractorVersion,
			}); err != nil {
				return Result{}, err
			}
		}
	}
	return Result{
		Adapter: a.Name(), Version: a.Version(), Captures: emitter.captures, Findings: emitter.findings,
		Pages: len(document.Pages),
	}, nil
}

func documentMIME(input Input) string {
	mime := strings.ToLower(strings.TrimSpace(input.MIME))
	if index := strings.IndexByte(mime, ';'); index >= 0 {
		mime = strings.TrimSpace(mime[:index])
	}
	if mime != "" && mime != "application/octet-stream" {
		return mime
	}
	switch strings.ToLower(filepath.Ext(input.Filename)) {
	case ".txt", ".log":
		return "text/plain"
	case ".md", ".markdown":
		return "text/markdown"
	case ".pdf":
		return "application/pdf"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	default:
		return mime
	}
}

func extractPlainDocument(content []byte, mime string, limits Limits) (extractedDocument, error) {
	text, encoding, err := decodeText(content, limits.MaxTextBytes)
	if err != nil {
		return extractedDocument{}, err
	}
	pageTexts := strings.Split(text, "\f")
	if len(pageTexts) > limits.MaxPages {
		return extractedDocument{}, ErrLimitExceeded
	}
	document := extractedDocument{Format: "text", MIME: mime, Encoding: encoding}
	for index, pageText := range pageTexts {
		document.Pages = append(document.Pages, extractedPage{
			Number: index + 1, Paragraphs: textParagraphs(pageText),
		})
	}
	return document, nil
}

func textParagraphs(text string) []extractedParagraph {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var out []extractedParagraph
	var current []string
	startLine := 0
	flush := func(endLine int) {
		if len(current) == 0 {
			return
		}
		paragraph := strings.TrimSpace(strings.Join(current, "\n"))
		if paragraph != "" {
			out = append(out, extractedParagraph{Text: paragraph, LineStart: startLine, LineEnd: endLine})
		}
		current = nil
		startLine = 0
	}
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush(index)
			continue
		}
		if len(current) == 0 {
			startLine = index + 1
		}
		current = append(current, strings.TrimRight(line, "\r"))
	}
	flush(len(lines))
	return out
}

func pdfLineParagraphs(text string) []extractedParagraph {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []extractedParagraph
	for index, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, extractedParagraph{Text: line, LineStart: index + 1, LineEnd: index + 1})
	}
	return out
}

func extractPDFDocument(content []byte, limits Limits) (extractedDocument, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(content), []byte("%PDF-")) {
		return extractedDocument{}, fmt.Errorf("%w: missing PDF header", ErrInvalidInput)
	}
	pageCount := len(pdfPageToken.FindAllIndex(content, -1))
	document := extractedDocument{Format: "pdf", MIME: "application/pdf", Encoding: "pdf-text"}
	var textBytes int64
	searchFrom := 0
	for searchFrom < len(content) {
		index := bytes.Index(content[searchFrom:], []byte("stream"))
		if index < 0 {
			break
		}
		index += searchFrom
		if index >= 3 && bytes.Equal(content[index-3:index], []byte("end")) {
			searchFrom = index + len("stream")
			continue
		}
		dictionaryStart := index - 512
		if dictionaryStart < 0 {
			dictionaryStart = 0
		}
		dictionary := content[dictionaryStart:index]
		start := index + len("stream")
		if start < len(content) && content[start] == '\r' {
			start++
		}
		if start < len(content) && content[start] == '\n' {
			start++
		}
		endOffset := bytes.Index(content[start:], []byte("endstream"))
		if endOffset < 0 {
			break
		}
		stream := content[start : start+endOffset]
		searchFrom = start + endOffset + len("endstream")
		if bytes.Contains(dictionary, []byte("/Subtype")) && bytes.Contains(dictionary, []byte("/Image")) {
			continue
		}
		if bytes.Contains(dictionary, []byte("/FlateDecode")) || bytes.Contains(dictionary, []byte("/Fl")) {
			reader, err := zlib.NewReader(bytes.NewReader(stream))
			if err != nil {
				continue
			}
			decoded, readErr := io.ReadAll(io.LimitReader(reader, limits.MaxTextBytes+1))
			_ = reader.Close()
			if readErr != nil {
				continue
			}
			if int64(len(decoded)) > limits.MaxTextBytes {
				return extractedDocument{}, ErrLimitExceeded
			}
			stream = decoded
		}
		if !bytes.Contains(stream, []byte("BT")) && !bytes.Contains(stream, []byte("Tj")) && !bytes.Contains(stream, []byte("TJ")) {
			continue
		}
		remaining := limits.MaxTextBytes - textBytes
		if remaining <= 0 {
			return extractedDocument{}, ErrLimitExceeded
		}
		text, err := extractContentText(stream, remaining)
		if err != nil {
			return extractedDocument{}, err
		}
		textBytes += int64(len(text))
		if strings.TrimSpace(text) == "" {
			continue
		}
		document.Pages = append(document.Pages, extractedPage{
			Number: len(document.Pages) + 1, Paragraphs: pdfLineParagraphs(text),
		})
		if len(document.Pages) > limits.MaxPages {
			return extractedDocument{}, ErrLimitExceeded
		}
	}
	if pageCount < len(document.Pages) {
		pageCount = len(document.Pages)
	}
	if pageCount == 0 {
		pageCount = 1
	}
	if pageCount > limits.MaxPages {
		return extractedDocument{}, ErrLimitExceeded
	}
	for len(document.Pages) < pageCount {
		document.Pages = append(document.Pages, extractedPage{Number: len(document.Pages) + 1})
	}
	for index := range document.Pages {
		document.Pages[index].Number = index + 1
	}
	return document, nil
}

func extractContentText(stream []byte, maxBytes int64) (string, error) {
	var builder strings.Builder
	appendText := func(value string) {
		if value == "" {
			return
		}
		if builder.Len() > 0 {
			current := builder.String()
			if last := current[len(current)-1]; last != ' ' && last != '\n' && last != '\t' {
				builder.WriteByte(' ')
			}
		}
		builder.WriteString(value)
	}
	newline := func() {
		if builder.Len() > 0 {
			current := builder.String()
			if current[len(current)-1] != '\n' {
				builder.WriteByte('\n')
			}
		}
	}
	for index := 0; index < len(stream); {
		switch stream[index] {
		case '(':
			value, next, ok := readPDFLiteralString(stream, index+1)
			if !ok {
				return "", fmt.Errorf("%w: unterminated PDF literal string", ErrInvalidInput)
			}
			appendText(value)
			index = next
		case '<':
			if index+1 < len(stream) && stream[index+1] == '<' {
				index += 2
				continue
			}
			end := bytes.IndexByte(stream[index+1:], '>')
			if end < 0 {
				return "", fmt.Errorf("%w: unterminated PDF hex string", ErrInvalidInput)
			}
			value, err := decodePDFHexString(stream[index+1 : index+1+end])
			if err != nil {
				return "", err
			}
			appendText(value)
			index = index + 1 + end + 1
		default:
			switch {
			case bytes.HasPrefix(stream[index:], []byte("T*")):
				newline()
				index += 2
			case bytes.HasPrefix(stream[index:], []byte("Td")), bytes.HasPrefix(stream[index:], []byte("TD")),
				bytes.HasPrefix(stream[index:], []byte("ET")):
				newline()
				index += 2
			default:
				index++
			}
		}
		if int64(builder.Len()) > maxBytes {
			return "", ErrLimitExceeded
		}
	}
	return strings.TrimSpace(builder.String()), nil
}

func readPDFLiteralString(stream []byte, start int) (string, int, bool) {
	var out []byte
	depth := 1
	for index := start; index < len(stream); index++ {
		char := stream[index]
		switch char {
		case '\\':
			index++
			if index >= len(stream) {
				return "", index, false
			}
			switch stream[index] {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '(', ')', '\\':
				out = append(out, stream[index])
			case '\r':
				if index+1 < len(stream) && stream[index+1] == '\n' {
					index++
				}
			case '\n':
			default:
				if stream[index] >= '0' && stream[index] <= '7' {
					value := int(stream[index] - '0')
					for count := 1; count < 3 && index+1 < len(stream) && stream[index+1] >= '0' && stream[index+1] <= '7'; count++ {
						index++
						value = value*8 + int(stream[index]-'0')
					}
					out = append(out, byte(value))
				} else {
					out = append(out, stream[index])
				}
			}
		case '(':
			depth++
			out = append(out, char)
		case ')':
			depth--
			if depth == 0 {
				return pdfBytesToText(out), index + 1, true
			}
			out = append(out, char)
		default:
			out = append(out, char)
		}
	}
	return "", start, false
}

func decodePDFHexString(raw []byte) (string, error) {
	digits := make([]byte, 0, len(raw))
	for _, char := range raw {
		if char == ' ' || char == '\n' || char == '\r' || char == '\t' {
			continue
		}
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return "", fmt.Errorf("%w: invalid PDF hex string", ErrInvalidInput)
		}
		digits = append(digits, char)
	}
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	decoded := make([]byte, len(digits)/2)
	if _, err := hex.Decode(decoded, digits); err != nil {
		return "", fmt.Errorf("%w: invalid PDF hex string: %v", ErrInvalidInput, err)
	}
	return pdfBytesToText(decoded), nil
}

func pdfBytesToText(raw []byte) string {
	if len(raw) >= 2 && raw[0] == 0xfe && raw[1] == 0xff {
		units := make([]uint16, 0, (len(raw)-2)/2)
		for index := 2; index+1 < len(raw); index += 2 {
			units = append(units, binary.BigEndian.Uint16(raw[index:index+2]))
		}
		return string(utf16.Decode(units))
	}
	var builder strings.Builder
	for _, value := range raw {
		builder.WriteRune(rune(value))
	}
	return builder.String()
}

func extractDOCXDocument(content []byte, limits Limits) (extractedDocument, error) {
	reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return extractedDocument{}, fmt.Errorf("%w: invalid DOCX archive: %v", ErrInvalidInput, err)
	}
	var documentXML *zip.File
	for _, file := range reader.File {
		if file.Name == "word/document.xml" {
			documentXML = file
			break
		}
	}
	if documentXML == nil {
		return extractedDocument{}, fmt.Errorf("%w: DOCX word/document.xml is missing", ErrInvalidInput)
	}
	data, err := readZipFile(documentXML, limits.MaxTextBytes)
	if err != nil {
		return extractedDocument{}, err
	}
	document := extractedDocument{Format: "docx", MIME: documentMIME(Input{Filename: "file.docx"}), Encoding: "xml"}
	document.Pages = []extractedPage{{Number: 1}}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var paragraph strings.Builder
	inText := false
	flushParagraph := func() {
		text := strings.TrimSpace(paragraph.String())
		paragraph.Reset()
		if text != "" {
			document.Pages[len(document.Pages)-1].Paragraphs = append(document.Pages[len(document.Pages)-1].Paragraphs,
				extractedParagraph{Text: text})
		}
	}
	pageBreak := func() {
		flushParagraph()
		document.Pages = append(document.Pages, extractedPage{Number: len(document.Pages) + 1})
		if len(document.Pages) > limits.MaxPages {
			return
		}
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return extractedDocument{}, fmt.Errorf("%w: invalid DOCX XML: %v", ErrInvalidInput, err)
		}
		switch value := token.(type) {
		case xml.StartElement:
			switch value.Name.Local {
			case "p":
				paragraph.Reset()
			case "t":
				inText = true
			case "br":
				for _, attr := range value.Attr {
					if attr.Name.Local == "type" && attr.Value == "page" {
						pageBreak()
					}
				}
			case "lastRenderedPageBreak":
				pageBreak()
			}
			if len(document.Pages) > limits.MaxPages {
				return extractedDocument{}, ErrLimitExceeded
			}
		case xml.CharData:
			if inText {
				paragraph.Write([]byte(value))
			}
		case xml.EndElement:
			switch value.Name.Local {
			case "t":
				inText = false
			case "p":
				flushParagraph()
			}
		}
	}
	flushParagraph()
	return document, nil
}

func extractPPTXDocument(content []byte, limits Limits) (extractedDocument, error) {
	reader, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return extractedDocument{}, fmt.Errorf("%w: invalid PPTX archive: %v", ErrInvalidInput, err)
	}
	type slideFile struct {
		number int
		file   *zip.File
	}
	var slides []slideFile
	for _, file := range reader.File {
		match := pptxSlideFile.FindStringSubmatch(file.Name)
		if len(match) != 2 {
			continue
		}
		number, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		slides = append(slides, slideFile{number: number, file: file})
	}
	if len(slides) == 0 {
		return extractedDocument{}, fmt.Errorf("%w: PPTX has no slides", ErrInvalidInput)
	}
	sort.Slice(slides, func(i, j int) bool { return slides[i].number < slides[j].number })
	if len(slides) > limits.MaxPages {
		return extractedDocument{}, ErrLimitExceeded
	}
	document := extractedDocument{Format: "pptx", MIME: documentMIME(Input{Filename: "file.pptx"}), Encoding: "xml"}
	for _, slide := range slides {
		data, err := readZipFile(slide.file, limits.MaxTextBytes)
		if err != nil {
			return extractedDocument{}, err
		}
		paragraphs, err := extractPresentationParagraphs(data)
		if err != nil {
			return extractedDocument{}, err
		}
		document.Pages = append(document.Pages, extractedPage{Number: len(document.Pages) + 1, Paragraphs: paragraphs})
	}
	return document, nil
}

func extractPresentationParagraphs(data []byte) ([]extractedParagraph, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var out []extractedParagraph
	var paragraph strings.Builder
	inText := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: invalid PPTX XML: %v", ErrInvalidInput, err)
		}
		switch value := token.(type) {
		case xml.StartElement:
			switch value.Name.Local {
			case "p":
				paragraph.Reset()
			case "t":
				inText = true
			}
		case xml.CharData:
			if inText {
				paragraph.Write([]byte(value))
			}
		case xml.EndElement:
			switch value.Name.Local {
			case "t":
				inText = false
			case "p":
				if text := strings.TrimSpace(paragraph.String()); text != "" {
					out = append(out, extractedParagraph{Text: text})
				}
				paragraph.Reset()
			}
		}
	}
	return out, nil
}

func readZipFile(file *zip.File, maxBytes int64) ([]byte, error) {
	if file.UncompressedSize64 > uint64(maxBytes) {
		return nil, ErrLimitExceeded
	}
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: open archive entry: %v", ErrInvalidInput, err)
	}
	defer func() { _ = reader.Close() }()
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read archive entry: %v", ErrInvalidInput, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrLimitExceeded
	}
	return data, nil
}

func discoveryAnchorDocumentPage(page, paragraph int, encoding string) discovery.EvidenceAnchor {
	return discovery.EvidenceAnchor{
		Kind: discovery.AnchorDocumentPage, Page: page, Paragraph: paragraph, Encoding: encoding,
	}
}

func pageCharacters(page extractedPage) int {
	total := 0
	for _, paragraph := range page.Paragraphs {
		total += len([]rune(paragraph.Text))
	}
	return total
}

func summarizeText(text string, limit int) string {
	trimmed := strings.Join(strings.Fields(text), " ")
	if runes := []rune(trimmed); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return trimmed
}

func truncateText(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}
