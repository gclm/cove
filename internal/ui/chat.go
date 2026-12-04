package coveui

import (
	"fmt"
	"math"
	"strings"

	"cove/internal/components"
	"cove/internal/i18n"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
)

func (a *App) renderChatPane(c *ui.Context, pal components.Palette, pane *ChatPane, paneIdx int) {
	isFocused := paneIdx == a.FocusedPane
	isLastPane := paneIdx == len(a.Panes)-1
	tab := pane.currentTab()

	ui.Column(c.Key(pane.ID)).Fill().Background(pal.Background).Children(func() {
		a.renderTabBar(c, pal, pane, paneIdx, isFocused, isLastPane)

		if tab == nil || tab.ThreadID == "" {
			a.renderNewThreadCanvas(c, pal, pane, tab)
			return
		}

		t := a.threadByID(tab.ThreadID)
		if t == nil {
			a.renderNewThreadCanvas(c, pal, pane, tab)
			return
		}

		a.renderThreadSubheader(c, pal, pane, tab, t)

		if tab.ViewMode == 1 {
			a.renderAgentTUIView(c, pal, pane, tab, t)
			return
		}

		// Auto-follow the bottom whenever new messages, tokens, or tool calls
		// arrive (or immediately after sending), unless the user manually scrolled up.
		sig := threadContentSignature(t)
		nearBottom := tab.ChatScroll.MaxY <= 0 || tab.ChatScroll.Y >= tab.ChatScroll.MaxY-24
		if tab.ForceScrollBottom || (tab.LastContentSig != 0 && sig != tab.LastContentSig && nearBottom) {
			tab.ChatScroll.Y = math.MaxFloat32
			tab.ForceScrollBottom = false
		}
		tab.LastContentSig = sig

		scrollWrap := ui.Box(c).Grow(1).FillWidth()
		wrapBounds := scrollWrap.Bounds()
		scrollWrap.Children(func() {
			ui.Scroll(c.Key("scroll-"+tab.ID)).TrackScroll(&tab.ChatScroll).Fill().Padding(18, 22).Children(func() {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Column(c).FillWidth().MaxWidth(740).Gap(20).Padding(0, 0, 14, 0).Children(func() {
						for i, msg := range t.Messages {
							isLast := i == len(t.Messages)-1
							a.renderMessage(c, pal, pane, tab, t, msg, isLast)
						}
					})
				})
			})

			if tab.ChatScroll.MaxY > 40 && tab.ChatScroll.Y < tab.ChatScroll.MaxY-48 {
				jump := ui.ButtonBase(c.Key("jump-bottom-"+tab.ID)).
					Absolute().
					Bottom(10).
					ZIndex(10).
					Padding(5, 12).
					Radius(components.RadiusPill).
					Background(pal.Surface).
					Border(1, pal.Border).
					Shadow(0, 4, 14, 0, pal.ShadowSoft).
					Gap(5).
					AlignItems(ui.Center).
					Cursor(ui.CursorPointer).
					Label(a.t(c, "chat.scrollToBottom"))
				if wrapBounds.W > 140 {
					jump.Left((wrapBounds.W - 108) / 2)
				} else {
					jump.Right(16)
				}
				if jump.Hovered() {
					jump.Background(pal.SurfaceHover).BorderColor(pal.BorderStrong)
				}
				jump.Children(func() {
					ui.Icon(c, icons.arrowDown).FontSize(12).TextColor(pal.TextSecondary)
					ui.Text(c, a.t(c, "chat.scrollToBottom")).FontSize(11).FontWeight(500).TextColor(pal.Text).SingleLine()
				})
				if jump.Clicked() {
					tab.ChatScroll.Y = math.MaxFloat32
					tab.ForceScrollBottom = true
				}
			}
		})

		if tab.ShowTray {
			a.renderTerminalTray(c, pal, tab, t)
		}

		a.renderComposer(c, pal, pane, tab, t)
	})
}

func (a *App) renderTabBar(c *ui.Context, pal components.Palette, pane *ChatPane, paneIdx int, isFocused, isLastPane bool) {
	bar := c.TitleBar()
	barH := max(float32(40), bar.Height)
	padL := float32(8)
	if paneIdx == 0 && a.SidebarHidden && bar.Left > 0 {
		padL = bar.Left + 8
	}
	padR := float32(8)
	if isLastPane && bar.Right > 0 && !(a.ShowDiff && a.activeThread() != nil) {
		padR = bar.Right + 8
	}
	ui.Row(c).
		Height(barH).
		Padding(4, padR, 0, padL).
		Background(pal.Stage).
		BorderWidth(0, 0, 1, 0).
		BorderColor(pal.BorderSubtle).
		AlignItems(ui.End).
		Justify(ui.SpaceBetween).
		Gap(6).
		DragWindow().
		Shrink(0).
		Children(func() {
			if len(pane.Tabs) > pane.LastTabCount && pane.LastTabCount > 0 {
				pane.TabScroll.X = math.MaxFloat32
			}
			pane.LastTabCount = len(pane.Tabs)

			ui.Row(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.End).Children(func() {
				if paneIdx == 0 && a.SidebarHidden {
					ui.Box(c).Margin(0, 2, 4, 0).Shrink(0).Children(func() {
						if components.IconButton(c, pal, a.t(c, "tab.toggleSidebarLabel"), icons.panelLeft, false) {
							a.SidebarHidden = false
						}
					})
				}
				ui.ScrollHorizontal(c.Key("tab-scroll-"+pane.ID)).TrackScroll(&pane.TabScroll).Scrollbars(false).Grow(1).MinWidth(0).Children(func() {
					ui.Row(c).Gap(3).AlignItems(ui.End).Children(func() {
						// Defer tab closure until after the loop: slices.Delete zeroes the
						// vacated tail slot in the backing array, which would hand a nil
						// *ChatTab to the next range iteration and panic.
						closeIdx := -1
						for i, tab := range pane.Tabs {
							if a.renderSingleTab(c, pal, pane, tab, i, i == pane.ActiveTab, isFocused) {
								closeIdx = i
							}
						}
						if closeIdx >= 0 {
							a.closeTab(pane, closeIdx)
						}
					})
				})

				addBtn := ui.ButtonBase(c.Key("add-tab-"+pane.ID)).
					Size(28, 28).
					Margin(0, 0, 4, 2).
					Radius(8).
					Center().
					Cursor(ui.CursorPointer).
					Shrink(0).
					Label(a.t(c, "tab.newTabLabel"))
				if addBtn.Hovered() {
					addBtn.Background(pal.SurfaceHover)
				}
				addBtn.Children(func() {
					ui.Icon(c, icons.plus).FontSize(13).TextColor(pal.TextMuted)
				})
				if addBtn.Clicked() {
					a.openBlankTab(pane)
				}
			})

			ui.Row(c).Gap(4).Margin(0, 0, 4, 0).AlignItems(ui.Center).Shrink(0).Children(func() {
				if isLastPane {
					if components.IconButton(c, pal, a.t(c, "tab.splitChatLabel"), icons.split, len(a.Panes) > 1) {
						a.toggleSplitPane()
					}

					// Compact live language switcher ("EN" / "中文").
					langBtn := ui.ButtonBase(c.Key("toggle-lang")).
						Height(28).
						Padding(0, 8).
						Radius(8).
						Center().
						Cursor(ui.CursorPointer).
						Shrink(0).
						Label(a.t(c, "tab.toggleLangLabel"))
					langFg := pal.TextMuted
					if langBtn.Hovered() {
						langBtn.Background(pal.SurfaceHover)
						langFg = pal.Text
					}
					langBtn.Children(func() {
						ui.Text(c, i18n.ShortLabel(a.lang(c))).FontSize(11).FontWeight(500).TextColor(langFg).SingleLine()
					})
					if langBtn.Clicked() {
						a.toggleLocale(c)
					}

					themeIcon := icons.moon
					if pal.Dark {
						themeIcon = icons.sun
					}
					if components.IconButton(c, pal, a.t(c, "tab.toggleThemeLabel"), themeIcon, false) {
						if pal.Dark {
							a.ThemeMode = 1
						} else {
							a.ThemeMode = 2
						}
						a.savePreferences()
					}

					if active := a.activeThread(); active != nil {
						diffLbl := a.tf(c, "tab.diffCount", map[string]any{"count": len(active.Files)})
						if components.SecondaryButton(c, pal, diffLbl, nil) {
							a.ShowDiff = !a.ShowDiff
						}
					}
				} else if paneIdx > 0 {
					if components.IconButton(c, pal, a.t(c, "tab.closeSplitLabel"), icons.closeX, false) {
						a.toggleSplitPane()
					}
				}
			})
		})
}

func (a *App) renderSingleTab(c *ui.Context, pal components.Palette, pane *ChatPane, tab *ChatTab, tabIdx int, active, paneFocused bool) (wantClose bool) {
	if tab == nil {
		return false
	}
	title := a.tabTitle(a.lang(c), tab)
	var leadBrand Provider
	var hasLeadBrand bool
	var statusDot ui.Color
	var spinning bool

	if tab.ThreadID != "" {
		if th := a.threadByID(tab.ThreadID); th != nil {
			leadBrand = th.Provider
			hasLeadBrand = true
			if th.Status == StatusWaiting {
				statusDot = pal.Warning
			} else if th.Status == StatusRunning {
				spinning = true
			}
		}
	}

	accentColor := tabColorAt(tab.ColorIdx)

	tabBox := ui.Row(c.Key(tab.ID)).
		Height(34).
		MaxWidth(186).
		MinWidth(100).
		Padding(0, 6, 0, 10).
		Gap(6).
		Radius(10, 10, 0, 0).
		AlignItems(ui.Center).
		Shrink(1)
	tabHovered := tabBox.Hovered()

	if active {
		tabBox.Background(pal.Background).
			BorderWidth(1, 1, 0, 1).
			BorderColor(pal.Border)
		if accentColor != ui.Transparent {
			tabBox.BorderWidth(2.5, 1, 0, 1).BorderColor(accentColor)
		} else if paneFocused && len(a.Panes) > 1 {
			tabBox.BorderWidth(2, 1, 0, 1).BorderColor(pal.BorderStrong)
		}
	} else {
		tabBox.Background(ui.Transparent).BorderWidth(1, 1, 0, 1).BorderColor(ui.Transparent)
		if accentColor != ui.Transparent {
			tabBox.BorderWidth(2, 0, 0, 0).BorderColor(accentColor.Alpha(0.75))
		}
	}

	tabBox.Children(func() {
		sel := ui.ButtonBase(c.Key("sel-"+tab.ID)).
			Grow(1).
			MinWidth(0).
			FillHeight().
			Gap(6).
			AlignItems(ui.Center).
			Justify(ui.Start).
			Cursor(ui.CursorPointer).
			Label("Tab " + title)
		sel.Children(func() {
			if accentColor != ui.Transparent {
				ui.Box(c).Size(7, 7).Radius(components.RadiusPill).Background(accentColor).Shrink(0)
			}
			if spinning {
				ui.Spinner(c).FontSize(11).TextColor(pal.TextMuted)
			} else if hasLeadBrand {
				renderProviderIcon(c, leadBrand, 13, pal)
			} else {
				ui.Icon(c, icons.chatIcon).FontSize(12).TextColor(pal.TextMuted)
			}
			fg := pal.TextMuted
			if active {
				fg = pal.Text
			}
			ui.Text(c, title).FontSize(12).FontWeight(500).TextColor(fg).SingleLine().Grow(1).MinWidth(0)
			if statusDot != ui.Transparent {
				ui.Box(c).Size(6, 6).Radius(components.RadiusPill).Background(statusDot).Shrink(0)
			}
		})
		if sel.Clicked() {
			pane.ActiveTab = tabIdx
			a.focusPane(pane)
		}
		if sel.RightClicked() {
			pane.ActiveTab = tabIdx
			a.focusPane(pane)
			a.openTabContextMenu(pane, tab, tabBox.Bounds())
		}

		if tab.Pinned {
			ui.Icon(c, icons.pin).FontSize(11).TextColor(pal.TextMuted)
		} else {
			closeBtn := ui.ButtonBase(c.Key("close-"+tab.ID)).
				Size(20, 20).
				Radius(6).
				Center().
				Cursor(ui.CursorPointer).
				Shrink(0).
				Label("Close " + title)
			if closeBtn.Hovered() {
				closeBtn.Background(pal.SurfaceHover)
			}
			if !active && !tabHovered && !closeBtn.Hovered() {
				closeBtn.Opacity(0)
			}
			closeBtn.Children(func() {
				ui.Icon(c, icons.closeX).FontSize(11).TextColor(pal.TextMuted)
			})
			if closeBtn.Clicked() {
				wantClose = true
			}
		}
	})
	return wantClose
}

func (a *App) renderThreadSubheader(c *ui.Context, pal components.Palette, pane *ChatPane, tab *ChatTab, t *Thread) {
	compact := len(a.Panes) > 1 || a.ShowDiff
	ui.Row(c).
		Height(44).
		Padding(0, 18).
		BorderWidth(0, 0, 1, 0).
		BorderColor(pal.BorderSubtle).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Gap(10).
		Shrink(0).
		Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).
					Padding(3, 8).
					Gap(5).
					Radius(components.RadiusPill).
					Background(pal.SurfaceMuted).
					AlignItems(ui.Center).
					Shrink(1).
					MinWidth(0).
					Children(func() {
						ui.Icon(c, icons.branch).FontSize(11).TextColor(pal.TextMuted)
						ui.Text(c, t.Branch).Font(components.MonoFont).FontSize(11).TextColor(pal.TextMuted).SingleLine()
					})

				switch t.Status {
				case StatusWaiting:
					components.StatusPill(c, pal.WarningBg, pal.Warning, icons.hand, false, a.t(c, "status.waiting"))
				case StatusRunning:
					lbl := a.t(c, "status.running")
					if !compact {
						lbl = a.tf(c, "status.runningElapsed", map[string]any{"elapsed": t.Elapsed})
					}
					components.StatusPill(c, pal.SurfaceMuted, pal.TextMuted, nil, true, lbl)
				default:
					components.StatusPill(c, pal.SuccessBg, pal.Success, icons.check, false, a.t(c, "status.ready"))
				}
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				prevMode := tab.ViewMode
				components.Segmented(c, pal, &tab.ViewMode, false, a.t(c, "chat.modeChat"), a.t(c, "chat.modeTUI"))
				if tab.ViewMode != prevMode {
					a.focusPane(pane)
					if tab.ViewMode == 1 {
						a.ensureAgentTUI(c, t, false)
					} else {
						a.refreshThreadDiffsAsync(t, nil, false)
					}
				}

				if !compact {
					if components.GhostButton(c, pal, a.t(c, "header.ide"), icons.external, pal.TextMuted, false) {
						a.focusPane(pane)
						a.openThreadInIDE(c, t)
					}
				} else {
					if components.IconButton(c, pal, a.t(c, "header.ide"), icons.external, false) {
						a.focusPane(pane)
						a.openThreadInIDE(c, t)
					}
				}
			})
		})
}

func (a *App) renderAgentTUIView(c *ui.Context, pal components.Palette, pane *ChatPane, tab *ChatTab, t *Thread) {
	if t.AgentTermCmd == "" {
		a.ensureAgentTUI(c, t, false)
	}

	ui.Column(c.Key("tui-"+tab.ID)).Grow(1).FillWidth().Background(pal.Background).Children(func() {
		// Slim TUI toolbar: CLI command preview + PTY status badge + Restart + Diff refresh.
		ui.Row(c).
			Height(38).
			Padding(0, 14).
			Background(pal.Stage).
			BorderWidth(0, 0, 1, 0).
			BorderColor(pal.BorderSubtle).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Gap(10).
			Shrink(0).
			Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
					renderProviderIcon(c, t.Provider, 14, pal)
					ui.Text(c, "$ "+t.AgentTermCmd).
						Font(components.MonoFont).
						FontSize(11).
						FontWeight(500).
						TextColor(pal.Text).
						SingleLine().
						Grow(1).
						MinWidth(0)
					if t.AgentTerm != nil {
						components.Badge(c, pal.SuccessBg, pal.Success, a.t(c, "chat.tuiLive"))
					} else {
						components.Badge(c, pal.SurfaceMuted, pal.TextMuted, a.t(c, "chat.tuiPreview"))
					}
				})

				ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
					if components.GhostButton(c, pal, a.t(c, "chat.tuiRestart"), icons.refresh, pal.TextMuted, false) {
						a.focusPane(pane)
						a.ensureAgentTUI(c, t, true)
					}
				})
			})

		// Live GPU-rendered libghostty-vt interactive CLI.
		if t.AgentTerm != nil {
			terminal.View(c, t.AgentTerm).Grow(1).FillWidth()
			return
		}

		// Clean fallback preview (headless tests or missing CLI binary).
		ui.Scroll(c.Key("tui-fallback-"+tab.ID)).Grow(1).FillWidth().Padding(20, 24).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(740).Gap(14).Children(func() {
				components.Card(c, pal).Padding(16).Gap(10).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, icons.terminal).FontSize(14).TextColor(pal.Text)
							sessionLbl := a.t(c, "chat.tuiFreshSession")
							if t.SessionID != "" {
								sessionLbl = a.tf(c, "chat.tuiResumeSession", map[string]any{"id": t.SessionID})
							}
							ui.Text(c, sessionLbl).FontSize(13).FontWeight(600).TextColor(pal.Text).SingleLine()
						})
						ui.Text(c, t.WorktreePath).Font(components.MonoFont).FontSize(11).TextColor(pal.TextMuted).SingleLine()
					})

					components.Inset(c, pal).Padding(10, 12).Gap(4).Children(func() {
						ui.Text(c, "$ "+t.AgentTermCmd).Font(components.MonoFont).FontSize(12).TextColor(pal.Text).Selectable()
						if t.AgentTermErr != "" {
							ui.Text(c, "✕ "+t.AgentTermErr).Font(components.MonoFont).FontSize(11).TextColor(pal.Danger)
						}
					})

					ui.Text(c, a.t(c, "chat.tuiFallbackHint")).FontSize(12).TextColor(pal.TextMuted)
				})

				if len(t.TerminalLogs) > 0 {
					components.Inset(c, pal).Padding(12, 14).Gap(4).Children(func() {
						for _, line := range t.TerminalLogs {
							col := pal.TextMuted
							if strings.HasPrefix(line, "✓") {
								col = pal.Success
							} else if strings.HasPrefix(line, "$") {
								col = pal.Text
							} else if strings.HasPrefix(line, "✕") {
								col = pal.Danger
							}
							ui.Text(c, line).Font(components.MonoFont).FontSize(11).TextColor(col).Selectable()
						}
					})
				}
			})
		})
	})
}

func (a *App) renderNewThreadCanvas(c *ui.Context, pal components.Palette, pane *ChatPane, tab *ChatTab) {
	if tab == nil {
		return
	}
	if len(a.Repos) == 0 {
		ui.Column(c.Key("blank-empty-"+tab.ID)).Grow(1).FillWidth().Center().Padding(32).Children(func() {
			ui.Column(c).MaxWidth(440).Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Box(c).
					Size(48, 48).
					Radius(14).
					Background(pal.SurfaceMuted).
					Border(1, pal.BorderSubtle).
					Center().
					Children(func() {
						ui.Icon(c, icons.folder).FontSize(20).TextColor(pal.TextMuted)
					})
				ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
					ui.Text(c, a.t(c, "blank.noRepoTitle")).FontSize(16).FontWeight(600).TextColor(pal.Text)
					ui.Text(c, a.t(c, "blank.noRepoSubtitle")).FontSize(12).TextColor(pal.TextMuted)
				})
				if components.PrimaryButton(c, pal, a.t(c, "blank.addRepoCTA"), icons.plus) {
					a.addLocalRepoDialog(c)
				}
			})
		})
		return
	}
	repo := a.Repos[tab.NewRepoIdx%len(a.Repos)]
	models := a.enabledModels()
	model := models[tab.NewModelIdx%len(models)]
	bases := a.repoBranches(repo)
	base := bases[tab.NewBranchIdx%len(bases)]

	ui.Column(c.Key("blank-"+tab.ID)).Grow(1).FillWidth().Children(func() {
		ui.Scroll(c).Grow(1).FillWidth().Padding(32, 24).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(580).Gap(18).Padding(36, 0, 12, 0).AlignItems(ui.Center).Children(func() {
					ui.Box(c).
						Size(42, 42).
						Radius(12).
						Background(pal.SurfaceMuted).
						Border(1, pal.BorderSubtle).
						Center().
						Children(func() {
							ui.Icon(c, icons.chatIcon).FontSize(18).TextColor(pal.TextMuted)
						})

					ui.Column(c).AlignItems(ui.Center).Gap(5).Children(func() {
						ui.Text(c, a.t(c, "blank.title")).FontSize(16).FontWeight(600).TextColor(pal.Text)
						ui.Text(c, a.t(c, "blank.subtitle")).FontSize(12).TextColor(pal.TextMuted)
					})

					suggestions := []string{
						a.t(c, "blank.suggestion1"),
						a.t(c, "blank.suggestion2"),
						a.t(c, "blank.suggestion3"),
						a.t(c, "blank.suggestion4"),
					}
					ui.Column(c).FillWidth().Gap(8).Padding(8, 0, 0, 0).Children(func() {
						for i := 0; i < len(suggestions); i += 2 {
							ui.Row(c).FillWidth().Gap(8).Children(func() {
								for j := i; j < i+2 && j < len(suggestions); j++ {
									s := suggestions[j]
									btn := ui.ButtonBase(c.Key(fmt.Sprintf("%s-sug-%d", tab.ID, j))).
										Grow(1).
										Padding(9, 13).
										Radius(12).
										Background(pal.Surface).
										Border(1, pal.Border).
										Justify(ui.Start).
										Cursor(ui.CursorPointer).
										Label(s)
									if btn.Hovered() {
										btn.Background(pal.SurfaceMuted).BorderColor(pal.BorderStrong)
									}
									btn.Children(func() {
										ui.Text(c, s).FontSize(12).TextColor(pal.TextSecondary).SingleLine()
									})
									if btn.Clicked() {
										a.focusPane(pane)
										tab.NewPrompt = s
									}
								}
							})
						}
					})
				})
			})
		})

		ui.Column(c).FillWidth().Padding(8, 22, 16, 22).AlignItems(ui.Center).Shrink(0).Children(func() {
			components.ComposerSurface(c, pal).MaxWidth(740).Children(func() {
				area := ui.TextAreaBase(c.Key("new-ta-"+tab.ID), &tab.NewPrompt).
					Label(a.t(c, "blank.placeholder")).
					Placeholder(a.t(c, "blank.placeholder")).
					PlaceholderColor(pal.TextMuted).
					FontSize(13).
					TextColor(pal.Text).
					Lines(2, 5).
					FillWidth().
					OnTextKey(func(k ui.TextKey) bool {
						if k.Key != ui.KeyEnter {
							return false
						}
						if k.Mods == ui.Cmd {
							next, nextCaret := insertNewlineAtCaret(k.Text(), tab.NewSelStart, tab.NewSelEnd, tab.NewLastLen)
							k.SetText(next)
							tab.NewPromptCaret = nextCaret
							return true
						}
						if k.Mods != 0 {
							return false
						}
						tab.NewPrompt = k.Text()
						if strings.TrimSpace(tab.NewPrompt) != "" {
							a.createThreadInTab(nil, pane, tab)
							k.SetText("")
						} else {
							a.createThreadInTab(nil, pane, tab)
						}
						return true
					})
				if tab.NewPromptCaret > 0 {
					area.SetTextSelection(tab.NewPromptCaret, tab.NewPromptCaret)
					tab.NewPromptCaret = 0
				}
				tab.NewSelStart, tab.NewSelEnd = area.TextSelection()
				tab.NewLastLen = len([]rune(tab.NewPrompt))

				compact := len(a.Panes) > 1 || (a.ShowDiff && a.activeThread() != nil)
				repoLabel := repo.Name
				selectedModelID := tab.NewModelID
				if selectedModelID == "" {
					selectedModelID = a.defaultModelIDFor(model.Provider)
				}
				selectedEffort := tab.NewEffort
				if selectedEffort == "" {
					selectedEffort = a.defaultEffortFor(model.Provider)
				}
				modelLabel := a.composerModelLabel(c, model.Provider, selectedModelID, selectedEffort, len(a.Panes) > 1)
				startLabel := a.t(c, "blank.startWorktree")
				if tab.TargetBranch != "" {
					shortTarget := tab.TargetBranch
					for _, prefix := range []string{"feat/", "fix/", "chore/", "task/"} {
						shortTarget = strings.TrimPrefix(shortTarget, prefix)
					}
					startLabel = a.tf(c, "blank.startSessionInWorktree", map[string]any{"branch": truncateRunes(shortTarget, 14)})
				}
				if compact {
					if parts := strings.Split(repo.Name, "/"); len(parts) > 1 {
						repoLabel = parts[len(parts)-1]
					}
					if len(a.Panes) > 1 {
						startLabel = a.t(c, "blank.startShort")
					}
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
						if tab.TargetWorktreePath != "" {
							// Bound to an existing worktree: display its branch pill cleanly.
							ui.Row(c).
								Padding(4, 9).
								Gap(5).
								Radius(components.RadiusControl).
								Background(pal.SurfaceMuted).
								AlignItems(ui.Center).
								Children(func() {
									ui.Icon(c, icons.branch).FontSize(11).TextColor(pal.TextMuted)
									ui.Text(c, tab.TargetBranch).Font(components.MonoFont).FontSize(11).TextColor(pal.Text).SingleLine()
								})
						} else {
							repoWrap := ui.Box(c.Key("blank-repo-" + tab.ID))
							repoWrap.Children(func() {
								active := a.SimplePicker.Open && a.SimplePicker.Kind == "repo" && a.SimplePicker.TabID == tab.ID
								if components.GhostButton(c, pal, repoLabel+" ▾", icons.folder, pal.TextMuted, active) {
									a.focusPane(pane)
									a.openSimplePicker("repo", pane, tab, repoWrap.Bounds())
								}
							})
							brWrap := ui.Box(c.Key("blank-br-" + tab.ID))
							brWrap.Children(func() {
								active := a.SimplePicker.Open && a.SimplePicker.Kind == "branch" && a.SimplePicker.TabID == tab.ID
								if components.GhostButton(c, pal, base+" ▾", icons.branch, pal.TextMuted, active) {
									a.focusPane(pane)
									a.openSimplePicker("branch", pane, tab, brWrap.Bounds())
								}
							})
						}
						modelWrap := ui.Box(c.Key("blank-mdl-" + tab.ID))
						modelWrap.Children(func() {
							active := a.ModelPicker.Open && a.ModelPicker.TabID == tab.ID
							if brandGhostButton(c, pal, modelLabel+" ▾", model.Provider, active) {
								a.focusPane(pane)
								a.openModelPicker(pane, tab, true, model.Provider, selectedModelID, selectedEffort, modelWrap.Bounds())
							}
						})
						if !compact {
							modeOpt := a.permissionModeOption(model.Provider, tab.NewMode)
							modeLbl := a.t(c, modeOpt.LabelKey)
							modeCol := pal.TextMuted
							if modeOpt.Danger {
								modeCol = pal.Danger
							}
							modeWrap := ui.Box(c.Key("blank-mode-" + tab.ID))
							modeWrap.Children(func() {
								active := a.SimplePicker.Open && a.SimplePicker.Kind == "mode" && a.SimplePicker.TabID == tab.ID
								if components.GhostButton(c, pal, modeLbl+" ▾", icons.shield, modeCol, active) {
									a.focusPane(pane)
									a.openSimplePicker("mode", pane, tab, modeWrap.Bounds())
								}
							})
						}
					})

					ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
						if !compact {
							components.Keycap(c, pal, "↵", false)
						}
						if components.PrimaryButton(c, pal, startLabel, icons.send) {
							a.createThreadInTab(c, pane, tab)
						}
					})
				})
			})
		})
	})
}

func (a *App) renderMessage(c *ui.Context, pal components.Palette, pane *ChatPane, tab *ChatTab, t *Thread, m *Message, isLast bool) {
	if m.IsUser {
		ui.Row(c.Key(m.ID)).FillWidth().Children(func() {
			ui.Spacer(c)
			ui.Box(c).
				MaxWidth(540).
				Padding(10, 15).
				Radius(18).
				Background(pal.SurfaceMuted).
				Border(1, pal.BorderSubtle).
				Children(func() {
					ui.Text(c, m.Text).Selectable().FontSize(13).TextColor(pal.Text)
				})
		})
		return
	}

	msgCol := ui.Column(c.Key(m.ID)).FillWidth().Gap(12)
	msgHovered := msgCol.Hovered()
	msgCol.Children(func() {
		if m.ThinkingLive {
			// Calm, borderless inline thinking indicator aligned with the finished
			// ReasoningBlock trigger; Stop lives naturally on the composer CTA.
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Row(c).
					AlignSelf(ui.Start).
					Padding(4, 2).
					Gap(7).
					AlignItems(ui.Center).
					Children(func() {
						renderProviderIcon(c, t.Provider, 14, pal)
						ui.Text(c, a.t(c, "chat.thinking")).FontSize(12).FontWeight(500).TextColor(pal.TextMuted).SingleLine()
						ui.Spinner(c).FontSize(11).TextColor(pal.TextMuted)
					})
				if m.Reasoning != nil && len(m.Reasoning.Steps) > 0 {
					ui.Column(c).
						MarginStart(6).
						PaddingStart(12).
						BorderWidth(0, 0, 0, 2).
						BorderColor(pal.BorderSubtle).
						Gap(4).
						Children(func() {
							for _, step := range m.Reasoning.Steps {
								ui.Text(c, step).FontSize(12).TextColor(pal.TextMuted)
							}
						})
				}
			})
		} else if m.Reasoning != nil {
			a.renderReasoningBlock(c, pal, t, m.Reasoning)
		}

		if m.Text != "" {
			markdown.View(c, m.Text, &a.MarkdownOpts)
		}

		if m.Tools != nil {
			a.renderToolCallGroup(c, pal, t, m.Tools)
		}

		if m.InlineDiff != nil && len(t.Files) > 0 {
			a.renderInlineDiffCard(c, pal, pane, tab, t, m.InlineDiff)
		}

		if m.Approval != nil {
			a.renderApprovalCard(c, pal, pane, t, m.Approval)
		}

		if !m.ThinkingLive && strings.TrimSpace(m.Text) != "" {
			canRetry := isLast && t.Status != StatusRunning && lastUserPrompt(t) != ""
			actions := ui.Row(c.Key("msg-act-"+m.ID)).Gap(4).AlignItems(ui.Center)
			if !msgHovered && !actions.Hovered() {
				actions.Opacity(0.55)
			}
			actions.Children(func() {
				copyBtn := ui.ButtonBase(c.Key("copy-msg-"+m.ID)).
					Padding(3, 7).
					Radius(7).
					Gap(5).
					AlignItems(ui.Center).
					Cursor(ui.CursorPointer).
					Label(a.t(c, "chat.copyResponse"))
				if copyBtn.Hovered() {
					copyBtn.Background(pal.SurfaceHover)
				}
				copyBtn.Children(func() {
					ui.Icon(c, icons.copyIcon).FontSize(11).TextColor(pal.TextMuted)
					ui.Text(c, a.t(c, "chat.copyResponse")).FontSize(11).TextColor(pal.TextMuted).SingleLine()
				})
				if copyBtn.Clicked() {
					c.WriteClipboard(m.Text)
					c.Toast(a.t(c, "toast.copiedResponse"))
				}

				if canRetry {
					retryBtn := ui.ButtonBase(c.Key("retry-msg-"+m.ID)).
						Padding(3, 7).
						Radius(7).
						Gap(5).
						AlignItems(ui.Center).
						Cursor(ui.CursorPointer).
						Label(a.t(c, "chat.retryResponse"))
					if retryBtn.Hovered() {
						retryBtn.Background(pal.SurfaceHover)
					}
					retryBtn.Children(func() {
						ui.Icon(c, icons.refresh).FontSize(11).TextColor(pal.TextMuted)
						ui.Text(c, a.t(c, "chat.retryResponse")).FontSize(11).TextColor(pal.TextMuted).SingleLine()
					})
					if retryBtn.Clicked() {
						a.retryLastPrompt(c, pane, tab, t)
					}
				}
			})
		}
	})
}

func lastUserPrompt(t *Thread) string {
	if t == nil {
		return ""
	}
	for i := len(t.Messages) - 1; i >= 0; i-- {
		if t.Messages[i].IsUser && strings.TrimSpace(t.Messages[i].Text) != "" {
			return strings.TrimSpace(t.Messages[i].Text)
		}
	}
	return ""
}

func (a *App) retryLastPrompt(c *ui.Context, pane *ChatPane, tab *ChatTab, t *Thread) {
	prompt := lastUserPrompt(t)
	if prompt == "" || t == nil {
		return
	}
	a.focusPane(pane)
	tab.ComposerInput = prompt
	a.sendMessageInTab(c, pane, tab)
}

func (a *App) renderReasoningBlock(c *ui.Context, pal components.Palette, t *Thread, r *ReasoningBlock) {
	ui.Column(c.Key(r.ID)).FillWidth().Gap(6).Children(func() {
		chev := icons.chevronR
		if r.Open {
			chev = icons.chevronD
		}
		lbl := a.tf(c, "chat.thoughtFor", map[string]any{"duration": r.Duration})
		trig := ui.ButtonBase(c).
			AlignSelf(ui.Start).
			Padding(4, 9).
			Radius(components.RadiusControl).
			Gap(7).
			AlignItems(ui.Center).
			Cursor(ui.CursorPointer).
			Label(lbl)
		if trig.Hovered() {
			trig.Background(pal.SurfaceHover)
		}
		trig.Children(func() {
			renderProviderIcon(c, t.Provider, 14, pal)
			ui.Text(c, lbl).FontSize(12).TextColor(pal.TextMuted).SingleLine()
			ui.Icon(c, chev).FontSize(12).TextColor(pal.TextMuted)
		})
		if trig.Clicked() {
			r.Open = !r.Open
		}

		if r.Open {
			ui.Column(c).
				MarginStart(6).
				PaddingStart(12).
				BorderWidth(0, 0, 0, 2).
				BorderColor(pal.Border).
				Gap(4).
				Children(func() {
					for _, step := range r.Steps {
						ui.Text(c, step).FontSize(12).TextColor(pal.TextMuted)
					}
				})
		}
	})
}

func (a *App) localizedToolGroupLabel(c *ui.Context, g *ToolCallGroup) string {
	n := len(g.Items)
	if n == 0 {
		return g.Label
	}
	running := false
	for _, it := range g.Items {
		if it.Running {
			running = true
			break
		}
	}
	if running {
		if n == 1 {
			return a.t(c, "chat.usingToolOne")
		}
		return a.tf(c, "chat.usingTools", map[string]any{"count": n})
	}
	if n == 1 {
		return a.t(c, "chat.usedToolOne")
	}
	return a.tf(c, "chat.usedTools", map[string]any{"count": n})
}

func (a *App) localizedToolMeta(c *ui.Context, meta string) string {
	switch meta {
	case "running":
		return a.t(c, "chat.toolRunning")
	case "done":
		return a.t(c, "chat.toolDone")
	case "stopped":
		return a.t(c, "chat.toolStopped")
	default:
		return meta
	}
}

func (a *App) renderToolCallGroup(c *ui.Context, pal components.Palette, t *Thread, g *ToolCallGroup) {
	groupLabel := a.localizedToolGroupLabel(c, g)
	components.Card(c.Key(g.ID), pal).Clip().Children(func() {
		chev := icons.chevronR
		if g.Open {
			chev = icons.chevronD
		}
		hdr := ui.ButtonBase(c).
			FillWidth().
			Padding(10, 14).
			Justify(ui.SpaceBetween).
			AlignItems(ui.Center).
			Cursor(ui.CursorPointer).
			Label(groupLabel)
		if hdr.Hovered() {
			hdr.Background(pal.SurfaceHover)
		}
		hdr.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				renderProviderIcon(c, t.Provider, 14, pal)
				ui.Text(c, groupLabel).FontSize(12).FontWeight(500).TextColor(pal.Text).SingleLine()
			})
			ui.Icon(c, chev).FontSize(13).TextColor(pal.TextMuted)
		})
		if hdr.Clicked() {
			g.Open = !g.Open
		}

		if !g.Open {
			return
		}

		for _, item := range g.Items {
			ic := icons.file
			switch item.Kind {
			case "search":
				ic = icons.search
			case "edit":
				ic = icons.edit
			}
			ui.Column(c.Key(item.ID)).
				FillWidth().
				BorderWidth(1, 0, 0, 0).
				BorderColor(pal.BorderSubtle).
				Children(func() {
					row := ui.ButtonBase(c).
						FillWidth().
						Padding(8, 14).
						Justify(ui.SpaceBetween).
						AlignItems(ui.Center).
						Gap(10).
						Cursor(ui.CursorPointer).
						Label(item.Label)
					if row.Hovered() {
						row.Background(pal.SurfaceHover)
					}
					row.Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
							ui.Icon(c, ic).FontSize(13).TextColor(pal.TextMuted)
							ui.Text(c, item.Label).FontSize(12).TextColor(pal.Text).SingleLine()
						})
						ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
							ui.Text(c, a.localizedToolMeta(c, item.Meta)).Font(components.MonoFont).FontSize(11).TextColor(pal.TextMuted).SingleLine()
							if item.Running {
								ui.Spinner(c).FontSize(12).TextColor(pal.TextMuted)
							} else {
								ui.Icon(c, icons.check).FontSize(12).TextColor(pal.Success)
							}
						})
					})
					if row.Clicked() {
						item.Open = !item.Open
					}

					if item.Open {
						ui.Box(c).Padding(0, 14, 10, 14).FillWidth().Children(func() {
							components.Inset(c, pal).Padding(8, 11).Radius(10).Children(func() {
								ui.Text(c, item.Detail).Font(components.MonoFont).FontSize(11).TextColor(pal.TextMuted)
							})
						})
					}
				})
		}
	})
}

func (a *App) renderInlineDiffCard(c *ui.Context, pal components.Palette, pane *ChatPane, tab *ChatTab, t *Thread, block *InlineDiffBlock) {
	if block.Active >= len(t.Files) {
		block.Active = 0
	}
	cur := t.Files[block.Active]

	components.Card(c, pal).Clip().Children(func() {
		ui.Row(c).
			FillWidth().
			Padding(8, 12).
			BorderWidth(0, 0, 1, 0).
			BorderColor(pal.BorderSubtle).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Gap(8).
			Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					for i, f := range t.Files {
						active := i == block.Active
						ftab := ui.ButtonBase(c.Key(f.Path)).
							Padding(4, 9).
							Radius(8).
							Gap(6).
							AlignItems(ui.Center).
							Cursor(ui.CursorPointer).
							Label(f.Name)
						if active {
							ftab.Background(pal.SurfaceMuted).Border(1, pal.BorderSubtle)
						} else {
							ftab.Border(1, ui.Transparent)
							if ftab.Hovered() {
								ftab.Background(pal.SurfaceHover)
							}
						}
						ftab.Children(func() {
							fg := pal.TextMuted
							if active {
								fg = pal.Text
							}
							ui.Text(c, f.Name).Font(components.MonoFont).FontSize(12).TextColor(fg).SingleLine()
							ui.Text(c, fmt.Sprintf("+%d", f.Added)).Font(components.MonoFont).FontSize(11).TextColor(pal.Success).SingleLine()
							if f.Deleted > 0 {
								ui.Text(c, fmt.Sprintf("-%d", f.Deleted)).Font(components.MonoFont).FontSize(11).TextColor(pal.Danger).SingleLine()
							}
						})
						if ftab.Clicked() {
							a.focusPane(pane)
							block.Active = i
						}
					}
				})

				if components.GhostButton(c, pal, a.t(c, "chat.quoteFile"), nil, pal.TextMuted, false) {
					a.focusPane(pane)
					a.addQuoteRefToTab(tab, cur.Name)
				}
			})

		ui.Box(c).FillWidth().Height(190).Background(pal.Background).Children(func() {
			editor.DiffView(c, cur.InlineDiff).Fill()
		})

		ui.Row(c).
			FillWidth().
			Padding(10, 14).
			BorderWidth(1, 0, 0, 0).
			BorderColor(pal.BorderSubtle).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Gap(10).
			Children(func() {
				note := a.t(c, "chat.diffPendingNote")
				noteColor := pal.TextMuted
				if block.Approved {
					note = a.t(c, "chat.diffApprovedNote")
					noteColor = pal.Success
				}
				ui.Text(c, note).FontSize(12).TextColor(noteColor)

				if !block.Approved {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
						if components.SecondaryButton(c, pal, a.t(c, "chat.reject"), nil) {
							a.focusPane(pane)
							a.addQuoteRefToTab(tab, cur.Name)
						}
						if components.PrimaryButton(c, pal, a.t(c, "chat.approve"), nil) {
							a.focusPane(pane)
							block.Approved = true
							t.Status = StatusReady
						}
					})
				}
			})
	})
}

func (a *App) renderApprovalCard(c *ui.Context, pal components.Palette, pane *ChatPane, t *Thread, ap *ApprovalCard) {
	if ap.State != ApprovalPending {
		statusText := a.t(c, "chat.approvedBadge")
		statusColor := pal.Success
		if ap.State == ApprovalDenied {
			statusText = a.t(c, "chat.deniedBadge")
			statusColor = pal.Danger
		}
		components.Inset(c.Key(ap.ID), pal).Padding(9, 13).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
				ui.Text(c, ap.Headline).Font(components.MonoFont).FontSize(12).TextColor(pal.TextMuted).SingleLine().Grow(1).MinWidth(0)
				ui.Text(c, statusText).FontSize(12).FontWeight(500).TextColor(statusColor).SingleLine()
			})
		})
		return
	}

	riskLabel := a.t(c, "chat.riskHigh")
	riskColor := pal.Danger
	if ap.Risk == "medium" {
		riskLabel = a.t(c, "chat.riskMedium")
		riskColor = pal.Warning
	} else if ap.Risk == "low" {
		riskLabel = a.t(c, "chat.riskLow")
		riskColor = pal.Success
	}

	components.Card(c.Key(ap.ID), pal).Padding(16).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.hand).FontSize(13).TextColor(pal.Warning)
				ui.Text(c, a.t(c, "chat.permissionRequired")).FontSize(12).FontWeight(500).TextColor(pal.Text).SingleLine()
			})
			ui.Text(c, riskLabel).FontSize(12).FontWeight(500).TextColor(riskColor).SingleLine()
		})

		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, ap.Headline).Font(components.MonoFont).FontSize(13).FontWeight(500).TextColor(pal.Text)
			ui.Text(c, ap.Note).FontSize(12).TextColor(pal.TextMuted)
		})

		components.Inset(c, pal).Padding(11, 14).Gap(6).Children(func() {
			for _, kv := range ap.Params {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, kv.Key).Width(78).FontSize(12).TextColor(pal.TextMuted).SingleLine()
					ui.Text(c, kv.Value).Font(components.MonoFont).FontSize(12).TextColor(pal.Text).Grow(1).MinWidth(0)
				})
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			if components.GhostButton(c, pal, a.t(c, "chat.deny"), nil, pal.Text, false) {
				a.focusPane(pane)
				ap.State = ApprovalDenied
				if ap.HookApprovalID != "" && a.HookServer != nil {
					a.HookServer.ResolveApproval(ap.HookApprovalID, false)
				}
				t.Status = StatusReady
			}

			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if components.GhostButton(c, pal, a.t(c, "chat.alwaysAllow"), nil, pal.Text, false) {
					a.focusPane(pane)
					a.approveToolCall(c, t, ap, true)
				}
				if components.PrimaryKeycapButton(c, pal, a.t(c, "chat.approve"), "↵", a.t(c, "chat.approveToolLabel")) {
					a.focusPane(pane)
					a.approveToolCall(c, t, ap, false)
				}
			})
		})
	})
}

func (a *App) approveToolCall(c *ui.Context, t *Thread, ap *ApprovalCard, always bool) {
	ap.State = ApprovalApproved
	if ap.HookApprovalID != "" && a.HookServer != nil {
		a.HookServer.ResolveApproval(ap.HookApprovalID, true)
	}
	if t.RunHandle != nil {
		t.Status = StatusRunning
	} else {
		t.Status = StatusReady
	}
	cmd := strings.TrimPrefix(ap.Headline, "Run ")
	t.TerminalLogs = append(t.TerminalLogs, "$ "+cmd)
	if t.IsDemo {
		t.TerminalLogs = append(t.TerminalLogs, "✓ ok  "+t.Branch+" (0 data races, all tests passed)")
		t.Messages = append(t.Messages, &Message{
			ID:   a.nextID("msg-ok"),
			Text: a.t(c, "reply.approvedDone"),
		})
	}
	_ = always
}

func (a *App) renderTerminalTray(c *ui.Context, pal components.Palette, tab *ChatTab, t *Thread) {
	ui.Column(c).
		Height(200).
		FillWidth().
		BorderWidth(1, 0, 0, 0).
		BorderColor(pal.BorderSubtle).
		Background(pal.Surface).
		Shrink(0).
		Children(func() {
			ui.Row(c).
				Height(34).
				Padding(0, 14).
				BorderWidth(0, 0, 1, 0).
				BorderColor(pal.BorderSubtle).
				Background(pal.SurfaceMuted).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Shrink(0).
				Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.terminal).FontSize(12).TextColor(pal.Text)
						ui.Text(c, string(t.Provider)+" · libghostty-vt").Font(components.MonoFont).FontSize(11).FontWeight(500).TextColor(pal.Text).SingleLine()
						ui.Text(c, t.WorktreePath).Font(components.MonoFont).FontSize(11).TextColor(pal.TextMuted).SingleLine()
					})
					if components.GhostButton(c, pal, a.t(c, "chat.hideTray"), nil, pal.TextMuted, false) {
						tab.ShowTray = false
					}
				})

			if t.Term != nil {
				terminal.View(c, t.Term).Grow(1).FillWidth()
				return
			}

			nearTrayBottom := tab.TrayScroll.MaxY <= 0 || tab.TrayScroll.Y >= tab.TrayScroll.MaxY-24
			if len(t.TerminalLogs) != tab.LastTrayLines && nearTrayBottom {
				tab.TrayScroll.Y = math.MaxFloat32
			}
			tab.LastTrayLines = len(t.TerminalLogs)

			ui.Scroll(c.Key("tray-scroll-"+tab.ID)).TrackScroll(&tab.TrayScroll).Grow(1).FillWidth().Padding(8, 14).Background(pal.Background).Children(func() {
				ui.Column(c).FillWidth().Gap(3).Children(func() {
					for _, line := range t.TerminalLogs {
						col := pal.TextMuted
						if strings.HasPrefix(line, "✓") {
							col = pal.Success
						} else if strings.HasPrefix(line, "$") {
							col = pal.Text
						}
						ui.Text(c, line).Font(components.MonoFont).FontSize(11).TextColor(col).Selectable()
					}
				})
			})

			ui.Row(c).
				Padding(6, 14).
				BorderWidth(1, 0, 0, 0).
				BorderColor(pal.BorderSubtle).
				AlignItems(ui.Center).
				Gap(8).
				Shrink(0).
				Children(func() {
					ui.Text(c, "$").Font(components.MonoFont).FontSize(12).TextColor(pal.TextMuted)
					in := ui.TextInputBase(c.Key("tray-in-"+tab.ID), &tab.TrayInput).
						Placeholder(a.t(c, "chat.trayPlaceholder")).
						PlaceholderColor(pal.TextMuted).
						Font(components.MonoFont).
						FontSize(12).
						TextColor(pal.Text).
						Grow(1)
					if in.Submitted() && strings.TrimSpace(tab.TrayInput) != "" {
						cmd := strings.TrimSpace(tab.TrayInput)
						a.runFallbackShellCommand(t, cmd)
						tab.TrayInput = ""
					}
				})
		})
}

func (a *App) renderComposer(c *ui.Context, pal components.Palette, pane *ChatPane, tab *ChatTab, t *Thread) {
	ui.Column(c).
		FillWidth().
		Padding(8, 22, 16, 22).
		AlignItems(ui.Center).
		Shrink(0).
		Children(func() {
			ui.Column(c).FillWidth().MaxWidth(740).Gap(8).Children(func() {
				if len(tab.QuotedRefs) > 0 {
					var removeRef string
					ui.Row(c).Gap(6).Wrap().Children(func() {
						for _, ref := range tab.QuotedRefs {
							r := ref
							if components.RemovableChip(c, pal, "quote-"+tab.ID+"-"+r, "@"+r, icons.closeX) {
								removeRef = r
							}
						}
					})
					if removeRef != "" {
						a.removeQuoteRefFromTab(tab, removeRef)
					}
				}

				components.ComposerSurface(c, pal).Children(func() {
					area := ui.TextAreaBase(c.Key("comp-"+tab.ID), &tab.ComposerInput).
						Label(a.t(c, "chat.composerPlaceholder")).
						Placeholder(a.t(c, "chat.composerPlaceholder")).
						PlaceholderColor(pal.TextMuted).
						FontSize(13).
						TextColor(pal.Text).
						Lines(2, 5).
						FillWidth().
						OnTextKey(func(k ui.TextKey) bool {
							if k.Key != ui.KeyEnter {
								return false
							}
							if k.Mods == ui.Cmd {
								next, nextCaret := insertNewlineAtCaret(k.Text(), tab.ComposerSelStart, tab.ComposerSelEnd, tab.ComposerLastLen)
								k.SetText(next)
								tab.ComposerCaret = nextCaret
								return true
							}
							if k.Mods != 0 {
								return false
							}
							tab.ComposerInput = k.Text()
							if strings.TrimSpace(tab.ComposerInput) != "" {
								a.sendMessageInTab(nil, pane, tab)
								k.SetText("")
							}
							return true
						})
					if tab.ComposerCaret > 0 {
						area.SetTextSelection(tab.ComposerCaret, tab.ComposerCaret)
						tab.ComposerCaret = 0
					}
					tab.ComposerSelStart, tab.ComposerSelEnd = area.TextSelection()
					tab.ComposerLastLen = len([]rune(tab.ComposerInput))

					compact := len(a.Panes) > 1
					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							if components.GhostButton(c, pal, a.t(c, "chat.terminal"), icons.terminal, pal.TextMuted, tab.ShowTray) {
								a.focusPane(pane)
								a.toggleTerminalTrayForTab(c, tab)
							}
							modelLbl := a.composerModelLabel(c, t.Provider, t.ModelID, t.Effort, compact)
							modelWrap := ui.Box(c.Key("comp-mdl-" + tab.ID))
							modelWrap.Children(func() {
								active := a.ModelPicker.Open && a.ModelPicker.TabID == tab.ID
								if brandGhostButton(c, pal, modelLbl+" ▾", t.Provider, active) {
									a.focusPane(pane)
									a.openModelPicker(pane, tab, false, t.Provider, t.ModelID, t.Effort, modelWrap.Bounds())
								}
							})
							if !compact {
								modeOpt := a.permissionModeOption(t.Provider, t.Mode)
								modeLbl := a.t(c, modeOpt.LabelKey)
								modeCol := pal.TextMuted
								if modeOpt.Danger {
									modeCol = pal.Danger
								}
								modeWrap := ui.Box(c.Key("comp-mode-" + tab.ID))
								modeWrap.Children(func() {
									active := a.SimplePicker.Open && a.SimplePicker.Kind == "mode" && a.SimplePicker.TabID == tab.ID
									if components.GhostButton(c, pal, modeLbl+" ▾", icons.shield, modeCol, active) {
										a.focusPane(pane)
										a.openSimplePicker("mode", pane, tab, modeWrap.Bounds())
									}
								})
								if components.GhostButton(c, pal, "@git-diff", nil, pal.TextMuted, false) {
									a.focusPane(pane)
									a.addQuoteRefToTab(tab, "git-diff")
								}
							}
						})

						ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
							var liveMsg *Message
							for i := len(t.Messages) - 1; i >= 0; i-- {
								if t.Messages[i].ThinkingLive {
									liveMsg = t.Messages[i]
									break
								}
							}
							isRunning := t.RunHandle != nil || liveMsg != nil
							if isRunning {
								if components.PrimaryButton(c, pal, a.t(c, "chat.stop"), icons.stopSquare) {
									a.focusPane(pane)
									a.stopThreadRun(c, t, liveMsg)
								}
								return
							}
							if !compact {
								components.Keycap(c, pal, "↵", false)
							}
							if components.PrimaryButton(c, pal, a.t(c, "chat.send"), icons.send) {
								a.sendMessageInTab(c, pane, tab)
							}
						})
					})
				})
			})
		})
}

// threadContentSignature computes a cheap monotonic-style fingerprint of a
// thread's visible conversation content so the scroll container knows whenever
// streamed text, thinking steps, tool calls, diffs, or approvals grew.
func threadContentSignature(t *Thread) int {
	sig := len(t.Messages) * 31
	for _, m := range t.Messages {
		sig += len(m.Text)
		if m.ThinkingLive {
			sig += 7
		}
		if m.Reasoning != nil {
			sig += len(m.Reasoning.Steps) * 13
			for _, s := range m.Reasoning.Steps {
				sig += len(s)
			}
		}
		if m.Tools != nil {
			sig += len(m.Tools.Items) * 19
			for _, it := range m.Tools.Items {
				sig += len(it.Label) + len(it.Detail)
				if !it.Running {
					sig += 3
				}
			}
		}
		if m.InlineDiff != nil {
			sig += 23
		}
		if m.Approval != nil {
			sig += 29 + int(m.Approval.State)
		}
	}
	return sig
}

// insertNewlineAtCaret splices "\n" at the last known selection when the text
// length matches the previous frame, or appends "\n" at the end otherwise, and
// returns the new text plus the rune offset right after the inserted newline.
func insertNewlineAtCaret(text string, selStart, selEnd, lastLen int) (string, int) {
	runes := []rune(text)
	if len(runes) == lastLen && selStart >= 0 && selEnd >= selStart && selEnd <= len(runes) {
		out := make([]rune, 0, len(runes)-(selEnd-selStart)+1)
		out = append(out, runes[:selStart]...)
		out = append(out, '\n')
		out = append(out, runes[selEnd:]...)
		return string(out), selStart + 1
	}
	return text + "\n", len(runes) + 1
}
