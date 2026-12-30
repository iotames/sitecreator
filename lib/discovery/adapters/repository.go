package adapters

import (
	"bytes"
	"context"
	"fmt"
	"mime"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/iotames/sitecreator/lib/discovery"
)

const repositoryExtractorVersion = "repository@1"

var repositorySymbolPatterns = []struct {
	kind    string
	pattern *regexp.Regexp
}{
	{"function", regexp.MustCompile(`^\s*(?:async\s+)?(?:def|defp|function)\s+([A-Za-z_]\w*)`)},
	{"function", regexp.MustCompile(`^\s*func\s+(?:\([^)]*\)\s*)?([A-Za-z_]\w*)\s*(?:\[[^\]]*\])?\(`)},
	{"function", regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)`)},
	{"class", regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:public\s+|private\s+|protected\s+|abstract\s+|final\s+|static\s+)*(?:class|interface|struct|enum|record)\s+([A-Za-z_$][\w$]*)`)},
	{"type", regexp.MustCompile(`^\s*(?:export\s+)?type\s+([A-Za-z_$][\w$]*)\s+`)},
	{"heading", regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.+?)\s*#*\s*$`)},
	{"shell_function", regexp.MustCompile(`^\s*(?:function\s+)?([A-Za-z_]\w*)\s*\(\)\s*\{`)},
}

type RepositoryAdapter struct{}

func (RepositoryAdapter) Name() string    { return "repository" }
func (RepositoryAdapter) Version() string { return repositoryExtractorVersion }

func (a RepositoryAdapter) Adapt(ctx context.Context, input Input, sink EvidenceSink) (Result, error) {
	limits := input.Limits.withDefaults()
	if strings.TrimSpace(input.Location) == "" || input.Repository == nil || strings.TrimSpace(input.Repository.Commit) == "" {
		return Result{}, fmt.Errorf("%w: repository location, snapshot and commit are required", ErrInvalidInput)
	}
	repo := input.Repository
	if len(repo.Files) == 0 {
		return Result{}, fmt.Errorf("%w: repository snapshot has no files", ErrInvalidInput)
	}
	if len(repo.Files) > limits.MaxFiles {
		return Result{}, ErrLimitExceeded
	}
	files := append([]RepositoryFile(nil), repo.Files...)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	var totalBytes int64
	for _, file := range files {
		if err := validateRepositoryPath(file.Path); err != nil {
			return Result{}, err
		}
		if int64(len(file.Content)) > limits.MaxTextBytes {
			return Result{}, ErrLimitExceeded
		}
		totalBytes += int64(len(file.Content))
		if totalBytes > limits.MaxInputBytes {
			return Result{}, ErrInputTooLarge
		}
	}
	emitter, err := newEmitter(ctx, sink, limits)
	if err != nil {
		return Result{}, err
	}
	snapshot := input.Snapshot
	snapshot.Commit = repo.Commit
	snapshot.Tree = repo.Tree
	if repo.ETag != "" {
		snapshot.ETag = repo.ETag
	}
	if !repo.CapturedAt.IsZero() {
		snapshot.CapturedAt = repo.CapturedAt
	}
	if snapshot.Version == "" {
		snapshot.Version = repo.Commit
	}
	for _, file := range files {
		mimeType := strings.ToLower(strings.TrimSpace(file.MIME))
		if mimeType == "" {
			mimeType = mime.TypeByExtension(filepath.Ext(file.Path))
		}
		if mimeType == "" {
			if utf8.Valid(file.Content) && !bytes.ContainsRune(file.Content, 0) {
				mimeType = "text/plain"
			} else {
				mimeType = "application/octet-stream"
			}
		}
		location := fmt.Sprintf("%s@%s/%s", strings.TrimRight(input.Location, "/"), repo.Commit, file.Path)
		fileSnapshot := snapshot
		if file.ETag != "" {
			fileSnapshot.ETag = file.ETag
		}
		capture, err := emitter.putCapture(CaptureDraft{
			Location: location, MIME: mimeType, Content: file.Content, Snapshot: fileSnapshot,
			RightsState: input.RightsState, ExtractorVersion: repositoryExtractorVersion,
			Metadata: map[string]any{
				"commit": repo.Commit, "tree": repo.Tree, "path": file.Path,
				"encoding": repositoryEncoding(file.Content),
			},
		})
		if err != nil {
			return Result{}, err
		}
		line := 1
		if len(file.Content) == 0 {
			line = 0
		}
		if err := emitter.putFinding(capture.ID, FindingDraft{
			Kind: "repository.file", Statement: fmt.Sprintf("Repository file %s", file.Path),
			Anchor: discovery.EvidenceAnchor{
				Kind: discovery.AnchorRepository, Commit: repo.Commit, Tree: repo.Tree, Path: file.Path, Line: line,
			},
			Details: map[string]any{
				"path": file.Path, "mime": mimeType, "size": len(file.Content),
				"encoding": repositoryEncoding(file.Content), "commit": repo.Commit, "tree": repo.Tree,
			},
			RightsState: input.RightsState, ExtractorVersion: repositoryExtractorVersion,
		}); err != nil {
			return Result{}, err
		}
		if !utf8.Valid(file.Content) || bytes.IndexByte(file.Content, 0) >= 0 {
			continue
		}
		for _, symbol := range extractRepositorySymbols(string(file.Content)) {
			if err := emitter.putFinding(capture.ID, FindingDraft{
				Kind: "repository.symbol", Statement: fmt.Sprintf("%s %s", symbol.kind, symbol.name),
				Anchor: discovery.EvidenceAnchor{
					Kind: discovery.AnchorRepository, Commit: repo.Commit, Tree: repo.Tree,
					Path: file.Path, Line: symbol.line,
				},
				Details: map[string]any{
					"name": symbol.name, "kind": symbol.kind, "line": symbol.line,
					"language": languageForPath(file.Path),
				},
				RightsState: input.RightsState, ExtractorVersion: repositoryExtractorVersion,
			}); err != nil {
				return Result{}, err
			}
		}
	}
	return Result{
		Adapter: a.Name(), Version: a.Version(), Captures: emitter.captures, Findings: emitter.findings,
		Files: len(files),
	}, nil
}

func validateRepositoryPath(path string) error {
	path = strings.TrimSpace(path)
	if path == "" || len(path) > 1024 || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "\\") ||
		strings.ContainsAny(path, "\\\x00") {
		return fmt.Errorf("%w: invalid repository path %q", ErrInvalidInput, path)
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("%w: invalid repository path %q", ErrInvalidInput, path)
		}
	}
	return nil
}

type repositorySymbol struct {
	line int
	kind string
	name string
}

func extractRepositorySymbols(content string) []repositorySymbol {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var out []repositorySymbol
	for index, line := range lines {
		if len(line) > 4096 {
			line = line[:4096]
		}
		for _, candidate := range repositorySymbolPatterns {
			match := candidate.pattern.FindStringSubmatch(line)
			if len(match) != 2 {
				continue
			}
			out = append(out, repositorySymbol{line: index + 1, kind: candidate.kind, name: strings.TrimSpace(match[1])})
			break
		}
	}
	return out
}

func repositoryEncoding(content []byte) string {
	if utf8.Valid(content) && !bytes.ContainsRune(content, 0) {
		return "utf-8"
	}
	return "binary"
}

func languageForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".js", ".mjs", ".cjs":
		return "javascript"
	case ".ts", ".tsx":
		return "typescript"
	case ".java":
		return "java"
	case ".cs":
		return "csharp"
	case ".rs":
		return "rust"
	case ".md":
		return "markdown"
	case ".sh":
		return "shell"
	default:
		return "text"
	}
}
