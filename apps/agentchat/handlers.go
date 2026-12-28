package agentchat

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/iotames/easyadmin/infra/apperror"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/sitecreator/internal/agentchatstore"
)

func (m *Module) handleStatus(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteOK(w, r, m.service.Status(r.Context()))
}

func (m *Module) handleListSessions(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if raw := strings.TrimSpace(httpapi.Query(r, "limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	sessions, err := m.service.ListSessions(r.Context(), httpapi.Query(r, "project"), limit)
	if err != nil {
		m.writeChatError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, map[string]any{"items": sessions})
}

type createSessionRequest struct {
	ProjectKey string `json:"project_key"`
	Title      string `json:"title"`
}

func (m *Module) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var request createSessionRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	principal := principalFromContext(r.Context())
	actor := ""
	if principal != nil {
		actor = principal.User.Username
	}
	session, err := m.service.CreateSession(r.Context(), request.ProjectKey, request.Title, actor)
	if err != nil {
		m.writeChatError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agentchat.session.create", "chat_session", session.ID, "创建智能助手会话", map[string]any{"project_key": session.ProjectKey})
	httpapi.WriteOK(w, r, map[string]any{"item": session})
}

func (m *Module) handleGetSession(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(httpapi.Query(r, "id"))
	if id == "" {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"id": {"会话 id 不能为空"}}))
		return
	}
	detail, err := m.service.SessionDetail(r.Context(), id)
	if err != nil {
		m.writeChatError(w, r, err)
		return
	}
	httpapi.WriteOK(w, r, detail)
}

type sendMessageRequest struct {
	SessionID string         `json:"session_id"`
	Text      string         `json:"text"`
	Context   map[string]any `json:"context"`
}

func (m *Module) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	var request sendMessageRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	principal := principalFromContext(r.Context())
	actor := ""
	if principal != nil {
		actor = principal.User.Username
	}
	result, err := m.service.SendMessage(r.Context(), request.SessionID, request.Text, sanitizeContext(request.Context), actor)
	if err != nil {
		m.writeChatError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agentchat.message", "chat_session", request.SessionID, "发送智能助手消息", map[string]any{"chars": len([]rune(strings.TrimSpace(request.Text)))})
	httpapi.WriteOK(w, r, result)
}

type runIDRequest struct {
	RunID string `json:"run_id"`
}

func (m *Module) handleCancel(w http.ResponseWriter, r *http.Request) {
	var request runIDRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	if strings.TrimSpace(request.RunID) == "" {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"run_id": {"运行 id 不能为空"}}))
		return
	}
	if err := m.service.Cancel(r.Context(), request.RunID); err != nil {
		m.writeChatError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agentchat.cancel", "chat_run", request.RunID, "取消智能助手运行", nil)
	httpapi.WriteOK(w, r, map[string]any{"cancelled": true})
}

func (m *Module) handleRollback(w http.ResponseWriter, r *http.Request) {
	var request runIDRequest
	if err := httpapi.DecodeJSON(r, &request); err != nil {
		httpapi.WriteAppError(w, r, err)
		return
	}
	if strings.TrimSpace(request.RunID) == "" {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{"run_id": {"运行 id 不能为空"}}))
		return
	}
	result, err := m.service.Rollback(r.Context(), request.RunID, "agentchat-rollback")
	if err != nil {
		m.writeChatError(w, r, err)
		return
	}
	m.recordAudit(r.Context(), r, "sitecreator.agentchat.rollback", "chat_run", request.RunID, "回滚智能助手改动", nil)
	httpapi.WriteOK(w, r, result)
}

// sanitizeContext 只保留界面上下文中的已知短字符串字段，避免把任意数据写入提示词。
func sanitizeContext(input map[string]any) map[string]any {
	out := make(map[string]any)
	for _, key := range []string{"tab", "route", "locale", "page_title", "selected"} {
		value, ok := input[key]
		if !ok {
			continue
		}
		text := strings.TrimSpace(strings.TrimSpace(toString(value)))
		if text == "" {
			continue
		}
		if len([]rune(text)) > 200 {
			text = string([]rune(text)[:200])
		}
		out[key] = text
	}
	return out
}

func toString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case nil:
		return ""
	default:
		return ""
	}
}

func (m *Module) writeChatError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *ValidationError
	if errors.As(err, &validation) {
		httpapi.WriteAppError(w, r, apperror.Validation(map[string][]string{validation.Field: {validation.Message}}))
		return
	}
	if errors.Is(err, agentchatstore.ErrNotFound) {
		httpapi.WriteAppError(w, r, apperror.NotFound("SITECREATOR_CHAT_NOT_FOUND", "会话或运行记录不存在"))
		return
	}
	if errors.Is(err, ErrRunInProgress) {
		httpapi.WriteAppError(w, r, apperror.Conflict("SITECREATOR_CHAT_RUN_ACTIVE", "已有智能助手任务正在运行，请等待完成或先取消"))
		return
	}
	if errors.Is(err, ErrRollbackUnavailable) {
		httpapi.WriteAppError(w, r, apperror.Conflict("SITECREATOR_CHAT_ROLLBACK_UNAVAILABLE", "本次运行没有可用的回滚快照").WithDetails(map[string]any{"reason": err.Error()}))
		return
	}
	if m.logger != nil {
		m.logger.WithRequestID(httpapi.RequestIDFrom(r)).Error("智能助手请求处理失败", "error", err, "path", r.URL.Path)
	}
	httpapi.WriteAppError(w, r, apperror.Internal("智能助手请求处理失败"))
}
