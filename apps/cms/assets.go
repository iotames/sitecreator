package cms

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/rendering"
)

const (
	maxAssetUploadBytes = 8 << 20
	uploadsSubdir       = "uploads"
)

var regexpAssetFileName = regexp.MustCompile(`^[0-9a-f]{64}\.(png|jpg|webp|gif)$`)

type slotPayload struct {
	rendering.ImageSlot
	CurrentURL string                `json:"current_url"`
	Asset      *cmsstore.AssetRecord `json:"asset"`
}

func assetExtForMime(mime string) (string, bool) {
	switch mime {
	case "image/png":
		return "png", true
	case "image/jpeg":
		return "jpg", true
	case "image/webp":
		return "webp", true
	case "image/gif":
		return "gif", true
	default:
		return "", false
	}
}

func imageDimensions(data []byte, mime string) (int, int) {
	if mime == "image/webp" {
		return 0, 0
	}
	config, _, err := image.DecodeConfig(strings.NewReader(string(data)))
	if err != nil {
		return 0, 0
	}
	return config.Width, config.Height
}

func sanitizeAssetFilename(raw, ext string) string {
	name := strings.TrimSpace(raw)
	name = strings.ReplaceAll(name, "\\", "/")
	if index := strings.LastIndex(name, "/"); index >= 0 {
		name = name[index+1:]
	}
	clean := make([]rune, 0, len(name))
	for _, char := range name {
		if char == '/' || char == '\\' || unicode.IsControl(char) || char == '<' || char == '>' || char == '"' || char == '\'' {
			continue
		}
		clean = append(clean, char)
	}
	name = strings.TrimSpace(string(clean))
	if name == "" {
		return "image." + ext
	}
	if runes := []rune(name); len(runes) > 120 {
		name = string(runes[:120])
	}
	return name
}

func (m *Module) assetPayload(record cmsstore.AssetRecord) map[string]any {
	return map[string]any{
		"id":         record.ID,
		"sha256":     record.SHA256,
		"filename":   record.Filename,
		"mime":       record.Mime,
		"size":       record.Size,
		"width":      record.Width,
		"height":     record.Height,
		"url":        record.URL,
		"created_at": formatTime(record.CreatedAt),
		"created_by": record.CreatedBy,
	}
}

func (m *Module) buildSlotPayloads(ctx context.Context, projectKey string) ([]slotPayload, []cmsstore.AssetRecord, error) {
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return nil, nil, err
	}
	slots, err := rendering.ScanImageSlots(m.siteDirValue())
	if err != nil {
		return nil, nil, err
	}
	assets, err := m.store.ListAssets(ctx, projectKey)
	if err != nil {
		return nil, nil, err
	}
	byURL := make(map[string]cmsstore.AssetRecord, len(assets))
	for _, asset := range assets {
		byURL[asset.URL] = asset
	}
	bindings := site.Document.AssetSlots
	out := make([]slotPayload, 0, len(slots))
	for _, slot := range slots {
		current := strings.TrimSpace(bindings[slot.Key])
		if current == "" && slot.Kind == rendering.SlotKindLogo {
			current = strings.TrimSpace(bindings[rendering.BrandSlotLogo])
		}
		item := slotPayload{ImageSlot: slot, CurrentURL: current}
		if asset, ok := byURL[current]; ok && current != "" {
			copied := asset
			item.Asset = &copied
		}
		out = append(out, item)
	}
	return out, assets, nil
}

// handleListAssetSlots 返回模板扫描与站点绑定合并后的图片槽位清单（含品牌聚合槽位）。
func (m *Module) handleListAssetSlots(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	slots, _, err := m.buildSlotPayloads(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": slots})
}

type setAssetSlotRequest struct {
	SlotKey string `json:"slot_key"`
	AssetID int64  `json:"asset_id"`
}

// handleSetAssetSlot 将槽位绑定到素材（asset_id=0 恢复原图）；绑定写入站点文档并立即对公开站点与预览生效。
func (m *Module) handleSetAssetSlot(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	var request setAssetSlotRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	assetURL := ""
	if request.AssetID > 0 {
		asset, err := m.store.GetAsset(r.Context(), projectKey, request.AssetID)
		if err != nil {
			m.writeCMSAppError(w, r, err)
			return
		}
		assetURL = asset.URL
	}
	principal := principalFromContext(r.Context())
	site, err := m.store.SetAssetSlot(r.Context(), projectKey, request.SlotKey, assetURL, principal.User.Username)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	previewUpdated, previewErr := m.refreshPreviewFiles(r.Context(), projectKey)
	if previewErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("刷新静态预览失败", "error", previewErr)
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.slot.update", "slot", projectKey+":"+request.SlotKey,
		"更新图片槽位", map[string]any{"version": site.Version, "asset_id": request.AssetID})
	slots, _, slotErr := m.buildSlotPayloads(r.Context(), projectKey)
	if slotErr != nil && m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Warn("读取图片槽位清单失败", "error", slotErr)
	}
	httpapi.WriteOK(w, r, map[string]any{
		"item":            m.sitePayload(site),
		"slots":           slots,
		"preview_updated": previewUpdated,
	})
}

// handleListAssets 返回素材库列表及每个素材被槽位引用的次数。
func (m *Module) handleListAssets(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	_, assets, err := m.buildSlotPayloads(r.Context(), projectKey)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	usage := m.assetUsage(r.Context(), projectKey)
	query := parseAssetQuery(r)
	items := make([]map[string]any, 0, len(assets))
	for _, asset := range assets {
		payload := m.assetPayload(asset)
		slots := usage[asset.URL]
		payload["slot_count"] = len(slots)
		payload["slots"] = slots
		if assetMatchesQuery(payload, query) {
			items = append(items, payload)
		}
	}
	sortAssetItems(items, query.Sort)
	total := len(items)
	if query.PageSize > 0 {
		start := (query.Page - 1) * query.PageSize
		if start > total {
			start = total
		}
		end := start + query.PageSize
		if end > total {
			end = total
		}
		items = items[start:end]
	}
	httpapi.WriteOK(w, r, map[string]any{"items": items, "total": total, "page": query.Page, "page_size": query.PageSize})
}

func (m *Module) assetUsage(ctx context.Context, projectKey string) map[string][]string {
	usage := map[string][]string{}
	site, err := m.store.GetSite(ctx, projectKey)
	if err != nil {
		return usage
	}
	for slotKey, url := range site.Document.AssetSlots {
		if url == "" {
			continue
		}
		usage[url] = append(usage[url], slotKey)
	}
	return usage
}

// handleUploadAsset 接收 multipart 图片上传：限 8 MB，仅允许 PNG/JPEG/WebP/GIF，内容寻址去重后写入 static/uploads。
func (m *Module) handleUploadAsset(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	if _, err := m.store.GetSite(r.Context(), projectKey); err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAssetUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(maxAssetUploadBytes); err != nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"file": {"上传内容过大或格式不正确，图片不能超过 8 MB"}}))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"file": {"请选择要上传的图片文件"}}))
		return
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxAssetUploadBytes+1))
	if err != nil {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"file": {"读取上传文件失败"}}))
		return
	}
	if len(data) == 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"file": {"上传文件为空"}}))
		return
	}
	if len(data) > maxAssetUploadBytes {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"file": {"图片不能超过 8 MB"}}))
		return
	}
	mime := http.DetectContentType(data)
	ext, ok := assetExtForMime(mime)
	if !ok {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"file": {"仅支持 PNG、JPEG、WebP 或 GIF 图片"}}))
		return
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	name := sha + "." + ext
	uploadsDir := filepath.Join(m.siteDirValue(), "static", uploadsSubdir)
	if err := os.MkdirAll(uploadsDir, 0o755); err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	target := filepath.Join(uploadsDir, name)
	if _, statErr := os.Stat(target); statErr != nil {
		if err := writeAssetFile(uploadsDir, name, data); err != nil {
			m.writeCMSAppError(w, r, err)
			return
		}
	}
	width, height := imageDimensions(data, mime)
	principal := principalFromContext(r.Context())
	record, created, err := m.store.CreateAsset(r.Context(), cmsstore.AssetRecord{
		ProjectKey: projectKey,
		SHA256:     sha,
		Filename:   sanitizeAssetFilename(header.Filename, ext),
		Mime:       mime,
		Size:       int64(len(data)),
		Width:      width,
		Height:     height,
		URL:        "/static/" + uploadsSubdir + "/" + name,
		CreatedBy:  principal.User.Username,
	})
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.asset.upload", "asset", projectKey+":"+strconv.FormatInt(record.ID, 10),
		"上传站点素材", map[string]any{"sha256": record.SHA256, "size": record.Size, "mime": record.Mime, "deduped": !created})
	httpapi.WriteOK(w, r, map[string]any{"item": m.assetPayload(record), "created": created})
}

func writeAssetFile(dir, name string, data []byte) error {
	temp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempName)
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	if err := os.Rename(tempName, filepath.Join(dir, name)); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	return nil
}

// handleDeleteAsset 删除未被任何槽位引用的素材，并清理磁盘文件。
func (m *Module) handleDeleteAsset(w http.ResponseWriter, r *http.Request) {
	projectKey := m.projectFromQuery(r)
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"id": {"素材 ID 不合法"}}))
		return
	}
	asset, err := m.store.GetAsset(r.Context(), projectKey, id)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	usage := m.assetUsage(r.Context(), projectKey)
	if slots := usage[asset.URL]; len(slots) > 0 {
		httpapi.WriteAppError(w, r, apperror.Conflict("SITECREATOR_CMS_ASSET_IN_USE", "素材正在被页面槽位引用，请先恢复原图或替换槽位后再删除").
			WithDetails(map[string]any{"slots": slots}))
		return
	}
	principal := principalFromContext(r.Context())
	deleted, err := m.store.DeleteAsset(r.Context(), projectKey, id)
	if err != nil {
		m.writeCMSAppError(w, r, err)
		return
	}
	fileName := filepath.Base(deleted.URL)
	if regexpAssetFileName.MatchString(fileName) {
		_ = os.Remove(filepath.Join(m.siteDirValue(), "static", uploadsSubdir, fileName))
	}
	m.recordAudit(r.Context(), r, "sitecreator.cms.asset.delete", "asset", projectKey+":"+strconv.FormatInt(id, 10),
		"删除站点素材", map[string]any{"sha256": deleted.SHA256, "actor": principal.User.Username})
	httpapi.WriteOK(w, r, map[string]any{"deleted": m.assetPayload(deleted)})
}

// handleLegacyVisualRedirect 把旧的可视化装修入口永久引导到单一工作台的页面装修域。
func (m *Module) handleLegacyVisualRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/sitecreator/cms?tab=pages&view=visual", http.StatusFound)
}
