package codexcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("CODEXCLI_HELPER") == "1" {
		helperMain()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// helperMain 模拟 codex exec --json 子进程：从 stdin 读 prompt，按模式输出 JSONL。
func helperMain() {
	prompt, _ := io.ReadAll(os.Stdin)
	mode := os.Getenv("CODEXCLI_HELPER_MODE")
	switch mode {
	case "success":
		fmt.Println(`{"type":"thread.started","thread_id":"thread-test-1"}`)
		fmt.Println(`{"type":"turn.started"}`)
		fmt.Println(`{"type":"item.started","item":{"id":"item_0","type":"command_execution","command":"echo hi","aggregated_output":"","exit_code":null,"status":"in_progress"}}`)
		fmt.Println(`{"type":"item.completed","item":{"id":"item_0","type":"command_execution","command":"echo hi","aggregated_output":"hi\n","exit_code":0,"status":"completed"}}`)
		fmt.Printf("{\"type\":\"item.completed\",\"item\":{\"id\":\"item_1\",\"type\":\"agent_message\",\"text\":\"已处理：%s\"}}"+"\n", strings.TrimSpace(string(prompt)))
		fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":120,"output_tokens":8}}`)
	case "fail":
		fmt.Println(`{"type":"thread.started","thread_id":"thread-fail"}`)
		fmt.Println(`{"type":"turn.failed","message":"model unavailable"}`)
		os.Exit(1)
	case "exit1":
		fmt.Println(`{"type":"thread.started","thread_id":"thread-exit"}`)
		fmt.Fprintln(os.Stderr, "boom: something broke")
		os.Exit(1)
	case "slow":
		fmt.Println(`{"type":"thread.started","thread_id":"thread-slow"}`)
		_ = os.Stdout.Sync()
		time.Sleep(30 * time.Second)
	case "noise":
		fmt.Println("not-json-line")
		fmt.Println(`{"type":"mystery.event","foo":1}`)
		fmt.Println(`{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":2}}`)
	default:
		fmt.Fprintln(os.Stderr, "unknown helper mode")
		os.Exit(2)
	}
}

func TestParseEventNormalizesItemTypes(t *testing.T) {
	ev := ParseEvent(`{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"a\n","exit_code":0,"status":"completed"}}`)
	if ev.Type != "item.completed" || ev.ItemType != "command_execution" || ev.Command != "ls" || ev.Status != "completed" {
		t.Fatalf("unexpected event: %#v", ev)
	}
	if ev.ExitCode == nil || *ev.ExitCode != 0 {
		t.Fatalf("exit code not parsed: %#v", ev.ExitCode)
	}
	ev = ParseEvent(`{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"你好"}}`)
	if ev.ItemType != "agent_message" || ev.Text != "你好" {
		t.Fatalf("agent message not parsed: %#v", ev)
	}
	ev = ParseEvent(`{"type":"thread.started","thread_id":"t-1"}`)
	if ev.ThreadID != "t-1" {
		t.Fatalf("thread id not parsed: %#v", ev)
	}
	ev = ParseEvent(`{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":2}}`)
	if ev.InputTokens != 10 || ev.OutputTokens != 2 {
		t.Fatalf("usage not parsed: %#v", ev)
	}
	ev = ParseEvent(`{"type":"turn.failed","message":"nope"}`)
	if ev.Message != "nope" {
		t.Fatalf("failure message not parsed: %#v", ev)
	}
	ev = ParseEvent("plain text")
	if ev.Type != "unknown" || ev.Raw != "plain text" {
		t.Fatalf("unknown line should be preserved: %#v", ev)
	}
	if ev := ParseEvent("   "); ev.Type != "" {
		t.Fatalf("blank line should be skipped: %#v", ev)
	}
}

func TestRunnerParsesEventsAndFinalMessage(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "success")
	workDir := t.TempDir()
	runner := &Runner{Executable: os.Args[0]}
	var seen []Event
	res, err := runner.Run(context.Background(), Request{
		WorkDir: workDir, Prompt: "你好", OnEvent: func(ev Event) { seen = append(seen, ev) },
	})
	if err != nil {
		t.Fatalf("run failed: %v (stderr=%s)", err, res.Stderr)
	}
	if res.ThreadID != "thread-test-1" {
		t.Fatalf("thread id = %q", res.ThreadID)
	}
	if !strings.Contains(res.FinalMessage, "已处理：你好") {
		t.Fatalf("final message = %q", res.FinalMessage)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit code = %d", res.ExitCode)
	}
	if len(seen) < 5 || len(res.Events) != len(seen) {
		t.Fatalf("events seen=%d stored=%d", len(seen), len(res.Events))
	}
	var commandEvent bool
	for _, ev := range res.Events {
		if ev.ItemType == "command_execution" && ev.Command == "echo hi" {
			commandEvent = true
		}
	}
	if !commandEvent {
		t.Fatal("command_execution event missing")
	}
}

func TestRunnerReportsFailureAndExitCode(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "fail")
	runner := &Runner{Executable: os.Args[0]}
	res, err := runner.Run(context.Background(), Request{WorkDir: t.TempDir(), Prompt: "x"})
	if err == nil {
		t.Fatalf("expected failure, got %#v", res)
	}
	if !strings.Contains(err.Error(), "model unavailable") {
		t.Fatalf("error should carry failure message: %v", err)
	}
}

func TestRunnerReportsStderrOnNonZeroExit(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "exit1")
	runner := &Runner{Executable: os.Args[0]}
	res, err := runner.Run(context.Background(), Request{WorkDir: t.TempDir(), Prompt: "x"})
	if err == nil || !strings.Contains(err.Error(), "boom: something broke") {
		t.Fatalf("expected stderr in error, got err=%v res=%#v", err, res)
	}
	if res.ExitCode != 1 {
		t.Fatalf("exit code = %d, want 1", res.ExitCode)
	}
}

func TestRunnerCancelsLongRun(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "slow")
	runner := &Runner{Executable: os.Args[0]}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(150 * time.Millisecond)
		cancel()
	}()
	started := time.Now()
	_, err := runner.Run(ctx, Request{WorkDir: t.TempDir(), Prompt: "x", Timeout: 20 * time.Second})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if time.Since(started) > 10*time.Second {
		t.Fatalf("cancel took too long: %s", time.Since(started))
	}
}

func TestRunnerTimeout(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "slow")
	runner := &Runner{Executable: os.Args[0]}
	_, err := runner.Run(context.Background(), Request{WorkDir: t.TempDir(), Prompt: "x", Timeout: 300 * time.Millisecond})
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
}

func TestRunnerRejectsDangerousSandbox(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "success")
	runner := &Runner{Executable: os.Args[0]}
	_, err := runner.Run(context.Background(), Request{WorkDir: t.TempDir(), Prompt: "x", Sandbox: "danger-full-access"})
	if err == nil || !strings.Contains(err.Error(), "danger-full-access") {
		t.Fatalf("expected sandbox rejection, got %v", err)
	}
}

func TestRunnerKeepsUnknownLinesAndEventCap(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "noise")
	runner := &Runner{Executable: os.Args[0]}
	res, err := runner.Run(context.Background(), Request{WorkDir: t.TempDir(), Prompt: "x"})
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if len(res.Events) != 3 {
		t.Fatalf("events = %d, want 3: %#v", len(res.Events), res.Events)
	}
	if res.Events[0].Type != "unknown" || res.Events[1].Type != "mystery.event" {
		t.Fatalf("unexpected event types: %#v", res.Events)
	}
}

func TestRunnerOutputLimitStopsRun(t *testing.T) {
	t.Setenv("CODEXCLI_HELPER", "1")
	t.Setenv("CODEXCLI_HELPER_MODE", "success")
	runner := &Runner{Executable: os.Args[0], MaxOutputBytes: 64}
	_, err := runner.Run(context.Background(), Request{WorkDir: t.TempDir(), Prompt: "x"})
	if !errors.Is(err, ErrOutputLimit) {
		t.Fatalf("expected output limit error, got %v", err)
	}
}
