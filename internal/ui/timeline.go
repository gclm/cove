package coveui

import (
	"cmp"
	"slices"
	"strings"

	"cove/internal/components"

	"github.com/egoist/mygo/ui/markdown/parser"
)

type activityGroup struct {
	prose         string
	end           int
	items         []*ToolCallItem
	question      bool
	afterQuestion bool
}

type replyProse struct {
	before, after string
}

func (m *Message) activityGroups(reply replyProse) []activityGroup {
	if m.Tools == nil || len(m.Tools.Items) == 0 {
		return nil
	}
	items := m.Tools.Items
	byOffset := func(a, b *ToolCallItem) int { return cmp.Compare(a.textOffset, b.textOffset) }
	if !slices.IsSortedFunc(items, byOffset) {
		// A provider snapshot can supply an earlier activity after newer events.
		items = slices.Clone(items)
		slices.SortStableFunc(items, byOffset)
	}
	last := min(len(m.Text), max(0, items[len(items)-1].textOffset))
	if strings.TrimSpace(m.Text[:last]) == "" {
		// Older turns have no recorded positions. The work log can still show
		// all their activity together, as it does for work before the first reply.
		return nil
	}
	var groups []activityGroup
	prose, rawBase, afterQuestion := reply.before, 0, false
	questionEnd := -1
	if prefix, ok := strings.CutSuffix(m.Text, reply.after); ok {
		questionEnd = len(prefix)
	}
	samePrefix := strings.HasPrefix(m.Text, prose)
	var doc *parser.Document
	if strings.Contains(m.Text, "```") || strings.Contains(m.Text, "~~~") {
		doc = parser.New(parser.Default)
		doc.Set(m.Text)
	}
	start, rawEnd, proseEnd := 0, 0, 0
	appendGroup := func(items []*ToolCallItem) {
		if !afterQuestion && reply.after != "" && questionEnd >= 0 && rawEnd >= questionEnd {
			groups = append(groups, activityGroup{prose: strings.Trim(prose[proseEnd:], "\r\n"), question: true})
			prose, rawBase, proseEnd, afterQuestion = reply.after, questionEnd, 0, true
			samePrefix = true
		}
		next := min(len(prose), rawEnd-rawBase)
		if !samePrefix {
			next = max(proseEnd, proseOffset(m.Text, prose, rawEnd))
		}
		groups = append(groups, activityGroup{
			prose: strings.Trim(prose[proseEnd:next], "\r\n"), end: next,
			items: slices.Clone(items), afterQuestion: afterQuestion,
		})
		proseEnd = next
	}
	for i, item := range items {
		offset := min(len(m.Text), max(rawEnd, item.textOffset))
		if doc != nil {
			offset = max(rawEnd, activityMarkdownOffset(doc, offset))
		}
		if i > 0 && strings.TrimSpace(m.Text[rawEnd:offset]) != "" {
			appendGroup(items[start:i])
			start = i
		}
		rawEnd = offset
	}
	appendGroup(items[start:])
	return groups
}

func activityMarkdownOffset(doc *parser.Document, offset int) int {
	// Place activity before the enclosing block when it arrives inside a
	// streaming code fence. Splitting there would break the code in both views.
	for i := range doc.Children(0) {
		block := doc.Block(i)
		if block.Start >= offset {
			break
		}
		if offset <= block.End {
			for j := i; j < block.Next; j++ {
				code := doc.Block(j)
				if code.Fenced && code.Start < offset && (offset < code.End || (offset == code.End && code.Open)) {
					return block.Start
				}
			}
		}
	}
	return offset
}

func proseOffset(raw, prose string, offset int) int {
	// Question cards can take the trailing questionnaire out of the Markdown
	// and normalize line endings. Activity offsets still refer to the raw text.
	prefix := raw[:offset]
	if strings.HasPrefix(prose, prefix) {
		return offset
	}
	if normalized := strings.ReplaceAll(prefix, "\r\n", "\n"); strings.HasPrefix(prose, normalized) {
		return len(normalized)
	}
	return len(prose)
}

func (a *App) renderActivityGroup(pal components.Palette, pane *ChatPane, t *Thread, m *Message, group activityGroup) {
	first := group.items[0]
	if len(group.items) == 1 && first.Kind == "reasoning" {
		a.renderReasoningTextRow(pal, first.ID, first.Detail, &first.Open)
		return
	}
	g := &ToolCallGroup{ID: "group-" + first.ID, Items: group.items}
	running := slices.ContainsFunc(group.items, func(item *ToolCallItem) bool { return item.Running })
	a.renderToolGroup(pal, pane, t, m, g, &first.groupOpen, nil, m.ThinkingLive && running)
}

func (a *App) bindRenderThread(t *Thread) func() {
	prevThread, prevPath := a.renderingThread, a.renderingWorktreePath
	a.renderingThread = t
	if t != nil {
		a.renderingWorktreePath = t.WorktreePath
	}
	return func() {
		a.renderingThread, a.renderingWorktreePath = prevThread, prevPath
	}
}
