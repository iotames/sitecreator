// Package codexcli 适配本机已安装的 Codex CLI（codex exec --json）。
// 只负责可执行文件探测、参数拼装、JSONL 事件解析与子进程生命周期控制，不持有业务状态。
package codexcli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultSandbox 固定为 workspace-write：模型生成的命令只能在 WorkDir 内写入。
	DefaultSandbox = "workspace-write"
	// DefaultTimeout 是单次运行的默认超时时间。
	DefaultTimeout = 10 * time.Minute
	// DefaultMaxOutputBytes 是 stdout 累计读取上限。
	DefaultMaxOutputBytes = 4 << 20
	// DefaultMaxStderrBytes 是 stderr 累计读取上限。
	DefaultMaxStderrBytes = 32 << 10
	maxLineBytes          = 1 << 20
	maxEvents             = 2000
)

// ErrExecutableNotFound 表示系统 PATH（及 CODEX_EXECUTABLE 覆盖）中找不到 codex。
var ErrExecutableNotFound = errors.New("codexcli: 未找到 codex 可执行文件")

// ErrOutputLimit 表示 codex 输出超过上限，运行被主动终止。
var ErrOutputLimit = errors.New("codexcli: codex 输出超过上限")

// Availability 描述本机 Codex CLI 的可用状态。
type Availability struct {
	Available  bool   `json:"available"`
	Version    string `json:"version,omitempty"`
	Executable string `json:"executable,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// Event 是 codex exec --json 的 JSONL 事件经归一化后的结构。
type Event struct {
	Type         string `json:"type"`
	ThreadID     string `json:"thread_id,omitempty"`
	ItemID       string `json:"item_id,omitempty"`
	ItemType     string `json:"item_type,omitempty"`
	Status       string `json:"status,omitempty"`
	Text         string `json:"text,omitempty"`
	Command      string `json:"command,omitempty"`
	Output       string `json:"output,omitempty"`
	ExitCode     *int   `json:"exit_code,omitempty"`
	Message      string `json:"message,omitempty"`
	InputTokens  int    `json:"input_tokens,omitempty"`
	OutputTokens int    `json:"output_tokens,omitempty"`
	Raw          string `json:"raw,omitempty"`
}

// Request 描述一次 codex exec 调用。
type Request struct {
	WorkDir   string
	Prompt    string
	Timeout   time.Duration
	Sandbox   string
	ExtraArgs []string
	Env       []string
	// OnEvent 在解析到每条事件时顺序回调；回调 panic 会被忽略，不影响子进程。
	OnEvent func(Event)
}

// Result 汇总一次 codex exec 的结果。
type Result struct {
	ThreadID     string
	FinalMessage string
	Events       []Event
	ExitCode     int
	Stderr       string
	Duration     time.Duration
}

// Runner 以子进程方式调用本机 codex。
type Runner struct {
	Executable     string
	Sandbox        string
	MaxOutputBytes int
	MaxStderrBytes int
}

// DefaultExecutable 依次检查 CODEX_EXECUTABLE 环境变量与 PATH 中的 codex。
func DefaultExecutable() (string, error) {
	if override := strings.TrimSpace(os.Getenv("CODEX_EXECUTABLE")); override != "" {
		return override, nil
	}
	path, err := exec.LookPath("codex")
	if err != nil {
		return "", ErrExecutableNotFound
	}
	return path, nil
}

// Probe 探测本机 codex 是否可用并返回版本；不以 `codex login status` 判死，
// 因为自定义 provider 配置下该命令可能显示未登录而 `codex exec` 实际可用。
func Probe(ctx context.Context) Availability {
	if ctx == nil {
		ctx = context.Background()
	}
	path, err := DefaultExecutable()
	if err != nil {
		return Availability{Reason: "未在系统 PATH 中找到 codex，请安装 Codex CLI 后重启服务"}
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, path, "--version")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return Availability{Executable: path, Reason: "codex --version 执行失败：" + err.Error()}
	}
	version := strings.TrimSpace(firstLine(out.String()))
	if version == "" {
		version = "unknown"
	}
	return Availability{Available: true, Version: version, Executable: path}
}

// Run 启动 `codex exec --json`，把 Prompt 经 stdin 传入（`-` 参数），逐行解析 JSONL 事件。
// 永远不会使用 danger-full-access；超时、取消或输出超限时终止整个进程树。
func (r *Runner) Run(ctx context.Context, req Request) (Result, error) {
	if ctx == nil {
		return Result{}, errors.New("codexcli: Run 需要 context")
	}
	started := time.Now()
	result := Result{ExitCode: -1}
	exe := strings.TrimSpace(r.Executable)
	if exe == "" {
		var err error
		exe, err = DefaultExecutable()
		if err != nil {
			return result, err
		}
	}
	workDir := strings.TrimSpace(req.WorkDir)
	if workDir == "" {
		return result, errors.New("codexcli: WorkDir 不能为空")
	}
	sandbox := strings.TrimSpace(req.Sandbox)
	if sandbox == "" {
		sandbox = strings.TrimSpace(r.Sandbox)
	}
	if sandbox == "" {
		sandbox = DefaultSandbox
	}
	if sandbox == "danger-full-access" {
		return result, errors.New("codexcli: 拒绝使用 danger-full-access 沙箱")
	}
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	maxOutput := r.MaxOutputBytes
	if maxOutput <= 0 {
		maxOutput = DefaultMaxOutputBytes
	}
	maxStderr := r.MaxStderrBytes
	if maxStderr <= 0 {
		maxStderr = DefaultMaxStderrBytes
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := []string{"exec", "--json", "--skip-git-repo-check", "-C", workDir, "-s", sandbox}
	args = append(args, req.ExtraArgs...)
	args = append(args, "-")
	cmd := exec.CommandContext(runCtx, exe, args...)
	cmd.Dir = workDir
	cmd.Stdin = strings.NewReader(req.Prompt)
	if len(req.Env) > 0 {
		cmd.Env = append(os.Environ(), req.Env...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return result, fmt.Errorf("codexcli: 创建 stdout 管道: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return result, fmt.Errorf("codexcli: 创建 stderr 管道: %w", err)
	}
	// 取消/超时时终止整个进程树（Windows 下 codex 会派生 shell 子进程）。
	cmd.Cancel = func() error { return killProcessTree(cmd) }
	cmd.WaitDelay = 5 * time.Second

	if err := cmd.Start(); err != nil {
		return result, fmt.Errorf("codexcli: 启动 codex 失败: %w", err)
	}

	var stderrBuf limitedBuffer
	stderrBuf.limit = maxStderr
	var stderrWG sync.WaitGroup
	stderrWG.Add(1)
	go func() {
		defer stderrWG.Done()
		_, _ = copyLimited(&stderrBuf, stderr, maxStderr)
	}()

	limitHit := false
	totalOut := 0
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
	for scanner.Scan() {
		line := scanner.Text()
		totalOut += len(line) + 1
		if totalOut > maxOutput {
			limitHit = true
			cancel()
			break
		}
		ev := ParseEvent(line)
		if ev.Type == "" {
			continue
		}
		if len(result.Events) < maxEvents {
			result.Events = append(result.Events, ev)
		}
		if ev.Type == "thread.started" && ev.ThreadID != "" {
			result.ThreadID = ev.ThreadID
		}
		if ev.Type == "item.completed" && ev.ItemType == "agent_message" && strings.TrimSpace(ev.Text) != "" {
			result.FinalMessage = ev.Text
		}
		if req.OnEvent != nil {
			notifyEvent(req.OnEvent, ev)
		}
	}
	scanErr := scanner.Err()

	waitErr := cmd.Wait()
	stderrWG.Wait()
	result.Stderr = strings.TrimSpace(stderrBuf.String())
	result.Duration = time.Since(started)
	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}

	if limitHit {
		return result, ErrOutputLimit
	}
	if runCtx.Err() != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return result, fmt.Errorf("codexcli: 运行超时（%s）: %w", timeout, context.DeadlineExceeded)
		}
		return result, fmt.Errorf("codexcli: 运行已取消: %w", ctx.Err())
	}
	if scanErr != nil && !errors.Is(scanErr, context.Canceled) {
		return result, fmt.Errorf("codexcli: 读取 codex 输出失败: %w", scanErr)
	}
	if msg := failureMessage(result.Events); msg != "" && result.FinalMessage == "" {
		return result, fmt.Errorf("codexcli: 运行失败: %s", truncate(msg, 500))
	}
	if waitErr != nil {
		detail := firstLine(result.Stderr)
		if detail != "" {
			return result, fmt.Errorf("codexcli: codex 退出异常（exit=%d）: %s", result.ExitCode, detail)
		}
		return result, fmt.Errorf("codexcli: codex 退出异常（exit=%d）: %w", result.ExitCode, waitErr)
	}
	return result, nil
}

// failureMessage 提取 turn.failed 或 error 事件中的可读失败原因。
func failureMessage(events []Event) string {
	for _, ev := range events {
		if ev.Type == "turn.failed" || ev.Type == "error" || (ev.Type == "item.completed" && ev.ItemType == "error") {
			msg := strings.TrimSpace(ev.Message)
			if msg == "" {
				msg = strings.TrimSpace(ev.Text)
			}
			if msg != "" {
				return msg
			}
		}
	}
	return ""
}

// ParseEvent 把一行 JSONL 解析为归一化事件；非法 JSON 返回 Type=unknown 且保留截断原文。
func ParseEvent(line string) Event {
	line = strings.TrimSpace(line)
	if line == "" {
		return Event{}
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return Event{Type: "unknown", Raw: truncate(line, 2000)}
	}
	ev := Event{Type: rawString(raw["type"])}
	switch ev.Type {
	case "thread.started":
		ev.ThreadID = rawString(raw["thread_id"])
	case "turn.completed":
		var usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		}
		if data, ok := raw["usage"]; ok && json.Unmarshal(data, &usage) == nil {
			ev.InputTokens = usage.InputTokens
			ev.OutputTokens = usage.OutputTokens
		}
	case "turn.failed", "error":
		ev.Message = firstNonEmpty(rawString(raw["message"]), rawString(raw["error"]))
		if errObj, ok := raw["error"]; ok {
			var nested struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(errObj, &nested) == nil && nested.Message != "" {
				ev.Message = nested.Message
			}
		}
	case "item.started", "item.completed":
		var item struct {
			ID               string `json:"id"`
			Type             string `json:"type"`
			Text             string `json:"text"`
			Message          string `json:"message"`
			Command          string `json:"command"`
			AggregatedOutput string `json:"aggregated_output"`
			Status           string `json:"status"`
			ExitCode         *int   `json:"exit_code"`
		}
		if data, ok := raw["item"]; ok && json.Unmarshal(data, &item) == nil {
			ev.ItemID = item.ID
			ev.ItemType = item.Type
			ev.Status = item.Status
			ev.Text = item.Text
			ev.Message = item.Message
			ev.Command = item.Command
			ev.Output = truncate(strings.TrimSpace(item.AggregatedOutput), 4000)
			ev.ExitCode = item.ExitCode
		}
	default:
		ev.Raw = truncate(line, 2000)
	}
	return ev
}

func rawString(data json.RawMessage) string {
	if len(data) == 0 {
		return ""
	}
	var value string
	if err := json.Unmarshal(data, &value); err == nil {
		return value
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func firstLine(text string) string {
	if index := strings.IndexByte(text, '\n'); index >= 0 {
		text = text[:index]
	}
	return strings.TrimSpace(text)
}

func truncate(text string, limit int) string {
	if limit <= 0 || len(text) <= limit {
		return text
	}
	return text[:limit] + "…(已截断)"
}

func notifyEvent(callback func(Event), ev Event) {
	defer func() { _ = recover() }()
	callback(ev)
}

// limitedBuffer 是带上限的字节缓冲；超限部分被丢弃并标记 truncated。
type limitedBuffer struct {
	buf       []byte
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(b.buf) < b.limit {
		room := b.limit - len(b.buf)
		if len(p) > room {
			b.buf = append(b.buf, p[:room]...)
			b.truncated = true
		} else {
			b.buf = append(b.buf, p...)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	if b.truncated {
		return string(b.buf) + "\n…(已截断)"
	}
	return string(b.buf)
}

func copyLimited(dst *limitedBuffer, src interface{ Read([]byte) (int, error) }, limit int) (int64, error) {
	buf := make([]byte, 4096)
	var total int64
	for {
		n, err := src.Read(buf)
		if n > 0 {
			_, _ = dst.Write(buf[:n])
			total += int64(n)
			if total >= int64(limit) {
				break
			}
		}
		if err != nil {
			return total, nil
		}
	}
	return total, nil
}
