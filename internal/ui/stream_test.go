package coveui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cove/internal/agent"
	"cove/internal/config"
)

type streamRunner chan func(agent.Event)

func (r streamRunner) Start(_ context.Context, _ agent.RunRequest, emit func(agent.Event)) (*agent.RunHandle, error) {
	r <- emit
	return agent.NewRunHandle(func() {}, make(chan struct{})), nil
}

func TestSupersededTurnEvents(t *testing.T) {
	a := &App{}
	a.DisableLiveTerminal()
	runner := make(streamRunner, 2)
	a.Runner = runner
	th := &Thread{IsDemo: true}
	old, current := &Message{}, &Message{}
	awaitStart := func() func(agent.Event) {
		t.Helper()
		select {
		case emit := <-runner:
			return emit
		case <-time.After(3 * time.Second):
			t.Fatal("runner did not start")
			return nil
		}
	}
	a.launchAgentTurn(th, old, "one")
	emitOld := awaitStart()
	a.launchAgentTurn(th, current, "two")
	emitCurrent := awaitStart()
	active := th.RunHandle
	emitOld(agent.Event{Kind: agent.EventSession, SessionID: "stale-session"})
	emitOld(agent.Event{Kind: agent.EventDone})
	if th.RunHandle != active || th.Status != StatusRunning || th.SessionID != "" || old.ThinkingLive {
		t.Fatalf("superseded turn changed current state: thread status %v, session %q, old live %v", th.Status, th.SessionID, old.ThinkingLive)
	}
	emitCurrent(agent.Event{Kind: agent.EventDone})
	if th.RunHandle != nil || current.ThinkingLive {
		t.Fatal("current turn did not finish")
	}
}

func TestToolCompletionUsesItsID(t *testing.T) {
	a := &App{}
	a.DisableLiveTerminal()
	th := &Thread{IsDemo: true}
	msg := &Message{}
	emit := func(ev agent.Event) { a.applyAgentEvent(th, msg, ev, nil, false) }
	emit(agent.Event{Kind: agent.EventToolStart, ToolID: "shell", ToolLabel: "Synthetic command"})
	emit(agent.Event{Kind: agent.EventToolUpdate, ToolID: "unknown", ToolLabel: "Another tool's update"})
	emit(agent.Event{Kind: agent.EventToolEnd, ToolID: "patch", ToolKind: "edit", ToolLabel: "Edited example.go"})
	if len(msg.Tools.Items) != 2 {
		t.Fatalf("expected separate shell and patch rows, got %d", len(msg.Tools.Items))
	}
	shell, patch := msg.Tools.Items[0], msg.Tools.Items[1]
	if !shell.Running || shell.Label != "Synthetic command" || patch.Running || patch.Kind != "edit" || patch.ID != "patch" {
		t.Fatalf("tool results misattributed: shell %+v, patch %+v", shell, patch)
	}
}

func TestToolGroupCollapsesWhenTurnCompletes(t *testing.T) {
	for _, tc := range []struct {
		locale, summary, worked string
		dark                    bool
	}{
		{locale: "en", summary: "Used 2 tools", worked: "Worked for 1s", dark: true},
		{locale: "zh-Hans", summary: "已使用 2 个工具", worked: "工作了 1s"},
	} {
		t.Run(tc.locale, func(t *testing.T) {
			a, tester := newHeadlessApp(tc.dark, tc.locale)
			th := a.activeThread()
			msg := &Message{ID: "synthetic-turn", ThinkingLive: true}
			th.Messages = []*Message{msg}
			th.Status = StatusRunning
			emit := func(ev agent.Event) { a.applyAgentEvent(th, msg, ev, nil, false) }
			const firstTool = "Read example.txt"
			emit(agent.Event{Kind: agent.EventToolStart, ToolID: "read", ToolLabel: firstTool})
			emit(agent.Event{Kind: agent.EventToolEnd, ToolID: "read"})
			emit(agent.Event{Kind: agent.EventText, Text: "Synthetic response."})
			emit(agent.Event{Kind: agent.EventToolEnd, ToolID: "inspect", ToolLabel: "Inspect example.json"})
			tester.Frame()
			if !tester.HasText(firstTool) {
				t.Fatal("tool rows should stay visible after individual tools finish")
			}

			emit(agent.Event{Kind: agent.EventTurnCompleted})
			tester.Frame()
			tester.Advance(260 * time.Millisecond)
			if msg.Tools.Open || tester.HasText(firstTool) || !tester.HasText("Synthetic response.") {
				t.Fatal("expected the tool rows to collapse and the response to stay visible at turn completion")
			}
			if !tester.HasText(tc.summary) {
				t.Fatal("expected the collapsed tool summary to stay visible")
			}
			if th.Status != StatusRunning {
				t.Fatal("process cleanup should still be pending")
			}
			if dir := os.Getenv("COVE_SCREENSHOT_DIR"); dir != "" {
				savePNG(t, filepath.Join(dir, "cove-tools-collapsed-"+tc.locale+".png"), tester.Image())
			}

			emit(agent.Event{Kind: agent.EventDone})
			tester.Frame()
			if err := tester.Click(tc.worked); err != nil {
				t.Fatal(err)
			}
			if !tester.HasText(firstTool) {
				t.Fatal("expected completed tool rows to remain accessible through the work log")
			}
		})
	}
}

func TestFailedTurnDoesNotReportSuccess(t *testing.T) {
	a := &App{}
	a.DisableLiveTerminal()
	th := &Thread{IsDemo: true, Status: StatusRunning}
	msg := &Message{}
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventToolStart, ToolID: "tool"}, nil, false)
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventError, Err: "synthetic failure"}, nil, false)
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventDone}, nil, false)
	for _, line := range th.TerminalLogs {
		if strings.HasPrefix(line, "✓") {
			t.Fatalf("failed turn reported success: %q", line)
		}
	}
	if tool := msg.Tools.Items[0]; tool.Running || tool.Meta == "done" {
		t.Fatalf("unfinished tool reported success: %+v", tool)
	}
}

func TestParallelApprovalKeepsRequests(t *testing.T) {
	a, tester := newHeadlessApp(false, "en")
	th := a.activeThread()
	msg := &Message{ID: "synthetic-parallel-approval"}
	th.Messages = []*Message{msg}
	var decisions []string
	th.RunHandle = agent.NewInteractiveRunHandle(func() {}, make(chan struct{}), func(id string, _ agent.ApprovalDecision) bool {
		decisions = append(decisions, id)
		return true
	})
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventApproval, ApprovalID: "one", ApprovalHeadline: "First synthetic request"}, nil, false)
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventApproval, ApprovalID: "two", ApprovalHeadline: "Second synthetic request"}, nil, false)
	tester.Frame()
	if !tester.HasText("First synthetic request") {
		t.Fatal("first request was hidden by the second request")
	}
	if dir := os.Getenv("COVE_SCREENSHOT_DIR"); dir != "" {
		savePNG(t, filepath.Join(dir, "cove-stream-approval-light.png"), tester.Image())
		a.ThemeMode = 2
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		savePNG(t, filepath.Join(dir, "cove-stream-approval-dark.png"), tester.Image())
	}
	if err := tester.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(decisions) != 1 || decisions[0] != "one" || th.Status != StatusWaiting || !tester.HasText("Second synthetic request") {
		t.Fatalf("first decision must leave the second request pending, got %v and status %v", decisions, th.Status)
	}
	if err := tester.Click("Approve tool call"); err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 2 || decisions[1] != "two" || th.Status != StatusRunning {
		t.Fatalf("second request was not resolved, got %v and status %v", decisions, th.Status)
	}
}

func TestStreamHistoryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs.json")
	a := NewApp()
	a.DisableLiveTerminal()
	a.PrefsPath = path
	a.Repos = []Repo{{ID: "example-repo", Name: "example", Path: dir}}
	a.Threads = []*Thread{{
		ID: "example-thread", RepoID: "example-repo", WorktreePath: dir, Provider: ProviderCodex,
		Messages: []*Message{{
			ID: "example-message", Text: "Synthetic reply",
			PlanSteps: []PlanStep{{Title: "Inspect example", Status: "done"}},
			Usage:     &MessageUsage{TotalTokens: 100, ThinkingTokens: 10},
			Tools: &ToolCallGroup{Items: []*ToolCallItem{{
				ID: "child", ParentID: "parent", Failed: true, Approval: "denied",
			}}},
			Approvals: []*ApprovalCard{
				{ID: "ap-1", State: ApprovalDenied, Headline: "Synthetic request"},
				{ID: "ap-2", State: ApprovalPending, Headline: "Pending request"},
			},
		}},
	}}
	a.savePreferences()
	prefs, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	restored := NewApp()
	restored.DisableLiveTerminal()
	restored.ApplyPreferences(path, prefs)
	if len(restored.Threads) != 1 || len(restored.Threads[0].Messages) != 1 {
		t.Fatal("conversation was not restored")
	}
	msg := restored.Threads[0].Messages[0]
	if len(msg.PlanSteps) != 1 || msg.Usage == nil || msg.Usage.ThinkingTokens != 10 {
		t.Fatalf("plan or usage missing after reload: %+v", msg)
	}
	row := msg.Tools.Items[0]
	if row.ParentID != "parent" || !row.Failed || row.Approval != "denied" {
		t.Fatalf("tool history lost: %+v", row)
	}
	if len(msg.Approvals) != 1 || msg.Approvals[0].State != ApprovalDenied {
		t.Fatalf("approval history lost or pending request reactivated: %+v", msg.Approvals)
	}
}

func TestHookStopDoesNotFinishActiveStream(t *testing.T) {
	a := &App{}
	a.DisableLiveTerminal()
	th := &Thread{ID: "example-thread", IsDemo: true, Status: StatusRunning}
	th.RunHandle = agent.NewRunHandle(func() {}, make(chan struct{}))
	a.Threads = []*Thread{th}
	a.handleHookEvent(agent.HookEvent{ThreadID: th.ID, EventName: "Stop"})
	if th.Status != StatusRunning {
		t.Fatalf("hook reported completion before the runner finished: %v", th.Status)
	}
}

func TestReadingPRFixtureDoesNotShowCreatedBadge(t *testing.T) {
	a := &App{}
	a.DisableLiveTerminal()
	th := &Thread{IsDemo: true}
	msg := &Message{}
	a.applyAgentEvent(th, msg, agent.Event{
		Kind: agent.EventToolStart, ToolID: "read",
		ToolLabel:   "Run sed -n '1,4p' fixture.txt",
		ToolCommand: "sed -n '1,4p' fixture.txt",
	}, nil, false)
	code := 0
	a.applyAgentEvent(th, msg, agent.Event{
		Kind: agent.EventToolEnd, ToolID: "read", ToolExitCode: &code,
		ToolDetail: "gh pr create --title \"Synthetic example\"\nhttps://github.com/example-owner/example-project/pull/17",
	}, nil, false)

	if msg.CreatedPR != nil {
		t.Fatalf("fixture output was mistaken for a created PR: %+v", msg.CreatedPR)
	}
}

func TestCreatedPRRequiresCreationResult(t *testing.T) {
	const prURL = "https://github.com/example-owner/example-project/pull/17"
	const ghCreate = "gh pr create --fill"
	for _, tc := range []struct {
		name, command, output string
	}{
		{"quoted command", "printf '%s' 'gh pr create --fill'", prURL},
		{"preview", ghCreate + " --dry-run", prURL},
		{"referenced link", ghCreate, "Related PR: " + prURL},
		{"ambiguous URLs", ghCreate, prURL + "\nhttps://github.com/example-owner/another-example/pull/18"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if badge := extractCreatedPR(tc.command, tc.output); badge != nil {
				t.Fatalf("unexpected PR card from %q: %+v", tc.command, badge)
			}
		})
	}
	if badge := extractCreatedPR(ghCreate, "Warning: synthetic warning\r\n"+prURL+"\r\n"); badge == nil || badge.URL != prURL {
		t.Fatalf("valid PR result was not recognized: %+v", badge)
	}
}

func TestCodexStatusInsertsParagraphBreakBetweenTextItems(t *testing.T) {
	a := &App{}
	a.DisableLiveTerminal()
	th := &Thread{IsDemo: true, Provider: ProviderCodex}
	msg := &Message{ThinkingLive: true}
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventText, Text: "First paragraph."}, nil, false)
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventStatus, Text: "Located sample app"}, nil, false)
	a.applyAgentEvent(th, msg, agent.Event{Kind: agent.EventText, Text: "Second paragraph."}, nil, false)

	if msg.Text != "First paragraph.\n\nSecond paragraph." {
		t.Fatalf("expected paragraph break across status event, got %q", msg.Text)
	}
	if msg.Tools == nil || len(msg.Tools.Items) != 1 || msg.Tools.Items[0].Kind != "status" || msg.Tools.Items[0].Label != "Located sample app" {
		t.Fatalf("expected status item in work-log, got %+v", msg.Tools)
	}
}

func TestPersistedCodexDirectivesCleanedOnRestoreAndRender(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs.json")

	rawText := strings.Join([]string{
		"Step one finished.",
		"",
		`::browser-complete{title="Located sample app"}`,
		"",
		`::browser-complete{title="Checked preview window"}`,
		"",
		"All checks passed.",
	}, "\n")

	prefs := config.Preferences{
		Onboarded: true,
		Locale:    "en",
		Repos:     []config.SavedRepo{{ID: "repo-1", Name: "example", Path: dir, BaseBranch: "main"}},
		Threads: []config.SavedThread{{
			ID: "th-1", RepoID: "repo-1", Title: "Codex check", Branch: "feat/check",
			WorktreePath: dir, Provider: string(ProviderCodex), ModelLabel: "Codex",
			Messages: []config.SavedMessage{{
				ID: "m-1", IsUser: false, Text: rawText, WorkDuration: "12s",
			}},
		}},
	}

	a, tester := newHeadlessApp(false, "en")
	a.ApplyPreferences(path, prefs)
	if len(a.Threads) != 1 || len(a.Threads[0].Messages) != 1 {
		t.Fatalf("expected restored Codex thread and message, got %d threads", len(a.Threads))
	}
	msg := a.Threads[0].Messages[0]
	if msg.Text != "Step one finished.\n\nAll checks passed." {
		t.Fatalf("expected cleaned restored message text, got %q", msg.Text)
	}
	if msg.Tools == nil || len(msg.Tools.Items) != 2 {
		t.Fatalf("expected 2 migrated status items in work-log, got %+v", msg.Tools)
	}
	if msg.Tools.Items[0].Label != "Located sample app" || msg.Tools.Items[1].Label != "Checked preview window" {
		t.Fatalf("unexpected migrated status labels: %+v, %+v", msg.Tools.Items[0], msg.Tools.Items[1])
	}

	a.selectThread(a.Threads[0].ID)
	tester.Frame()
	if tester.HasText("::browser-complete") {
		t.Fatal("raw ::browser-complete directive leaked into rendered chat")
	}
	if !tester.HasText("Step one finished.") || !tester.HasText("All checks passed.") {
		t.Fatal("expected clean prose to render")
	}

	// Expand the work-log to verify the migrated status entries appear inside it.
	if err := tester.Click("Worked for 12s"); err != nil {
		t.Fatalf("failed to expand work-log: %v", err)
	}
	tester.Frame()
	tester.Advance(400 * time.Millisecond)
	if !tester.HasText("Located sample app") || !tester.HasText("Checked preview window") {
		t.Fatal("expected migrated browser-complete entries inside expanded work-log")
	}

	// Verify displayMessageText also strips unmigrated in-memory Codex directives
	// (protecting both rendering and Copy response).
	inMem := &Message{Text: "Before.\n\n::browser-complete{title=\"Sample step\"}\n\nAfter."}
	if got := displayMessageText(a.Threads[0], inMem); got != "Before.\n\nAfter." {
		t.Fatalf("displayMessageText = %q, want %q", got, "Before.\n\nAfter.")
	}

	if dir := os.Getenv("COVE_SCREENSHOT_DIR"); dir != "" {
		savePNG(t, filepath.Join(dir, "cove-codex-directive-light.png"), tester.Image())
		a.ThemeMode = 2
		tester.Frame()
		tester.Advance(400 * time.Millisecond)
		savePNG(t, filepath.Join(dir, "cove-codex-directive-dark.png"), tester.Image())
	}
}
