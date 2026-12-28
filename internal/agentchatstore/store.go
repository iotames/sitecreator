package agentchatstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/iotames/easyadmin/infra/db"
)

// ErrNotFound 表示会话或运行记录不存在。
var ErrNotFound = errors.New("agentchatstore: not found")

func newID(prefix string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("agentchatstore: generate id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}

func classifyNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// CreateSession 创建会话并写入初始标题（为空时使用默认标题）。
func (s *Store) CreateSession(ctx context.Context, session Session) (Session, error) {
	if ctx == nil {
		return Session{}, fmt.Errorf("agentchatstore: CreateSession requires context")
	}
	now := time.Now().UTC()
	if session.ID == "" {
		id, err := newID("sess")
		if err != nil {
			return Session{}, err
		}
		session.ID = id
	}
	session.ProjectKey = strings.TrimSpace(session.ProjectKey)
	session.Title = strings.TrimSpace(session.Title)
	if session.Title == "" {
		session.Title = "新的对话"
	}
	if session.CreatedAt.IsZero() {
		session.CreatedAt = now
	}
	if session.UpdatedAt.IsZero() {
		session.UpdatedAt = session.CreatedAt
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO sc_chat_session (id, project_key, title, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		session.ID, session.ProjectKey, session.Title, session.CreatedBy,
		db.FormatTime(session.CreatedAt), db.FormatTime(session.UpdatedAt))
	if err != nil {
		return Session{}, fmt.Errorf("agentchatstore: create session: %w", err)
	}
	return session, nil
}

// GetSession 读取单个会话（不含消息统计）。
func (s *Store) GetSession(ctx context.Context, id string) (Session, error) {
	if ctx == nil {
		return Session{}, fmt.Errorf("agentchatstore: GetSession requires context")
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT id, project_key, title, created_by, created_at, updated_at
		FROM sc_chat_session WHERE id = ?`, strings.TrimSpace(id))
	if err != nil {
		return Session{}, err
	}
	return scanSession(row)
}

// ListSessions 按更新时间倒序列出会话，并附带消息数与最后一条消息摘要。
func (s *Store) ListSessions(ctx context.Context, projectKey string, limit int) ([]Session, error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentchatstore: ListSessions requires context")
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.project_key, s.title, s.created_by, s.created_at, s.updated_at,
			(SELECT COUNT(*) FROM sc_chat_message m WHERE m.session_id = s.id),
			COALESCE((SELECT m.content FROM sc_chat_message m WHERE m.session_id = s.id ORDER BY m.seq DESC LIMIT 1), ''),
			COALESCE((SELECT m.role FROM sc_chat_message m WHERE m.session_id = s.id ORDER BY m.seq DESC LIMIT 1), '')
		FROM sc_chat_session s
		WHERE (? = '' OR s.project_key = ?)
		ORDER BY s.updated_at DESC
		LIMIT ?`, strings.TrimSpace(projectKey), strings.TrimSpace(projectKey), limit)
	if err != nil {
		return nil, fmt.Errorf("agentchatstore: list sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]Session, 0)
	for rows.Next() {
		var item Session
		var createdAt, updatedAt string
		if err := rows.Scan(&item.ID, &item.ProjectKey, &item.Title, &item.CreatedBy, &createdAt, &updatedAt,
			&item.MessageCount, &item.LastMessage, &item.LastRole); err != nil {
			return nil, fmt.Errorf("agentchatstore: scan session: %w", err)
		}
		if item.CreatedAt, err = db.ParseTime(createdAt); err != nil {
			return nil, err
		}
		if item.UpdatedAt, err = db.ParseTime(updatedAt); err != nil {
			return nil, err
		}
		item.LastMessage = truncateText(item.LastMessage, 120)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agentchatstore: iterate sessions: %w", err)
	}
	return items, nil
}

func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var session Session
	var createdAt, updatedAt string
	if err := row.Scan(&session.ID, &session.ProjectKey, &session.Title, &session.CreatedBy, &createdAt, &updatedAt); err != nil {
		return session, classifyNoRows(err)
	}
	var err error
	if session.CreatedAt, err = db.ParseTime(createdAt); err != nil {
		return session, err
	}
	if session.UpdatedAt, err = db.ParseTime(updatedAt); err != nil {
		return session, err
	}
	return session, nil
}

// UpdateSessionTitle 更新会话标题与更新时间；空标题不覆盖已有标题。
func (s *Store) UpdateSessionTitle(ctx context.Context, id, title string) error {
	if ctx == nil {
		return fmt.Errorf("agentchatstore: UpdateSessionTitle requires context")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE sc_chat_session SET title = ?, updated_at = ? WHERE id = ?`,
		truncateText(title, 80), db.FormatTime(time.Now().UTC()), id)
	return err
}

// AppendMessage 追加一条消息（自动分配 seq 并刷新会话更新时间）。
func (s *Store) AppendMessage(ctx context.Context, message Message) (Message, error) {
	if ctx == nil {
		return Message{}, fmt.Errorf("agentchatstore: AppendMessage requires context")
	}
	if message.ID == "" {
		id, err := newID("msg")
		if err != nil {
			return Message{}, err
		}
		message.ID = id
	}
	if message.CreatedAt.IsZero() {
		message.CreatedAt = time.Now().UTC()
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq), 0) + 1 FROM sc_chat_message WHERE session_id = ?`,
			message.SessionID).Scan(&message.Seq); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sc_chat_message (id, session_id, seq, role, content, run_id, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			message.ID, message.SessionID, message.Seq, message.Role, message.Content, message.RunID,
			db.FormatTime(message.CreatedAt)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE sc_chat_session SET updated_at = ? WHERE id = ?`,
			db.FormatTime(message.CreatedAt), message.SessionID)
		return err
	})
	if err != nil {
		return Message{}, fmt.Errorf("agentchatstore: append message: %w", err)
	}
	return message, nil
}

// ListMessages 按 seq 升序返回会话的全部消息。
func (s *Store) ListMessages(ctx context.Context, sessionID string) ([]Message, error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentchatstore: ListMessages requires context")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, session_id, seq, role, content, run_id, created_at
		FROM sc_chat_message WHERE session_id = ? ORDER BY seq ASC`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("agentchatstore: list messages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]Message, 0)
	for rows.Next() {
		var item Message
		var createdAt string
		if err := rows.Scan(&item.ID, &item.SessionID, &item.Seq, &item.Role, &item.Content, &item.RunID, &createdAt); err != nil {
			return nil, fmt.Errorf("agentchatstore: scan message: %w", err)
		}
		if item.CreatedAt, err = db.ParseTime(createdAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agentchatstore: iterate messages: %w", err)
	}
	return items, nil
}

// CreateRun 写入一条 running 状态的运行记录。
func (s *Store) CreateRun(ctx context.Context, run Run) (Run, error) {
	if ctx == nil {
		return Run{}, fmt.Errorf("agentchatstore: CreateRun requires context")
	}
	if run.ID == "" {
		id, err := newID("run")
		if err != nil {
			return Run{}, err
		}
		run.ID = id
	}
	if run.Status == "" {
		run.Status = RunRunning
	}
	if run.StartedAt.IsZero() {
		run.StartedAt = time.Now().UTC()
	}
	if len(run.Context) == 0 {
		run.Context = json.RawMessage("{}")
	}
	if run.Events == nil {
		run.Events = []RunEvent{}
	}
	if run.Changes == nil {
		run.Changes = []FileChange{}
	}
	eventsJSON, _ := json.Marshal(run.Events)
	changesJSON, _ := json.Marshal(run.Changes)
	_, err := s.db.ExecContext(ctx, `INSERT INTO sc_chat_run
		(id, session_id, status, prompt, context_json, thread_id, events_json, changes_json, reply, error,
		 snapshot_dir, rollback_ready, rollback_reason, created_by, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '')`,
		run.ID, run.SessionID, run.Status, run.Prompt, string(run.Context), run.ThreadID, string(eventsJSON), string(changesJSON),
		run.Reply, run.Error, run.SnapshotDir, boolInt(run.RollbackReady), run.RollbackReason, run.CreatedBy,
		db.FormatTime(run.StartedAt))
	if err != nil {
		return Run{}, fmt.Errorf("agentchatstore: create run: %w", err)
	}
	return run, nil
}

// UpdateRunProgress 更新运行中的事件时间线与 thread_id。
func (s *Store) UpdateRunProgress(ctx context.Context, id, threadID string, events []RunEvent) error {
	if ctx == nil {
		return fmt.Errorf("agentchatstore: UpdateRunProgress requires context")
	}
	eventsJSON, err := json.Marshal(events)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE sc_chat_run SET events_json = ?, thread_id = CASE WHEN ? <> '' THEN ? ELSE thread_id END
		WHERE id = ? AND status = 'running'`, string(eventsJSON), threadID, threadID, id)
	return err
}

// FinishRun 写入终态、回复、错误、变更清单与回滚信息。
func (s *Store) FinishRun(ctx context.Context, run Run) error {
	if ctx == nil {
		return fmt.Errorf("agentchatstore: FinishRun requires context")
	}
	if run.FinishedAt.IsZero() {
		run.FinishedAt = time.Now().UTC()
	}
	eventsJSON, err := json.Marshal(run.Events)
	if err != nil {
		return err
	}
	changesJSON, err := json.Marshal(run.Changes)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, `UPDATE sc_chat_run SET status = ?,
		thread_id = CASE WHEN ? <> '' THEN ? ELSE thread_id END, events_json = ?, changes_json = ?,
		reply = ?, error = ?, snapshot_dir = ?, rollback_ready = ?, rollback_reason = ?, finished_at = ?
		WHERE id = ?`,
		run.Status, run.ThreadID, run.ThreadID, string(eventsJSON), string(changesJSON), run.Reply, run.Error, run.SnapshotDir,
		boolInt(run.RollbackReady), run.RollbackReason, db.FormatTime(run.FinishedAt), run.ID)
	if err != nil {
		return fmt.Errorf("agentchatstore: finish run: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return ErrNotFound
	}
	return nil
}

// GetRun 读取单条运行记录。
func (s *Store) GetRun(ctx context.Context, id string) (Run, error) {
	if ctx == nil {
		return Run{}, fmt.Errorf("agentchatstore: GetRun requires context")
	}
	row, err := s.db.QueryRowContext(ctx, `SELECT `+runColumns+` FROM sc_chat_run WHERE id = ?`, id)
	if err != nil {
		return Run{}, err
	}
	return scanRun(row)
}

// ListRuns 返回会话最近的运行记录（按开始时间倒序），用于展示变更与回滚入口。
func (s *Store) ListRuns(ctx context.Context, sessionID string, limit int) ([]Run, error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentchatstore: ListRuns requires context")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+runColumns+` FROM sc_chat_run WHERE session_id = ?
		ORDER BY started_at DESC LIMIT ?`, sessionID, limit)
	if err != nil {
		return nil, fmt.Errorf("agentchatstore: list runs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]Run, 0)
	for rows.Next() {
		item, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agentchatstore: iterate runs: %w", err)
	}
	return items, nil
}

// FailInterruptedRuns 在进程启动时把上次残留的 running 运行标记为失败，避免界面永久等待。
func (s *Store) FailInterruptedRuns(ctx context.Context, reason string) (int64, error) {
	if ctx == nil {
		return 0, fmt.Errorf("agentchatstore: FailInterruptedRuns requires context")
	}
	result, err := s.db.ExecContext(ctx, `UPDATE sc_chat_run SET status = 'failed', error = ?, finished_at = ?
		WHERE status = 'running'`, reason, db.FormatTime(time.Now().UTC()))
	if err != nil {
		return 0, fmt.Errorf("agentchatstore: fail interrupted runs: %w", err)
	}
	return result.RowsAffected()
}

const runColumns = `id, session_id, status, prompt, context_json, thread_id, events_json, changes_json, reply, error,
	snapshot_dir, rollback_ready, rollback_reason, created_by, started_at, finished_at`

func scanRun(row interface{ Scan(...any) error }) (Run, error) {
	var run Run
	var contextJSON, eventsJSON, changesJSON, startedAt, finishedAt string
	var rollbackReady int
	if err := row.Scan(&run.ID, &run.SessionID, &run.Status, &run.Prompt, &contextJSON, &run.ThreadID,
		&eventsJSON, &changesJSON, &run.Reply, &run.Error, &run.SnapshotDir, &rollbackReady,
		&run.RollbackReason, &run.CreatedBy, &startedAt, &finishedAt); err != nil {
		return run, classifyNoRows(err)
	}
	run.Context = json.RawMessage(contextJSON)
	if len(run.Context) == 0 {
		run.Context = json.RawMessage("{}")
	}
	run.Events = []RunEvent{}
	if err := json.Unmarshal([]byte(eventsJSON), &run.Events); err != nil {
		return run, fmt.Errorf("agentchatstore: decode run events: %w", err)
	}
	run.Changes = []FileChange{}
	if err := json.Unmarshal([]byte(changesJSON), &run.Changes); err != nil {
		return run, fmt.Errorf("agentchatstore: decode run changes: %w", err)
	}
	run.RollbackReady = rollbackReady != 0
	var err error
	if run.StartedAt, err = db.ParseTime(startedAt); err != nil {
		return run, err
	}
	if strings.TrimSpace(finishedAt) != "" {
		if run.FinishedAt, err = db.ParseTime(finishedAt); err != nil {
			return run, err
		}
	}
	return run, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func truncateText(text string, limit int) string {
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}
