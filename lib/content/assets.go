package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// RightsStatus 是素材权利审核状态。
type RightsStatus string

const (
	RightsUnknown       RightsStatus = "unknown"
	RightsPendingReview RightsStatus = "pending_review"
	RightsCleared       RightsStatus = "cleared"
	RightsRestricted    RightsStatus = "restricted"
	RightsRejected      RightsStatus = "rejected"
)

// Rights 描述 License、权利主体、允许用途、过期时间与审核状态。
type Rights struct {
	License      string       `json:"license,omitempty"`
	RightsHolder string       `json:"rights_holder,omitempty"`
	AllowedUses  []string     `json:"allowed_uses,omitempty"`
	ExpiresAt    *time.Time   `json:"expires_at,omitempty"`
	Status       RightsStatus `json:"status"`
	Reviewer     string       `json:"reviewer,omitempty"`
	ReviewedAt   *time.Time   `json:"reviewed_at,omitempty"`
}

// AllowsProduction 判定权利是否允许进入 Production Release。
func (r Rights) AllowsProduction(now time.Time) bool {
	if r.Status != RightsCleared {
		return false
	}
	if r.ExpiresAt != nil && !now.Before(*r.ExpiresAt) {
		return false
	}
	for _, use := range r.AllowedUses {
		if use == "production" || use == "all" {
			return true
		}
	}
	return false
}

// Asset 是素材元数据；StorageKey 永不是公开路径，访问必须经授权 Handler。
type Asset struct {
	ID            string    `json:"id"`
	ProjectKey    string    `json:"project_key"`
	ExperienceKey string    `json:"experience_key,omitempty"`
	FileName      string    `json:"file_name"`
	MediaType     string    `json:"media_type"`
	Size          int64     `json:"size"`
	SHA256        string    `json:"sha256"`
	Source        string    `json:"source,omitempty"`
	SourceURL     string    `json:"source_url,omitempty"`
	StorageKey    string    `json:"storage_key"`
	Rights        Rights    `json:"rights"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	CreatedBy     string    `json:"created_by"`
}

// Rendition 是从原始素材派生、可追溯到来源的受控版本。
type Rendition struct {
	ID        string    `json:"id"`
	AssetID   string    `json:"asset_id"`
	Kind      string    `json:"kind"`
	MediaType string    `json:"media_type"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	Transform string    `json:"transform"`
	CreatedAt time.Time `json:"created_at"`
}

// UploadPolicy 限制上传大小、MIME 与扩展名。
type UploadPolicy struct {
	MaxBytes          int64
	AllowedMediaTypes []string
	AllowedExtensions []string
}

// DefaultUploadPolicy 是保守的默认上传策略（拒绝 SVG 等可执行脚本内容）。
func DefaultUploadPolicy() UploadPolicy {
	return UploadPolicy{
		MaxBytes:          20 << 20,
		AllowedMediaTypes: []string{"image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf"},
		AllowedExtensions: []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".pdf"},
	}
}

var extensionMedia = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".gif": "image/gif", ".webp": "image/webp", ".pdf": "application/pdf",
}

func normalizeMediaType(mediaType string) string {
	mediaType, _, _ = strings.Cut(mediaType, ";")
	return strings.ToLower(strings.TrimSpace(mediaType))
}

// SniffMediaType 通过内容嗅探识别 MIME。
func SniffMediaType(data []byte) string {
	return normalizeMediaType(http.DetectContentType(data))
}

// ValidateUpload 校验大小、MIME 嗅探、扩展名一致性与校验和。
func ValidateUpload(data []byte, fileName, claimedMediaType string, policy UploadPolicy) (mediaType string, checksum string, err error) {
	if len(data) == 0 {
		return "", "", fmt.Errorf("%w: empty upload", ErrInvalid)
	}
	if policy.MaxBytes > 0 && int64(len(data)) > policy.MaxBytes {
		return "", "", fmt.Errorf("%w: upload exceeds size limit %d", ErrInvalid, policy.MaxBytes)
	}
	detected := SniffMediaType(data)
	if detected == "application/octet-stream" {
		return "", "", fmt.Errorf("%w: unrecognized media content", ErrInvalid)
	}
	if !containsString(policy.AllowedMediaTypes, detected) {
		return "", "", fmt.Errorf("%w: media type %q is not allowed", ErrInvalid, detected)
	}
	extension := strings.ToLower(filepath.Ext(fileName))
	if !containsString(policy.AllowedExtensions, extension) {
		return "", "", fmt.Errorf("%w: file extension %q is not allowed", ErrInvalid, extension)
	}
	expected, ok := extensionMedia[extension]
	if !ok || expected != detected {
		return "", "", fmt.Errorf("%w: extension %q does not match detected media type %q", ErrInvalid, extension, detected)
	}
	if claimedMediaType != "" && normalizeMediaType(claimedMediaType) != detected {
		return "", "", fmt.Errorf("%w: claimed media type %q does not match detected %q", ErrInvalid, claimedMediaType, detected)
	}
	sum := sha256.Sum256(data)
	return detected, hex.EncodeToString(sum[:]), nil
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// BlobStore 是素材对象的私有存储端口。
type BlobStore interface {
	Put(ctx context.Context, key string, data []byte) (string, error)
	Get(ctx context.Context, key string) ([]byte, error)
}

// MemoryBlobStore 是进程内 Blob 存储（测试用）。
type MemoryBlobStore struct {
	mu    sync.Mutex
	blobs map[string][]byte
}

// NewMemoryBlobStore 创建内存 Blob 存储。
func NewMemoryBlobStore() *MemoryBlobStore {
	return &MemoryBlobStore{blobs: make(map[string][]byte)}
}

// Put 写入对象。
func (s *MemoryBlobStore) Put(ctx context.Context, key string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.blobs[key] = append([]byte(nil), data...)
	return key, nil
}

// Get 读取对象。
func (s *MemoryBlobStore) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.blobs[key]
	if !ok {
		return nil, fmt.Errorf("%w: blob %s", ErrNotFound, key)
	}
	return append([]byte(nil), data...), nil
}

// RenditionPolicy 描述允许的 Rendition 类型和尺寸上限。
type RenditionPolicy struct {
	Kind      string
	MaxWidth  int
	MaxHeight int
	Transform string
}

// AssetAuditEvent 是素材操作的只追加审计事件。
type AssetAuditEvent struct {
	AssetID string    `json:"asset_id"`
	Actor   string    `json:"actor"`
	Action  string    `json:"action"`
	Detail  string    `json:"detail,omitempty"`
	At      time.Time `json:"at"`
}

// AssetStore 是素材元数据、派生、引用与审计的持久化端口。
type AssetStore interface {
	NextAssetSequence(ctx context.Context) (int, error)
	SaveAsset(ctx context.Context, asset Asset) error
	GetAsset(ctx context.Context, projectKey, assetID string) (Asset, error)
	SaveRendition(ctx context.Context, rendition Rendition) error
	ListRenditions(ctx context.Context, assetID string) ([]Rendition, error)
	AddAssetReference(ctx context.Context, assetID, reference string) error
	RemoveAssetReference(ctx context.Context, assetID, reference string) error
	ListAssetReferences(ctx context.Context, assetID string) ([]string, error)
	AppendAssetAudit(ctx context.Context, event AssetAuditEvent) error
	ListAssetAudit(ctx context.Context, assetID string) ([]AssetAuditEvent, error)
}

// AssetService 管理素材上传、权利、引用、删除策略与受控 Rendition。
type AssetService struct {
	mu                sync.Mutex
	policy            UploadPolicy
	blobs             BlobStore
	store             AssetStore
	assets            map[string]map[string]*Asset
	renditions        map[string][]Rendition
	references        map[string]map[string]int
	audit             []AssetAuditEvent
	renditionPolicies map[string]RenditionPolicy
	now               func() time.Time
	sequence          int
}

// NewAssetService 创建进程内素材服务。
func NewAssetService(blobs BlobStore, policy UploadPolicy) *AssetService {
	return NewAssetServiceWithStore(blobs, policy, nil)
}

// NewAssetServiceWithStore 创建带持久化仓储的素材服务；store 为 nil 时退化为进程内实现。
func NewAssetServiceWithStore(blobs BlobStore, policy UploadPolicy, store AssetStore) *AssetService {
	if blobs == nil {
		blobs = NewMemoryBlobStore()
	}
	return &AssetService{
		policy: policy, blobs: blobs, store: store,
		assets:     make(map[string]map[string]*Asset),
		renditions: make(map[string][]Rendition),
		references: make(map[string]map[string]int),
		renditionPolicies: map[string]RenditionPolicy{
			"thumbnail": {Kind: "thumbnail", MaxWidth: 320, MaxHeight: 320, Transform: "downscale-nearest png"},
			"preview":   {Kind: "preview", MaxWidth: 1280, MaxHeight: 1280, Transform: "downscale-nearest png"},
		},
		now: time.Now,
	}
}

func assetKey(projectKey, assetID string) string { return projectKey + "|" + assetID }

func cloneAsset(asset Asset) Asset {
	asset.Rights.AllowedUses = append([]string(nil), asset.Rights.AllowedUses...)
	if asset.Rights.ExpiresAt != nil {
		expires := *asset.Rights.ExpiresAt
		asset.Rights.ExpiresAt = &expires
	}
	if asset.Rights.ReviewedAt != nil {
		reviewed := *asset.Rights.ReviewedAt
		asset.Rights.ReviewedAt = &reviewed
	}
	return asset
}

func (s *AssetService) appendAudit(assetID, actor, action, detail string) {
	s.audit = append(s.audit, AssetAuditEvent{AssetID: assetID, Actor: actor, Action: action, Detail: detail, At: s.now().UTC()})
}

// Upload 校验并保存素材；原始对象仅通过 BlobStore 访问。
func (s *AssetService) Upload(ctx context.Context, projectKey, actor, fileName, claimedMediaType string, data []byte, source string, rights Rights) (Asset, error) {
	if err := ctx.Err(); err != nil {
		return Asset{}, err
	}
	if !contentKeyPattern.MatchString(projectKey) || strings.TrimSpace(actor) == "" {
		return Asset{}, fmt.Errorf("%w: project key and actor are required", ErrInvalid)
	}
	mediaType, checksum, err := ValidateUpload(data, fileName, claimedMediaType, s.policy)
	if err != nil {
		return Asset{}, err
	}
	storageKey := "assets/" + projectKey + "/" + checksum[:2] + "/" + checksum
	storedKey, err := s.blobs.Put(ctx, storageKey, data)
	if err != nil {
		return Asset{}, err
	}
	if storedKey != "" {
		storageKey = storedKey
	}
	if rights.Status == "" {
		rights.Status = RightsUnknown
	}
	now := s.now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	var sequence int
	if s.store != nil {
		sequence, err = s.store.NextAssetSequence(ctx)
		if err != nil {
			return Asset{}, err
		}
	} else {
		s.sequence++
		sequence = s.sequence
	}
	asset := Asset{
		ID: fmt.Sprintf("ast_%s_%04d", checksum[:12], sequence), ProjectKey: projectKey,
		FileName: fileName, MediaType: mediaType, Size: int64(len(data)), SHA256: checksum,
		Source: source, StorageKey: storageKey, Rights: rights, Status: "active",
		CreatedAt: now, UpdatedAt: now, CreatedBy: actor,
	}
	if s.store != nil {
		if err := s.store.SaveAsset(ctx, cloneAsset(asset)); err != nil {
			return Asset{}, err
		}
		if err := s.store.AppendAssetAudit(ctx, AssetAuditEvent{AssetID: asset.ID, Actor: actor, Action: "upload", Detail: checksum, At: now}); err != nil {
			return Asset{}, err
		}
		return cloneAsset(asset), nil
	}
	projectAssets := s.assets[projectKey]
	if projectAssets == nil {
		projectAssets = make(map[string]*Asset)
		s.assets[projectKey] = projectAssets
	}
	projectAssets[asset.ID] = &asset
	s.appendAudit(asset.ID, actor, "upload", checksum)
	return cloneAsset(asset), nil
}

// Get 返回素材元数据（跨项目访问被拒绝）。
func (s *AssetService) Get(ctx context.Context, projectKey, assetID string) (Asset, error) {
	if err := ctx.Err(); err != nil {
		return Asset{}, err
	}
	if s.store != nil {
		asset, err := s.store.GetAsset(ctx, projectKey, assetID)
		if err != nil {
			return Asset{}, err
		}
		return cloneAsset(asset), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	asset, ok := s.assets[projectKey][assetID]
	if !ok {
		return Asset{}, fmt.Errorf("%w: asset %s/%s", ErrNotFound, projectKey, assetID)
	}
	return cloneAsset(*asset), nil
}

// SetRights 记录独立的人工权利决定。
func (s *AssetService) SetRights(ctx context.Context, projectKey, assetID, actor string, rights Rights) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(actor) == "" {
		return fmt.Errorf("%w: actor is required", ErrInvalid)
	}
	if len(rights.AllowedUses) == 0 && rights.Status == RightsCleared {
		return fmt.Errorf("%w: cleared rights require allowed uses", ErrInvalid)
	}
	now := s.now().UTC()
	rights.Reviewer = actor
	rights.ReviewedAt = &now
	if s.store != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		asset, err := s.store.GetAsset(ctx, projectKey, assetID)
		if err != nil {
			return err
		}
		asset.Rights = rights
		asset.UpdatedAt = now
		if err := s.store.SaveAsset(ctx, asset); err != nil {
			return err
		}
		return s.store.AppendAssetAudit(ctx, AssetAuditEvent{AssetID: assetID, Actor: actor, Action: "set_rights", Detail: string(rights.Status), At: now})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	asset, ok := s.assets[projectKey][assetID]
	if !ok {
		return fmt.Errorf("%w: asset %s/%s", ErrNotFound, projectKey, assetID)
	}
	asset.Rights = rights
	asset.UpdatedAt = now
	s.appendAudit(assetID, actor, "set_rights", string(rights.Status))
	return nil
}

// ReadAuthorized 是唯一的内容读取入口；production 用途要求权利已清算。
func (s *AssetService) ReadAuthorized(ctx context.Context, projectKey, assetID, use string) ([]byte, error) {
	asset, err := s.Get(ctx, projectKey, assetID)
	if err != nil {
		return nil, err
	}
	if asset.Status != "active" {
		return nil, fmt.Errorf("%w: asset %s is %s", ErrNotFound, assetID, asset.Status)
	}
	switch use {
	case "production":
		if !asset.Rights.AllowsProduction(s.now().UTC()) {
			return nil, fmt.Errorf("%w: asset %s rights status %q", ErrRightsBlocked, assetID, asset.Rights.Status)
		}
	case "preview":
		if asset.Rights.Status == RightsRejected {
			return nil, fmt.Errorf("%w: asset %s rights rejected", ErrRightsBlocked, assetID)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported use %q", ErrInvalid, use)
	}
	return s.blobs.Get(ctx, asset.StorageKey)
}

// AddReference 记录素材被内容引用（同一引用重复登记幂等）。
func (s *AssetService) AddReference(ctx context.Context, projectKey, assetID, reference string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(reference) == "" {
		return fmt.Errorf("%w: reference is required", ErrInvalid)
	}
	if s.store != nil {
		if _, err := s.store.GetAsset(ctx, projectKey, assetID); err != nil {
			return err
		}
		return s.store.AddAssetReference(ctx, assetID, reference)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.assets[projectKey][assetID]; !ok {
		return fmt.Errorf("%w: asset %s/%s", ErrNotFound, projectKey, assetID)
	}
	if s.references[assetID] == nil {
		s.references[assetID] = make(map[string]int)
	}
	s.references[assetID][reference] = 1
	return nil
}

// RemoveReference 移除素材引用。
func (s *AssetService) RemoveReference(projectKey, assetID, reference string) {
	_ = projectKey
	if s.store != nil {
		_ = s.store.RemoveAssetReference(context.Background(), assetID, reference)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if refs := s.references[assetID]; refs != nil {
		delete(refs, reference)
	}
}

// References 返回当前引用（排序）。
func (s *AssetService) References(assetID string) []string {
	if s.store != nil {
		refs, err := s.store.ListAssetReferences(context.Background(), assetID)
		if err != nil {
			return []string{}
		}
		return refs
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.references[assetID]))
	for reference, count := range s.references[assetID] {
		if count > 0 {
			out = append(out, reference)
		}
	}
	sortStrings(out)
	return out
}

// Delete 按显式策略软删除素材：仍有引用时默认拒绝，审计记录与 Blob 保留。
func (s *AssetService) Delete(ctx context.Context, projectKey, assetID, actor string, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.store != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		asset, err := s.store.GetAsset(ctx, projectKey, assetID)
		if err != nil {
			return err
		}
		refs, err := s.store.ListAssetReferences(ctx, assetID)
		if err != nil {
			return err
		}
		if len(refs) > 0 && !force {
			return fmt.Errorf("%w: asset %s is still referenced", ErrInvalid, assetID)
		}
		now := s.now().UTC()
		asset.Status = "deleted"
		asset.UpdatedAt = now
		if err := s.store.SaveAsset(ctx, asset); err != nil {
			return err
		}
		return s.store.AppendAssetAudit(ctx, AssetAuditEvent{AssetID: assetID, Actor: actor, Action: "delete", Detail: fmt.Sprintf("force=%t", force), At: now})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	asset, ok := s.assets[projectKey][assetID]
	if !ok {
		return fmt.Errorf("%w: asset %s/%s", ErrNotFound, projectKey, assetID)
	}
	if len(s.references[assetID]) > 0 && !force {
		return fmt.Errorf("%w: asset %s is still referenced", ErrInvalid, assetID)
	}
	asset.Status = "deleted"
	asset.UpdatedAt = s.now().UTC()
	s.appendAudit(assetID, actor, "delete", fmt.Sprintf("force=%t", force))
	return nil
}

// AuditEvents 返回某素材的只追加审计事件。
func (s *AssetService) AuditEvents(assetID string) []AssetAuditEvent {
	if s.store != nil {
		events, err := s.store.ListAssetAudit(context.Background(), assetID)
		if err != nil {
			return []AssetAuditEvent{}
		}
		return events
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]AssetAuditEvent, 0)
	for _, event := range s.audit {
		if event.AssetID == assetID {
			out = append(out, event)
		}
	}
	return out
}

// CreateRendition 生成经批准的 Rendition，并记录处理元数据与来源。
func (s *AssetService) CreateRendition(ctx context.Context, projectKey, assetID, kind string) (Rendition, error) {
	asset, err := s.Get(ctx, projectKey, assetID)
	if err != nil {
		return Rendition{}, err
	}
	policy, ok := s.renditionPolicies[kind]
	if !ok {
		return Rendition{}, fmt.Errorf("%w: rendition kind %q is not approved", ErrInvalid, kind)
	}
	if !strings.HasPrefix(asset.MediaType, "image/") {
		return Rendition{}, fmt.Errorf("%w: rendition requires image asset", ErrInvalid)
	}
	data, err := s.ReadAuthorized(ctx, projectKey, assetID, "preview")
	if err != nil {
		return Rendition{}, err
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Rendition{}, fmt.Errorf("%w: decode image: %v", ErrInvalid, err)
	}
	bounds := source.Bounds()
	width, height := fitWithin(bounds.Dx(), bounds.Dy(), policy.MaxWidth, policy.MaxHeight)
	scaled := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			scaled.Set(x, y, source.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height))
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, scaled); err != nil {
		return Rendition{}, fmt.Errorf("%w: encode rendition: %v", ErrInvalid, err)
	}
	rendered := buffer.Bytes()
	sum := sha256.Sum256(rendered)
	rendition := Rendition{
		ID: fmt.Sprintf("rnd_%s_%s", kind, hex.EncodeToString(sum[:6])), AssetID: assetID, Kind: kind,
		MediaType: "image/png", Width: width, Height: height, Size: int64(len(rendered)),
		SHA256: hex.EncodeToString(sum[:]), Transform: policy.Transform + " from " + asset.SHA256,
		CreatedAt: s.now().UTC(),
	}
	if _, err := s.blobs.Put(ctx, "renditions/"+projectKey+"/"+assetID+"/"+kind, rendered); err != nil {
		return Rendition{}, err
	}
	if s.store != nil {
		if err := s.store.SaveRendition(ctx, rendition); err != nil {
			return Rendition{}, err
		}
		return rendition, nil
	}
	s.mu.Lock()
	s.renditions[assetID] = append(s.renditions[assetID], rendition)
	s.mu.Unlock()
	return rendition, nil
}

// ListRenditions 返回素材的全部 Rendition。
func (s *AssetService) ListRenditions(assetID string) []Rendition {
	if s.store != nil {
		renditions, err := s.store.ListRenditions(context.Background(), assetID)
		if err != nil {
			return []Rendition{}
		}
		return renditions
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Rendition(nil), s.renditions[assetID]...)
}

func fitWithin(width, height, maxWidth, maxHeight int) (int, int) {
	if width <= 0 || height <= 0 {
		return 1, 1
	}
	scale := 1.0
	if maxWidth > 0 && width > maxWidth {
		scale = float64(maxWidth) / float64(width)
	}
	if maxHeight > 0 && height*int(scale) > maxHeight {
		scale = float64(maxHeight) / float64(height)
	}
	outWidth := int(float64(width) * scale)
	outHeight := int(float64(height) * scale)
	if outWidth < 1 {
		outWidth = 1
	}
	if outHeight < 1 {
		outHeight = 1
	}
	return outWidth, outHeight
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j-1] > values[j]; j-- {
			values[j-1], values[j] = values[j], values[j-1]
		}
	}
}
