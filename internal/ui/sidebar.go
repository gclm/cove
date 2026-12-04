package coveui

import (
	"fmt"
	"path/filepath"
	"strings"

	"cove/internal/components"

	"github.com/egoist/mygo/ui"
)

type worktreeGroup struct {
	key            string
	repo           Repo
	branch         string
	shortBranch    string
	baseBranch     string
	worktreePath   string
	isDemo         bool
	threads        []*Thread
	added          int
	deleted        int
	containsActive bool
}

func normalizeWorktreeKey(repoID, wtPath, branch string) string {
	p := strings.TrimSpace(wtPath)
	if p != "" {
		return repoID + "::" + filepath.Clean(expandHome(p))
	}
	return repoID + "::" + branch
}

func (a *App) groupThreadsByWorktree(repo Repo, threads []*Thread, activeThreadID string) []*worktreeGroup {
	byKey := map[string]*worktreeGroup{}
	var order []*worktreeGroup
	for _, th := range threads {
		key := normalizeWorktreeKey(repo.ID, th.WorktreePath, th.Branch)
		g, ok := byKey[key]
		if !ok {
			add, del := th.diffStats()
			g = &worktreeGroup{
				key:          key,
				repo:         repo,
				branch:       th.Branch,
				shortBranch:  th.shortBranch(),
				baseBranch:   th.BaseBranch,
				worktreePath: th.WorktreePath,
				isDemo:       th.IsDemo,
				added:        add,
				deleted:      del,
			}
			byKey[key] = g
			order = append(order, g)
		}
		g.threads = append(g.threads, th)
		if g.added == 0 && g.deleted == 0 {
			g.added, g.deleted = th.diffStats()
		}
		if th.ID == activeThreadID {
			g.containsActive = true
		}
	}
	return order
}

func (a *App) openNewSessionInWorktree(g *worktreeGroup) {
	if g == nil {
		return
	}
	tab := a.openBlankTab(a.focusedPane())
	tab.NewRepoIdx = a.repoIndexByID(g.repo.ID)
	tab.TargetRepoID = g.repo.ID
	tab.TargetBranch = g.branch
	tab.TargetBaseBranch = g.baseBranch
	tab.TargetWorktreePath = g.worktreePath
	tab.TargetIsDemo = g.isDemo
	if a.WorktreeCollapsed != nil {
		a.WorktreeCollapsed[g.key] = false
	}
}

func (a *App) renderSidebar(c *ui.Context, pal components.Palette) {
	curTab := a.activeTab()
	activeThreadID := ""
	if curTab != nil {
		activeThreadID = curTab.ThreadID
	}

	ui.Column(c).Fill().Background(pal.Stage).Children(func() {
		// Unified Orca-style 40px top titlebar strip: sits flush beside the tab
		// bar hairline with macOS traffic lights on the left, Cove mark, sidebar
		// toggle, and Back/Forward thread navigation arrows on the right.
		bar := c.TitleBar()
		topH := max(float32(40), bar.Height)
		padL := float32(12)
		if bar.Left > 0 {
			padL = bar.Left + 8
		}
		ui.Row(c).
			Height(topH).
			Padding(0, 8, 0, padL).
			BorderWidth(0, 0, 1, 0).
			BorderColor(pal.BorderSubtle).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Gap(6).
			DragWindow().
			Shrink(0).
			Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if bar.Left == 0 {
						ui.Image(c, icons.logo).Size(20, 20).Shrink(0)
					}
					ui.Text(c, "Cove").FontSize(13).FontWeight(600).TextColor(pal.Text).SingleLine()
					if components.IconButton(c, pal, a.t(c, "tab.toggleSidebarLabel"), icons.panelLeft, false) {
						a.SidebarHidden = true
					}
				})
				ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
					canBack := a.canNavBack()
					backBtn := ui.ButtonBase(c.Key("nav-back")).
						Size(24, 24).
						Radius(6).
						Center().
						Cursor(ui.CursorPointer).
						Label(a.t(c, "sidebar.navBack"))
					if canBack && backBtn.Hovered() {
						backBtn.Background(pal.SurfaceHover)
					}
					if !canBack {
						backBtn.Opacity(0.32)
					}
					backBtn.Children(func() {
						ui.Icon(c, icons.arrowLeft).FontSize(12).TextColor(pal.TextMuted)
					})
					if canBack && backBtn.Clicked() {
						a.navBack()
					}

					canFwd := a.canNavForward()
					fwdBtn := ui.ButtonBase(c.Key("nav-forward")).
						Size(24, 24).
						Radius(6).
						Center().
						Cursor(ui.CursorPointer).
						Label(a.t(c, "sidebar.navForward"))
					if canFwd && fwdBtn.Hovered() {
						fwdBtn.Background(pal.SurfaceHover)
					}
					if !canFwd {
						fwdBtn.Opacity(0.32)
					}
					fwdBtn.Children(func() {
						ui.Icon(c, icons.arrowRight).FontSize(12).TextColor(pal.TextMuted)
					})
					if canFwd && fwdBtn.Clicked() {
						a.navForward()
					}
				})
			})

		// Compact workspace actions (+ Repo / + New) + Search + Status Filter.
		ui.Column(c).Padding(10, 12, 12, 12).Gap(8).Shrink(0).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					if bar.Left > 0 {
						ui.Image(c, icons.logo).Size(20, 20).Shrink(0)
					}
					if components.GhostButton(c, pal, a.t(c, "sidebar.addRepo"), nil, pal.TextMuted, false) {
						a.addLocalRepoDialog(c)
					}
				})
				if components.SecondaryButton(c, pal, a.t(c, "sidebar.new"), icons.plus) {
					a.openBlankTab(a.focusedPane())
				}
			})
			components.SearchInput(c, pal, &a.SearchQuery, a.t(c, "sidebar.searchPlaceholder"), icons.search)
			components.Segmented(c, pal, &a.StatusFilter, true,
				a.t(c, "sidebar.filterAll"),
				a.t(c, "sidebar.filterWaiting"),
				a.t(c, "sidebar.filterRunning"),
			)
		})

		// Repo -> Worktree -> Agent Sessions 3-level hierarchy (Orca style).
		ui.Scroll(c).Grow(1).FillWidth().Padding(0, 10, 12, 10).Children(func() {
			ui.Column(c).FillWidth().Gap(14).Children(func() {
				if len(a.Repos) == 0 {
					ui.Column(c).FillWidth().Padding(18, 10).Gap(10).AlignItems(ui.Start).Children(func() {
						ui.Text(c, a.t(c, "sidebar.emptyReposTitle")).FontSize(13).FontWeight(600).TextColor(pal.Text)
						ui.Text(c, a.t(c, "sidebar.emptyReposSubtitle")).FontSize(12).TextColor(pal.TextMuted)
						if components.SecondaryButton(c, pal, a.t(c, "blank.addRepoCTA"), icons.folder) {
							a.addLocalRepoDialog(c)
						}
					})
					return
				}
				var removeRepoID string
				var refreshRepo *Repo
				var newWorktreeRepo *Repo
				q := strings.ToLower(strings.TrimSpace(a.SearchQuery))
				for _, repo := range a.Repos {
					repoCopy := repo
					var matched []*Thread
					for _, th := range a.Threads {
						if th.RepoID != repo.ID {
							continue
						}
						if a.StatusFilter == 1 && th.Status != StatusWaiting {
							continue
						}
						if a.StatusFilter == 2 && th.Status != StatusRunning {
							continue
						}
						if q != "" && !strings.Contains(strings.ToLower(th.Title), q) && !strings.Contains(strings.ToLower(th.Branch), q) {
							continue
						}
						matched = append(matched, th)
					}

					groups := a.groupThreadsByWorktree(repo, matched, activeThreadID)
					if a.RepoCollapsed == nil {
						a.RepoCollapsed = map[string]bool{}
					}
					repoCollapsed := q == "" && a.RepoCollapsed[repo.ID]

					ui.Column(c.Key(repo.ID)).FillWidth().Gap(6).Children(func() {
						repoHdr := ui.Row(c.Key("repo-hdr-"+repo.ID)).Padding(2, 6, 2, 4).Radius(7).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(4)
						repoHovered := repoHdr.Hovered()
						if repoHovered {
							repoHdr.Background(pal.SurfaceHover)
						}
						repoHdr.Children(func() {
							toggleBtn := ui.ButtonBase(c.Key("toggle-repo-"+repo.ID)).
								Grow(1).
								MinWidth(0).
								Padding(3, 4).
								Radius(6).
								Gap(5).
								AlignItems(ui.Center).
								Justify(ui.Start).
								Cursor(ui.CursorPointer).
								Label(repo.Name)
							toggleBtn.Children(func() {
								chev := icons.chevronD
								if repoCollapsed {
									chev = icons.chevronR
								}
								ui.Icon(c, chev).FontSize(11).TextColor(pal.TextMuted)
								ui.Icon(c, icons.folder).FontSize(12).TextColor(pal.TextMuted)
								ui.Text(c, repo.Name).FontSize(12).FontWeight(500).TextColor(pal.TextMuted).SingleLine().Grow(1).MinWidth(0)
							})
							if toggleBtn.Clicked() {
								a.RepoCollapsed[repo.ID] = !a.RepoCollapsed[repo.ID]
							}
							ui.Row(c).Gap(2).AlignItems(ui.Center).Shrink(0).Children(func() {
								refBtn := ui.ButtonBase(c.Key("sync-repo-"+repo.ID)).
									Size(18, 18).
									Radius(5).
									Center().
									Cursor(ui.CursorPointer).
									Label(a.tf(c, "sidebar.syncRepo", map[string]any{"name": repo.Name}))
								if refBtn.Hovered() {
									refBtn.Background(pal.SurfaceActive)
								}
								if !repoHovered && !refBtn.Hovered() {
									refBtn.Opacity(0)
								}
								refBtn.Children(func() {
									ui.Icon(c, icons.refresh).FontSize(10).TextColor(pal.TextMuted)
								})
								if refBtn.Clicked() {
									refreshRepo = &repoCopy
								}

								rmBtn := ui.ButtonBase(c.Key("rm-repo-"+repo.ID)).
									Size(18, 18).
									Radius(5).
									Center().
									Cursor(ui.CursorPointer).
									Label(a.tf(c, "sidebar.removeRepo", map[string]any{"name": repo.Name}))
								if rmBtn.Hovered() {
									rmBtn.Background(pal.SurfaceActive)
								}
								if !repoHovered && !rmBtn.Hovered() {
									rmBtn.Opacity(0)
								}
								rmBtn.Children(func() {
									ui.Icon(c, icons.closeX).FontSize(10).TextColor(pal.TextMuted)
								})
								if rmBtn.Clicked() {
									removeRepoID = repo.ID
								}

								addWtBtn := ui.ButtonBase(c.Key("add-wt-"+repo.ID)).
									Size(18, 18).
									Radius(5).
									Center().
									Cursor(ui.CursorPointer).
									Label(a.tf(c, "sidebar.newWorktreeInRepo", map[string]any{"name": repo.Name}))
								if addWtBtn.Hovered() {
									addWtBtn.Background(pal.SurfaceActive)
								}
								addWtBtn.Children(func() {
									ui.Icon(c, icons.plus).FontSize(11).TextColor(pal.TextMuted)
								})
								if addWtBtn.Clicked() {
									newWorktreeRepo = &repoCopy
								}

								ui.Text(c, fmt.Sprintf("%d", len(groups))).Font(components.MonoFont).FontSize(11).TextColor(pal.TextMuted).SingleLine().Padding(0, 2)
							})
						})

						if repoCollapsed {
							return
						}

						if len(groups) == 0 {
							emptyKey := "sidebar.noMatches"
							if q == "" && a.StatusFilter == 0 {
								emptyKey = "sidebar.emptyWorktrees"
							}
							ui.Text(c, a.t(c, emptyKey)).FontSize(12).TextColor(pal.TextMuted).Padding(6, 10)
							return
						}

						for _, grp := range groups {
							a.renderWorktreeGroup(c, pal, grp, activeThreadID)
						}
					})
				}
				if newWorktreeRepo != nil {
					a.openNewWorktreeModal(*newWorktreeRepo)
				}
				if refreshRepo != nil {
					a.refreshRepoWorktrees(c, *refreshRepo)
				}
				if removeRepoID != "" {
					a.removeRepo(c, removeRepoID)
				}
			})
		})

		// Footer: Live Hook port / runtime indicator + Settings gear.
		ui.Row(c).
			Padding(10, 12).
			BorderWidth(1, 0, 0, 0).
			BorderColor(pal.BorderSubtle).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Shrink(0).
			Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(6, 6).Radius(components.RadiusPill).Background(pal.Success)
					footLbl := "mygo · native"
					if port := a.hookPortLabel(); port != "" {
						footLbl = a.tf(c, "sidebar.hookLive", map[string]any{"port": port})
					}
					ui.Text(c, footLbl).Font(components.MonoFont).FontSize(11).TextColor(pal.TextMuted).SingleLine()
				})
				ui.Row(c).Gap(2).AlignItems(ui.Center).Children(func() {
					if a.Runner == nil {
						if components.GhostButton(c, pal, a.t(c, "sidebar.simulateHook"), nil, pal.TextMuted, false) {
							a.simulateBackgroundHook(c)
						}
					}
					if components.IconButton(c, pal, a.t(c, "settings.title"), icons.settings, a.ShowSettings) {
						a.OpenSettings()
					}
				})
			})
	})
}

func (a *App) renderWorktreeGroup(c *ui.Context, pal components.Palette, g *worktreeGroup, activeThreadID string) {
	if a.WorktreeCollapsed == nil {
		a.WorktreeCollapsed = map[string]bool{}
	}
	if a.WorktreeCardCollapsed == nil {
		a.WorktreeCardCollapsed = map[string]bool{}
	}
	cardCollapsed := strings.TrimSpace(a.SearchQuery) == "" && a.WorktreeCardCollapsed[g.key]
	collapsed := len(g.threads) > 1 && a.WorktreeCollapsed[g.key]

	boxPad := float32(8)
	boxGap := float32(5)
	if a.CompactDensity {
		boxPad = 5
		boxGap = 3
	}
	box := ui.Column(c.Key("wt-"+g.key)).
		FillWidth().
		Padding(boxPad, 8).
		Gap(boxGap).
		Radius(12)
	wtHovered := box.Hovered()
	if g.containsActive {
		box.Background(pal.Surface).
			Border(1, pal.Border).
			Shadow(0, 1, 2, 0, pal.ShadowSoft)
	} else {
		box.Border(1, ui.Transparent)
	}

	var removeSessionID string
	box.Children(func() {
		// Worktree header row: [chevron] [branch icon] branch-name   +add -del  [+] [trash]
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			foldBtn := ui.ButtonBase(c.Key("wt-fold-"+g.key)).
				Size(18, 18).
				Radius(5).
				Center().
				Cursor(ui.CursorPointer).
				Shrink(0).
				Label(a.tf(c, "sidebar.toggleWorktree", map[string]any{"branch": g.shortBranch}))
			if foldBtn.Hovered() {
				foldBtn.Background(pal.SurfaceHover)
			}
			foldBtn.Children(func() {
				chev := icons.chevronD
				if cardCollapsed {
					chev = icons.chevronR
				}
				ui.Icon(c, chev).FontSize(11).TextColor(pal.TextMuted)
			})
			if foldBtn.Clicked() {
				a.WorktreeCardCollapsed[g.key] = !a.WorktreeCardCollapsed[g.key]
			}

			hdrBtn := ui.ButtonBase(c.Key("wt-hdr-"+g.key)).
				Grow(1).
				MinWidth(0).
				Padding(2, 3).
				Radius(7).
				Gap(6).
				AlignItems(ui.Center).
				Justify(ui.Start).
				Cursor(ui.CursorPointer).
				Label(g.shortBranch)
			if hdrBtn.Hovered() {
				hdrBtn.Background(pal.SurfaceHover)
			}
			hdrBtn.Children(func() {
				branchCol := pal.TextMuted
				if g.containsActive {
					branchCol = pal.Text
				}
				ui.Icon(c, icons.branch).FontSize(12).TextColor(branchCol)
				ui.Text(c, g.shortBranch).
					FontSize(12).
					FontWeight(600).
					TextColor(pal.Text).
					SingleLine().
					Grow(1).
					MinWidth(0)
			})
			if hdrBtn.Clicked() {
				if len(g.threads) > 0 {
					a.selectThread(g.threads[0].ID)
				}
			}

			ui.Row(c).Gap(3).AlignItems(ui.Center).Shrink(0).Children(func() {
				if g.added > 0 || g.deleted > 0 {
					ui.Text(c, fmt.Sprintf("+%d", g.added)).Font(components.MonoFont).FontSize(10).TextColor(pal.Success).SingleLine()
					if g.deleted > 0 {
						ui.Text(c, fmt.Sprintf("-%d", g.deleted)).Font(components.MonoFont).FontSize(10).TextColor(pal.Danger).SingleLine()
					}
				}
				addBtn := ui.ButtonBase(c.Key("wt-add-"+g.key)).
					Size(20, 20).
					Radius(6).
					Center().
					Cursor(ui.CursorPointer).
					Label(a.tf(c, "sidebar.newSessionInWorktree", map[string]any{"branch": g.shortBranch}))
				if addBtn.Hovered() {
					addBtn.Background(pal.SurfaceHover)
				}
				if !wtHovered && !addBtn.Hovered() {
					addBtn.Opacity(0)
				}
				addBtn.Children(func() {
					ui.Icon(c, icons.plus).FontSize(11).TextColor(pal.TextMuted)
				})
				if addBtn.Clicked() {
					a.openNewSessionInWorktree(g)
				}
				delBtn := ui.ButtonBase(c.Key("wt-del-"+g.key)).
					Size(20, 20).
					Radius(6).
					Center().
					Cursor(ui.CursorPointer).
					Label(a.tf(c, "sidebar.deleteWorktreeAction", map[string]any{"branch": g.shortBranch}))
				if delBtn.Hovered() {
					delBtn.Background(pal.SurfaceHover)
				}
				if !wtHovered && !delBtn.Hovered() {
					delBtn.Opacity(0)
				}
				delBtn.Children(func() {
					ui.Icon(c, icons.trash).FontSize(11).TextColor(pal.TextMuted)
				})
				if delBtn.Clicked() && len(g.threads) > 0 {
					a.requestDeleteWorktree(g.threads[0])
				}
			})
		})

		if cardCollapsed {
			return
		}

		// Single session inside worktree: render indented session row directly (matches Orca).
		if len(g.threads) == 1 {
			if a.renderSessionRow(c, pal, g.threads[0], g.threads[0].ID == activeThreadID, false) {
				a.requestDeleteWorktree(g.threads[0])
			}
			return
		}

		// Multiple sessions inside worktree: collapsed avatar summary bar OR expanded list.
		if collapsed {
			pill := ui.ButtonBase(c.Key("wt-pill-"+g.key)).
				FillWidth().
				Padding(5, 8).
				Radius(9).
				Background(pal.SurfaceMuted).
				Border(1, pal.BorderSubtle).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Gap(8).
				Cursor(ui.CursorPointer).
				Label(a.tf(c, "sidebar.agentCount", map[string]any{"count": len(g.threads)}))
			if pill.Hovered() {
				pill.Background(pal.SurfaceHover)
			}
			pill.Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					a.renderAggregateStatusIcon(c, pal, g.threads)
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						for _, th := range g.threads {
							renderProviderIcon(c, th.Provider, 13, pal)
						}
					})
					ui.Text(c, a.tf(c, "sidebar.agentCount", map[string]any{"count": len(g.threads)})).
						FontSize(11).
						TextColor(pal.TextMuted).
						SingleLine()
				})
				ui.Icon(c, icons.chevronR).FontSize(11).TextColor(pal.TextMuted)
			})
			if pill.Clicked() {
				a.WorktreeCollapsed[g.key] = false
			}
			return
		}

		// Expanded multi-agent header ("2 个智能体 ⌄").
		toggle := ui.ButtonBase(c.Key("wt-exp-"+g.key)).
			FillWidth().
			Padding(3, 6).
			Radius(7).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Cursor(ui.CursorPointer).
			Label(a.tf(c, "sidebar.agentCount", map[string]any{"count": len(g.threads)}))
		if toggle.Hovered() {
			toggle.Background(pal.SurfaceHover)
		}
		toggle.Children(func() {
			ui.Text(c, a.tf(c, "sidebar.agentCount", map[string]any{"count": len(g.threads)})).
				FontSize(11).
				FontWeight(500).
				TextColor(pal.TextMuted).
				SingleLine()
			ui.Icon(c, icons.chevronD).FontSize(11).TextColor(pal.TextMuted)
		})
		if toggle.Clicked() {
			a.WorktreeCollapsed[g.key] = true
		}

		ui.Column(c).FillWidth().Gap(2).Children(func() {
			for _, th := range g.threads {
				if a.renderSessionRow(c, pal, th, th.ID == activeThreadID, true) {
					removeSessionID = th.ID
				}
			}
		})
	})
	if removeSessionID != "" {
		a.deleteSessionOnly(c, removeSessionID)
	}
}

func (a *App) renderAggregateStatusIcon(c *ui.Context, pal components.Palette, threads []*Thread) {
	hasWaiting := false
	hasRunning := false
	for _, th := range threads {
		if th.Status == StatusWaiting {
			hasWaiting = true
		} else if th.Status == StatusRunning {
			hasRunning = true
		}
	}
	switch {
	case hasWaiting:
		ui.Box(c).Size(7, 7).Radius(components.RadiusPill).Background(pal.Warning)
	case hasRunning:
		ui.Spinner(c).FontSize(11).TextColor(pal.TextMuted)
	default:
		ui.Icon(c, icons.check).FontSize(11).TextColor(pal.Success)
	}
}

func shortModelTag(th *Thread) string {
	id := strings.ToLower(strings.TrimSpace(th.ModelID))
	switch {
	case id == "":
		if th.Provider == ProviderAntigravity {
			return "agy"
		}
		return string(th.Provider)
	case strings.Contains(id, "neon"):
		return "neon"
	case strings.Contains(id, "carbon"):
		return "carbon"
	case strings.Contains(id, "hydrogen"):
		return "hydro"
	case strings.Contains(id, "opus"):
		return "opus"
	case strings.Contains(id, "sonnet"):
		return "sonnet"
	case strings.Contains(id, "haiku"):
		return "haiku"
	case strings.HasPrefix(id, "gpt-"):
		parts := strings.Split(id, "-")
		if len(parts) >= 2 {
			return parts[0] + "-" + parts[1]
		}
		return truncateRunes(id, 8)
	default:
		return truncateRunes(id, 8)
	}
}

func (a *App) renderSessionRow(c *ui.Context, pal components.Palette, th *Thread, active, showQuickRemove bool) (wantRemove bool) {
	padV := float32(6)
	if a.CompactDensity {
		padV = 4
	}
	wrap := ui.Row(c.Key("sess-"+th.ID)).
		FillWidth().
		Padding(padV, 6).
		Radius(8).
		Gap(5).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween)
	rowHovered := wrap.Hovered()
	if active {
		wrap.Background(pal.SurfaceMuted)
	} else if rowHovered {
		wrap.Background(pal.SurfaceHover)
	}

	wrap.Children(func() {
		sel := ui.ButtonBase(c.Key("sess-sel-"+th.ID)).
			Grow(1).
			MinWidth(0).
			Gap(6).
			AlignItems(ui.Center).
			Justify(ui.Start).
			Cursor(ui.CursorPointer).
			Label(th.Title)
		sel.Children(func() {
			switch th.Status {
			case StatusWaiting:
				ui.Box(c).Size(7, 7).Radius(components.RadiusPill).Background(pal.Warning).Shrink(0)
			case StatusRunning:
				ui.Spinner(c).FontSize(11).TextColor(pal.TextMuted)
			default:
				ui.Icon(c, icons.check).FontSize(11).TextColor(pal.Success)
			}
			renderProviderIcon(c, th.Provider, 13, pal)
			titleColor := pal.TextSecondary
			weight := 400
			if active {
				titleColor = pal.Text
				weight = 500
			}
			ui.Text(c, th.Title).
				FontSize(12).
				FontWeight(weight).
				TextColor(titleColor).
				SingleLine().
				Grow(1).
				MinWidth(0)
		})
		if sel.Clicked() {
			a.selectThread(th.ID)
		}

		ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			if th.Status == StatusWaiting {
				components.Badge(c, pal.WarningBg, pal.Warning, a.t(c, "sidebar.badgeWaiting"))
			} else {
				ui.Text(c, shortModelTag(th)).
					Font(components.MonoFont).
					FontSize(10).
					TextColor(pal.TextMuted).
					SingleLine()
			}
			if showQuickRemove {
				rmBtn := ui.ButtonBase(c.Key("rm-sess-"+th.ID)).
					Size(18, 18).
					Radius(5).
					Center().
					Cursor(ui.CursorPointer).
					Label(a.tf(c, "sidebar.removeSession", map[string]any{"title": th.Title}))
				if rmBtn.Hovered() {
					rmBtn.Background(pal.SurfaceHover)
				}
				if !rowHovered && !rmBtn.Hovered() {
					rmBtn.Opacity(0)
				}
				rmBtn.Children(func() {
					ui.Icon(c, icons.closeX).FontSize(10).TextColor(pal.TextMuted)
				})
				if rmBtn.Clicked() {
					wantRemove = true
				}
			}
		})
	})
	return wantRemove
}
