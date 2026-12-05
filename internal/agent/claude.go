package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

func buildClaudeArgs(req RunRequest) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--verbose",
	}
	if req.SessionID != "" {
		args = append(args, "--resume", req.SessionID)
	}
	if strings.TrimSpace(req.Model) != "" {
		args = append(args, "--model", strings.TrimSpace(req.Model))
	}
	if eff := strings.TrimSpace(req.Effort); eff != "" {
		args = append(args, "--effort", eff)
	}
	mode := NormalizePermissionMode(ProviderClaude, req.Mode)
	args = append(args, "--permission-mode", string(mode))
	args = append(args, "--", req.Prompt)
	return args
}

type claudeEnvelope struct {
	Type      string          `json:"type"`
	Subtype   string          `json:"subtype"`
	SessionID string          `json:"session_id"`
	Result    string          `json:"result"`
	IsError   bool            `json:"is_error"`
	Message   *claudeMessage  `json:"message"`
	Event     json.RawMessage `json:"event"`
}

type claudeMessage struct {
	Content []claudeBlock `json:"content"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

func newClaudeParser() func(string, func(Event)) {
	var streamedText bool
	return func(line string, emit func(Event)) {
		line = strings.TrimSpace(line)
		if line == "" {
			return
		}
		var env claudeEnvelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			emit(Event{Kind: EventLog, Text: line})
			return
		}
		if env.SessionID != "" {
			emit(Event{Kind: EventSession, SessionID: env.SessionID})
		}

		switch env.Type {
		case "assistant":
			if env.Message == nil {
				return
			}
			for _, blk := range env.Message.Content {
				switch blk.Type {
				case "thinking":
					if s := strings.TrimSpace(blk.Thinking); s != "" {
						emit(Event{Kind: EventThinking, Text: s})
					}
				case "text":
					if blk.Text != "" {
						streamedText = true
						emit(Event{Kind: EventText, Text: blk.Text})
					}
				case "tool_use":
					label, detail := formatToolCall(blk.Name, blk.Input)
					emit(Event{
						Kind:       EventToolStart,
						ToolID:     blk.ID,
						ToolKind:   classifyToolKind(blk.Name),
						ToolLabel:  label,
						ToolDetail: detail,
					})
					emit(Event{Kind: EventLog, Text: "$ " + label})
				}
			}

		case "user":
			if env.Message == nil {
				return
			}
			for _, blk := range env.Message.Content {
				if blk.Type == "tool_result" {
					detail := extractToolResultText(blk.Content)
					emit(Event{
						Kind:         EventToolEnd,
						ToolID:       blk.ToolUseID,
						ToolDetail:   detail,
						ToolExitCode: extractExitCode(detail),
					})
				}
			}

		case "stream_event":
			var delta struct {
				Type  string `json:"type"`
				Delta struct {
					Type     string `json:"type"`
					Text     string `json:"text"`
					Thinking string `json:"thinking"`
				} `json:"delta"`
			}
			if json.Unmarshal(env.Event, &delta) == nil && delta.Type == "content_block_delta" {
				if delta.Delta.Type == "text_delta" && delta.Delta.Text != "" {
					streamedText = true
					emit(Event{Kind: EventText, Text: delta.Delta.Text})
				} else if delta.Delta.Type == "thinking_delta" && delta.Delta.Thinking != "" {
					emit(Event{Kind: EventThinking, Text: delta.Delta.Thinking})
				}
			}

		case "result":
			if env.IsError {
				msg := env.Result
				if msg == "" {
					msg = "Claude returned an error result"
				}
				emit(Event{Kind: EventError, Err: msg})
				return
			}
			if env.Result != "" && !streamedText {
				emit(Event{Kind: EventText, Text: env.Result})
			}
		}
	}
}

func formatToolCall(name string, rawInput json.RawMessage) (string, string) {
	if len(rawInput) == 0 {
		return name, ""
	}
	var m map[string]any
	if err := json.Unmarshal(rawInput, &m); err != nil {
		return name, truncateLine(string(rawInput), 200)
	}
	for _, key := range []string{"command", "CommandLine", "file_path", "path", "Path", "AbsolutePath", "TargetFile", "pattern", "Query", "query", "url"} {
		if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
			return fmt.Sprintf("%s %s", name, truncateLine(v, 54)), truncateLine(string(rawInput), 260)
		}
	}
	return name, truncateLine(string(rawInput), 260)
}

func extractToolResultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return truncateBlock(s, 6000)
	}
	var arr []struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &arr); err == nil && len(arr) > 0 {
		var parts []string
		for _, a := range arr {
			if a.Text != "" {
				parts = append(parts, a.Text)
			}
		}
		return truncateBlock(strings.Join(parts, "\n"), 6000)
	}
	return truncateBlock(string(raw), 6000)
}
