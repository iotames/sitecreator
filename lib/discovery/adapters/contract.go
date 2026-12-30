// Package adapters 把文档、代码仓库、API 契约和数据集转换为统一的 Capture/Finding 证据。
package adapters

import (
	"context"
	"errors"
	"time"

	"github.com/iotames/sitecreator/lib/discovery"
)

var (
	ErrUnsupportedFormat = errors.New("adapters: unsupported source format")
	ErrInputTooLarge     = errors.New("adapters: input exceeds adapter limit")
	ErrInvalidInput      = errors.New("adapters: invalid source input")
	ErrLimitExceeded     = errors.New("adapters: adapter output exceeds limit")
)

// SnapshotInfo 记录外部来源版本、时间和内容标识；所有字段都来自调用方持有的可信采集记录。
type SnapshotInfo struct {
	Version    string    `json:"version,omitempty"`
	ETag       string    `json:"etag,omitempty"`
	Commit     string    `json:"commit,omitempty"`
	Tree       string    `json:"tree,omitempty"`
	CapturedAt time.Time `json:"captured_at,omitempty"`
}

// Limits 约束不可信输入与解析产出的资源消耗。
type Limits struct {
	MaxInputBytes int64 `json:"max_input_bytes,omitempty"`
	MaxFindings   int   `json:"max_findings,omitempty"`
	MaxPages      int   `json:"max_pages,omitempty"`
	MaxRows       int   `json:"max_rows,omitempty"`
	MaxColumns    int   `json:"max_columns,omitempty"`
	MaxFiles      int   `json:"max_files,omitempty"`
	MaxTextBytes  int64 `json:"max_text_bytes,omitempty"`
	MaxJSONDepth  int   `json:"max_json_depth,omitempty"`
	MaxJSONNodes  int   `json:"max_json_nodes,omitempty"`
	MaxExceptions int   `json:"max_exceptions,omitempty"`
}

func (l Limits) withDefaults() Limits {
	if l.MaxInputBytes <= 0 {
		l.MaxInputBytes = 16 << 20
	}
	if l.MaxFindings <= 0 {
		l.MaxFindings = 2000
	}
	if l.MaxPages <= 0 {
		l.MaxPages = 500
	}
	if l.MaxRows <= 0 {
		l.MaxRows = 10000
	}
	if l.MaxColumns <= 0 {
		l.MaxColumns = 200
	}
	if l.MaxFiles <= 0 {
		l.MaxFiles = 2000
	}
	if l.MaxTextBytes <= 0 {
		l.MaxTextBytes = 8 << 20
	}
	if l.MaxJSONDepth <= 0 {
		l.MaxJSONDepth = 64
	}
	if l.MaxJSONNodes <= 0 {
		l.MaxJSONNodes = 100000
	}
	if l.MaxExceptions <= 0 {
		l.MaxExceptions = 200
	}
	return l
}

// Input 是单一来源快照。Content 一律按不可信字节处理，不执行其中的宏、脚本或外部链接。
type Input struct {
	Location    string
	Filename    string
	MIME        string
	Content     []byte
	Snapshot    SnapshotInfo
	Repository  *RepositorySnapshot
	RightsState discovery.RightsState
	Limits      Limits
}

// RepositorySnapshot 是由调用方读取的代码仓库固定快照；适配器自身不访问网络。
type RepositorySnapshot struct {
	Commit     string
	Tree       string
	ETag       string
	CapturedAt time.Time
	Files      []RepositoryFile
}

type RepositoryFile struct {
	Path    string
	Content []byte
	MIME    string
	ETag    string
}

// CaptureDraft 是适配器产出的统一采集草稿；SHA-256 与大小由 EvidenceService 落盘时计算并校验。
type CaptureDraft struct {
	Location         string
	FinalLocation    string
	MIME             string
	Content          []byte
	Snapshot         SnapshotInfo
	RightsState      discovery.RightsState
	Metadata         map[string]any
	ExtractorVersion string
}

// FindingDraft 绑定已持久化 Capture 的精确锚点。
type FindingDraft struct {
	Kind             string
	Statement        string
	Anchor           discovery.EvidenceAnchor
	Details          any
	RightsState      discovery.RightsState
	ExtractorVersion string
}

// EvidenceSink 由应用层实现，统一负责校验、权限、对象存储与持久化。
type EvidenceSink interface {
	PutCapture(context.Context, CaptureDraft) (discovery.SourceCapture, error)
	PutFinding(ctx context.Context, captureID string, draft FindingDraft) (discovery.EvidenceFinding, error)
}

// SourceAdapter 将一种来源快照转换为 Capture 与带锚点 Finding。
type SourceAdapter interface {
	Name() string
	Version() string
	Adapt(ctx context.Context, input Input, sink EvidenceSink) (Result, error)
}

type Result struct {
	Adapter    string `json:"adapter"`
	Version    string `json:"version"`
	Captures   int    `json:"captures"`
	Findings   int    `json:"findings"`
	Pages      int    `json:"pages,omitempty"`
	Rows       int    `json:"rows,omitempty"`
	Files      int    `json:"files,omitempty"`
	Exceptions int    `json:"exceptions,omitempty"`
}

type emitter struct {
	ctx      context.Context
	sink     EvidenceSink
	max      int
	captures int
	findings int
}

func newEmitter(ctx context.Context, sink EvidenceSink, limits Limits) (*emitter, error) {
	if ctx == nil || sink == nil {
		return nil, errors.New("adapters: context and evidence sink are required")
	}
	return &emitter{ctx: ctx, sink: sink, max: limits.MaxFindings}, nil
}

func (e *emitter) putCapture(draft CaptureDraft) (discovery.SourceCapture, error) {
	if err := e.ctx.Err(); err != nil {
		return discovery.SourceCapture{}, err
	}
	capture, err := e.sink.PutCapture(e.ctx, draft)
	if err != nil {
		return discovery.SourceCapture{}, err
	}
	e.captures++
	return capture, nil
}

func (e *emitter) putFinding(captureID string, draft FindingDraft) error {
	if err := e.ctx.Err(); err != nil {
		return err
	}
	if e.findings >= e.max {
		return ErrLimitExceeded
	}
	if _, err := e.sink.PutFinding(e.ctx, captureID, draft); err != nil {
		return err
	}
	e.findings++
	return nil
}
