package coveui

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cove/internal/agent"
	"cove/internal/core"
	"cove/internal/remote"
)

type syntheticRemoteRunner struct{}

func (syntheticRemoteRunner) Start(ctx context.Context, req agent.RunRequest, onEvent func(agent.Event)) (*agent.RunHandle, error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		onEvent(agent.Event{Kind: agent.EventText, Text: "Live synced reply for: " + req.Prompt})
		onEvent(agent.Event{Kind: agent.EventDone})
	}()
	return agent.NewRunHandle(func() {}, done), nil
}

func TestDesktopRemoteBidirectionalRealtimeSync(t *testing.T) {
	tmp := t.TempDir()
	app := NewApp()
	app.DisableLiveTerminal()
	app.Runner = syntheticRemoteRunner{}
	app.Repos = []Repo{{ID: "r1", Name: "demo", Path: tmp, BaseBranch: "main"}}
	app.Threads = []*Thread{{
		ID:           "th-live-1",
		RepoID:       "r1",
		Title:        "Live sync test",
		Branch:       "main",
		BaseBranch:   "main",
		WorktreePath: tmp,
		Workspace:    WorkspaceMainRepo,
		Provider:     ProviderClaude,
		ModelLabel:   "Claude Code",
		Status:       StatusReady,
		IsDemo:       false,
	}}
	app.ActiveThreadID = "th-live-1"
	defer app.Close()

	auth, err := remote.NewAuthStore(filepath.Join(tmp, "remote-devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	code := auth.CreatePairingCode(5 * time.Minute)
	_, token, err := auth.ExchangePairingCode(code, "Synthetic Phone")
	if err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(app.RemoteHandler(auth))
	defer ts.Close()

	// 1. Open SSE stream from "mobile" BEFORE desktop sends a prompt.
	sseCtx, cancelSSE := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelSSE()

	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/v1/events", nil)
	sseReq.Header.Set("Authorization", "Bearer "+token)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil || sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE open failed: err=%v resp=%v", err, sseResp)
	}
	defer sseResp.Body.Close()

	eventsCh := make(chan string, 16)
	go func() {
		scanner := bufio.NewScanner(sseResp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "event: ") {
				eventsCh <- strings.TrimPrefix(line, "event: ")
			}
		}
	}()

	// 2. Desktop sends a message -> mobile MUST receive real-time SSE events immediately.
	app.dispatchPromptToThread(nil, app.Threads[0], "hello from desktop", nil, nil)

	seen := map[string]bool{}
	deadline := time.After(2 * time.Second)
	for !(seen["message.created"] && seen["thread.finished"]) {
		select {
		case ev := <-eventsCh:
			seen[ev] = true
		case <-deadline:
			t.Fatalf("timed out waiting for desktop->mobile SSE events, saw=%v", seen)
		}
	}

	// Verify mobile GET /api/v1/threads/{id} sees both desktop user prompt and live reply.
	getReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/threads/th-live-1", nil)
	getReq.Header.Set("Authorization", "Bearer "+token)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil || getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET thread failed: %v %v", err, getResp)
	}
	var remoteTh core.Thread
	_ = json.NewDecoder(getResp.Body).Decode(&remoteTh)
	getResp.Body.Close()
	if len(remoteTh.Messages) < 2 || remoteTh.Messages[0].Text != "hello from desktop" {
		t.Fatalf("unexpected remote thread messages: %+v", remoteTh.Messages)
	}

	// 3. Mobile sends a message -> desktop app.Threads MUST update immediately.
	postReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/threads/th-live-1/messages",
		strings.NewReader(`{"text":"hello from phone","permission_mode":"ask"}`))
	postReq.Header.Set("Authorization", "Bearer "+token)
	postReq.Header.Set("Content-Type", "application/json")
	postResp, err := http.DefaultClient.Do(postReq)
	if err != nil || postResp.StatusCode != http.StatusAccepted {
		t.Fatalf("POST mobile message failed: %v %v", err, postResp)
	}
	postResp.Body.Close()

	// Wait briefly for the synthetic runner turn to complete on desktop.
	waitDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(waitDeadline) {
		app.testMu.Lock()
		n := len(app.Threads[0].Messages)
		lastText := ""
		if n > 0 {
			lastText = app.Threads[0].Messages[n-1].Text
		}
		app.testMu.Unlock()
		if n >= 4 && strings.Contains(lastText, "hello from phone") {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	app.testMu.Lock()
	msgs := app.Threads[0].Messages
	app.testMu.Unlock()
	if len(msgs) < 4 || msgs[2].Text != "hello from phone" || !strings.Contains(msgs[3].Text, "hello from phone") {
		t.Fatalf("expected mobile prompt and reply synced into desktop App, got len=%d", len(msgs))
	}

	// 4. Mobile resolves a desktop pending approval card in real time.
	app.testMu.Lock()
	ap := &ApprovalCard{
		ID:       "ap-sync-1",
		Headline: "Run git push",
		State:    ApprovalPending,
	}
	app.Threads[0].Status = StatusWaiting
	app.Threads[0].Messages = append(app.Threads[0].Messages, &Message{
		ID:        "msg-ap-1",
		Approvals: []*ApprovalCard{ap},
	})
	app.testMu.Unlock()

	apReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/approvals/ap-sync-1",
		strings.NewReader(`{"decision":"approved"}`))
	apReq.Header.Set("Authorization", "Bearer "+token)
	apReq.Header.Set("Content-Type", "application/json")
	apResp, err := http.DefaultClient.Do(apReq)
	if err != nil || apResp.StatusCode != http.StatusOK {
		t.Fatalf("POST approval resolve failed: %v %v", err, apResp)
	}
	apResp.Body.Close()

	app.testMu.Lock()
	state := ap.State
	app.testMu.Unlock()
	if state != ApprovalApproved {
		t.Fatalf("expected desktop ApprovalCard to become ApprovalApproved, got %v", state)
	}
}
