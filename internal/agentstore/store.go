package agentstore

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
	"github.com/iotames/sitecreator/lib/agent"
)

type scanner interface {
	Scan(...any) error
}

func newID(prefix string) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("agentstore: generate id: %w", err)
	}
	return prefix + "_" + hex.EncodeToString(raw[:]), nil
}

func timestamp(value string) (time.Time, error) {
	t, err := db.ParseTime(value)
	if err != nil {
		return time.Time{}, fmt.Errorf("agentstore: invalid stored timestamp %q: %w", value, err)
	}
	return t, nil
}

func jsonValue(value []byte) json.RawMessage {
	if len(value) == 0 {
		return json.RawMessage("{}")
	}
	return append(json.RawMessage(nil), value...)
}

func classifyNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return agent.ErrNotFound
	}
	return err
}

func scanProfile(row scanner) (agent.AgentProfile, error) {
	var p agent.AgentProfile
	var config, createdAt, updatedAt string
	if err := row.Scan(
		&p.ID, &p.ProjectID, &p.Key, &p.Role, &p.ExecutorKey, &p.PolicyRef,
		&p.Status, &config, &p.ConfigVersion, &createdAt, &updatedAt,
	); err != nil {
		return p, classifyNoRows(err)
	}
	p.Config = jsonValue([]byte(config))
	var err error
	if p.CreatedAt, err = timestamp(createdAt); err != nil {
		return p, err
	}
	if p.UpdatedAt, err = timestamp(updatedAt); err != nil {
		return p, err
	}
	return p, nil
}

const profileColumns = `id, project_id, profile_key, role, executor_key, policy_ref, status, config_json, config_version, created_at, updated_at`

func (s *Store) CreateProfile(ctx context.Context, profile agent.AgentProfile) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: CreateProfile requires context")
	}
	now := time.Now().UTC()
	if profile.Status == "" {
		profile.Status = agent.ProfileActive
	}
	if profile.ConfigVersion == 0 {
		profile.ConfigVersion = 1
	}
	if len(profile.Config) == 0 {
		profile.Config = json.RawMessage("{}")
	}
	if profile.CreatedAt.IsZero() {
		profile.CreatedAt = now
	}
	if profile.UpdatedAt.IsZero() {
		profile.UpdatedAt = profile.CreatedAt
	}
	if err := profile.Validate(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sc_agent_profile
		(id, project_id, profile_key, role, executor_key, policy_ref, status, config_json, config_version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		profile.ID, profile.ProjectID, profile.Key, profile.Role, profile.ExecutorKey, profile.PolicyRef,
		profile.Status, string(profile.Config), profile.ConfigVersion,
		db.FormatTime(profile.CreatedAt), db.FormatTime(profile.UpdatedAt))
	if err != nil {
		return fmt.Errorf("agentstore: create profile: %w", err)
	}
	return nil
}

func (s *Store) GetProfile(ctx context.Context, projectID, profileID string) (agent.AgentProfile, error) {
	if ctx == nil {
		return agent.AgentProfile{}, fmt.Errorf("agentstore: GetProfile requires context")
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+profileColumns+` FROM sc_agent_profile WHERE project_id = ? AND id = ?`,
		projectID, profileID)
	if err != nil {
		return agent.AgentProfile{}, err
	}
	profile, err := scanProfile(row)
	if err != nil {
		return agent.AgentProfile{}, fmt.Errorf("agentstore: get profile: %w", err)
	}
	return profile, nil
}

func (s *Store) ListProfiles(ctx context.Context, projectID string) (profiles []agent.AgentProfile, retErr error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentstore: ListProfiles requires context")
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+profileColumns+` FROM sc_agent_profile WHERE project_id = ? ORDER BY profile_key ASC`,
		projectID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			if retErr != nil {
				retErr = fmt.Errorf("%w (close profile rows: %v)", retErr, closeErr)
			} else {
				retErr = fmt.Errorf("agentstore: close profile rows: %w", closeErr)
			}
		}
	}()
	out := make([]agent.AgentProfile, 0)
	for rows.Next() {
		profile, err := scanProfile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, profile)
	}
	return out, rows.Err()
}

func scanSession(row scanner) (agent.AgentSession, error) {
	var session agent.AgentSession
	var createdAt, updatedAt string
	if err := row.Scan(
		&session.ID, &session.ProjectID, &session.ProfileID, &session.ExecutorKey,
		&session.Status, &session.ContextVersion, &session.Summary, &session.LastSequence,
		&createdAt, &updatedAt,
	); err != nil {
		return session, classifyNoRows(err)
	}
	var err error
	if session.CreatedAt, err = timestamp(createdAt); err != nil {
		return session, err
	}
	if session.UpdatedAt, err = timestamp(updatedAt); err != nil {
		return session, err
	}
	return session, nil
}

const sessionColumns = `id, project_id, profile_id, executor_key, status, context_version, summary, last_sequence, created_at, updated_at`

func (s *Store) CreateSession(ctx context.Context, session agent.AgentSession, startedEvent agent.AgentEventDraft) (agent.AgentEvent, error) {
	if ctx == nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: CreateSession requires context")
	}
	if session.Status == "" {
		session.Status = agent.SessionActive
	}
	if session.Status != agent.SessionActive {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: a new session must start active")
	}
	if session.ContextVersion == 0 {
		session.ContextVersion = 1
	}
	if session.LastSequence != 0 {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: a new session must start at sequence zero")
	}
	now := time.Now().UTC()
	if session.CreatedAt.IsZero() {
		session.CreatedAt = now
	}
	if session.UpdatedAt.IsZero() {
		session.UpdatedAt = session.CreatedAt
	}
	if err := session.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}
	if startedEvent.ProjectID != session.ProjectID || startedEvent.SessionID != session.ID ||
		startedEvent.EventType != "session.started" {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: initial event must be session.started for the new session scope")
	}
	if len(startedEvent.Payload) == 0 {
		startedEvent.Payload = json.RawMessage("{}")
	}
	if startedEvent.OccurredAt.IsZero() {
		startedEvent.OccurredAt = now
	}
	if err := startedEvent.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}
	startedPayload, err := json.Marshal(map[string]any{
		"profile_id":      session.ProfileID,
		"executor_key":    session.ExecutorKey,
		"status":          session.Status,
		"context_version": session.ContextVersion,
		"summary":         session.Summary,
		"data":            json.RawMessage(startedEvent.Payload),
	})
	if err != nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: encode session.started payload: %w", err)
	}
	startedEvent.Payload = startedPayload
	if err := startedEvent.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}

	var savedEvent agent.AgentEvent
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var status, profileExecutor string
		err := tx.QueryRowContext(ctx,
			`SELECT status, executor_key FROM sc_agent_profile WHERE project_id = ? AND id = ?`,
			session.ProjectID, session.ProfileID).Scan(&status, &profileExecutor)
		if err != nil {
			return fmt.Errorf("agentstore: verify session profile: %w", classifyNoRows(err))
		}
		if status != string(agent.ProfileActive) {
			return fmt.Errorf("agentstore: %w: profile is disabled", agent.ErrConflict)
		}
		if session.ExecutorKey != profileExecutor {
			return fmt.Errorf("agentstore: %w: initial executor does not match profile", agent.ErrConflict)
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO sc_agent_session
			(id, project_id, profile_id, executor_key, status, context_version, summary, last_sequence, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 0, ?, ?)`,
			session.ID, session.ProjectID, session.ProfileID, session.ExecutorKey, session.Status,
			session.ContextVersion, session.Summary, db.FormatTime(session.CreatedAt), db.FormatTime(session.UpdatedAt))
		if err != nil {
			return fmt.Errorf("agentstore: create session: %w", err)
		}
		savedEvent, err = appendEventTx(ctx, tx, startedEvent)
		return err
	})
	if err != nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: create session: %w", err)
	}
	return savedEvent, nil
}

func (s *Store) GetSession(ctx context.Context, projectID, sessionID string) (agent.AgentSession, error) {
	if ctx == nil {
		return agent.AgentSession{}, fmt.Errorf("agentstore: GetSession requires context")
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+sessionColumns+` FROM sc_agent_session WHERE project_id = ? AND id = ?`,
		projectID, sessionID)
	if err != nil {
		return agent.AgentSession{}, err
	}
	session, err := scanSession(row)
	if err != nil {
		return agent.AgentSession{}, fmt.Errorf("agentstore: get session: %w", err)
	}
	return session, nil
}

func (s *Store) ListSessions(ctx context.Context, projectID string) (sessions []agent.AgentSession, retErr error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentstore: ListSessions requires context")
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+sessionColumns+` FROM sc_agent_session WHERE project_id = ? ORDER BY updated_at DESC, id ASC`,
		projectID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			if retErr != nil {
				retErr = fmt.Errorf("%w (close session rows: %v)", retErr, closeErr)
			} else {
				retErr = fmt.Errorf("agentstore: close session rows: %w", closeErr)
			}
		}
	}()
	out := make([]agent.AgentSession, 0)
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, rows.Err()
}

func validSessionTransition(from, to agent.SessionStatus) bool {
	switch from {
	case agent.SessionActive:
		return to == agent.SessionWaiting || to == agent.SessionCompleted || to == agent.SessionFailed || to == agent.SessionCancelled
	case agent.SessionWaiting:
		return to == agent.SessionActive || to == agent.SessionFailed || to == agent.SessionCancelled
	default:
		return false
	}
}

func (s *Store) TransitionSession(ctx context.Context, projectID, sessionID string, expected, next agent.SessionStatus, summary string, lifecycleEvent agent.AgentEventDraft) (agent.AgentEvent, error) {
	if ctx == nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: TransitionSession requires context")
	}
	if !validSessionTransition(expected, next) {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: %w: invalid session transition %q -> %q", agent.ErrConflict, expected, next)
	}
	if lifecycleEvent.EventType != "session."+string(next) {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: lifecycle event type must be session.%s", next)
	}
	if lifecycleEvent.ProjectID != projectID || lifecycleEvent.SessionID != sessionID {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: lifecycle event scope does not match session")
	}
	if len(lifecycleEvent.Payload) == 0 {
		lifecycleEvent.Payload = json.RawMessage("{}")
	}
	if lifecycleEvent.OccurredAt.IsZero() {
		lifecycleEvent.OccurredAt = time.Now().UTC()
	}
	if err := lifecycleEvent.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}
	transitionPayload, err := json.Marshal(map[string]any{
		"status":  next,
		"summary": summary,
		"data":    json.RawMessage(lifecycleEvent.Payload),
	})
	if err != nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: encode session lifecycle payload: %w", err)
	}
	lifecycleEvent.Payload = transitionPayload
	if err := lifecycleEvent.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}

	var savedEvent agent.AgentEvent
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE sc_agent_session SET status = ?, summary = CASE WHEN ? = '' THEN summary ELSE ? END, updated_at = ?
			WHERE project_id = ? AND id = ? AND status = ?`,
			next, summary, summary, db.NowText(), projectID, sessionID, expected)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			var exists int
			if err := tx.QueryRowContext(ctx,
				`SELECT 1 FROM sc_agent_session WHERE project_id = ? AND id = ?`, projectID, sessionID).Scan(&exists); err != nil {
				return classifyNoRows(err)
			}
			return agent.ErrConflict
		}
		savedEvent, err = appendEventTx(ctx, tx, lifecycleEvent)
		return err
	})
	if err != nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: transition session: %w", err)
	}
	return savedEvent, nil
}

func (s *Store) AppendEvent(ctx context.Context, draft agent.AgentEventDraft) (agent.AgentEvent, error) {
	if ctx == nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: AppendEvent requires context")
	}
	if len(draft.Payload) == 0 {
		draft.Payload = json.RawMessage("{}")
	}
	if draft.OccurredAt.IsZero() {
		draft.OccurredAt = time.Now().UTC()
	}
	if err := draft.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}
	var event agent.AgentEvent
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var err error
		event, err = appendEventTx(ctx, tx, draft)
		return err
	})
	if err != nil {
		return agent.AgentEvent{}, fmt.Errorf("agentstore: append event: %w", err)
	}
	return event, nil
}

func appendEventTx(ctx context.Context, tx *sql.Tx, draft agent.AgentEventDraft) (agent.AgentEvent, error) {
	if len(draft.Payload) == 0 {
		draft.Payload = json.RawMessage("{}")
	}
	if draft.OccurredAt.IsZero() {
		draft.OccurredAt = time.Now().UTC()
	}
	if err := draft.Validate(); err != nil {
		return agent.AgentEvent{}, err
	}
	now := time.Now().UTC()
	res, err := tx.ExecContext(ctx,
		`UPDATE sc_agent_session SET last_sequence = last_sequence + 1, updated_at = ?
		WHERE project_id = ? AND id = ?`,
		db.FormatTime(now), draft.ProjectID, draft.SessionID)
	if err != nil {
		return agent.AgentEvent{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return agent.AgentEvent{}, agent.ErrNotFound
	}
	var sequence int64
	if err := tx.QueryRowContext(ctx,
		`SELECT last_sequence FROM sc_agent_session WHERE project_id = ? AND id = ?`,
		draft.ProjectID, draft.SessionID).Scan(&sequence); err != nil {
		return agent.AgentEvent{}, classifyNoRows(err)
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO sc_agent_event
		(event_id, project_id, session_id, sequence_no, event_type, schema_version, actor_kind, actor_id,
		 correlation_id, causation_id, payload_json, occurred_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		draft.ID, draft.ProjectID, draft.SessionID, sequence, draft.EventType, draft.SchemaVersion,
		draft.ActorKind, draft.ActorID, draft.CorrelationID, draft.CausationID,
		string(draft.Payload), db.FormatTime(draft.OccurredAt), db.FormatTime(now))
	if err != nil {
		return agent.AgentEvent{}, err
	}
	return agent.AgentEvent{AgentEventDraft: draft, Sequence: sequence, CreatedAt: now}, nil
}

func scanEvent(row scanner) (agent.AgentEvent, error) {
	var event agent.AgentEvent
	var payload, occurredAt, createdAt string
	if err := row.Scan(
		&event.ID, &event.ProjectID, &event.SessionID, &event.Sequence,
		&event.EventType, &event.SchemaVersion, &event.ActorKind, &event.ActorID,
		&event.CorrelationID, &event.CausationID, &payload, &occurredAt, &createdAt,
	); err != nil {
		return event, classifyNoRows(err)
	}
	event.Payload = jsonValue([]byte(payload))
	var err error
	if event.OccurredAt, err = timestamp(occurredAt); err != nil {
		return event, err
	}
	if event.CreatedAt, err = timestamp(createdAt); err != nil {
		return event, err
	}
	return event, nil
}

const eventColumns = `event_id, project_id, session_id, sequence_no, event_type, schema_version, actor_kind, actor_id,
correlation_id, causation_id, payload_json, occurred_at, created_at`

func (s *Store) ListEvents(ctx context.Context, projectID, sessionID string, afterSequence int64, limit int) (events []agent.AgentEvent, retErr error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentstore: ListEvents requires context")
	}
	if afterSequence < 0 {
		return nil, fmt.Errorf("agentstore: after sequence cannot be negative")
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+eventColumns+` FROM sc_agent_event
		WHERE project_id = ? AND session_id = ? AND sequence_no > ?
		ORDER BY sequence_no ASC LIMIT ?`,
		projectID, sessionID, afterSequence, limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			if retErr != nil {
				retErr = fmt.Errorf("%w (close event rows: %v)", retErr, closeErr)
			} else {
				retErr = fmt.Errorf("agentstore: close event rows: %w", closeErr)
			}
		}
	}()
	out := make([]agent.AgentEvent, 0)
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

func (s *Store) ListEventsByCorrelationID(ctx context.Context, projectID, sessionID, correlationID string, limit int) (events []agent.AgentEvent, retErr error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentstore: ListEventsByCorrelationID requires context")
	}
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(sessionID) == "" || strings.TrimSpace(correlationID) == "" {
		return nil, fmt.Errorf("agentstore: project, session and correlation IDs are required")
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+eventColumns+" FROM sc_agent_event WHERE project_id = ? AND session_id = ? AND correlation_id = ? ORDER BY sequence_no ASC LIMIT ?",
		projectID, sessionID, correlationID, limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			if retErr != nil {
				retErr = fmt.Errorf("%w (close correlated event rows: %v)", retErr, closeErr)
			} else {
				retErr = fmt.Errorf("agentstore: close correlated event rows: %w", closeErr)
			}
		}
	}()
	out := make([]agent.AgentEvent, 0)
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, event)
	}
	return out, rows.Err()
}

func (s *Store) SaveCheckpoint(ctx context.Context, checkpoint agent.AgentCheckpoint) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: SaveCheckpoint requires context")
	}
	if checkpoint.CreatedAt.IsZero() {
		checkpoint.CreatedAt = time.Now().UTC()
	}
	if err := checkpoint.Validate(); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var lastSequence int64
		err := tx.QueryRowContext(ctx,
			`SELECT last_sequence FROM sc_agent_session WHERE project_id = ? AND id = ?`,
			checkpoint.ProjectID, checkpoint.SessionID).Scan(&lastSequence)
		if err != nil {
			return classifyNoRows(err)
		}
		if checkpoint.Sequence > lastSequence {
			return fmt.Errorf("agentstore: %w: checkpoint sequence %d exceeds session sequence %d",
				agent.ErrConflict, checkpoint.Sequence, lastSequence)
		}
		var latest int64
		err = tx.QueryRowContext(ctx,
			`SELECT COALESCE(MAX(sequence_no), -1) FROM sc_agent_checkpoint WHERE project_id = ? AND session_id = ?`,
			checkpoint.ProjectID, checkpoint.SessionID).Scan(&latest)
		if err != nil {
			return err
		}
		if checkpoint.Sequence <= latest {
			return fmt.Errorf("agentstore: %w: checkpoint sequence must increase (latest %d)",
				agent.ErrConflict, latest)
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO sc_agent_checkpoint
			(id, project_id, session_id, sequence_no, schema_version, summary, state_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			checkpoint.ID, checkpoint.ProjectID, checkpoint.SessionID, checkpoint.Sequence,
			checkpoint.SchemaVersion, checkpoint.Summary, string(checkpoint.State), db.FormatTime(checkpoint.CreatedAt))
		return err
	})
}

func scanCheckpoint(row scanner) (agent.AgentCheckpoint, error) {
	var checkpoint agent.AgentCheckpoint
	var state, createdAt string
	if err := row.Scan(&checkpoint.ID, &checkpoint.ProjectID, &checkpoint.SessionID,
		&checkpoint.Sequence, &checkpoint.SchemaVersion, &checkpoint.Summary, &state, &createdAt); err != nil {
		return checkpoint, classifyNoRows(err)
	}
	checkpoint.State = jsonValue([]byte(state))
	var err error
	if checkpoint.CreatedAt, err = timestamp(createdAt); err != nil {
		return checkpoint, err
	}
	return checkpoint, nil
}

func (s *Store) GetLatestCheckpoint(ctx context.Context, projectID, sessionID string, atOrBeforeSequence int64) (agent.AgentCheckpoint, error) {
	if ctx == nil {
		return agent.AgentCheckpoint{}, fmt.Errorf("agentstore: GetLatestCheckpoint requires context")
	}
	if atOrBeforeSequence < 0 {
		return agent.AgentCheckpoint{}, fmt.Errorf("agentstore: checkpoint sequence cannot be negative")
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT id, project_id, session_id, sequence_no, schema_version, summary, state_json, created_at
		FROM sc_agent_checkpoint WHERE project_id = ? AND session_id = ? AND sequence_no <= ?
		ORDER BY sequence_no DESC LIMIT 1`,
		projectID, sessionID, atOrBeforeSequence)
	if err != nil {
		return agent.AgentCheckpoint{}, err
	}
	checkpoint, err := scanCheckpoint(row)
	if err != nil {
		return agent.AgentCheckpoint{}, fmt.Errorf("agentstore: get checkpoint: %w", err)
	}
	return checkpoint, nil
}

func scanHandoff(row scanner) (agent.AgentHandoff, error) {
	var handoff agent.AgentHandoff
	var contextJSON, createdAt string
	var completedAt sql.NullString
	if err := row.Scan(
		&handoff.ID, &handoff.ProjectID, &handoff.SessionID,
		&handoff.FromExecutor, &handoff.ToExecutor, &handoff.Reason,
		&handoff.ActorKind, &handoff.ActorID, &handoff.Status,
		&contextJSON, &createdAt, &completedAt,
	); err != nil {
		return handoff, classifyNoRows(err)
	}
	if err := json.Unmarshal([]byte(contextJSON), &handoff.Context); err != nil {
		return handoff, fmt.Errorf("agentstore: decode handoff context: %w", err)
	}
	var err error
	if handoff.CreatedAt, err = timestamp(createdAt); err != nil {
		return handoff, err
	}
	if completedAt.Valid {
		t, err := timestamp(completedAt.String)
		if err != nil {
			return handoff, err
		}
		handoff.CompletedAt = &t
	}
	return handoff, nil
}

const handoffColumns = `id, project_id, session_id, from_executor, to_executor, reason, actor_kind, actor_id,
status, context_json, created_at, completed_at`

func (s *Store) CreateHandoff(ctx context.Context, handoff agent.AgentHandoff) (agent.AgentHandoff, agent.AgentEvent, error) {
	if ctx == nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, fmt.Errorf("agentstore: CreateHandoff requires context")
	}
	if handoff.Status == "" {
		handoff.Status = agent.HandoffPending
	}
	if handoff.CreatedAt.IsZero() {
		handoff.CreatedAt = time.Now().UTC()
	}
	if err := handoff.Validate(); err != nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, err
	}
	contextJSON, err := handoff.ContextJSON()
	if err != nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, err
	}
	eventID, err := newID("evt")
	if err != nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, err
	}
	payload, _ := json.Marshal(map[string]any{
		"handoff_id":    handoff.ID,
		"from_executor": handoff.FromExecutor,
		"to_executor":   handoff.ToExecutor,
		"reason":        handoff.Reason,
	})
	draft := agent.AgentEventDraft{
		ID: eventID, ProjectID: handoff.ProjectID, SessionID: handoff.SessionID,
		EventType: "handoff.requested", SchemaVersion: 1,
		ActorKind: handoff.ActorKind, ActorID: handoff.ActorID,
		Payload: payload, OccurredAt: handoff.CreatedAt,
	}
	if err := draft.Validate(); err != nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, err
	}

	var savedEvent agent.AgentEvent
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var executorKey, status string
		if err := tx.QueryRowContext(ctx,
			`SELECT executor_key, status FROM sc_agent_session WHERE project_id = ? AND id = ?`,
			handoff.ProjectID, handoff.SessionID).Scan(&executorKey, &status); err != nil {
			return classifyNoRows(err)
		}
		if executorKey != handoff.FromExecutor || status != string(agent.SessionActive) {
			return fmt.Errorf("agentstore: %w: session is not active on handoff source executor", agent.ErrConflict)
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO sc_agent_handoff
			(id, project_id, session_id, from_executor, to_executor, reason, actor_kind, actor_id,
			 status, context_json, created_at, completed_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)`,
			handoff.ID, handoff.ProjectID, handoff.SessionID, handoff.FromExecutor, handoff.ToExecutor,
			handoff.Reason, handoff.ActorKind, handoff.ActorID, handoff.Status,
			string(contextJSON), db.FormatTime(handoff.CreatedAt))
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE sc_agent_session SET status = ?, updated_at = ?
			WHERE project_id = ? AND id = ? AND status = ? AND executor_key = ?`,
			agent.SessionWaiting, db.NowText(), handoff.ProjectID, handoff.SessionID,
			agent.SessionActive, handoff.FromExecutor)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return agent.ErrConflict
		}
		savedEvent, err = appendEventTx(ctx, tx, draft)
		return err
	})
	if err != nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, fmt.Errorf("agentstore: create handoff: %w", err)
	}
	return handoff, savedEvent, nil
}

func (s *Store) GetHandoff(ctx context.Context, projectID, handoffID string) (agent.AgentHandoff, error) {
	if ctx == nil {
		return agent.AgentHandoff{}, fmt.Errorf("agentstore: GetHandoff requires context")
	}
	row, err := s.db.QueryRowContext(ctx,
		`SELECT `+handoffColumns+` FROM sc_agent_handoff WHERE project_id = ? AND id = ?`,
		projectID, handoffID)
	if err != nil {
		return agent.AgentHandoff{}, err
	}
	handoff, err := scanHandoff(row)
	if err != nil {
		return agent.AgentHandoff{}, fmt.Errorf("agentstore: get handoff: %w", err)
	}
	return handoff, nil
}

func (s *Store) ListHandoffs(ctx context.Context, projectID, sessionID string) (handoffs []agent.AgentHandoff, retErr error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentstore: ListHandoffs requires context")
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+handoffColumns+` FROM sc_agent_handoff
		WHERE project_id = ? AND session_id = ? ORDER BY created_at ASC, id ASC`,
		projectID, sessionID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			if retErr != nil {
				retErr = fmt.Errorf("%w (close rows: %v)", retErr, closeErr)
			} else {
				retErr = fmt.Errorf("agentstore: close rows: %w", closeErr)
			}
		}
	}()
	out := make([]agent.AgentHandoff, 0)
	for rows.Next() {
		handoff, err := scanHandoff(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, handoff)
	}
	return out, rows.Err()
}

func (s *Store) CompleteHandoff(ctx context.Context, projectID, handoffID string) (agent.AgentHandoff, agent.AgentEvent, error) {
	if ctx == nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, fmt.Errorf("agentstore: CompleteHandoff requires context")
	}
	var (
		handoff agent.AgentHandoff
		event   agent.AgentEvent
	)
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx,
			`SELECT `+handoffColumns+` FROM sc_agent_handoff WHERE project_id = ? AND id = ?`,
			projectID, handoffID)
		var err error
		handoff, err = scanHandoff(row)
		if err != nil {
			return err
		}
		if handoff.Status != agent.HandoffPending {
			return agent.ErrConflict
		}
		now := time.Now().UTC()
		res, err := tx.ExecContext(ctx,
			`UPDATE sc_agent_handoff SET status = ?, completed_at = ?
			WHERE project_id = ? AND id = ? AND status = ?`,
			agent.HandoffCompleted, db.FormatTime(now), projectID, handoffID, agent.HandoffPending)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return agent.ErrConflict
		}
		res, err = tx.ExecContext(ctx,
			`UPDATE sc_agent_session SET executor_key = ?, status = ?, context_version = context_version + 1, updated_at = ?
			WHERE project_id = ? AND id = ? AND status = ? AND executor_key = ?`,
			handoff.ToExecutor, agent.SessionActive, db.FormatTime(now),
			projectID, handoff.SessionID, agent.SessionWaiting, handoff.FromExecutor)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return agent.ErrConflict
		}
		handoff.Status = agent.HandoffCompleted
		handoff.CompletedAt = &now
		eventID, err := newID("evt")
		if err != nil {
			return err
		}
		payload, _ := json.Marshal(map[string]any{
			"handoff_id":    handoff.ID,
			"from_executor": handoff.FromExecutor,
			"to_executor":   handoff.ToExecutor,
		})
		draft := agent.AgentEventDraft{
			ID: eventID, ProjectID: handoff.ProjectID, SessionID: handoff.SessionID,
			EventType: "handoff.completed", SchemaVersion: 1,
			ActorKind: agent.EventActorSystem, ActorID: "sitecreator",
			Payload: payload, OccurredAt: now,
		}
		event, err = appendEventTx(ctx, tx, draft)
		return err
	})
	if err != nil {
		return agent.AgentHandoff{}, agent.AgentEvent{}, fmt.Errorf("agentstore: complete handoff: %w", err)
	}
	return handoff, event, nil
}

var _ agent.AgentRepository = (*Store)(nil)

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

const toolExecutionColumns = "id, project_id, session_id, run_id, actor_kind, actor_id, tool_name, tool_version, " +
	"effect, idempotency_key, input_hash, action_digest, status, result_json, result_digest, error_code, error_summary, created_at, completed_at"

func scanToolExecution(row scanner) (agent.ToolExecutionRecord, error) {
	var record agent.ToolExecutionRecord
	var resultJSON, completedAt sql.NullString
	var createdAt string
	if err := row.Scan(
		&record.ID, &record.ProjectID, &record.SessionID, &record.RunID,
		&record.ActorKind, &record.ActorID, &record.ToolName, &record.ToolVersion,
		&record.Effect, &record.IdempotencyKey, &record.InputHash, &record.ActionDigest, &record.Status,
		&resultJSON, &record.ResultDigest, &record.ErrorCode, &record.ErrorSummary,
		&createdAt, &completedAt,
	); err != nil {
		return record, classifyNoRows(err)
	}
	if resultJSON.Valid {
		record.ResultJSON = []byte(resultJSON.String)
	}
	var err error
	if record.CreatedAt, err = timestamp(createdAt); err != nil {
		return record, err
	}
	if completedAt.Valid {
		t, err := timestamp(completedAt.String)
		if err != nil {
			return record, err
		}
		record.CompletedAt = &t
	}
	return record, nil
}

// ReserveToolExecution claims an idempotency key before any policy decision or tool side effect.
func (s *Store) ReserveToolExecution(ctx context.Context, record agent.ToolExecutionRecord) (agent.ToolExecutionRecord, bool, error) {
	if ctx == nil {
		return agent.ToolExecutionRecord{}, false, fmt.Errorf("agentstore: ReserveToolExecution requires context")
	}
	if record.ID == "" || record.ProjectID == "" || record.SessionID == "" || record.RunID == "" ||
		record.ActorID == "" || record.ToolName == "" || record.ToolVersion == "" || record.InputHash == "" || record.ActionDigest == "" {
		return agent.ToolExecutionRecord{}, false, fmt.Errorf("agentstore: tool execution identity and input digest are required")
	}
	if record.Status != agent.ToolExecutionPending {
		return agent.ToolExecutionRecord{}, false, fmt.Errorf("agentstore: new tool execution must be pending")
	}
	switch record.ActorKind {
	case agent.EventActorHuman, agent.EventActorAgent:
	default:
		return agent.ToolExecutionRecord{}, false, fmt.Errorf("agentstore: invalid tool execution actor kind %q", record.ActorKind)
	}
	switch record.Effect {
	case agent.EffectRead, agent.EffectWrite, agent.EffectExternal, agent.EffectDestructive:
	default:
		return agent.ToolExecutionRecord{}, false, fmt.Errorf("agentstore: invalid tool execution effect %q", record.Effect)
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}

	var saved agent.ToolExecutionRecord
	reserved := false
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var sessionExists int
		if err := tx.QueryRowContext(ctx,
			"SELECT 1 FROM sc_agent_session WHERE project_id = ? AND id = ?",
			record.ProjectID, record.SessionID).Scan(&sessionExists); err != nil {
			return classifyNoRows(err)
		}
		_, err := tx.ExecContext(ctx,
			"INSERT INTO sc_tool_execution "+
				"(id, project_id, session_id, run_id, actor_kind, actor_id, tool_name, tool_version, effect, "+
				"idempotency_key, input_hash, action_digest, status, result_json, result_digest, error_code, error_summary, created_at, completed_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, '', '', '', ?, NULL) ON CONFLICT DO NOTHING",
			record.ID, record.ProjectID, record.SessionID, record.RunID,
			record.ActorKind, record.ActorID, record.ToolName, record.ToolVersion,
			record.Effect, record.IdempotencyKey, record.InputHash, record.ActionDigest, record.Status, db.FormatTime(record.CreatedAt))
		if err != nil {
			return err
		}

		query := "SELECT " + toolExecutionColumns + " FROM sc_tool_execution WHERE id = ? AND project_id = ?"
		args := []any{record.ID, record.ProjectID}
		if record.IdempotencyKey != "" {
			query = "SELECT " + toolExecutionColumns + " FROM sc_tool_execution WHERE project_id = ? AND actor_id = ? AND tool_name = ? AND idempotency_key = ?"
			args = []any{record.ProjectID, record.ActorID, record.ToolName, record.IdempotencyKey}
		}
		saved, err = scanToolExecution(tx.QueryRowContext(ctx, query, args...))
		if err != nil {
			return err
		}
		reserved = saved.ID == record.ID
		if !reserved && (saved.ProjectID != record.ProjectID || saved.ActorKind != record.ActorKind ||
			saved.ActorID != record.ActorID || saved.ToolName != record.ToolName) {
			return agent.ErrConflict
		}
		return nil
	})
	if err != nil {
		return agent.ToolExecutionRecord{}, false, fmt.Errorf("agentstore: reserve tool execution: %w", err)
	}
	return saved, reserved, nil
}

func (s *Store) ResumeToolExecution(ctx context.Context, projectID, executionID string) (bool, error) {
	if ctx == nil {
		return false, fmt.Errorf("agentstore: ResumeToolExecution requires context")
	}
	res, err := s.db.ExecContext(ctx,
		"UPDATE sc_tool_execution SET status = ?, error_code = '', error_summary = '', completed_at = NULL "+
			"WHERE project_id = ? AND id = ? AND status = ?",
		agent.ToolExecutionPending, projectID, executionID, agent.ToolExecutionApprovalRequired)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

func (s *Store) CompleteToolExecution(ctx context.Context, projectID, executionID string, resultJSON []byte, resultDigest string, completedAt time.Time) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: CompleteToolExecution requires context")
	}
	if completedAt.IsZero() {
		completedAt = time.Now().UTC()
	}
	if resultDigest == "" {
		return fmt.Errorf("agentstore: completed tool execution requires result digest")
	}
	var persisted any
	if resultJSON != nil {
		if !json.Valid(resultJSON) || len(resultJSON) > agent.MaxAgentEventPayloadBytes {
			return fmt.Errorf("agentstore: tool result must be valid bounded JSON")
		}
		persisted = string(resultJSON)
	}
	res, err := s.db.ExecContext(ctx,
		"UPDATE sc_tool_execution SET status = ?, result_json = ?, result_digest = ?, completed_at = ? "+
			"WHERE project_id = ? AND id = ? AND status = ?",
		agent.ToolExecutionSucceeded, persisted, resultDigest, db.FormatTime(completedAt),
		projectID, executionID, agent.ToolExecutionPending)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("agentstore: read terminal execution rows affected: %w", err)
	}
	if n == 0 {
		var exists int
		row, queryErr := s.db.QueryRowContext(ctx, "SELECT 1 FROM sc_tool_execution WHERE project_id = ? AND id = ?", projectID, executionID)
		if queryErr != nil {
			return queryErr
		}
		if err := row.Scan(&exists); err != nil {
			return classifyNoRows(err)
		}
		return agent.ErrConflict
	}
	return nil
}

func (s *Store) FinishToolExecution(ctx context.Context, projectID, executionID string, status agent.ToolExecutionStatus, errorCode, errorSummary string, completedAt time.Time) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: FinishToolExecution requires context")
	}
	switch status {
	case agent.ToolExecutionFailed, agent.ToolExecutionDenied, agent.ToolExecutionApprovalRequired, agent.ToolExecutionIndeterminate:
	default:
		return fmt.Errorf("agentstore: invalid non-success tool execution status %q", status)
	}
	if completedAt.IsZero() {
		completedAt = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx,
		"UPDATE sc_tool_execution SET status = ?, error_code = ?, error_summary = ?, completed_at = ? "+
			"WHERE project_id = ? AND id = ? AND status = ?",
		status, truncateText(errorCode, 128), truncateText(errorSummary, 512), db.FormatTime(completedAt),
		projectID, executionID, agent.ToolExecutionPending)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("agentstore: read completed execution rows affected: %w", err)
	}
	if n == 0 {
		var exists int
		row, queryErr := s.db.QueryRowContext(ctx, "SELECT 1 FROM sc_tool_execution WHERE project_id = ? AND id = ?", projectID, executionID)
		if queryErr != nil {
			return queryErr
		}
		if err := row.Scan(&exists); err != nil {
			return classifyNoRows(err)
		}
		return agent.ErrConflict
	}
	return nil
}

func truncateText(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func (s *Store) RecordToolPolicyDecision(ctx context.Context, decision agent.ToolPolicyDecisionRecord) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: RecordToolPolicyDecision requires context")
	}
	if decision.ID == "" || decision.ExecutionID == "" || decision.ProjectID == "" ||
		decision.SessionID == "" || decision.ActorID == "" || decision.ToolName == "" ||
		decision.InputHash == "" || decision.ActionDigest == "" {
		return fmt.Errorf("agentstore: policy decision identity and digests are required")
	}
	switch decision.ActorKind {
	case agent.EventActorHuman, agent.EventActorAgent:
	default:
		return fmt.Errorf("agentstore: invalid policy decision actor kind %q", decision.ActorKind)
	}
	if decision.CreatedAt.IsZero() {
		decision.CreatedAt = time.Now().UTC()
	}
	var execution struct {
		SessionID   string
		ActorKind   agent.EventActorKind
		ActorID     string
		ToolName    string
		ToolVersion string
		InputHash   string
	}
	row, err := s.db.QueryRowContext(ctx,
		"SELECT session_id, actor_kind, actor_id, tool_name, tool_version, input_hash "+
			"FROM sc_tool_execution WHERE project_id = ? AND id = ?",
		decision.ProjectID, decision.ExecutionID)
	if err != nil {
		return err
	}
	if err := row.Scan(
		&execution.SessionID, &execution.ActorKind, &execution.ActorID,
		&execution.ToolName, &execution.ToolVersion, &execution.InputHash,
	); err != nil {
		return classifyNoRows(err)
	}
	if execution.SessionID != decision.SessionID || execution.ActorKind != decision.ActorKind ||
		execution.ActorID != decision.ActorID || execution.ToolName != decision.ToolName ||
		execution.ToolVersion != decision.ToolVersion || execution.InputHash != decision.InputHash {
		return fmt.Errorf("agentstore: %w: policy decision scope does not match execution", agent.ErrConflict)
	}
	_, err = s.db.ExecContext(ctx,
		"INSERT INTO sc_tool_policy_decision "+
			"(id, execution_id, project_id, session_id, actor_kind, actor_id, tool_name, tool_version, input_hash, "+
			"action_digest, allowed, approval_required, policy_version, reason_code, reason, created_at) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		decision.ID, decision.ExecutionID, decision.ProjectID, decision.SessionID,
		decision.ActorKind, decision.ActorID, decision.ToolName, decision.ToolVersion,
		decision.InputHash, decision.ActionDigest, boolInt(decision.Allowed), boolInt(decision.ApprovalRequired),
		truncateText(decision.PolicyVersion, 128), truncateText(decision.ReasonCode, 128),
		truncateText(decision.Reason, 512), db.FormatTime(decision.CreatedAt))
	if err != nil {
		return fmt.Errorf("agentstore: record tool policy decision: %w", err)
	}
	return nil
}

// --- AgentTaskLink repository ------------------------------------------------

const taskLinkColumns = "id, task_no, project_id, session_id, run_id, task_kind, attempt_no, status, created_at, updated_at"

func scanTaskLink(row scanner) (agent.AgentTaskLink, error) {
	var link agent.AgentTaskLink
	var createdAt, updatedAt string
	if err := row.Scan(
		&link.ID, &link.TaskNo, &link.ProjectID, &link.SessionID, &link.RunID,
		&link.TaskKind, &link.AttemptNo, &link.Status, &createdAt, &updatedAt,
	); err != nil {
		return link, classifyNoRows(err)
	}
	var err error
	if link.CreatedAt, err = timestamp(createdAt); err != nil {
		return link, err
	}
	if link.UpdatedAt, err = timestamp(updatedAt); err != nil {
		return link, err
	}
	return link, nil
}

func (s *Store) CreateTaskLink(ctx context.Context, link agent.AgentTaskLink) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: CreateTaskLink requires context")
	}
	if link.ID == "" {
		id, err := newID("tasklink")
		if err != nil {
			return err
		}
		link.ID = id
	}
	if link.Status == "" {
		link.Status = agent.AgentTaskPending
	}
	if link.Status != agent.AgentTaskPending {
		return fmt.Errorf("agentstore: new task link must start pending")
	}
	now := time.Now().UTC()
	if link.CreatedAt.IsZero() {
		link.CreatedAt = now
	}
	if link.UpdatedAt.IsZero() {
		link.UpdatedAt = link.CreatedAt
	}
	if err := link.Validate(); err != nil {
		return err
	}
	eventID, err := newID("evt")
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]any{
		"task_no": link.TaskNo, "run_id": link.RunID, "task_kind": link.TaskKind,
		"attempt_no": link.AttemptNo, "status": link.Status,
	})
	if err != nil {
		return err
	}

	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var status string
		if err := tx.QueryRowContext(ctx,
			"SELECT status FROM sc_agent_session WHERE project_id = ? AND id = ?",
			link.ProjectID, link.SessionID).Scan(&status); err != nil {
			return classifyNoRows(err)
		}
		if status != string(agent.SessionActive) {
			return fmt.Errorf("agentstore: %w: only an active session can be scheduled", agent.ErrConflict)
		}
		var activeTaskNo string
		err := tx.QueryRowContext(ctx,
			"SELECT task_no FROM sc_agent_task_link WHERE session_id = ? AND status IN (?, ?)",
			link.SessionID, agent.AgentTaskPending, agent.AgentTaskRunning).Scan(&activeTaskNo)
		if err == nil {
			return fmt.Errorf("agentstore: %w: session already has active task %s", agent.ErrConflict, activeTaskNo)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.ExecContext(ctx,
			"INSERT INTO sc_agent_task_link "+
				"(id, task_no, project_id, session_id, run_id, task_kind, attempt_no, status, created_at, updated_at) "+
				"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			link.ID, link.TaskNo, link.ProjectID, link.SessionID, link.RunID,
			link.TaskKind, link.AttemptNo, link.Status, db.FormatTime(link.CreatedAt), db.FormatTime(link.UpdatedAt))
		if err != nil {
			return fmt.Errorf("agentstore: create task link: %w", err)
		}
		_, err = appendEventTx(ctx, tx, agent.AgentEventDraft{
			ID: eventID, ProjectID: link.ProjectID, SessionID: link.SessionID,
			EventType: "task.pending", SchemaVersion: 1,
			ActorKind: agent.EventActorSystem, ActorID: "sitecreator", CorrelationID: link.RunID,
			Payload: payload, OccurredAt: link.CreatedAt,
		})
		return err
	})
}

func (s *Store) GetTaskLinkByTaskNo(ctx context.Context, taskNo string) (agent.AgentTaskLink, error) {
	if ctx == nil {
		return agent.AgentTaskLink{}, fmt.Errorf("agentstore: GetTaskLinkByTaskNo requires context")
	}
	row, err := s.db.QueryRowContext(ctx,
		"SELECT "+taskLinkColumns+" FROM sc_agent_task_link WHERE task_no = ?", taskNo)
	if err != nil {
		return agent.AgentTaskLink{}, err
	}
	link, err := scanTaskLink(row)
	if err != nil {
		return agent.AgentTaskLink{}, fmt.Errorf("agentstore: get task link: %w", err)
	}
	return link, nil
}

func (s *Store) ListTaskLinks(ctx context.Context, projectID, sessionID string, limit int) (links []agent.AgentTaskLink, retErr error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentstore: ListTaskLinks requires context")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+taskLinkColumns+" FROM sc_agent_task_link "+
			"WHERE project_id = ? AND session_id = ? ORDER BY created_at DESC, task_no DESC LIMIT ?",
		projectID, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			if retErr != nil {
				retErr = fmt.Errorf("%w (close rows: %v)", retErr, closeErr)
			} else {
				retErr = fmt.Errorf("agentstore: close rows: %w", closeErr)
			}
		}
	}()
	out := make([]agent.AgentTaskLink, 0)
	for rows.Next() {
		link, err := scanTaskLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, link)
	}
	return out, rows.Err()
}

func (s *Store) TransitionTaskLink(ctx context.Context, projectID, taskNo string, expected, next agent.AgentTaskLinkStatus) error {
	if ctx == nil {
		return fmt.Errorf("agentstore: TransitionTaskLink requires context")
	}
	if !agent.CanTransitionTaskLink(expected, next) {
		return fmt.Errorf("agentstore: %w: invalid task link transition %q -> %q", agent.ErrConflict, expected, next)
	}
	eventID, err := newID("evt")
	if err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var sessionID, runID string
		res, err := tx.ExecContext(ctx,
			"UPDATE sc_agent_task_link SET status = ?, updated_at = ? "+
				"WHERE project_id = ? AND task_no = ? AND status = ?",
			next, db.NowText(), projectID, taskNo, expected)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			if err := tx.QueryRowContext(ctx,
				"SELECT session_id, run_id FROM sc_agent_task_link WHERE project_id = ? AND task_no = ?",
				projectID, taskNo).Scan(&sessionID, &runID); err != nil {
				return classifyNoRows(err)
			}
			return agent.ErrConflict
		}
		if err := tx.QueryRowContext(ctx,
			"SELECT session_id, run_id FROM sc_agent_task_link WHERE project_id = ? AND task_no = ?",
			projectID, taskNo).Scan(&sessionID, &runID); err != nil {
			return classifyNoRows(err)
		}
		payload, err := json.Marshal(map[string]any{
			"task_no": taskNo, "run_id": runID, "status": next,
		})
		if err != nil {
			return err
		}
		_, err = appendEventTx(ctx, tx, agent.AgentEventDraft{
			ID: eventID, ProjectID: projectID, SessionID: sessionID,
			EventType: "task." + string(next), SchemaVersion: 1,
			ActorKind: agent.EventActorSystem, ActorID: "sitecreator", CorrelationID: runID,
			Payload: payload, OccurredAt: time.Now().UTC(),
		})
		return err
	})
}

func (s *Store) RecoverInterruptedTaskLinks(ctx context.Context) ([]agent.AgentTaskLink, error) {
	if ctx == nil {
		return nil, fmt.Errorf("agentstore: RecoverInterruptedTaskLinks requires context")
	}
	recovered := make([]agent.AgentTaskLink, 0)
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx,
			"SELECT "+taskLinkColumns+" FROM sc_agent_task_link WHERE status IN (?, ?) ORDER BY created_at ASC",
			agent.AgentTaskPending, agent.AgentTaskRunning)
		if err != nil {
			return err
		}
		pending := make([]agent.AgentTaskLink, 0)
		for rows.Next() {
			link, err := scanTaskLink(rows)
			if err != nil {
				_ = rows.Close()
				return err
			}
			pending = append(pending, link)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, link := range pending {
			res, err := tx.ExecContext(ctx,
				"UPDATE sc_agent_task_link SET status = ?, updated_at = ? "+
					"WHERE project_id = ? AND task_no = ? AND status = ?",
				agent.AgentTaskInterrupted, db.NowText(), link.ProjectID, link.TaskNo, link.Status)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n == 0 {
				continue
			}
			payload, err := json.Marshal(map[string]any{
				"task_no": link.TaskNo, "run_id": link.RunID, "status": agent.AgentTaskInterrupted,
			})
			if err != nil {
				return err
			}
			eventID, err := newID("evt")
			if err != nil {
				return err
			}
			if _, err := appendEventTx(ctx, tx, agent.AgentEventDraft{
				ID: eventID, ProjectID: link.ProjectID, SessionID: link.SessionID,
				EventType: "task.interrupted", SchemaVersion: 1,
				ActorKind: agent.EventActorSystem, ActorID: "sitecreator", CorrelationID: link.RunID,
				Payload: payload, OccurredAt: time.Now().UTC(),
			}); err != nil {
				return err
			}
			link.Status = agent.AgentTaskInterrupted
			recovered = append(recovered, link)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("agentstore: recover interrupted task links: %w", err)
	}
	return recovered, nil
}
