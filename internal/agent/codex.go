package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

func buildCodexArgs(req RunRequest) []string {
	if req.SessionID != "" {
		args := []string{
			"exec", "resume",
			"--json",
			"--skip-git-repo-check",
		}
		if strings.TrimSpace(req.Model) != "" {
			args = append(args, "-m", strings.TrimSpace(req.Model))
		}
		if eff := strings.TrimSpace(req.Effort); eff != "" {
			args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", eff))
		}
		args = append(args, req.SessionID, req.Prompt)
		return args
	}

	args := []string{
		"exec",
		"--json",
		"--skip-git-repo-check",
	}
	if req.WorktreePath != "" {
		args = append(args, "-C", req.WorktreePath)
	}
	if strings.TrimSpace(req.Model) != "" {
		args = append(args, "-m", strings.TrimSpace(req.Model))
	}
	if eff := strings.TrimSpace(req.Effort); eff != "" {
		args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", eff))
	}
	switch NormalizePermissionMode(ProviderCodex, req.Mode) {
	case ModeCodexReadOnly:
		args = append(args, "-s", "read-only")
	case ModeCodexBypass:
		args = append(args, "--dangerously-bypass-approvals-and-sandbox")
	case ModeCodexWorkspaceWrite:
		args = append(args, "-s", "workspace-write")
	default: // ModeCodexApproveForMe
		// Codex rejects combining --approve-for-me with --sandbox/-s because
		// --approve-for-me already enforces the workspace-write sandbox.
		args = append(args, "--approve-for-me")
	}
	args = append(args, req.Prompt)
	return args
}

type codexEvent struct {
	Type     string     `json:"type"`
	ThreadID string     `json:"thread_id"`
	Message  string     `json:"message"`
	Error    *codexErr  `json:"error"`
	Item     *codexItem `json:"item"`
}

type codexErr struct {
	Message string `json:"message"`
}

type codexItem struct {
	ID               string `json:"id"`
	Type             string `json:"type"`
	Text             string `json:"text"`
	Command          string `json:"command"`
	AggregatedOutput string `json:"aggregated_output"`
	ExitCode         *int   `json:"exit_code"`
	Status           string `json:"status"`
	Tool             string `json:"tool"`
	Query            string `json:"query"`
	Changes          []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"changes"`
}

func newCodexParser() func(string, func(Event)) {
	return func(line string, emit func(Event)) {
		line = strings.TrimSpace(line)
		if line == "" {
			return
		}
		var ev codexEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			emit(Event{Kind: EventLog, Text: line})
			return
		}

		switch ev.Type {
		case "thread.started":
			if ev.ThreadID != "" {
				emit(Event{Kind: EventSession, SessionID: ev.ThreadID})
			}

		case "item.started":
			if ev.Item == nil {
				return
			}
			switch ev.Item.Type {
			case "command_execution":
				lbl := "Run " + truncateLine(ev.Item.Command, 54)
				emit(Event{
					Kind:       EventToolStart,
					ToolID:     ev.Item.ID,
					ToolKind:   "search",
					ToolLabel:  lbl,
					ToolDetail: ev.Item.Command,
				})
				emit(Event{Kind: EventLog, Text: "$ " + ev.Item.Command})
			case "file_change":
				emit(Event{
					Kind:      EventToolStart,
					ToolID:    ev.Item.ID,
					ToolKind:  "edit",
					ToolLabel: "Applying patch",
				})
			case "mcp_tool_call":
				emit(Event{
					Kind:      EventToolStart,
					ToolID:    ev.Item.ID,
					ToolKind:  classifyToolKind(ev.Item.Tool),
					ToolLabel: "MCP " + ev.Item.Tool,
				})
			case "web_search":
				emit(Event{
					Kind:      EventToolStart,
					ToolID:    ev.Item.ID,
					ToolKind:  "search",
					ToolLabel: "Search " + truncateLine(ev.Item.Query, 48),
				})
			}

		case "item.completed":
			if ev.Item == nil {
				return
			}
			switch ev.Item.Type {
			case "reasoning":
				if s := strings.TrimSpace(ev.Item.Text); s != "" {
					emit(Event{Kind: EventThinking, Text: s})
				}
			case "agent_message":
				if ev.Item.Text != "" {
					emit(Event{Kind: EventText, Text: ev.Item.Text})
				}
			case "command_execution":
				detail := truncateLine(ev.Item.AggregatedOutput, 260)
				if ev.Item.ExitCode != nil {
					prefix := fmt.Sprintf("exit %d", *ev.Item.ExitCode)
					if detail != "" {
						detail = prefix + " · " + detail
					} else {
						detail = prefix
					}
				}
				emit(Event{
					Kind:       EventToolEnd,
					ToolID:     ev.Item.ID,
					ToolLabel:  "Run " + truncateLine(ev.Item.Command, 54),
					ToolDetail: detail,
				})
			case "file_change":
				var paths []string
				for _, ch := range ev.Item.Changes {
					paths = append(paths, ch.Path)
				}
				lbl := "Edited files"
				if len(paths) == 1 {
					lbl = "Edited " + paths[0]
				} else if len(paths) > 1 {
					lbl = fmt.Sprintf("Edited %d files", len(paths))
				}
				emit(Event{
					Kind:       EventToolEnd,
					ToolID:     ev.Item.ID,
					ToolKind:   "edit",
					ToolLabel:  lbl,
					ToolDetail: strings.Join(paths, ", "),
				})
			case "mcp_tool_call", "web_search":
				emit(Event{
					Kind:   EventToolEnd,
					ToolID: ev.Item.ID,
				})
			}

		case "error", "turn.failed":
			msg := ev.Message
			if msg == "" && ev.Error != nil {
				msg = ev.Error.Message
			}
			if msg == "" {
				msg = "Codex turn failed"
			}
			emit(Event{Kind: EventError, Err: msg})
		}
	}
}
