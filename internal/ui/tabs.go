package coveui

import (
	"slices"

	"cove/internal/agent"
	"cove/internal/components"
	"cove/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// SplitDirection determines where a tab is moved when splitting a chat pane.
type SplitDirection int

const (
	SplitRight SplitDirection = iota
	SplitLeft
	SplitDown
	SplitUp
)

// tabColorKeys maps swatch index -> i18n key + color.
var tabColorKeys = []struct {
	key   string
	color ui.Color
}{
	{"color.none", ui.Transparent},
	{"color.blue", ui.Hex("#3B82F6")},
	{"color.purple", ui.Hex("#A855F7")},
	{"color.pink", ui.Hex("#EC4899")},
	{"color.red", ui.Hex("#EF4444")},
	{"color.orange", ui.Hex("#F97316")},
	{"color.yellow", ui.Hex("#EAB308")},
	{"color.green", ui.Hex("#22C55E")},
	{"color.teal", ui.Hex("#14B8A6")},
	{"color.slate", ui.Hex("#94A3B8")},
}

func localizedTabColors(locale string) []components.Swatch {
	out := make([]components.Swatch, len(tabColorKeys))
	for i, item := range tabColorKeys {
		out[i] = components.Swatch{
			Name:  i18n.T(locale, item.key),
			Color: item.color,
		}
	}
	return out
}

func tabColorAt(idx int) ui.Color {
	if idx > 0 && idx < len(tabColorKeys) {
		return tabColorKeys[idx].color
	}
	return ui.Transparent
}

// ChatTab represents a single open tab inside a ChatPane. When ThreadID is
// empty, the tab renders the "New Chat / Worktree" composer canvas.
type ChatTab struct {
	ID                string
	ThreadID          string
	CustomTitle       string
	Pinned            bool
	ColorIdx          int
	ComposerInput     string
	ComposerCaret     int // >= 0 sets caret rune offset on next frame after Cmd+Enter newline
	ComposerSelStart  int
	ComposerSelEnd    int
	ComposerLastLen   int
	QuotedRefs        []string
	Attachments       []Attachment
	ShowTray          bool
	TrayInput         string
	ViewMode          int // 0 = Chat, 1 = Interactive TUI
	ChatScroll        ui.ScrollState
	TrayScroll        ui.ScrollState
	LastContentSig    int
	LastTrayLines     int
	ForceScrollBottom bool

	// Per-tab draft state when ThreadID == "" (New Chat canvas).
	NewPrompt      string
	NewPromptCaret int
	NewSelStart    int
	NewSelEnd      int
	NewLastLen     int
	NewRepoIdx     int
	NewBranchIdx   int
	NewModelIdx    int
	NewModelID     string
	NewEffort      string
	NewMode        agent.PermissionMode

	// Optional existing worktree binding when user clicks "+" on a worktree in
	// the sidebar to launch another agent session inside that same worktree.
	TargetRepoID       string
	TargetBranch       string
	TargetBaseBranch   string
	TargetWorktreePath string
	TargetIsDemo       bool
}

// ChatPane is one chat column with its own tab strip and active tab index.
type ChatPane struct {
	ID           string
	Tabs         []*ChatTab
	ActiveTab    int
	TabScroll    ui.ScrollState
	LastTabCount int
}

// TabContextMenuState holds the open floating right-click menu for a tab.
type TabContextMenuState struct {
	Open             bool
	PaneID           string
	TabID            string
	X, Y             float32
	ShowSplitSubmenu bool
}

// RenameTabState holds the open rename modal state triggered by "更改标题" / ⌘R.
type RenameTabState struct {
	Open   bool
	PaneID string
	TabID  string
	Draft  string
}

// CommitModalState holds the editable Commit / Commit & Push confirmation modal.
type CommitModalState struct {
	Open      bool
	ThreadID  string
	Branch    string
	FileCount int
	Message   string
	Push      bool
}

// NewWorktreeModalState holds the modal for creating a standalone Git worktree
// directly from a repository's "+" button in the sidebar (Orca style).
type NewWorktreeModalState struct {
	Open           bool
	RepoID         string
	RepoName       string
	BranchName     string
	BaseBranch     string
	BranchDropOpen bool
	BranchSearch   string
	BranchAnchor   ui.Rect
	AgentDropOpen  bool
	AgentAnchor    ui.Rect
	Provider       Provider
	ModelID        string
	Effort         string
	ModelSearch    string
}

func (p *ChatPane) currentTab() *ChatTab {
	if len(p.Tabs) == 0 {
		return nil
	}
	if p.ActiveTab < 0 {
		p.ActiveTab = 0
	}
	if p.ActiveTab >= len(p.Tabs) {
		p.ActiveTab = len(p.Tabs) - 1
	}
	return p.Tabs[p.ActiveTab]
}

func (a *App) tabTitle(locale string, tab *ChatTab) string {
	if tab == nil {
		return i18n.T(locale, "tab.newChat")
	}
	if tab.CustomTitle != "" {
		return tab.CustomTitle
	}
	if tab.ThreadID != "" {
		if th := a.threadByID(tab.ThreadID); th != nil {
			return th.Title
		}
	}
	return i18n.T(locale, "tab.newChat")
}

func (a *App) focusedPane() *ChatPane {
	if len(a.Panes) == 0 {
		p := &ChatPane{
			ID:   a.nextID("pane"),
			Tabs: []*ChatTab{{ID: a.nextID("tab")}},
		}
		a.Panes = []*ChatPane{p}
		a.FocusedPane = 0
		return p
	}
	if a.FocusedPane < 0 || a.FocusedPane >= len(a.Panes) {
		a.FocusedPane = 0
	}
	return a.Panes[a.FocusedPane]
}

func (a *App) paneIndex(p *ChatPane) int {
	for i, cand := range a.Panes {
		if cand == p {
			return i
		}
	}
	return 0
}

func (a *App) findPaneAndTab(paneID, tabID string) (*ChatPane, int, *ChatTab) {
	for _, p := range a.Panes {
		if p.ID != paneID {
			continue
		}
		for i, tab := range p.Tabs {
			if tab.ID == tabID {
				return p, i, tab
			}
		}
	}
	return nil, -1, nil
}

func (a *App) focusPane(p *ChatPane) {
	a.FocusedPane = a.paneIndex(p)
	if tab := p.currentTab(); tab != nil && tab.ThreadID != "" {
		a.ActiveThreadID = tab.ThreadID
		a.ActiveFileIdx = 0
		a.recordNav(tab.ThreadID)
	}
}

// openThreadInPane focuses an existing tab for threadID in pane, or replaces
// an untouched blank tab, or appends a new tab.
func (a *App) openThreadInPane(p *ChatPane, threadID string) {
	a.FocusedPane = a.paneIndex(p)
	a.ActiveThreadID = threadID
	a.ActiveFileIdx = 0
	a.recordNav(threadID)

	for i, tab := range p.Tabs {
		if tab.ThreadID == threadID {
			p.ActiveTab = i
			return
		}
	}
	if cur := p.currentTab(); cur != nil && cur.ThreadID == "" && cur.NewPrompt == "" && cur.CustomTitle == "" {
		cur.ThreadID = threadID
		return
	}
	p.Tabs = append(p.Tabs, &ChatTab{
		ID:       a.nextID("tab"),
		ThreadID: threadID,
	})
	p.ActiveTab = len(p.Tabs) - 1
}

func (a *App) newBlankTab() *ChatTab {
	prov := a.preferredProvider()
	tab := &ChatTab{
		ID:          a.nextID("tab"),
		NewModelIdx: a.preferredModelIndex(),
		NewModelID:  a.defaultModelIDFor(prov),
		NewEffort:   a.defaultEffortFor(prov),
		NewMode:     agent.DefaultPermissionMode(agent.Provider(prov)),
	}
	if len(a.Repos) > 0 {
		tab.NewBranchIdx = a.preferredBranchIndex(a.Repos[0])
	}
	return tab
}

// openBlankTab appends and activates a fresh "New Chat" tab inside pane.
func (a *App) openBlankTab(p *ChatPane) *ChatTab {
	a.FocusedPane = a.paneIndex(p)
	tab := a.newBlankTab()
	p.Tabs = append(p.Tabs, tab)
	p.ActiveTab = len(p.Tabs) - 1
	return tab
}

// closeTab removes tabIdx from pane. Closing the last tab of a split pane
// collapses that split pane; closing the last tab of the only pane leaves a
// clean blank "New Chat" tab.
func (a *App) closeTab(p *ChatPane, tabIdx int) {
	if tabIdx < 0 || tabIdx >= len(p.Tabs) {
		return
	}
	p.Tabs = slices.Delete(p.Tabs, tabIdx, tabIdx+1)
	if len(p.Tabs) == 0 {
		if len(a.Panes) > 1 {
			idx := a.paneIndex(p)
			a.Panes = slices.Delete(a.Panes, idx, idx+1)
			if a.FocusedPane >= len(a.Panes) {
				a.FocusedPane = len(a.Panes) - 1
			}
			a.SplitVertical = false
			a.syncActiveThreadFromFocus()
			return
		}
		p.Tabs = []*ChatTab{a.newBlankTab()}
		p.ActiveTab = 0
		return
	}
	if p.ActiveTab >= len(p.Tabs) {
		p.ActiveTab = len(p.Tabs) - 1
	}
	if a.paneIndex(p) == a.FocusedPane {
		a.syncActiveThreadFromFocus()
	}
}

// closeOtherTabs closes all unpinned tabs in pane except keepIdx.
func (a *App) closeOtherTabs(p *ChatPane, keepIdx int) {
	if keepIdx < 0 || keepIdx >= len(p.Tabs) {
		return
	}
	keep := p.Tabs[keepIdx]
	var remaining []*ChatTab
	newActive := 0
	for i, tab := range p.Tabs {
		if i == keepIdx || tab.Pinned {
			if tab == keep {
				newActive = len(remaining)
			}
			remaining = append(remaining, tab)
		}
	}
	p.Tabs = remaining
	p.ActiveTab = newActive
	a.focusPane(p)
}

// togglePinTab pins or unpins tabIdx and keeps pinned tabs grouped at the left
// edge of the tab bar while preserving the active selection.
func (a *App) togglePinTab(p *ChatPane, tabIdx int) {
	if tabIdx < 0 || tabIdx >= len(p.Tabs) {
		return
	}
	active := p.currentTab()
	p.Tabs[tabIdx].Pinned = !p.Tabs[tabIdx].Pinned

	var pinned, normal []*ChatTab
	for _, tab := range p.Tabs {
		if tab.Pinned {
			pinned = append(pinned, tab)
		} else {
			normal = append(normal, tab)
		}
	}
	p.Tabs = append(pinned, normal...)
	for i, tab := range p.Tabs {
		if tab == active {
			p.ActiveTab = i
			break
		}
	}
}

// moveTabToSplit moves a tab into a new or existing split pane in dir
// (Right/Left horizontal split, Down/Up vertical split).
func (a *App) moveTabToSplit(srcPane *ChatPane, tabIdx int, dir SplitDirection) {
	if srcPane == nil || tabIdx < 0 || tabIdx >= len(srcPane.Tabs) {
		return
	}
	tab := srcPane.Tabs[tabIdx]
	vertical := dir == SplitDown || dir == SplitUp
	placeFirst := dir == SplitLeft || dir == SplitUp

	// Remove from source pane; if source becomes empty, keep a fresh New Chat tab
	// when creating a split so both panes remain valid.
	srcPane.Tabs = slices.Delete(srcPane.Tabs, tabIdx, tabIdx+1)
	if len(srcPane.Tabs) == 0 {
		srcPane.Tabs = []*ChatTab{{ID: a.nextID("tab")}}
		srcPane.ActiveTab = 0
	} else if srcPane.ActiveTab >= len(srcPane.Tabs) {
		srcPane.ActiveTab = len(srcPane.Tabs) - 1
	}

	if len(a.Panes) == 1 {
		newPane := &ChatPane{
			ID:        a.nextID("pane"),
			Tabs:      []*ChatTab{tab},
			ActiveTab: 0,
		}
		if placeFirst {
			a.Panes = []*ChatPane{newPane, srcPane}
			a.FocusedPane = 0
		} else {
			a.Panes = []*ChatPane{srcPane, newPane}
			a.FocusedPane = 1
		}
		a.SplitVertical = vertical
		a.ChatSplitPct = 50
		a.ShowDiff = false
		a.syncActiveThreadFromFocus()
		return
	}

	// Already in 2-pane mode: move tab to the target side and apply orientation.
	a.SplitVertical = vertical
	targetIdx := 1
	if placeFirst {
		targetIdx = 0
	}
	dst := a.Panes[targetIdx]
	dst.Tabs = append(dst.Tabs, tab)
	dst.ActiveTab = len(dst.Tabs) - 1
	a.FocusedPane = targetIdx
	a.syncActiveThreadFromFocus()
}

// toggleSplitPane toggles between single-pane and side-by-side two-pane chat.
func (a *App) toggleSplitPane() {
	if len(a.Panes) > 1 {
		keep := a.focusedPane()
		a.Panes = []*ChatPane{keep}
		a.FocusedPane = 0
		a.SplitVertical = false
		a.syncActiveThreadFromFocus()
		return
	}
	right := &ChatPane{
		ID:        a.nextID("pane"),
		Tabs:      []*ChatTab{{ID: a.nextID("tab")}},
		ActiveTab: 0,
	}
	a.Panes = append(a.Panes, right)
	a.FocusedPane = 1
	a.SplitVertical = false
	a.ChatSplitPct = 50
	a.ShowDiff = false
}

func (a *App) openTabContextMenu(p *ChatPane, tab *ChatTab, anchor ui.Rect) {
	a.TabMenu = TabContextMenuState{
		Open:             true,
		PaneID:           p.ID,
		TabID:            tab.ID,
		X:                anchor.X,
		Y:                anchor.Y + anchor.H + 4,
		ShowSplitSubmenu: false,
	}
}

func (a *App) closeTabContextMenu() {
	a.TabMenu.Open = false
	a.TabMenu.ShowSplitSubmenu = false
}

func (a *App) startRenameTab(locale string, p *ChatPane, tab *ChatTab) {
	if p == nil || tab == nil {
		return
	}
	a.closeTabContextMenu()
	a.RenameTab = RenameTabState{
		Open:   true,
		PaneID: p.ID,
		TabID:  tab.ID,
		Draft:  a.tabTitle(locale, tab),
	}
}

func (a *App) commitRenameTab() {
	if !a.RenameTab.Open {
		return
	}
	_, _, tab := a.findPaneAndTab(a.RenameTab.PaneID, a.RenameTab.TabID)
	if tab != nil {
		tab.CustomTitle = a.RenameTab.Draft
	}
	a.RenameTab.Open = false
}

func (a *App) syncActiveThreadFromFocus() {
	p := a.focusedPane()
	if tab := p.currentTab(); tab != nil && tab.ThreadID != "" {
		a.ActiveThreadID = tab.ThreadID
		a.ActiveFileIdx = 0
	}
}

func (a *App) threadByID(id string) *Thread {
	for _, t := range a.Threads {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (a *App) activeTab() *ChatTab {
	return a.focusedPane().currentTab()
}

// removeThreadFromTabs cleans up tabs referencing a deleted worktree thread.
func (a *App) removeThreadFromTabs(threadID string) {
	for i := len(a.Panes) - 1; i >= 0; i-- {
		p := a.Panes[i]
		for j := len(p.Tabs) - 1; j >= 0; j-- {
			if p.Tabs[j].ThreadID == threadID {
				a.closeTab(p, j)
				if i >= len(a.Panes) {
					break
				}
			}
		}
	}
}
