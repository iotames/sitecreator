package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalid            = errors.New("discovery: invalid evidence input")
	ErrRetentionHold      = errors.New("discovery: evidence retention prevents deletion")
	ErrRightsProhibited   = errors.New("discovery: rights state prohibits capture")
	ErrLimitExceeded      = errors.New("discovery: evidence exceeds source limit")
	ErrEvidenceReferenced = errors.New("discovery: evidence is referenced by another record")
)

const (
	maxEvidenceLocationBytes = 4096
	maxEvidenceJSONBytes     = 1 << 20
)

type RightsState string

const (
	RightsUnknown    RightsState = "unknown"
	RightsCleared    RightsState = "cleared"
	RightsRestricted RightsState = "restricted"
	RightsProhibited RightsState = "prohibited"
)

type AnchorKind string

const (
	AnchorPage         AnchorKind = "page"
	AnchorDOM          AnchorKind = "dom"
	AnchorRegion       AnchorKind = "region"
	AnchorRow          AnchorKind = "row"
	AnchorDocumentPage AnchorKind = "document_page"
	AnchorRepository   AnchorKind = "repository"
	AnchorAPI          AnchorKind = "api"
	AnchorDataset      AnchorKind = "dataset"
)

// EvidenceAnchor 描述 Finding 在原始证据中的精确位置，适配器必须保留自身来源的定位信息。
type EvidenceAnchor struct {
	Kind        AnchorKind `json:"kind"`
	URL         string     `json:"url,omitempty"`
	Selector    string     `json:"selector,omitempty"`
	Page        int        `json:"page,omitempty"`
	Paragraph   int        `json:"paragraph,omitempty"`
	Region      string     `json:"region,omitempty"`
	Row         int        `json:"row,omitempty"`
	Commit      string     `json:"commit,omitempty"`
	Tree        string     `json:"tree,omitempty"`
	Path        string     `json:"path,omitempty"`
	Line        int        `json:"line,omitempty"`
	OperationID string     `json:"operation_id,omitempty"`
	SchemaName  string     `json:"schema_name,omitempty"`
	Sheet       string     `json:"sheet,omitempty"`
	Column      string     `json:"column,omitempty"`
	Encoding    string     `json:"encoding,omitempty"`
}

// SourceCapture 是一次来源内容采集的不可变事实记录；内容对象按 SHA-256 内容寻址去重。
type SourceCapture struct {
	ID               string          `json:"id"`
	ProjectID        string          `json:"project_id"`
	SourceKey        string          `json:"source_key"`
	SourceType       SourceType      `json:"source_type"`
	Location         string          `json:"location"`
	FinalLocation    string          `json:"final_location,omitempty"`
	CaptureMode      CaptureMode     `json:"capture_mode,omitempty"`
	MIME             string          `json:"mime"`
	ObjectKey        string          `json:"object_key"`
	SHA256           string          `json:"sha256"`
	Size             int64           `json:"size"`
	HTTPStatus       int             `json:"http_status,omitempty"`
	ExtractorVersion string          `json:"extractor_version"`
	RightsState      RightsState     `json:"rights_state"`
	LegalHold        bool            `json:"legal_hold"`
	RetainUntil      *time.Time      `json:"retain_until,omitempty"`
	Metadata         json.RawMessage `json:"metadata,omitempty"`
	CapturedAt       time.Time       `json:"captured_at"`
	CreatedAt        time.Time       `json:"created_at"`
}

// SourceAsset 是 Capture 内发现并保存的二进制度源，可与其他来源共享同一内容对象。
type SourceAsset struct {
	ID               string      `json:"id"`
	ProjectID        string      `json:"project_id"`
	SourceKey        string      `json:"source_key"`
	CaptureID        string      `json:"capture_id"`
	Location         string      `json:"location"`
	AssetKind        string      `json:"asset_kind"`
	MIME             string      `json:"mime"`
	ObjectKey        string      `json:"object_key"`
	SHA256           string      `json:"sha256"`
	Size             int64       `json:"size"`
	ExtractorVersion string      `json:"extractor_version"`
	RightsState      RightsState `json:"rights_state"`
	CapturedAt       time.Time   `json:"captured_at"`
	CreatedAt        time.Time   `json:"created_at"`
}

// CrawlEdge 记录来源内部或来源之间的发现关系；跳过原因同样被保留。
type CrawlEdge struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project_id"`
	SourceKey    string    `json:"source_key"`
	FromLocation string    `json:"from_location"`
	ToLocation   string    `json:"to_location"`
	Relation     string    `json:"relation"`
	Status       string    `json:"status"`
	SkipReason   string    `json:"skip_reason,omitempty"`
	Depth        int       `json:"depth"`
	CreatedAt    time.Time `json:"created_at"`
}

// EvidenceFinding 是提取器对 Capture 的结论；结论必须绑定精确锚点，不替代原始证据。
type EvidenceFinding struct {
	ID               string          `json:"id"`
	ProjectID        string          `json:"project_id"`
	SourceKey        string          `json:"source_key"`
	CaptureID        string          `json:"capture_id"`
	Kind             string          `json:"kind"`
	Statement        string          `json:"statement"`
	Anchor           EvidenceAnchor  `json:"anchor"`
	Details          json.RawMessage `json:"details,omitempty"`
	ExtractorVersion string          `json:"extractor_version"`
	RightsState      RightsState     `json:"rights_state"`
	CreatedAt        time.Time       `json:"created_at"`
}

// ObjectStore 是内容寻址对象存储端口，实现由 EasyAdmin Storage 提供。
type ObjectStore interface {
	Put(io.Reader) (objectKey, sha256 string, size int64, err error)
	Open(objectKey string) (io.ReadCloser, error)
	Delete(objectKey string) error
	Exists(objectKey string) bool
}

// EvidenceRepository 保存不可变证据元数据；内容字节通过 ObjectStore 保存。
type EvidenceRepository interface {
	CreateCapture(context.Context, SourceCapture) error
	GetCapture(ctx context.Context, projectID, captureID string) (SourceCapture, error)
	ListCaptures(ctx context.Context, projectID, sourceKey string) ([]SourceCapture, error)
	DeleteCapture(ctx context.Context, projectID, captureID string) (SourceCapture, error)
	CountObjectReferences(ctx context.Context, projectID, objectKey string) (int, error)

	CreateAsset(context.Context, SourceAsset) error
	GetAsset(ctx context.Context, projectID, assetID string) (SourceAsset, error)
	ListAssets(ctx context.Context, projectID, captureID string) ([]SourceAsset, error)

	CreateCrawlEdge(context.Context, CrawlEdge) error
	ListCrawlEdges(ctx context.Context, projectID, sourceKey string) ([]CrawlEdge, error)

	CreateFinding(context.Context, EvidenceFinding) error
	GetFinding(ctx context.Context, projectID, findingID string) (EvidenceFinding, error)
	ListFindings(ctx context.Context, projectID, captureID string) ([]EvidenceFinding, error)
}

type CaptureInput struct {
	ID               string
	SourceKey        string
	Location         string
	FinalLocation    string
	MIME             string
	ExtractorVersion string
	RightsState      RightsState
	HTTPStatus       int
	Metadata         json.RawMessage
	CapturedAt       time.Time
	LegalHold        bool
	RetainUntil      *time.Time
	Content          io.Reader
}

type AssetInput struct {
	ID               string
	CaptureID        string
	Location         string
	AssetKind        string
	MIME             string
	ExtractorVersion string
	RightsState      RightsState
	CapturedAt       time.Time
	Content          io.Reader
}

// EvidenceService 统一校验不可变证据、内容寻址存储、保留策略和项目边界。
type EvidenceService struct {
	sources  SourceRepository
	evidence EvidenceRepository
	objects  ObjectStore
	mu       sync.Mutex
}

func NewEvidenceService(sources SourceRepository, evidence EvidenceRepository, objects ObjectStore) (*EvidenceService, error) {
	if sources == nil || evidence == nil || objects == nil {
		return nil, fmt.Errorf("discovery: source, evidence and object repositories are required")
	}
	return &EvidenceService{sources: sources, evidence: evidence, objects: objects}, nil
}

// CaptureForProject 在明确项目边界内保存一次采集。
func (s *EvidenceService) CaptureForProject(ctx context.Context, projectID string, input CaptureInput) (SourceCapture, error) {
	if ctx == nil || input.Content == nil {
		return SourceCapture{}, fmt.Errorf("%w: capture requires context and content", ErrInvalid)
	}
	projectID = strings.TrimSpace(projectID)
	source, err := s.sources.GetSource(ctx, projectID, input.SourceKey)
	if err != nil {
		return SourceCapture{}, err
	}
	if input.RightsState == RightsProhibited {
		return SourceCapture{}, ErrRightsProhibited
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key, sha, size, err := s.putLimited(input.Content, source.Limits.MaxPageBytes)
	if err != nil {
		return SourceCapture{}, err
	}
	if size > source.Limits.MaxPageBytes {
		s.deleteIfUnreferenced(ctx, projectID, key)
		return SourceCapture{}, ErrLimitExceeded
	}
	if input.ID == "" {
		input.ID, err = newEvidenceID("capture")
		if err != nil {
			s.deleteIfUnreferenced(ctx, projectID, key)
			return SourceCapture{}, err
		}
	}
	now := time.Now().UTC()
	capture := SourceCapture{
		ID: input.ID, ProjectID: projectID, SourceKey: source.SourceKey, SourceType: source.SourceType,
		Location: input.Location, FinalLocation: input.FinalLocation, CaptureMode: source.CaptureMode,
		MIME: input.MIME, ObjectKey: key, SHA256: sha, Size: size, HTTPStatus: input.HTTPStatus,
		ExtractorVersion: input.ExtractorVersion, RightsState: input.RightsState,
		LegalHold: input.LegalHold, RetainUntil: input.RetainUntil, Metadata: input.Metadata,
		CapturedAt: input.CapturedAt, CreatedAt: now,
	}
	normalized, err := NormalizeSourceCapture(capture)
	if err != nil {
		s.deleteIfUnreferenced(ctx, projectID, key)
		return SourceCapture{}, wrapEvidenceInputError(err)
	}
	if err := s.evidence.CreateCapture(ctx, normalized); err != nil {
		s.deleteIfUnreferenced(ctx, projectID, key)
		return SourceCapture{}, err
	}
	return normalized, nil
}

func (s *EvidenceService) CaptureAsset(ctx context.Context, projectID string, input AssetInput) (SourceAsset, error) {
	if ctx == nil || input.Content == nil {
		return SourceAsset{}, fmt.Errorf("%w: asset capture requires context and content", ErrInvalid)
	}
	projectID = strings.TrimSpace(projectID)
	capture, err := s.evidence.GetCapture(ctx, projectID, input.CaptureID)
	if err != nil {
		return SourceAsset{}, err
	}
	if input.RightsState == RightsProhibited {
		return SourceAsset{}, ErrRightsProhibited
	}
	source, err := s.sources.GetSource(ctx, projectID, capture.SourceKey)
	if err != nil {
		return SourceAsset{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key, sha, size, err := s.putLimited(input.Content, source.Limits.MaxAssetBytes)
	if err != nil {
		return SourceAsset{}, err
	}
	if size > source.Limits.MaxAssetBytes {
		s.deleteIfUnreferenced(ctx, projectID, key)
		return SourceAsset{}, ErrLimitExceeded
	}
	if input.ID == "" {
		input.ID, err = newEvidenceID("asset")
		if err != nil {
			s.deleteIfUnreferenced(ctx, projectID, key)
			return SourceAsset{}, err
		}
	}
	now := time.Now().UTC()
	asset := SourceAsset{
		ID: input.ID, ProjectID: projectID, SourceKey: capture.SourceKey, CaptureID: capture.ID,
		Location: input.Location, AssetKind: input.AssetKind, MIME: input.MIME,
		ObjectKey: key, SHA256: sha, Size: size, ExtractorVersion: input.ExtractorVersion,
		RightsState: input.RightsState, CapturedAt: input.CapturedAt, CreatedAt: now,
	}
	normalized, err := NormalizeSourceAsset(asset)
	if err != nil {
		s.deleteIfUnreferenced(ctx, projectID, key)
		return SourceAsset{}, wrapEvidenceInputError(err)
	}
	if err := s.evidence.CreateAsset(ctx, normalized); err != nil {
		s.deleteIfUnreferenced(ctx, projectID, key)
		return SourceAsset{}, err
	}
	return normalized, nil
}

func (s *EvidenceService) AddCrawlEdge(ctx context.Context, projectID string, edge CrawlEdge) (CrawlEdge, error) {
	if ctx == nil {
		return CrawlEdge{}, fmt.Errorf("discovery: crawl edge requires context")
	}
	projectID = strings.TrimSpace(projectID)
	if _, err := s.sources.GetSource(ctx, projectID, edge.SourceKey); err != nil {
		return CrawlEdge{}, err
	}
	edge.ProjectID = projectID
	if edge.ID == "" {
		id, err := newEvidenceID("edge")
		if err != nil {
			return CrawlEdge{}, err
		}
		edge.ID = id
	}
	if edge.CreatedAt.IsZero() {
		edge.CreatedAt = time.Now().UTC()
	}
	normalized, err := NormalizeCrawlEdge(edge)
	if err != nil {
		return CrawlEdge{}, wrapEvidenceInputError(err)
	}
	if err := s.evidence.CreateCrawlEdge(ctx, normalized); err != nil {
		return CrawlEdge{}, err
	}
	return normalized, nil
}

func (s *EvidenceService) AddFinding(ctx context.Context, projectID string, finding EvidenceFinding) (EvidenceFinding, error) {
	if ctx == nil {
		return EvidenceFinding{}, fmt.Errorf("discovery: finding requires context")
	}
	projectID = strings.TrimSpace(projectID)
	capture, err := s.evidence.GetCapture(ctx, projectID, finding.CaptureID)
	if err != nil {
		return EvidenceFinding{}, err
	}
	finding.ProjectID = projectID
	if finding.SourceKey == "" {
		finding.SourceKey = capture.SourceKey
	}
	if finding.SourceKey != capture.SourceKey {
		return EvidenceFinding{}, fmt.Errorf("%w: finding source %q does not match capture source %q", ErrInvalid, finding.SourceKey, capture.SourceKey)
	}
	if finding.ID == "" {
		finding.ID, err = newEvidenceID("finding")
		if err != nil {
			return EvidenceFinding{}, err
		}
	}
	if finding.CreatedAt.IsZero() {
		finding.CreatedAt = time.Now().UTC()
	}
	normalized, err := NormalizeFinding(finding)
	if err != nil {
		return EvidenceFinding{}, wrapEvidenceInputError(err)
	}
	if err := s.evidence.CreateFinding(ctx, normalized); err != nil {
		return EvidenceFinding{}, err
	}
	return normalized, nil
}

func (s *EvidenceService) GetCapture(ctx context.Context, projectID, captureID string) (SourceCapture, error) {
	return s.evidence.GetCapture(ctx, projectID, captureID)
}

func (s *EvidenceService) ListCaptures(ctx context.Context, projectID, sourceKey string) ([]SourceCapture, error) {
	return s.evidence.ListCaptures(ctx, projectID, sourceKey)
}

func (s *EvidenceService) OpenCapture(ctx context.Context, projectID, captureID string) (SourceCapture, io.ReadCloser, error) {
	capture, err := s.evidence.GetCapture(ctx, projectID, captureID)
	if err != nil {
		return SourceCapture{}, nil, err
	}
	if !s.objects.Exists(capture.ObjectKey) {
		return SourceCapture{}, nil, fmt.Errorf("discovery: evidence object %q is missing", capture.ObjectKey)
	}
	reader, err := s.objects.Open(capture.ObjectKey)
	if err != nil {
		return SourceCapture{}, nil, err
	}
	return capture, reader, nil
}

func (s *EvidenceService) DeleteCapture(ctx context.Context, projectID, captureID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	capture, err := s.evidence.GetCapture(ctx, projectID, captureID)
	if err != nil {
		return err
	}
	if capture.LegalHold {
		return ErrRetentionHold
	}
	if capture.RetainUntil != nil && time.Now().UTC().Before(capture.RetainUntil.UTC()) {
		return ErrRetentionHold
	}
	deleted, err := s.evidence.DeleteCapture(ctx, projectID, captureID)
	if err != nil {
		return err
	}
	references, err := s.evidence.CountObjectReferences(ctx, projectID, deleted.ObjectKey)
	if err != nil {
		return err
	}
	if references == 0 {
		if err := s.objects.Delete(deleted.ObjectKey); err != nil {
			return fmt.Errorf("discovery: delete evidence object: %w", err)
		}
	}
	return nil
}

func (s *EvidenceService) ListAssets(ctx context.Context, projectID, captureID string) ([]SourceAsset, error) {
	return s.evidence.ListAssets(ctx, projectID, captureID)
}

func (s *EvidenceService) ListCrawlEdges(ctx context.Context, projectID, sourceKey string) ([]CrawlEdge, error) {
	return s.evidence.ListCrawlEdges(ctx, projectID, sourceKey)
}

func (s *EvidenceService) GetFinding(ctx context.Context, projectID, findingID string) (EvidenceFinding, error) {
	return s.evidence.GetFinding(ctx, projectID, findingID)
}

func (s *EvidenceService) ListFindings(ctx context.Context, projectID, captureID string) ([]EvidenceFinding, error) {
	return s.evidence.ListFindings(ctx, projectID, captureID)
}

func (s *EvidenceService) putLimited(content io.Reader, limit int64) (string, string, int64, error) {
	if limit <= 0 {
		return "", "", 0, fmt.Errorf("discovery: capture byte limit must be positive")
	}
	return s.objects.Put(io.LimitReader(content, limit+1))
}

func (s *EvidenceService) deleteIfUnreferenced(ctx context.Context, projectID, objectKey string) {
	references, err := s.evidence.CountObjectReferences(ctx, projectID, objectKey)
	if err == nil && references == 0 {
		_ = s.objects.Delete(objectKey)
	}
}

func wrapEvidenceInputError(err error) error {
	if err == nil || errors.Is(err, ErrInvalid) || errors.Is(err, ErrRightsProhibited) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrInvalid, err)
}

func NormalizeSourceCapture(capture SourceCapture) (SourceCapture, error) {
	capture.ID = strings.TrimSpace(capture.ID)
	capture.ProjectID = strings.TrimSpace(capture.ProjectID)
	capture.SourceKey = strings.TrimSpace(capture.SourceKey)
	capture.Location = strings.TrimSpace(capture.Location)
	capture.FinalLocation = strings.TrimSpace(capture.FinalLocation)
	capture.MIME = strings.ToLower(strings.TrimSpace(capture.MIME))
	capture.SHA256 = strings.ToLower(strings.TrimSpace(capture.SHA256))
	capture.ObjectKey = strings.TrimSpace(capture.ObjectKey)
	capture.ExtractorVersion = strings.TrimSpace(capture.ExtractorVersion)
	if capture.ID == "" || capture.ProjectID == "" || !stableKeyPattern.MatchString(capture.SourceKey) {
		return SourceCapture{}, fmt.Errorf("discovery: capture id, project and source key are required")
	}
	if !capture.SourceType.valid() {
		return SourceCapture{}, fmt.Errorf("discovery: unsupported capture source type %q", capture.SourceType)
	}
	if err := validateEvidenceLocation(capture.Location); err != nil {
		return SourceCapture{}, err
	}
	if len(capture.FinalLocation) > maxEvidenceLocationBytes {
		return SourceCapture{}, fmt.Errorf("discovery: final location is too long")
	}
	if capture.CaptureMode != "" && capture.CaptureMode != CaptureHTTP && capture.CaptureMode != CaptureBrowser {
		return SourceCapture{}, fmt.Errorf("discovery: unsupported capture mode %q", capture.CaptureMode)
	}
	normalizedMIME, err := normalizeEvidenceMIME(capture.MIME)
	if err != nil {
		return SourceCapture{}, err
	}
	capture.MIME = normalizedMIME
	if err := validateEvidenceObject(capture.ObjectKey, capture.SHA256, capture.Size); err != nil {
		return SourceCapture{}, err
	}
	if capture.HTTPStatus < 0 || capture.HTTPStatus > 599 {
		return SourceCapture{}, fmt.Errorf("discovery: invalid HTTP status %d", capture.HTTPStatus)
	}
	if capture.ExtractorVersion == "" || len(capture.ExtractorVersion) > 128 {
		return SourceCapture{}, fmt.Errorf("discovery: extractor version is required and must be at most 128 bytes")
	}
	rights, err := normalizeRightsState(capture.RightsState)
	if err != nil {
		return SourceCapture{}, err
	}
	capture.RightsState = rights
	metadata, err := normalizeEvidenceJSON(capture.Metadata, "metadata")
	if err != nil {
		return SourceCapture{}, err
	}
	capture.Metadata = metadata
	if capture.CapturedAt.IsZero() {
		capture.CapturedAt = time.Now().UTC()
	}
	capture.CapturedAt = capture.CapturedAt.UTC()
	if capture.CreatedAt.IsZero() {
		capture.CreatedAt = time.Now().UTC()
	}
	capture.CreatedAt = capture.CreatedAt.UTC()
	if capture.RetainUntil != nil {
		retain := capture.RetainUntil.UTC()
		capture.RetainUntil = &retain
	}
	return capture, nil
}

func NormalizeSourceAsset(asset SourceAsset) (SourceAsset, error) {
	asset.ID = strings.TrimSpace(asset.ID)
	asset.ProjectID = strings.TrimSpace(asset.ProjectID)
	asset.SourceKey = strings.TrimSpace(asset.SourceKey)
	asset.CaptureID = strings.TrimSpace(asset.CaptureID)
	asset.Location = strings.TrimSpace(asset.Location)
	asset.AssetKind = strings.TrimSpace(asset.AssetKind)
	asset.MIME = strings.ToLower(strings.TrimSpace(asset.MIME))
	asset.SHA256 = strings.ToLower(strings.TrimSpace(asset.SHA256))
	asset.ObjectKey = strings.TrimSpace(asset.ObjectKey)
	asset.ExtractorVersion = strings.TrimSpace(asset.ExtractorVersion)
	if asset.ID == "" || asset.ProjectID == "" || !stableKeyPattern.MatchString(asset.SourceKey) || asset.CaptureID == "" {
		return SourceAsset{}, fmt.Errorf("discovery: asset id, project, source and capture are required")
	}
	if err := validateEvidenceLocation(asset.Location); err != nil {
		return SourceAsset{}, err
	}
	if asset.AssetKind == "" || len(asset.AssetKind) > 64 {
		return SourceAsset{}, fmt.Errorf("discovery: asset kind is required and must be at most 64 bytes")
	}
	normalizedMIME, err := normalizeEvidenceMIME(asset.MIME)
	if err != nil {
		return SourceAsset{}, err
	}
	asset.MIME = normalizedMIME
	if err := validateEvidenceObject(asset.ObjectKey, asset.SHA256, asset.Size); err != nil {
		return SourceAsset{}, err
	}
	if asset.ExtractorVersion == "" || len(asset.ExtractorVersion) > 128 {
		return SourceAsset{}, fmt.Errorf("discovery: asset extractor version is required")
	}
	rights, err := normalizeRightsState(asset.RightsState)
	if err != nil {
		return SourceAsset{}, err
	}
	asset.RightsState = rights
	if asset.CapturedAt.IsZero() {
		asset.CapturedAt = time.Now().UTC()
	}
	if asset.CreatedAt.IsZero() {
		asset.CreatedAt = time.Now().UTC()
	}
	asset.CapturedAt = asset.CapturedAt.UTC()
	asset.CreatedAt = asset.CreatedAt.UTC()
	return asset, nil
}

func NormalizeCrawlEdge(edge CrawlEdge) (CrawlEdge, error) {
	edge.ID = strings.TrimSpace(edge.ID)
	edge.ProjectID = strings.TrimSpace(edge.ProjectID)
	edge.SourceKey = strings.TrimSpace(edge.SourceKey)
	edge.FromLocation = strings.TrimSpace(edge.FromLocation)
	edge.ToLocation = strings.TrimSpace(edge.ToLocation)
	edge.Relation = strings.TrimSpace(edge.Relation)
	edge.Status = strings.TrimSpace(edge.Status)
	edge.SkipReason = strings.TrimSpace(edge.SkipReason)
	if edge.ID == "" || edge.ProjectID == "" || !stableKeyPattern.MatchString(edge.SourceKey) {
		return CrawlEdge{}, fmt.Errorf("discovery: crawl edge id, project and source are required")
	}
	if err := validateEvidenceLocation(edge.FromLocation); err != nil {
		return CrawlEdge{}, fmt.Errorf("discovery: invalid crawl edge source: %w", err)
	}
	if err := validateEvidenceLocation(edge.ToLocation); err != nil {
		return CrawlEdge{}, fmt.Errorf("discovery: invalid crawl edge target: %w", err)
	}
	if edge.Relation == "" || len(edge.Relation) > 64 || !stableKeyPattern.MatchString(edge.Relation) {
		return CrawlEdge{}, fmt.Errorf("discovery: invalid crawl relation %q", edge.Relation)
	}
	if edge.Status == "" || edge.Status == "captured" || edge.Status == "skipped" || edge.Status == "discovered" {
		if edge.Status == "" {
			edge.Status = "discovered"
		}
	} else {
		return CrawlEdge{}, fmt.Errorf("discovery: unsupported crawl edge status %q", edge.Status)
	}
	if len(edge.SkipReason) > 512 || edge.Depth < 0 {
		return CrawlEdge{}, fmt.Errorf("discovery: invalid crawl edge skip reason or depth")
	}
	if edge.CreatedAt.IsZero() {
		edge.CreatedAt = time.Now().UTC()
	}
	edge.CreatedAt = edge.CreatedAt.UTC()
	return edge, nil
}

func NormalizeFinding(finding EvidenceFinding) (EvidenceFinding, error) {
	finding.ID = strings.TrimSpace(finding.ID)
	finding.ProjectID = strings.TrimSpace(finding.ProjectID)
	finding.SourceKey = strings.TrimSpace(finding.SourceKey)
	finding.CaptureID = strings.TrimSpace(finding.CaptureID)
	finding.Kind = strings.TrimSpace(finding.Kind)
	finding.Statement = strings.TrimSpace(finding.Statement)
	finding.ExtractorVersion = strings.TrimSpace(finding.ExtractorVersion)
	if finding.ID == "" || finding.ProjectID == "" || !stableKeyPattern.MatchString(finding.SourceKey) || finding.CaptureID == "" {
		return EvidenceFinding{}, fmt.Errorf("discovery: finding id, project, source and capture are required")
	}
	if finding.Kind == "" || len(finding.Kind) > 128 {
		return EvidenceFinding{}, fmt.Errorf("discovery: finding kind is required and must be at most 128 bytes")
	}
	if finding.Statement == "" || len(finding.Statement) > 8192 {
		return EvidenceFinding{}, fmt.Errorf("discovery: finding statement is required and must be at most 8192 bytes")
	}
	anchor, err := NormalizeAnchor(finding.Anchor)
	if err != nil {
		return EvidenceFinding{}, err
	}
	finding.Anchor = anchor
	details, err := normalizeEvidenceJSON(finding.Details, "details")
	if err != nil {
		return EvidenceFinding{}, err
	}
	finding.Details = details
	if finding.ExtractorVersion == "" || len(finding.ExtractorVersion) > 128 {
		return EvidenceFinding{}, fmt.Errorf("discovery: finding extractor version is required")
	}
	rights, err := normalizeRightsState(finding.RightsState)
	if err != nil {
		return EvidenceFinding{}, err
	}
	finding.RightsState = rights
	if finding.CreatedAt.IsZero() {
		finding.CreatedAt = time.Now().UTC()
	}
	finding.CreatedAt = finding.CreatedAt.UTC()
	return finding, nil
}

func NormalizeAnchor(anchor EvidenceAnchor) (EvidenceAnchor, error) {
	anchor.Kind = AnchorKind(strings.TrimSpace(string(anchor.Kind)))
	anchor.URL = strings.TrimSpace(anchor.URL)
	anchor.Selector = strings.TrimSpace(anchor.Selector)
	anchor.Region = strings.TrimSpace(anchor.Region)
	anchor.Commit = strings.TrimSpace(anchor.Commit)
	anchor.Tree = strings.TrimSpace(anchor.Tree)
	anchor.Path = strings.TrimSpace(anchor.Path)
	anchor.OperationID = strings.TrimSpace(anchor.OperationID)
	anchor.SchemaName = strings.TrimSpace(anchor.SchemaName)
	anchor.Sheet = strings.TrimSpace(anchor.Sheet)
	anchor.Column = strings.TrimSpace(anchor.Column)
	anchor.Encoding = strings.TrimSpace(anchor.Encoding)
	for _, value := range []string{anchor.URL, anchor.Selector, anchor.Region, anchor.Commit, anchor.Tree,
		anchor.Path, anchor.OperationID, anchor.SchemaName, anchor.Sheet, anchor.Column, anchor.Encoding} {
		if len(value) > maxEvidenceLocationBytes {
			return EvidenceAnchor{}, fmt.Errorf("discovery: anchor field exceeds %d bytes", maxEvidenceLocationBytes)
		}
	}
	if anchor.Page < 0 || anchor.Paragraph < 0 || anchor.Row < 0 || anchor.Line < 0 {
		return EvidenceAnchor{}, fmt.Errorf("discovery: anchor positions must not be negative")
	}
	switch anchor.Kind {
	case AnchorPage:
		if anchor.URL == "" {
			return EvidenceAnchor{}, fmt.Errorf("discovery: page anchor requires a url")
		}
	case AnchorDOM:
		if anchor.Selector == "" {
			return EvidenceAnchor{}, fmt.Errorf("discovery: dom anchor requires a selector")
		}
	case AnchorRegion:
		if anchor.Region == "" {
			return EvidenceAnchor{}, fmt.Errorf("discovery: region anchor requires a region")
		}
	case AnchorRow:
		if anchor.Row <= 0 {
			return EvidenceAnchor{}, fmt.Errorf("discovery: row anchor requires a positive row")
		}
	case AnchorDocumentPage:
		if anchor.Page <= 0 {
			return EvidenceAnchor{}, fmt.Errorf("discovery: document_page anchor requires a positive page")
		}
	case AnchorRepository:
		if anchor.Path == "" {
			return EvidenceAnchor{}, fmt.Errorf("discovery: repository anchor requires a path")
		}
		if anchor.Line < 0 {
			return EvidenceAnchor{}, fmt.Errorf("discovery: repository line must not be negative")
		}
	case AnchorAPI:
		if anchor.OperationID == "" && anchor.SchemaName == "" {
			return EvidenceAnchor{}, fmt.Errorf("discovery: api anchor requires an operation or schema")
		}
	case AnchorDataset:
		if anchor.Row <= 0 && anchor.Column == "" && anchor.Path == "" {
			return EvidenceAnchor{}, fmt.Errorf("discovery: dataset anchor requires a row, column or path")
		}
	default:
		return EvidenceAnchor{}, fmt.Errorf("discovery: unsupported anchor kind %q", anchor.Kind)
	}
	return anchor, nil
}

func normalizeRightsState(state RightsState) (RightsState, error) {
	if state == "" {
		state = RightsUnknown
	}
	switch state {
	case RightsUnknown, RightsCleared, RightsRestricted:
		return state, nil
	case RightsProhibited:
		return "", ErrRightsProhibited
	default:
		return "", fmt.Errorf("discovery: unsupported rights state %q", state)
	}
}

func validateEvidenceLocation(location string) error {
	if location == "" {
		return fmt.Errorf("discovery: evidence location is required")
	}
	if len(location) > maxEvidenceLocationBytes {
		return fmt.Errorf("discovery: evidence location exceeds %d bytes", maxEvidenceLocationBytes)
	}
	return nil
}

func normalizeEvidenceMIME(mime string) (string, error) {
	mime = strings.ToLower(strings.TrimSpace(mime))
	if mime == "" || len(mime) > 255 {
		return "", fmt.Errorf("discovery: evidence mime is required and must be at most 255 bytes")
	}
	base := mime
	if index := strings.IndexByte(base, ';'); index >= 0 {
		base = strings.TrimSpace(base[:index])
	}
	if base == "" || strings.ContainsAny(base, " \t\r\n") || !strings.Contains(base, "/") {
		return "", fmt.Errorf("discovery: invalid evidence mime %q", mime)
	}
	return mime, nil
}

func validateEvidenceObject(objectKey, sha string, size int64) error {
	if len(sha) != 64 || strings.Trim(sha, "0123456789abcdef") != "" {
		return fmt.Errorf("discovery: evidence sha256 must be 64 lowercase hexadecimal characters")
	}
	wantKey := sha[:2] + "/" + sha
	if objectKey != wantKey {
		return fmt.Errorf("discovery: object key must match content sha256")
	}
	if size < 0 {
		return fmt.Errorf("discovery: evidence size must not be negative")
	}
	return nil
}

func normalizeEvidenceJSON(raw json.RawMessage, field string) (json.RawMessage, error) {
	if len(raw) == 0 {
		if field == "metadata" {
			return json.RawMessage(`{}`), nil
		}
		return nil, nil
	}
	if len(raw) > maxEvidenceJSONBytes {
		return nil, fmt.Errorf("discovery: evidence %s exceeds %d bytes", field, maxEvidenceJSONBytes)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("discovery: evidence %s is not valid JSON: %w", field, err)
	}
	if field == "metadata" {
		if _, ok := value.(map[string]any); !ok {
			return nil, fmt.Errorf("discovery: evidence metadata must be a JSON object")
		}
	}
	return json.RawMessage(bytesTrimSpace(raw)), nil
}

func bytesTrimSpace(raw []byte) []byte {
	start, end := 0, len(raw)
	for start < end && (raw[start] == ' ' || raw[start] == '\n' || raw[start] == '\r' || raw[start] == '\t') {
		start++
	}
	for end > start && (raw[end-1] == ' ' || raw[end-1] == '\n' || raw[end-1] == '\r' || raw[end-1] == '\t') {
		end--
	}
	return raw[start:end]
}

func newEvidenceID(prefix string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("discovery: generate evidence id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}
