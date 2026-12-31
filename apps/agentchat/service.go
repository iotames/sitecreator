package agentchat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/iotames/easyadmin/infra/db"
	"github.com/iotames/sitecreator/internal/agentchatstore"
	"github.com/iotames/sitecreator/internal/cmsstore"
	"github.com/iotames/sitecreator/lib/codexcli"
	"github.com/iotames/sitecreator/lib/rendering"
)

// ErrRunInProgress 表示已有 Codex 任务在运行；同一时间只允许一个任务写站点文件。
var ErrRunInProgress = errors.New("agentchat: 已有任务正在运行，请等待完成或先取消")

// ErrRollbackUnavailable 表示该次运行没有可用的快照，不能回滚。
var ErrRollbackUnavailable = errors.New("agentchat: 本次运行不支持回滚")

const (
	defaultTimeout       = 10 * time.Minute
	defaultMaxMessageLen = 8000
	agentChatDirName     = "agent-chat"
)

// Runner 是 Codex 执行的窄接口，便于用 fake 替换测试。
type Runner interface {
	Run(ctx context.Context, req codexcli.Request) (codexcli.Result, error)
}

// Options 是智能助手服务的显式依赖。
type Options struct {
	DataDir    string
	SiteDir    func() string
	PreviewDir func() string
	ProjectKey func() string
	CMS        *cmsstore.Store
	BinaryPath string
	Timeout    time.Duration
	Probe      func(context.Context) codexcli.Availability
	Runner     Runner
}

type activeRun struct {
	cancel    context.CancelFunc
	sessionID string
}

// Service 编排对话消息、Codex 运行、文件快照/回滚与 CMS 快照/回滚。
type Service struct {
	store *agentchatstore.Store
	cms   *cmsstore.Store
	opts  Options
	slot  chan struct{}

	mu     sync.Mutex
	active map[string]*activeRun
}

// NewService 构造服务；未注入 Runner/Probe 时使用真实 codexcli。
func NewService(database *db.DB, store *agentchatstore.Store, opts Options) (*Service, error) {
	if database == nil || store == nil {
		return nil, errors.New("agentchat: database 与 store 不能为空")
	}
	cms := opts.CMS
	if cms == nil {
		var err error
		cms, err = cmsstore.New(database)
		if err != nil {
			return nil, fmt.Errorf("agentchat: 初始化 CMS 存储: %w", err)
		}
	}
	if strings.TrimSpace(opts.DataDir) == "" {
		opts.DataDir = "data"
	}
	if abs, err := filepath.Abs(opts.DataDir); err == nil {
		opts.DataDir = abs
	}
	if opts.SiteDir == nil {
		opts.SiteDir = func() string { return filepath.Join(opts.DataDir, "sites", "jianyetextiles") }
	}
	if opts.PreviewDir == nil {
		opts.PreviewDir = func() string { return filepath.Join(opts.SiteDir(), "dist") }
	}
	if opts.ProjectKey == nil {
		opts.ProjectKey = func() string { return "jianyetextiles" }
	}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTimeout
	}
	if opts.Runner == nil {
		opts.Runner = &codexcli.Runner{}
	}
	if opts.Probe == nil {
		opts.Probe = codexcli.Probe
	}
	if strings.TrimSpace(opts.BinaryPath) == "" {
		if exe, err := os.Executable(); err == nil {
			opts.BinaryPath = exe
		}
	}
	return &Service{
		store:  store,
		cms:    cms,
		opts:   opts,
		slot:   make(chan struct{}, 1),
		active: make(map[string]*activeRun),
	}, nil
}

// Status 返回 Codex 可用性、版本与并发占用状态。
func (s *Service) Status(ctx context.Context) map[string]any {
	availability := s.opts.Probe(ctx)
	s.mu.Lock()
	busy := len(s.active) > 0
	s.mu.Unlock()
	return map[string]any{
		"available":  availability.Available,
		"version":    availability.Version,
		"executable": availability.Executable,
		"reason":     availability.Reason,
		"busy":       busy,
		"site_dir":   s.opts.SiteDir(),
		"data_dir":   s.opts.DataDir,
		"project":    s.opts.ProjectKey(),
	}
}

// CreateSession 创建一个对话会话。
func (s *Service) CreateSession(ctx context.Context, projectKey, title, actor string) (agentchatstore.Session, error) {
	if strings.TrimSpace(projectKey) == "" {
		projectKey = s.opts.ProjectKey()
	}
	return s.store.CreateSession(ctx, agentchatstore.Session{ProjectKey: projectKey, Title: title, CreatedBy: actor})
}

// ListSessions 列出最近会话。
func (s *Service) ListSessions(ctx context.Context, projectKey string, limit int) ([]agentchatstore.Session, error) {
	if strings.TrimSpace(projectKey) == "" {
		projectKey = s.opts.ProjectKey()
	}
	return s.store.ListSessions(ctx, projectKey, limit)
}

// SessionDetail 返回会话、消息与最近运行（含事件与变更清单）。
func (s *Service) SessionDetail(ctx context.Context, id string) (map[string]any, error) {
	session, err := s.store.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}
	messages, err := s.store.ListMessages(ctx, id)
	if err != nil {
		return nil, err
	}
	runs, err := s.store.ListRuns(ctx, id, 20)
	if err != nil {
		return nil, err
	}
	for i := range runs {
		if runs[i].SnapshotDir == "" || !runs[i].RollbackReady {
			continue
		}
		snapshotFile := filepath.Join(s.opts.DataDir, filepath.FromSlash(runs[i].SnapshotDir), "cms.json")
		if info, statErr := os.Stat(snapshotFile); statErr == nil && !info.IsDir() {
			runs[i].CMSRollbackReady = true
		}
	}
	return map[string]any{"session": session, "messages": messages, "runs": runs}, nil
}

// SendMessage 保存用户消息、创建运行记录并在后台执行 Codex。
func (s *Service) SendMessage(ctx context.Context, sessionID, text string, contextMap map[string]any, actor string) (map[string]any, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, &ValidationError{Field: "text", Message: "请输入要修改的内容"}
	}
	if len([]rune(text)) > defaultMaxMessageLen {
		return nil, &ValidationError{Field: "text", Message: "输入内容过长，请控制在 8000 字以内"}
	}
	session, err := s.store.GetSession(ctx, strings.TrimSpace(sessionID))
	if err != nil {
		return nil, err
	}
	select {
	case s.slot <- struct{}{}:
	default:
		return nil, ErrRunInProgress
	}
	release := true
	defer func() {
		if release {
			<-s.slot
		}
	}()

	s.mu.Lock()
	for _, active := range s.active {
		if active.sessionID == session.ID {
			s.mu.Unlock()
			return nil, ErrRunInProgress
		}
	}
	s.mu.Unlock()

	message, err := s.store.AppendMessage(ctx, agentchatstore.Message{
		SessionID: session.ID, Role: agentchatstore.RoleUser, Content: text,
	})
	if err != nil {
		return nil, err
	}
	contextJSON, err := json.Marshal(contextMap)
	if err != nil {
		contextJSON = []byte("{}")
	}
	run, err := s.store.CreateRun(ctx, agentchatstore.Run{
		SessionID:     session.ID,
		Prompt:        text,
		Context:       contextJSON,
		CreatedBy:     actor,
		RollbackReady: true,
	})
	if err != nil {
		return nil, err
	}
	if session.Title == "" || session.Title == "新的对话" {
		_ = s.store.UpdateSessionTitle(ctx, session.ID, truncateRunes(text, 30))
	}
	release = false
	go s.execute(run.ID, session.ID, text, contextMap)
	return map[string]any{"message": message, "run": run}, nil
}

// Cancel 取消进行中的运行（幂等：已结束的运行返回 nil）。
func (s *Service) Cancel(ctx context.Context, runID string) error {
	run, err := s.store.GetRun(ctx, strings.TrimSpace(runID))
	if err != nil {
		return err
	}
	if run.Status != agentchatstore.RunRunning {
		return nil
	}
	s.mu.Lock()
	active, ok := s.active[run.ID]
	s.mu.Unlock()
	if !ok {
		return nil
	}
	active.cancel()
	return nil
}

// Rollback 恢复某次运行前的站点文件与 CMS 内容快照。
func (s *Service) Rollback(ctx context.Context, runID, actor string) (map[string]any, error) {
	run, err := s.store.GetRun(ctx, strings.TrimSpace(runID))
	if err != nil {
		return nil, err
	}
	if run.Status == agentchatstore.RunRunning {
		return nil, ErrRunInProgress
	}
	if !run.RollbackReady {
		reason := run.RollbackReason
		if reason == "" {
			reason = "没有可用的快照"
		}
		return nil, fmt.Errorf("%w：%s", ErrRollbackUnavailable, reason)
	}
	session, err := s.store.GetSession(ctx, run.SessionID)
	if err != nil {
		return nil, err
	}
	siteDir := s.opts.SiteDir()
	dataDir := s.opts.DataDir
	snapRoot := filepath.Join(dataDir, filepath.FromSlash(run.SnapshotDir))
	restoredFiles, err := restoreChanges(siteDir, filepath.Join(snapRoot, "before"), run.Changes)
	if err != nil {
		return nil, err
	}
	cmsRestored := false
	warnings := make([]string, 0)
	cmsSnapshot := filepath.Join(snapRoot, "cms.json")
	if _, statErr := os.Stat(cmsSnapshot); statErr == nil {
		projectKey := session.ProjectKey
		if strings.TrimSpace(projectKey) == "" {
			projectKey = s.opts.ProjectKey()
		}
		restored, restoreWarnings, err := s.restoreCMS(ctx, cmsSnapshot, projectKey, siteDir, "agentchat-rollback")
		if err != nil {
			return nil, fmt.Errorf("agentchat: 恢复 CMS 快照失败: %w", err)
		}
		cmsRestored = restored
		warnings = append(warnings, restoreWarnings...)
	}
	summary := fmt.Sprintf("已回滚运行 %s 的改动：恢复 %d 个文件", shortID(run.ID), restoredFiles)
	if cmsRestored {
		summary += "，并恢复 CMS 内容快照"
	}
	summary += "。"
	if _, err := s.store.AppendMessage(ctx, agentchatstore.Message{
		SessionID: run.SessionID, Role: agentchatstore.RoleAssistant, Content: summary, RunID: run.ID,
	}); err != nil {
		return nil, err
	}
	return map[string]any{"files_restored": restoredFiles, "cms_restored": cmsRestored, "warnings": warnings, "message": summary}, nil
}

// execute 在后台执行一次运行：快照 → Codex → 文件差异/备份 → 落库终态与助手消息。
func (s *Service) execute(runID, sessionID, userText string, contextMap map[string]any) {
	defer func() { <-s.slot }()
	baseCtx := context.Background()
	ctx, cancel := context.WithCancel(baseCtx)
	s.mu.Lock()
	s.active[runID] = &activeRun{cancel: cancel, sessionID: sessionID}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.active, runID)
		s.mu.Unlock()
		cancel()
	}()

	run, err := s.store.GetRun(baseCtx, runID)
	if err != nil {
		return
	}
	siteDir := s.opts.SiteDir()
	dataDir := s.opts.DataDir
	session, _ := s.store.GetSession(baseCtx, sessionID)
	projectKey := strings.TrimSpace(session.ProjectKey)
	if projectKey == "" {
		projectKey = s.opts.ProjectKey()
	}
	snapRel := filepath.ToSlash(filepath.Join(agentChatDirName, "snapshots", runID))
	snapRoot := filepath.Join(dataDir, filepath.FromSlash(snapRel))
	_ = os.MkdirAll(snapRoot, 0o755)

	before, manifestErr := takeManifest(siteDir)
	rollbackReady := manifestErr == nil
	rollbackReason := ""
	if manifestErr != nil {
		rollbackReason = "运行前无法读取站点目录：" + manifestErr.Error()
	}
	beforeDir := filepath.Join(snapRoot, "before")
	if rollbackReady {
		if err := backupBefore(siteDir, beforeDir); err != nil {
			rollbackReady = false
			rollbackReason = "运行前文件备份失败：" + err.Error()
		}
	}
	if rollbackReady {
		if err := s.snapshotCMS(baseCtx, projectKey, snapRoot); err != nil {
			// CMS 快照失败不阻止文件回滚；回滚时会跳过 CMS 恢复并在响应中说明。
			rollbackReason = "CMS 快照不可用，回滚时仅恢复文件：" + err.Error()
		}
	}

	events := make([]agentchatstore.RunEvent, 0, 16)
	threadID := ""
	appendEvent := func(event agentchatstore.RunEvent) {
		if len(events) >= 500 {
			return
		}
		events = append(events, event)
		_ = s.store.UpdateRunProgress(baseCtx, runID, threadID, events)
	}

	prompt := buildPrompt(PromptInput{
		SiteKey: projectKey, SiteDir: siteDir, DataDir: dataDir,
		BinaryPath: s.opts.BinaryPath, UserText: userText, Context: contextMap,
	})
	result, runErr := s.opts.Runner.Run(ctx, codexcli.Request{
		WorkDir: dataDir,
		Prompt:  prompt,
		Timeout: s.opts.Timeout,
		OnEvent: func(ev codexcli.Event) {
			if ev.Type == "thread.started" && ev.ThreadID != "" {
				threadID = ev.ThreadID
			}
			if mapped, ok := mapCodexEvent(ev); ok {
				appendEvent(mapped)
			}
		},
	})

	changes := make([]agentchatstore.FileChange, 0)
	if manifestErr == nil {
		after, afterErr := takeManifest(siteDir)
		if afterErr == nil {
			changes = diffManifests(before, after)
			if len(changes) > 0 && rollbackReady {
				ready, reason := attachBackups(beforeDir, changes)
				if !ready {
					rollbackReady = false
					rollbackReason = reason
				}
			}
		} else {
			rollbackReady = false
			rollbackReason = "运行后无法读取站点目录：" + afterErr.Error()
		}
	}

	status := agentchatstore.RunSucceeded
	errorText := ""
	if runErr != nil {
		switch {
		case errors.Is(runErr, context.Canceled):
			status = agentchatstore.RunCancelled
			errorText = "运行已取消"
		case errors.Is(runErr, context.DeadlineExceeded):
			status = agentchatstore.RunFailed
			errorText = fmt.Sprintf("运行超时（%s）", s.opts.Timeout)
		default:
			status = agentchatstore.RunFailed
			errorText = runErr.Error()
		}
		if strings.TrimSpace(result.Stderr) != "" && errorText == "" {
			errorText = strings.TrimSpace(result.Stderr)
		}
	}
	reply := strings.TrimSpace(result.FinalMessage)
	if reply == "" {
		switch status {
		case agentchatstore.RunSucceeded:
			reply = "已完成（未返回文本回复）"
		case agentchatstore.RunCancelled:
			reply = "运行已取消。"
		default:
			reply = "运行失败：" + errorText
		}
	}

	run.Status = status
	run.ThreadID = threadID
	run.Events = events
	run.Changes = changes
	run.Reply = reply
	run.Error = errorText
	run.SnapshotDir = snapRel
	run.RollbackReady = rollbackReady
	run.RollbackReason = rollbackReason
	run.FinishedAt = time.Now().UTC()
	// 先落助手回复再标记终态：轮询方看到 running 结束时，消息列表已经完整。
	_, _ = s.store.AppendMessage(baseCtx, agentchatstore.Message{
		SessionID: sessionID, Role: agentchatstore.RoleAssistant, Content: reply, RunID: runID,
	})
	_ = s.store.FinishRun(baseCtx, run)
}

// snapshotCMS 把当前项目的 CMS 内容导出到本次运行的快照目录。
func (s *Service) snapshotCMS(ctx context.Context, projectKey, snapRoot string) error {
	snapshot, err := s.cms.ExportSnapshot(ctx, projectKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(snapRoot, 0o755); err != nil {
		return err
	}
	file, err := os.Create(filepath.Join(snapRoot, "cms.json"))
	if err != nil {
		return err
	}
	if err := cmsstore.EncodeSnapshot(file, snapshot); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// restoreCMS 用运行前的 CMS 快照覆盖数据库，并尽力同步站点内容文件与 dist 预览。
// 数据库恢复成功即视为成功；内容文件/预览同步失败作为 warning 返回，不掩盖已恢复的事实。
func (s *Service) restoreCMS(ctx context.Context, snapshotFile, projectKey, siteDir, actor string) (bool, []string, error) {
	file, err := os.Open(snapshotFile)
	if err != nil {
		return false, nil, err
	}
	snapshot, err := cmsstore.DecodeSnapshot(file)
	_ = file.Close()
	if err != nil {
		return false, nil, err
	}
	if err := cmsstore.ValidateSnapshot(snapshot); err != nil {
		return false, nil, err
	}
	if snapshot.ProjectKey != projectKey {
		return false, nil, fmt.Errorf("快照项目 %q 与当前会话项目 %q 不一致", snapshot.ProjectKey, projectKey)
	}
	if _, err := s.cms.ImportSnapshot(ctx, snapshot, true, actor); err != nil {
		return false, nil, err
	}
	warnings := make([]string, 0)
	site, err := s.cms.GetSite(ctx, projectKey)
	if err != nil {
		return true, append(warnings, "读取恢复后的站点内容失败："+err.Error()), nil
	}
	pages, err := s.cms.AllPages(ctx, projectKey)
	if err != nil {
		return true, append(warnings, "读取恢复后的页面内容失败："+err.Error()), nil
	}
	if err := rendering.ExportContent(siteDir, site.Document, pages); err != nil {
		return true, append(warnings, "同步站点内容文件失败："+err.Error()), nil
	}
	distDir := strings.TrimSpace(s.previewDir())
	if distDir == "" || distDir == "." || distDir == string(filepath.Separator) {
		return true, append(warnings, "静态预览目录配置无效："+distDir), nil
	}
	distDir = filepath.Clean(distDir)
	_ = os.RemoveAll(distDir)
	if err := rendering.RenderStatic(ctx, siteDir, distDir); err != nil {
		return true, append(warnings, "重建静态预览失败："+err.Error()), nil
	}
	return true, warnings, nil
}

func (s *Service) previewDir() string {
	if s.opts.PreviewDir != nil {
		if dir := strings.TrimSpace(s.opts.PreviewDir()); dir != "" {
			return dir
		}
	}
	return filepath.Join(s.opts.SiteDir(), "dist")
}

// mapCodexEvent 把 codexcli 事件映射为界面时间线条目。
func mapCodexEvent(ev codexcli.Event) (agentchatstore.RunEvent, bool) {
	switch ev.Type {
	case "turn.completed":
		return agentchatstore.RunEvent{Kind: "turn", Text: fmt.Sprintf("模型回合完成（输入 %d / 输出 %d tokens）", ev.InputTokens, ev.OutputTokens)}, true
	case "turn.failed":
		return agentchatstore.RunEvent{Kind: "error", Text: firstNonEmpty(ev.Message, "模型回合失败")}, true
	case "error":
		return agentchatstore.RunEvent{Kind: "error", Text: firstNonEmpty(ev.Message, "Codex 错误")}, true
	case "item.started", "item.completed":
		switch ev.ItemType {
		case "command_execution":
			item := agentchatstore.RunEvent{Kind: "command", Command: ev.Command, Output: ev.Output, Status: "done", ExitCode: ev.ExitCode}
			if ev.Type == "item.started" {
				item.Status = "running"
				item.Output = ""
				item.ExitCode = nil
			}
			return item, true
		case "agent_message":
			if ev.Type == "item.completed" && strings.TrimSpace(ev.Text) != "" {
				return agentchatstore.RunEvent{Kind: "message", Text: ev.Text}, true
			}
		case "file_change":
			return agentchatstore.RunEvent{Kind: "file", Text: firstNonEmpty(ev.Text, ev.Message, "文件变更")}, true
		case "error":
			return agentchatstore.RunEvent{Kind: "error", Text: firstNonEmpty(ev.Message, ev.Text, "Codex 错误")}, true
		case "reasoning":
			if ev.Type == "item.completed" && strings.TrimSpace(ev.Text) != "" {
				return agentchatstore.RunEvent{Kind: "reasoning", Text: truncateRunes(ev.Text, 400)}, true
			}
		}
	}
	return agentchatstore.RunEvent{}, false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// ValidationError 是携带字段名的输入校验错误。
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }
