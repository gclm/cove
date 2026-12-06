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
	for _, img := range req.Images {
		if strings.TrimSpace(img) != "" {
			args = append(args, "-i", strings.TrimSpace(img))
		}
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

type codexUsage struct {
	InputTokens       int `json:"input_tokens"`
	CachedInputTokens int `json:"cached_input_tokens"`
	OutputTokens      int `json:"output_tokens"`
}

type codexEvent struct {
	Type     string      `json:"type"`
	ThreadID string      `json:"thread_id"`
	Message  string      `json:"message"`
	Error    *codexErr   `json:"error"`
	Item     *codexItem  `json:"item"`
	Usage    *codexUsage `json:"usage"`
}

type codexErr struct {
	Message string `json:"message"`
}

type codexTodoItem struct {
	Text      string `json:"text"`
	Completed bool   `json:"completed"`
	Status    string `json:"status"`
}

type codexItem struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	Text             string          `json:"text"`
	Command          string          `json:"command"`
	AggregatedOutput string          `json:"aggregated_output"`
	ExitCode         *int            `json:"exit_code"`
	Status           string          `json:"status"`
	Tool             string          `json:"tool"`
	Query            string          `json:"query"`
	Error            string          `json:"error"`
	Items            []codexTodoItem `json:"items"`
	Changes          []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"changes"`
}

func newCodexParser() func(string, func(Event)) {
	emittedText := map[string]int{}
	emittedThink := map[string]int{}

	emitDelta := func(itemID, full string, seen map[string]int, kind EventKind, emit func(Event)) {
		if full == "" {
			return
		}
		prev := seen[itemID]
		if len(full) <= prev {
			return
		}
		delta := full[prev:]
		seen[itemID] = len(full)
		if kind == EventThinking && strings.TrimSpace(delta) == "" {
			return
		}
		emit(Event{Kind: kind, Text: delta})
	}

	emitTodoPlan := func(items []codexTodoItem, emit func(Event)) {
		if len(items) == 0 {
			return
		}
		steps := make([]PlanStep, 0, len(items))
		for _, it := range items {
			title := strings.TrimSpace(it.Text)
			if title == "" {
				continue
			}
			st := "pending"
			if it.Status != "" {
				st = normalizePlanStatus(it.Status)
			} else if it.Completed {
				st = "done"
			}
			steps = append(steps, PlanStep{Title: title, Status: st})
		}
		if len(steps) > 0 {
			emit(Event{Kind: EventPlan, PlanSteps: steps})
		}
	}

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
			case "todo_list":
				emitTodoPlan(ev.Item.Items, emit)
			case "reasoning":
				emitDelta(ev.Item.ID, ev.Item.Text, emittedThink, EventThinking, emit)
			case "agent_message":
				emitDelta(ev.Item.ID, ev.Item.Text, emittedText, EventText, emit)
			}

		case "item.updated":
			if ev.Item == nil {
				return
			}
			switch ev.Item.Type {
			case "reasoning":
				emitDelta(ev.Item.ID, ev.Item.Text, emittedThink, EventThinking, emit)
			case "agent_message":
				emitDelta(ev.Item.ID, ev.Item.Text, emittedText, EventText, emit)
			case "command_execution":
				if detail := truncateBlock(ev.Item.AggregatedOutput, 6000); detail != "" {
					emit(Event{
						Kind:       EventToolUpdate,
						ToolID:     ev.Item.ID,
						ToolLabel:  "Run " + truncateLine(ev.Item.Command, 54),
						ToolDetail: detail,
					})
				}
			case "todo_list":
				emitTodoPlan(ev.Item.Items, emit)
			}

		case "item.completed":
			if ev.Item == nil {
				return
			}
			failed := strings.EqualFold(ev.Item.Status, "failed") ||
				strings.EqualFold(ev.Item.Status, "error") ||
				strings.TrimSpace(ev.Item.Error) != "" ||
				(ev.Item.ExitCode != nil && *ev.Item.ExitCode != 0)

			switch ev.Item.Type {
			case "reasoning":
				emitDelta(ev.Item.ID, ev.Item.Text, emittedThink, EventThinking, emit)
			case "agent_message":
				emitDelta(ev.Item.ID, ev.Item.Text, emittedText, EventText, emit)
			case "todo_list":
				emitTodoPlan(ev.Item.Items, emit)
			case "command_execution":
				detail := firstNonEmpty(truncateBlock(ev.Item.AggregatedOutput, 6000), ev.Item.Error)
				emit(Event{
					Kind:         EventToolEnd,
					ToolID:       ev.Item.ID,
					ToolLabel:    "Run " + truncateLine(ev.Item.Command, 54),
					ToolDetail:   detail,
					ToolExitCode: ev.Item.ExitCode,
					ToolError:    failed,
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
					ToolDetail: firstNonEmpty(strings.Join(paths, ", "), ev.Item.Error),
					ToolError:  failed,
				})
			case "mcp_tool_call", "web_search":
				emit(Event{
					Kind:       EventToolEnd,
					ToolID:     ev.Item.ID,
					ToolDetail: ev.Item.Error,
					ToolError:  failed,
				})
			}

		case "turn.completed":
			if ev.Usage != nil {
				total := ev.Usage.InputTokens + ev.Usage.OutputTokens
				emit(Event{
					Kind: EventUsage,
					Usage: &UsageStats{
						InputTokens:  ev.Usage.InputTokens,
						OutputTokens: ev.Usage.OutputTokens,
						CachedTokens: ev.Usage.CachedInputTokens,
						TotalTokens:  total,
					},
				})
			}

		case "reconnecting", "turn.reconnecting":
			msg := firstNonEmpty(ev.Message, "Reconnecting…")
			emit(Event{Kind: EventStatus, Text: msg})

		case "context.compacted":
			emit(Event{Kind: EventStatus, Text: "Context compacted"})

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
