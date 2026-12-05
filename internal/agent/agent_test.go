package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestParseClaudeStream(t *testing.T) {
	lines := []string{
		`{"type":"system","subtype":"init","session_id":"sess-claude-42"}`,
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"Inspect routes first."},{"type":"tool_use","id":"tu-1","name":"Read","input":{"file_path":"internal/api/routes.go"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tu-1","content":"package api"}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Added rate limiting middleware."}]}}`,
		`{"type":"result","session_id":"sess-claude-42","result":"Added rate limiting middleware."}`,
	}

	var events []Event
	parse := newClaudeParser()
	for _, l := range lines {
		parse(l, func(e Event) { events = append(events, e) })
	}

	var gotSession, gotThinking, gotText, gotToolStart, gotToolEnd bool
	for _, e := range events {
		switch e.Kind {
		case EventSession:
			if e.SessionID == "sess-claude-42" {
				gotSession = true
			}
		case EventThinking:
			if strings.Contains(e.Text, "Inspect routes") {
				gotThinking = true
			}
		case EventText:
			if strings.Contains(e.Text, "Added rate limiting") {
				gotText = true
			}
		case EventToolStart:
			if e.ToolID == "tu-1" && e.ToolKind == "file" {
				gotToolStart = true
			}
		case EventToolEnd:
			if e.ToolID == "tu-1" && strings.Contains(e.ToolDetail, "package api") {
				gotToolEnd = true
			}
		}
	}
	if !gotSession || !gotThinking || !gotText || !gotToolStart || !gotToolEnd {
		t.Fatalf("missing expected Claude events: session=%v thinking=%v text=%v toolStart=%v toolEnd=%v",
			gotSession, gotThinking, gotText, gotToolStart, gotToolEnd)
	}
}

func TestParseCodexStream(t *testing.T) {
	lines := []string{
		`{"type":"thread.started","thread_id":"codex-th-99"}`,
		`{"type":"item.started","item":{"id":"cmd-1","type":"command_execution","command":"go test ./..."}}`,
		`{"type":"item.completed","item":{"id":"cmd-1","type":"command_execution","command":"go test ./...","aggregated_output":"ok demo 0.1s","exit_code":0}}`,
		`{"type":"item.completed","item":{"id":"r-1","type":"reasoning","text":"All checks pass."}}`,
		`{"type":"item.completed","item":{"id":"m-1","type":"agent_message","text":"Patched singleflight lock."}}`,
	}

	var events []Event
	parse := newCodexParser()
	for _, l := range lines {
		parse(l, func(e Event) { events = append(events, e) })
	}

	var gotSession, gotToolStart, gotToolEnd, gotThinking, gotText bool
	for _, e := range events {
		switch e.Kind {
		case EventSession:
			gotSession = e.SessionID == "codex-th-99"
		case EventToolStart:
			gotToolStart = e.ToolID == "cmd-1" && e.ToolKind == "search"
		case EventToolEnd:
			gotToolEnd = e.ToolID == "cmd-1" && e.ToolExitCode != nil && *e.ToolExitCode == 0 && strings.Contains(e.ToolDetail, "ok")
		case EventThinking:
			gotThinking = strings.Contains(e.Text, "All checks pass")
		case EventText:
			gotText = strings.Contains(e.Text, "Patched singleflight")
		}
	}
	if !gotSession || !gotToolStart || !gotToolEnd || !gotThinking || !gotText {
		t.Fatalf("missing expected Codex events: session=%v toolStart=%v toolEnd=%v thinking=%v text=%v",
			gotSession, gotToolStart, gotToolEnd, gotThinking, gotText)
	}
}

func TestParseAntigravityStream(t *testing.T) {
	lines := []string{
		`{"event":"init","conversation_id":"agy-conv-7","init":{"cwd":"/tmp/demo"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"agy-conv-7","step_index":0,"state":"DONE","step_type":"user_input"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"agy-conv-7","step_index":1,"state":"DONE","step_type":"agent_response","duration_seconds":2.4,"usage":{"thinking_tokens":120}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"agy-conv-7","step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"edit_file","tool_info":{"name":"edit_file","parameters":{"Path":"DataTable.tsx"}}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"agy-conv-7","step_index":2,"state":"DONE","step_type":"tool","tool_name":"edit_file","duration_seconds":0.4,"tool_info":{"name":"edit_file","parameters":{"Path":"DataTable.tsx"},"output":"Updated 1 line"}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"agy-conv-7","step_index":3,"state":"ACTIVE","step_type":"agent_response","text_delta":"Replaced hardcoded borders."}}`,
		`{"event":"result","result":{"conversation_id":"agy-conv-7","status":"SUCCESS","response":"Replaced hardcoded borders.\n","duration_seconds":3.1,"num_turns":1,"usage":{"total_tokens":1400}}}`,
	}

	var events []Event
	parse := newAntigravityParser()
	for _, l := range lines {
		parse(l, func(e Event) { events = append(events, e) })
	}

	var gotSession, gotThinking, gotToolStart, gotToolEnd bool
	var textOut string
	for _, e := range events {
		switch e.Kind {
		case EventSession:
			gotSession = e.SessionID == "agy-conv-7"
		case EventThinking:
			if strings.Contains(e.Text, "120 thinking tokens") {
				gotThinking = true
			}
		case EventToolStart:
			gotToolStart = e.ToolID == "agy-step-2" && e.ToolKind == "edit" && strings.Contains(e.ToolLabel, "DataTable.tsx")
		case EventToolEnd:
			gotToolEnd = e.ToolID == "agy-step-2" && e.ToolMeta == "0.4s" && strings.Contains(e.ToolDetail, "Updated 1 line")
		case EventText:
			textOut += e.Text
		}
	}
	if textOut != "Replaced hardcoded borders." {
		t.Fatalf("expected clean streamed text without duplicate result or raw JSON, got %q", textOut)
	}
	if !gotSession || !gotThinking || !gotToolStart || !gotToolEnd {
		t.Fatalf("missing expected Antigravity events: session=%v thinking=%v toolStart=%v toolEnd=%v",
			gotSession, gotThinking, gotToolStart, gotToolEnd)
	}
}

func TestHookServerBlockingApproval(t *testing.T) {
	hookCh := make(chan HookEvent, 1)
	hs, err := StartHookServer("0", func(ev HookEvent) {
		hookCh <- ev
	})
	if err != nil {
		t.Fatalf("StartHookServer failed: %v", err)
	}
	defer hs.Close()

	respCh := make(chan string, 1)
	go func() {
		body := `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git push -u origin feat/demo"}}`
		resp, err := http.Post(hs.ThreadURL("th-1")+"?wait=1", "application/json", bytes.NewBufferString(body))
		if err != nil {
			respCh <- "err:" + err.Error()
			return
		}
		defer resp.Body.Close()
		var out map[string]string
		_ = json.NewDecoder(resp.Body).Decode(&out)
		respCh <- out["decision"]
	}()

	select {
	case ev := <-hookCh:
		if ev.ThreadID != "th-1" || ev.Command != "git push -u origin feat/demo" {
			t.Fatalf("unexpected hook event: %+v", ev)
		}
		if !hs.ResolveApproval(ev.ApprovalID, true) {
			t.Fatalf("expected ResolveApproval to unblock waiter")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for hook callback")
	}

	select {
	case decision := <-respCh:
		if decision != "approve" {
			t.Fatalf("expected approve decision, got %q", decision)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for HTTP response")
	}
}

func TestSubprocessCancel(t *testing.T) {
	h, err := startSubprocess(
		context.Background(),
		"/bin/sh",
		[]string{"-c", "echo started; sleep 10"},
		RunRequest{},
		func(line string, emit func(Event)) {
			emit(Event{Kind: EventText, Text: line})
		},
		func(Event) {},
	)
	if err != nil {
		t.Fatalf("startSubprocess failed: %v", err)
	}
	h.Cancel()
	select {
	case <-h.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("subprocess did not terminate promptly after Cancel")
	}
}

func TestBuildInteractiveCommand(t *testing.T) {
	cases := []struct {
		name     string
		req      RunRequest
		wantCmd  string
		wantPart string
	}{
		{
			name: "claude-resume-auto",
			req: RunRequest{
				Provider:  ProviderClaude,
				SessionID: "sess-123",
				Model:     "opus",
				Effort:    "xhigh",
				Mode:      ModeClaudeAuto,
			},
			wantCmd:  "claude --resume sess-123 --model opus --effort xhigh --permission-mode auto",
			wantPart: "--effort xhigh",
		},
		{
			name: "claude-bypass",
			req: RunRequest{
				Provider: ProviderClaude,
				Mode:     ModeClaudeBypass,
			},
			wantCmd:  "claude --permission-mode bypassPermissions",
			wantPart: "bypassPermissions",
		},
		{
			name: "codex-bypass",
			req: RunRequest{
				Provider: ProviderCodex,
				Mode:     ModeCodexBypass,
			},
			wantCmd:  "codex --dangerously-bypass-approvals-and-sandbox",
			wantPart: "--dangerously-bypass-approvals-and-sandbox",
		},
		{
			name: "agy-bypass",
			req: RunRequest{
				Provider: ProviderAntigravity,
				Mode:     ModeAgyBypass,
			},
			wantCmd:  "agy --dangerously-skip-permissions",
			wantPart: "--dangerously-skip-permissions",
		},
		{
			name: "codex-resume-plan",
			req: RunRequest{
				Provider:     ProviderCodex,
				WorktreePath: "/tmp/wt-demo",
				SessionID:    "thread-456",
				Model:        "gpt-5.4",
				Effort:       "high",
				Mode:         ModePlan,
			},
			wantCmd:  `codex resume -C /tmp/wt-demo -m gpt-5.4 -c model_reasoning_effort="high" -s read-only thread-456`,
			wantPart: `model_reasoning_effort="high"`,
		},
		{
			name: "agy-fresh-auto",
			req: RunRequest{
				Provider: ProviderAntigravity,
				Mode:     ModeAuto,
			},
			wantCmd:  "agy --mode auto",
			wantPart: "--mode auto",
		},
		{
			name: "agy-resume-ask",
			req: RunRequest{
				Provider:  ProviderAntigravity,
				SessionID: "conv-789",
				Model:     "gemini-4-neon-high",
				Mode:      ModeAsk,
			},
			wantCmd:  "agy --conversation conv-789 --model gemini-4-neon-high --mode accept-edits",
			wantPart: "--model gemini-4-neon-high",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec, err := BuildInteractiveCommand(tc.req, false)
			if err != nil {
				t.Fatalf("BuildInteractiveCommand failed: %v", err)
			}
			if spec.Display != tc.wantCmd {
				t.Fatalf("expected display %q, got %q", tc.wantCmd, spec.Display)
			}
			if !strings.Contains(strings.Join(spec.Command, " "), tc.wantPart) {
				t.Fatalf("expected command %v to contain %q", spec.Command, tc.wantPart)
			}
		})
	}
}

func TestParseTabModels(t *testing.T) {
	raw := "Fetching available models...\n" +
		"gemini-4-neon-high\tGemini 4 Neon (High)\n" +
		"gemini-4-neon-xhigh\tGemini 4 Neon (XHigh)\n" +
		"gemini-4-neon-low\tGemini 4 Neon (Low)\n" +
		"gemini-4-neon-medium\tGemini 4 Neon (Medium)\n" +
		"claude-sonnet-5-5-medium\tClaude Sonnet 5.5 (Medium)\n" +
		"claude-sonnet-5-5-high\tClaude Sonnet 5.5 (High)\n"
	got := ParseTabModels(raw)
	if len(got) != 2 {
		t.Fatalf("expected 2 grouped model families, got %d (%+v)", len(got), got)
	}
	if got[0].Label != "Gemini 4 Neon" || got[0].IconKind != "gemini" || len(got[0].Efforts) != 4 {
		t.Fatalf("unexpected Gemini group: %+v", got[0])
	}
	if got[0].Efforts[0].Level != "low" || got[0].Efforts[1].Level != "medium" || got[0].Efforts[2].Level != "high" || got[0].Efforts[3].Level != "xhigh" {
		t.Fatalf("expected efforts sorted Low->Medium->High->Extra High, got %+v", got[0].Efforts)
	}
	if got[1].Label != "Claude Sonnet 5.5" || got[1].IconKind != "claude" || len(got[1].Efforts) != 2 {
		t.Fatalf("unexpected Claude group: %+v", got[1])
	}
}

func TestParseCodexModelsCache(t *testing.T) {
	raw := []byte(`{
		"models": [
			{"slug":"alpha-2","display_name":"Alpha 2","visibility":"list","priority":2,"default_reasoning_level":"medium","supported_reasoning_levels":[{"effort":"high"},{"effort":"low"},{"effort":"ultra"}]},
			{"slug":"hidden-1","display_name":"Hidden","visibility":"hide","priority":0,"default_reasoning_level":"low","supported_reasoning_levels":[]},
			{"slug":"alpha-1","display_name":"Alpha 1","visibility":"list","priority":1,"default_reasoning_level":"low","supported_reasoning_levels":[{"effort":"low"},{"effort":"xhigh"},{"effort":"max"}]}
		]
	}`)
	got, err := ParseCodexModelsCache(raw)
	if err != nil {
		t.Fatalf("ParseCodexModelsCache failed: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 visible models, got %d (%+v)", len(got), got)
	}
	if got[0].ID != "alpha-1" || got[1].ID != "alpha-2" {
		t.Fatalf("expected priority ordering [alpha-1, alpha-2], got %+v", got)
	}
	if len(got[1].Efforts) != 3 || got[1].Efforts[0].Level != "low" || got[1].Efforts[2].Level != "ultra" {
		t.Fatalf("expected sorted efforts ending in ultra, got %+v", got[1].Efforts)
	}
}

func TestBuildCodexArgsAutoHasNoConflictingSandbox(t *testing.T) {
	args := buildCodexArgs(RunRequest{
		Provider:     ProviderCodex,
		WorktreePath: "/tmp/wt",
		Mode:         ModeAuto,
		Prompt:       "fix bug",
	})
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--approve-for-me") {
		t.Fatalf("expected --approve-for-me in auto mode args: %v", args)
	}
	if strings.Contains(joined, " -s ") || strings.Contains(joined, "--sandbox") {
		t.Fatalf("codex auto mode must not pass -s/--sandbox alongside --approve-for-me: %v", args)
	}

	if got := summarizeStderr([]string{
		"error: the argument '--approve-for-me' cannot be used with '--sandbox <SANDBOX_MODE>'",
		"For more information, try '--help'.",
	}); !strings.Contains(got, "cannot be used with") {
		t.Fatalf("expected summarizeStderr to surface the error line, got %q", got)
	}
}

func TestBuildAntigravityArgsAttachesPromptToPrintFlag(t *testing.T) {
	args := buildAntigravityArgs(RunRequest{
		Provider:  ProviderAntigravity,
		SessionID: "conv-1",
		Model:     "gemini-4-neon-high",
		Effort:    "high",
		Mode:      ModeAuto,
		Prompt:    "-check flags",
	})
	if len(args) == 0 || args[len(args)-1] != "-p=-check flags" {
		t.Fatalf("expected final arg to be -p=<prompt>, got %v", args)
	}
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "-p" {
			t.Fatalf("must not emit bare -p before other flags: %v", args)
		}
	}
}

func TestStartSubprocessRejectsMissingWorktreeDir(t *testing.T) {
	missing := t.TempDir() + "/does-not-exist"
	_, err := startSubprocess(context.Background(), "/bin/sh", []string{"-c", "pwd"}, RunRequest{
		Provider:     ProviderCodex,
		WorktreePath: missing,
		Prompt:       "hi",
	}, func(string, func(Event)) {}, nil)
	if err == nil {
		t.Fatalf("expected startSubprocess to reject nonexistent WorktreePath %q instead of falling back to process CWD", missing)
	}
}

func TestParsersPreserveMultilineOutputAndExitCodes(t *testing.T) {
	// 1. Codex command_execution preserves multiline output and structured ExitCode.
	codexParse := newCodexParser()
	var codexEvs []Event
	codexParse(`{"type":"item.completed","item":{"id":"cmd-1","type":"command_execution","command":"go test ./...","aggregated_output":"ok\tcove/internal/git\t0.4s\nFAIL\tcove/internal/ui\t1.2s","exit_code":1}}`, func(ev Event) {
		codexEvs = append(codexEvs, ev)
	})
	if len(codexEvs) != 1 || codexEvs[0].ToolExitCode == nil || *codexEvs[0].ToolExitCode != 1 {
		t.Fatalf("expected Codex ToolExitCode=1, got %+v", codexEvs)
	}
	if !strings.Contains(codexEvs[0].ToolDetail, "\nFAIL\t") {
		t.Fatalf("expected multiline Codex output preserved, got %q", codexEvs[0].ToolDetail)
	}

	// 2. Claude tool_result preserves multiline file contents and extracts command exit code.
	claudeParse := newClaudeParser()
	var claudeEvs []Event
	claudeParse(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"1: package main\n2: func main() {}\nCommand exited with code 0"}]}}`, func(ev Event) {
		claudeEvs = append(claudeEvs, ev)
	})
	if len(claudeEvs) != 1 || claudeEvs[0].ToolExitCode == nil || *claudeEvs[0].ToolExitCode != 0 {
		t.Fatalf("expected Claude ToolExitCode=0, got %+v", claudeEvs)
	}
	if !strings.Contains(claudeEvs[0].ToolDetail, "\n2: func main()") {
		t.Fatalf("expected multiline Claude tool_result preserved, got %q", claudeEvs[0].ToolDetail)
	}
}
