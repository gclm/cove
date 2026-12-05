package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

func buildAntigravityArgs(req RunRequest) []string {
	args := []string{
		"--output-format", "stream-json",
	}
	if req.SessionID != "" {
		args = append(args, "--conversation", req.SessionID)
	}
	model := strings.TrimSpace(req.Model)
	if model != "" {
		args = append(args, "--model", model)
	}
	if eff := strings.TrimSpace(req.Effort); eff != "" && !strings.HasSuffix(model, "-"+eff) {
		args = append(args, "--effort", eff)
	}
	switch NormalizePermissionMode(ProviderAntigravity, req.Mode) {
	case ModeAgyBypass:
		args = append(args, "--dangerously-skip-permissions")
	case ModeAgyPlan:
		args = append(args, "--mode", "plan")
	case ModeAgyAcceptEdits:
		args = append(args, "--mode", "accept-edits")
	default: // ModeAgyAuto
		args = append(args, "--mode", "auto")
	}
	// agy's -p/--print is a string flag (unlike claude's bool -p); attaching
	// with "=" prevents prompts starting with "-" from being parsed as flags.
	args = append(args, "-p="+req.Prompt)
	return args
}

// agyWireEnvelope decodes Antigravity CLI's `--output-format stream-json`
// NDJSON format:
//   - {"event":"init","conversation_id":"...","init":{...}}
//   - {"event":"step_update","step_update":{"step_index":N,"state":"ACTIVE|DONE","step_type":"user_input|agent_response|tool",...}}
//   - {"event":"result","result":{"conversation_id":"...","status":"SUCCESS","response":"...","duration_seconds":...,"usage":{...}}}
//
// It also tolerates legacy "type"-keyed envelopes so parser tests and older
// CLI builds remain compatible.
type agyWireEnvelope struct {
	Event          string          `json:"event"`
	Type           string          `json:"type"`
	ConversationID string          `json:"conversation_id"`
	SessionID      string          `json:"session_id"`
	StepUpdate     *agyStepUpdate  `json:"step_update"`
	Result         json.RawMessage `json:"result"`
	Error          string          `json:"error"`
	IsError        bool            `json:"is_error"`

	// Legacy / alternate flat fields
	Text     string          `json:"text"`
	Delta    string          `json:"delta"`
	Thinking string          `json:"thinking"`
	Content  string          `json:"content"`
	ID       string          `json:"id"`
	ToolID   string          `json:"tool_id"`
	ToolName string          `json:"tool_name"`
	Name     string          `json:"name"`
	Input    json.RawMessage `json:"input"`
	Output   json.RawMessage `json:"output"`
	Message  *claudeMessage  `json:"message"`
}

type agyStepUpdate struct {
	ConversationID  string       `json:"conversation_id"`
	StepIndex       int          `json:"step_index"`
	State           string       `json:"state"`
	StepType        string       `json:"step_type"`
	TextDelta       string       `json:"text_delta"`
	ThinkingDelta   string       `json:"thinking_delta"`
	Thinking        string       `json:"thinking"`
	ThoughtDelta    string       `json:"thought_delta"`
	Thought         string       `json:"thought"`
	ReasoningDelta  string       `json:"reasoning_delta"`
	Reasoning       string       `json:"reasoning"`
	ToolName        string       `json:"tool_name"`
	DurationSeconds float64      `json:"duration_seconds"`
	Error           string       `json:"error"`
	ToolInfo        *agyToolInfo `json:"tool_info"`
	Usage           *agyUsage    `json:"usage"`
}

type agyToolInfo struct {
	Name       string          `json:"name"`
	Parameters json.RawMessage `json:"parameters"`
	Output     json.RawMessage `json:"output"`
}

type agyResultPayload struct {
	ConversationID  string    `json:"conversation_id"`
	Status          string    `json:"status"`
	Response        string    `json:"response"`
	Error           string    `json:"error"`
	DurationSeconds float64   `json:"duration_seconds"`
	NumTurns        int       `json:"num_turns"`
	Usage           *agyUsage `json:"usage"`
}

type agyUsage struct {
	InputTokens     int `json:"input_tokens"`
	OutputTokens    int `json:"output_tokens"`
	ThinkingTokens  int `json:"thinking_tokens"`
	CacheReadTokens int `json:"cache_read_tokens"`
	TotalTokens     int `json:"total_tokens"`
}

func newAntigravityParser() func(string, func(Event)) {
	var streamedText bool
	var streamedThinking bool
	startedTools := map[string]bool{}

	return func(line string, emit func(Event)) {
		line = strings.TrimSpace(line)
		if line == "" {
			return
		}
		var env agyWireEnvelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			// Never leak malformed/partial JSON blobs into the chat bubble; route
			// unrecognized lines to the terminal log instead.
			if strings.HasPrefix(line, "{") {
				emit(Event{Kind: EventLog, Text: line})
			} else {
				emit(Event{Kind: EventText, Text: line + "\n"})
			}
			return
		}

		sid := firstNonEmpty(env.ConversationID, env.SessionID)
		if env.StepUpdate != nil && sid == "" {
			sid = env.StepUpdate.ConversationID
		}
		if sid != "" {
			emit(Event{Kind: EventSession, SessionID: sid})
		}

		kind := firstNonEmpty(env.Event, env.Type)
		switch kind {
		case "init":
			emit(Event{Kind: EventLog, Text: "agy session initialized"})

		case "step_update":
			if env.StepUpdate == nil {
				return
			}
			su := env.StepUpdate
			switch su.StepType {
			case "user_input":
				return

			case "agent_response":
				if th := firstNonEmpty(su.ThinkingDelta, su.Thinking, su.ThoughtDelta, su.Thought, su.ReasoningDelta, su.Reasoning); th != "" {
					streamedThinking = true
					emit(Event{Kind: EventThinking, Text: th})
				}
				if su.TextDelta != "" {
					streamedText = true
					emit(Event{Kind: EventText, Text: su.TextDelta})
				}
				if strings.EqualFold(su.State, "DONE") && su.Usage != nil && su.Usage.ThinkingTokens > 0 && !streamedThinking {
					streamedThinking = true
					emit(Event{
						Kind: EventThinking,
						Text: fmt.Sprintf("Reasoning completed (%.1fs · %d thinking tokens)", su.DurationSeconds, su.Usage.ThinkingTokens),
					})
				}

			case "tool":
				toolID := fmt.Sprintf("agy-step-%d", su.StepIndex)
				toolName := su.ToolName
				var params, out json.RawMessage
				if su.ToolInfo != nil {
					toolName = firstNonEmpty(su.ToolInfo.Name, toolName)
					params = su.ToolInfo.Parameters
					out = su.ToolInfo.Output
				}
				if toolName == "" {
					toolName = "tool"
				}
				label, detail := formatToolCall(toolName, params)

				if !startedTools[toolID] {
					startedTools[toolID] = true
					emit(Event{
						Kind:       EventToolStart,
						ToolID:     toolID,
						ToolKind:   classifyToolKind(toolName),
						ToolLabel:  label,
						ToolDetail: detail,
					})
					emit(Event{Kind: EventLog, Text: "$ " + label})
				}

				if strings.EqualFold(su.State, "DONE") || strings.EqualFold(su.State, "ERROR") {
					resDetail := firstNonEmpty(extractToolResultText(out), su.Error, detail)
					meta := ""
					if su.DurationSeconds > 0 {
						meta = fmt.Sprintf("%.1fs", su.DurationSeconds)
					}
					emit(Event{
						Kind:         EventToolEnd,
						ToolID:       toolID,
						ToolLabel:    label,
						ToolMeta:     meta,
						ToolDetail:   resDetail,
						ToolExitCode: extractExitCode(resDetail),
					})
				}
			}

		case "result":
			var rp agyResultPayload
			if len(env.Result) > 0 && json.Unmarshal(env.Result, &rp) == nil && (rp.Status != "" || rp.Response != "" || rp.ConversationID != "" || rp.Error != "") {
				if rp.ConversationID != "" {
					emit(Event{Kind: EventSession, SessionID: rp.ConversationID})
				}
				if rp.Status != "" && !strings.EqualFold(rp.Status, "SUCCESS") {
					emit(Event{Kind: EventError, Err: firstNonEmpty(rp.Error, rp.Response, "Antigravity status: "+rp.Status)})
					return
				}
				if rp.Usage != nil && rp.Usage.ThinkingTokens > 0 && !streamedThinking {
					streamedThinking = true
					emit(Event{
						Kind: EventThinking,
						Text: fmt.Sprintf("Reasoning completed (%.1fs · %d thinking tokens)", rp.DurationSeconds, rp.Usage.ThinkingTokens),
					})
				}
				if rp.Response != "" && !streamedText {
					streamedText = true
					emit(Event{Kind: EventText, Text: rp.Response})
				}
				if rp.Usage != nil && rp.Usage.TotalTokens > 0 {
					emit(Event{Kind: EventLog, Text: fmt.Sprintf("✓ %.1fs · %d tokens", rp.DurationSeconds, rp.Usage.TotalTokens)})
				}
				return
			}
			// Fallback for string-typed result field.
			var resStr string
			_ = json.Unmarshal(env.Result, &resStr)
			if env.IsError {
				emit(Event{Kind: EventError, Err: firstNonEmpty(env.Error, resStr, "Antigravity returned an error")})
				return
			}
			if resStr != "" && !streamedText {
				streamedText = true
				emit(Event{Kind: EventText, Text: resStr})
			}

		case "thinking", "reasoning":
			if txt := firstNonEmpty(env.Thinking, env.Text, env.Delta, env.Content); txt != "" {
				streamedThinking = true
				emit(Event{Kind: EventThinking, Text: txt})
			}

		case "text", "text_delta", "assistant_delta", "message_delta":
			if txt := firstNonEmpty(env.Delta, env.Text, env.Content); txt != "" {
				streamedText = true
				emit(Event{Kind: EventText, Text: txt})
			}

		case "assistant":
			if env.Message != nil {
				for _, blk := range env.Message.Content {
					switch blk.Type {
					case "thinking":
						if s := strings.TrimSpace(blk.Thinking); s != "" {
							streamedThinking = true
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
					}
				}
			} else if txt := firstNonEmpty(env.Text, env.Content); txt != "" {
				streamedText = true
				emit(Event{Kind: EventText, Text: txt})
			}

		case "tool_use", "tool_call", "tool_start":
			name := firstNonEmpty(env.ToolName, env.Name, "tool")
			id := firstNonEmpty(env.ToolID, env.ID, name)
			label, detail := formatToolCall(name, env.Input)
			emit(Event{
				Kind:       EventToolStart,
				ToolID:     id,
				ToolKind:   classifyToolKind(name),
				ToolLabel:  label,
				ToolDetail: detail,
			})
			emit(Event{Kind: EventLog, Text: "$ " + label})

		case "tool_result", "tool_end":
			id := firstNonEmpty(env.ToolID, env.ID)
			detail := firstNonEmpty(extractToolResultText(env.Output), env.Text, env.Content)
			emit(Event{
				Kind:       EventToolEnd,
				ToolID:     id,
				ToolDetail: detail,
			})

		case "error":
			emit(Event{Kind: EventError, Err: firstNonEmpty(env.Error, env.Text, "Antigravity error")})

		default:
			emit(Event{Kind: EventLog, Text: line})
		}
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
