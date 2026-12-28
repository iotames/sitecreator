// Package agentchat 提供管理后台智能助手（Codex 对话）的 HTTP API 与运行编排。
package agentchat

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/iotames/easyadmin/apps/system"
	"github.com/iotames/easyadmin/infra/audit"
	"github.com/iotames/easyadmin/infra/auth"
	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/easyadmin/infra/httpapi"
	"github.com/iotames/easyadmin/infra/logx"
	"github.com/iotames/easyadmin/kernel/module"
	"github.com/iotames/sitecreator/internal/agentchatstore"
)

const (
	// 复用 CMS 的读写权限，不新增权限点，管理员已拥有该能力。
	permissionRead  = "sitecreator.cms.read"
	permissionWrite = "sitecreator.cms.write"
)

// Module 持有智能助手服务、鉴权依赖与审计记录器。
type Module struct {
	db      *db.DB
	logger  *logx.Logger
	store   *agentchatstore.Store
	service *Service
	auth    *system.System
	audit   audit.Recorder
}

// New 使用 EasyAdmin 托管数据库与日志构造智能助手模块。
func New(database *db.DB, logger *logx.Logger, opts Options) (*Module, error) {
	store, err := agentchatstore.New(database)
	if err != nil {
		return nil, err
	}
	service, err := NewService(database, store, opts)
	if err != nil {
		return nil, err
	}
	return &Module{
		db:      database,
		logger:  logger,
		store:   store,
		service: service,
		auth:    system.NewSystem(database, httpapi.NewCatalog(), nil),
		audit:   audit.NewSQLRecorder(database),
	}, nil
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		ID:          "sitecreator.agentchat",
		Version:     "0.1.0",
		Description: "SiteCreator 管理后台 Codex 智能助手（自然语言修改站点装修与内容）",
	}
}

func (m *Module) Declare(module.ConfigRegistrar) error { return nil }

func (m *Module) Register(reg module.Registrar) error {
	routes := []struct {
		pattern string
		perm    string
		handler http.Handler
	}{
		{"GET /api/sitecreator/agent-chat/status", permissionRead, http.HandlerFunc(m.handleStatus)},
		{"GET /api/sitecreator/agent-chat/sessions", permissionRead, http.HandlerFunc(m.handleListSessions)},
		{"POST /api/sitecreator/agent-chat/session", permissionWrite, http.HandlerFunc(m.handleCreateSession)},
		{"GET /api/sitecreator/agent-chat/session", permissionRead, http.HandlerFunc(m.handleGetSession)},
		{"POST /api/sitecreator/agent-chat/message", permissionWrite, http.HandlerFunc(m.handleSendMessage)},
		{"POST /api/sitecreator/agent-chat/cancel", permissionWrite, http.HandlerFunc(m.handleCancel)},
		{"POST /api/sitecreator/agent-chat/rollback", permissionWrite, http.HandlerFunc(m.handleRollback)},
	}
	for _, route := range routes {
		if err := reg.Handle(route.pattern, m.protected(route.perm, route.handler)); err != nil {
			return err
		}
	}
	return nil
}

// Start 在服务启动时把上次残留的 running 运行标记为失败，避免界面永久等待。
func (m *Module) Start(ctx context.Context) error {
	if m == nil || m.store == nil {
		return nil
	}
	if _, err := m.store.FailInterruptedRuns(ctx, "服务重启，运行已中断"); err != nil && m.logger != nil {
		m.logger.Warn("恢复中断的智能助手运行失败", "error", err)
	}
	return nil
}

func (m *Module) Stop(context.Context) error { return nil }

type principalContextKey struct{}

func principalFromContext(ctx context.Context) *system.Principal {
	principal, _ := ctx.Value(principalContextKey{}).(*system.Principal)
	return principal
}

func unsafeMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

// protected 复用 EasyAdmin 持久化会话与权限；写操作额外验证同源请求标记，阻止跨站表单提交。
func (m *Module) protected(permission string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawCookie := ""
		if cookie, err := r.Cookie(auth.CookieName); err == nil {
			rawCookie = cookie.Value
		}
		principal, err := m.auth.Authenticate(r.Context(), rawCookie)
		if err != nil {
			httpapi.WriteAppError(w, r, err)
			return
		}
		if unsafeMethod(r.Method) {
			if strings.TrimSpace(r.Header.Get("X-Requested-With")) != "fetch" || !sameOrigin(r) {
				httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_CSRF_INVALID", "请求来源校验失败，请刷新页面后重试")
				return
			}
		}
		if !auth.Has(principal.Perms, permission) {
			httpapi.WriteError(w, r, http.StatusForbidden, "AUTH_FORBIDDEN", "没有权限执行该操作")
			return
		}
		ctx := context.WithValue(r.Context(), principalContextKey{}, principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func sameOrigin(r *http.Request) bool {
	raw := strings.TrimSpace(r.Header.Get("Origin"))
	if raw == "" {
		raw = strings.TrimSpace(r.Header.Get("Referer"))
	}
	if raw == "" {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return strings.EqualFold(parsed.Scheme, scheme) && strings.EqualFold(parsed.Host, r.Host)
}

func (m *Module) recordAudit(ctx context.Context, r *http.Request, action, targetType, targetID, summary string, detail map[string]any) {
	principal := principalFromContext(r.Context())
	if principal == nil || m.audit == nil {
		return
	}
	event := audit.Event{
		ActorID:    &principal.User.ID,
		ActorName:  principal.User.Username,
		Action:     action,
		Outcome:    audit.OutcomeSuccess,
		TargetType: targetType,
		TargetID:   targetID,
		Summary:    summary,
		IP:         requestIP(r),
		UserAgent:  r.UserAgent(),
		RequestID:  httpapi.RequestIDFrom(r),
	}
	if len(detail) > 0 {
		if encoded, err := json.Marshal(detail); err == nil {
			event.DetailJSON = string(encoded)
		}
	}
	if err := m.audit.Record(ctx, event); err != nil && m.logger != nil {
		m.logger.Warn("写入智能助手审计记录失败", "error", err, "action", action)
	}
}

func requestIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
