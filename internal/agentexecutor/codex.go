// Package agentexecutor adapts concrete agent providers to the provider-neutral
// lib/agent Executor contract.
package agentexecutor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/iotames/sitecreator/lib/agent"
	"github.com/iotames/sitecreator/lib/codexcli"
)

const (
	CodexExecutorKey          = "codex.cli"
	codexExecutorVersion      = "1.0.0"
	codexDefaultTimeout       = 10 * time.Minute
	codexMaxTimeout           = 30 * time.Minute
	codexMaxEventTextBytes    = 4000
	codexMaxEventCommandBytes = 2000
)

// CodexRunner is the narrow subprocess seam used by the Codex executor.
// The production implementation is *codexcli.Runner; tests may substitute it.
type CodexRunner interface {
	Run(context.Context, codexcli.Request) (codexcli.Result, error)
}

// CodexOptions configures the built-in Codex CLI executor adapter.
type CodexOptions struct {
	WorkDir string
	Runner  CodexRunner
	Probe   func(context.Context) codexcli.Availability
}

// CodexExecutor executes runs through `codex exec --json` in workspace-write mode.
// Missing local CLI availability does not block the platform from starting: runs fail
// explicitly when the adapter is invoked without a usable executable.
type CodexExecutor struct {
	workDir string
	runner  CodexRunner
	probe   func(context.Context) codexcli.Availability

	mu           sync.RWMutex
	probed       bool
	availability codexcli.Availability
}

func NewCodex(options CodexOptions) *CodexExecutor {
	runner := options.Runner
	if runner == nil {
		runner = &codexcli.Runner{}
	}
	probe := options.Probe
	if probe == nil {
		probe = codexcli.Probe
	}
	return &CodexExecutor{
		workDir: strings.TrimSpace(options.WorkDir),
		runner:  runner,
		probe:   probe,
	}
}

func (e *CodexExecutor) Spec() agent.ExecutorSpec {
	return agent.ExecutorSpec{
		Key:                  CodexExecutorKey,
		Version:              codexExecutorVersion,
		Description:          "Local Codex CLI executor (codex exec --json, workspace-write)",
		Capabilities:         []string{"text", "streaming", "workspace_write"},
		MaxConcurrentRuns:    1,
		DefaultTimeoutMillis: codexDefaultTimeout.Milliseconds(),
		MaxTimeoutMillis:     codexMaxTimeout.Milliseconds(),
	}
}

// Start probes the local executable and records availability without failing platform
// startup; the adapter must remain visible in the frozen executor catalog.
func (e *CodexExecutor) Start(ctx context.Context) error {
	availability := e.probe(ctx)
	e.mu.Lock()
	e.probed = true
	e.availability = availability
	e.mu.Unlock()
	return nil
}

func (e *CodexExecutor) Ready(context.Context) error { return nil }

func (e *CodexExecutor) Stop(context.Context) error { return nil }

// Availability returns the latest probe result, refreshing it when Start was not called.
func (e *CodexExecutor) Availability(ctx context.Context) codexcli.Availability {
	e.mu.RLock()
	probed, availability := e.probed, e.availability
	e.mu.RUnlock()
	if probed {
		return availability
	}
	return e.probe(ctx)
}

func (e *CodexExecutor) Execute(ctx context.Context, request agent.ExecutionRequest) (agent.ExecutionResult, error) {
	if ctx == nil {
		return agent.ExecutionResult{}, fmt.Errorf("agentexecutor: codex run requires context")
	}
	workDir := strings.TrimSpace(request.WorkDir)
	if workDir == "" {
		workDir = e.workDir
	}
	if workDir == "" {
		return agent.ExecutionResult{}, fmt.Errorf("agentexecutor: codex work directory is not configured")
	}
	if strings.TrimSpace(request.Input) == "" {
		return agent.ExecutionResult{}, fmt.Errorf("agentexecutor: codex prompt cannot be empty")
	}
	e.mu.RLock()
	probed, availability := e.probed, e.availability
	e.mu.RUnlock()
	if probed && !availability.Available && availability.Reason != "" {
		return agent.ExecutionResult{}, fmt.Errorf("agentexecutor: codex is unavailable: %s", availability.Reason)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var sinkErr error
	var sinkOnce sync.Once
	recordSinkErr := func(err error) {
		sinkOnce.Do(func() {
			sinkErr = err
			cancel()
		})
	}

	result, err := e.runner.Run(runCtx, codexcli.Request{
		WorkDir: workDir,
		Prompt:  request.Input,
		Sandbox: codexcli.DefaultSandbox,
		OnEvent: func(event codexcli.Event) {
			if request.EventSink == nil {
				return
			}
			payload, marshalErr := codexEventPayload(event, workDir)
			if marshalErr != nil {
				recordSinkErr(marshalErr)
				return
			}
			if emitErr := request.EventSink.Emit(runCtx, agent.ExecutionEvent{
				Type:    codexEventType(event.Type),
				Payload: payload,
			}); emitErr != nil {
				recordSinkErr(emitErr)
			}
		},
	})
	if sinkErr != nil {
		return agent.ExecutionResult{}, sinkErr
	}
	if err != nil {
		return agent.ExecutionResult{}, err
	}
	return agent.ExecutionResult{Output: result.FinalMessage}, nil
}

func codexEventType(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return "codex.event"
	}
	var normalized strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			normalized.WriteRune(r)
		}
	}
	if normalized.Len() == 0 {
		return "codex.event"
	}
	return "codex." + normalized.String()
}

func codexEventPayload(event codexcli.Event, workDir string) (json.RawMessage, error) {
	payload := map[string]any{
		"source": "codex_cli",
		"type":   codexcliRedact(event.Type, workDir),
	}
	if event.ThreadID != "" {
		payload["thread_id"] = event.ThreadID
	}
	if event.ItemID != "" {
		payload["item_id"] = event.ItemID
	}
	if event.ItemType != "" {
		payload["item_type"] = event.ItemType
	}
	if event.Status != "" {
		payload["status"] = event.Status
	}
	if event.Text != "" {
		payload["text"] = truncateRedacted(event.Text, workDir, codexMaxEventTextBytes)
	}
	if event.Message != "" {
		payload["message"] = truncateRedacted(event.Message, workDir, codexMaxEventTextBytes)
	}
	if event.Command != "" {
		payload["command"] = truncateRedacted(event.Command, workDir, codexMaxEventCommandBytes)
	}
	if event.Output != "" {
		payload["output"] = truncateRedacted(event.Output, workDir, codexMaxEventTextBytes)
	}
	if event.ExitCode != nil {
		payload["exit_code"] = *event.ExitCode
	}
	if event.InputTokens > 0 {
		payload["input_tokens"] = event.InputTokens
	}
	if event.OutputTokens > 0 {
		payload["output_tokens"] = event.OutputTokens
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("agentexecutor: encode codex event: %w", err)
	}
	if len(encoded) > agent.MaxAgentEventPayloadBytes {
		return nil, fmt.Errorf("agentexecutor: codex event exceeds %d bytes", agent.MaxAgentEventPayloadBytes)
	}
	return encoded, nil
}

func truncateRedacted(value, workDir string, limit int) string {
	value = codexcliRedact(value, workDir)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	cut := limit
	for cut > 0 && (value[cut]&0xC0) == 0x80 {
		cut--
	}
	return value[:cut] + "…"
}

func codexcliRedact(value, workDir string) string {
	value = strings.TrimSpace(value)
	if workDir = strings.TrimSpace(workDir); workDir != "" {
		normalized := strings.ReplaceAll(workDir, "\\", "/")
		value = strings.ReplaceAll(value, normalized, "[workspace]")
		value = strings.ReplaceAll(value, workDir, "[workspace]")
	}
	return value
}

var _ agent.Executor = (*CodexExecutor)(nil)
var _ agent.ExecutorLifecycle = (*CodexExecutor)(nil)
