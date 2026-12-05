package components

import "github.com/egoist/mygo/ui"

// Swatch describes one circular color option in a ColorSwatches picker.
// A transparent Color represents "no color" and renders noneIcon instead.
type Swatch struct {
	Name  string
	Color ui.Color
}

// ClampX keeps a floating overlay of width w inside container bounds
// horizontally with pad DIPs of breathing room on both sides.
func ClampX(x, w, pad float32, container ui.Rect) float32 {
	if container.W > 0 && x+w+pad > container.W {
		x = max(pad, container.W-w-pad)
	}
	return max(pad, x)
}

// ClampPosition keeps a floating overlay of size (w, h) inside container bounds
// with pad DIPs of breathing room on all sides.
func ClampPosition(x, y, w, h, pad float32, container ui.Rect) (float32, float32) {
	x = ClampX(x, w, pad, container)
	if container.H > 0 && y+h+pad > container.H {
		y = max(pad, container.H-h-pad)
	}
	return x, max(pad, y)
}

// MenuBackdrop renders a full-window transparent click-away layer behind a
// floating menu. Returns true when left-clicked or right-clicked.
func MenuBackdrop(c *ui.Context, key string, zIndex int) bool {
	b := ui.ButtonBase(c.Key(key)).
		Absolute().
		Left(0).
		Top(0).
		Fill().
		ZIndex(zIndex).
		Label("Dismiss menu")
	return b.Clicked() || b.RightClicked()
}

// MenuCard creates a positioned floating context-menu container with Arc
// rounded corners, hairline border, and elevated shadow.
func MenuCard(c *ui.Context, pal Palette, key string, x, y, width float32, zIndex int) ui.Element {
	return ui.Column(c.Key(key)).
		Absolute().
		Left(x).
		Top(y).
		Width(width).
		Padding(6).
		Radius(14).
		Background(pal.Surface).
		Border(1, pal.Border).
		Shadow(0, 12, 32, 0, pal.ShadowSoft).
		ZIndex(zIndex).
		Transition(PopoverDownTransition)
}

// MenuCardBottom creates a bottom-anchored floating menu container whose bottom
// edge sits `bottom` DIPs above the window bottom. Leaving Top unset lets
// MyGo measure intrinsic content height so upward popovers stay flush above
// their trigger even as row counts change.
func MenuCardBottom(c *ui.Context, pal Palette, key string, x, bottom, width float32, zIndex int) ui.Element {
	return ui.Column(c.Key(key)).
		Absolute().
		Left(x).
		Bottom(bottom).
		Width(width).
		Padding(6).
		Radius(14).
		Background(pal.Surface).
		Border(1, pal.Border).
		Shadow(0, 12, 32, 0, pal.ShadowSoft).
		ZIndex(zIndex).
		Transition(PopoverUpTransition)
}

// MenuItem renders a standard context menu row with leading icon, label, and
// optional right-aligned shortcut hint. If onHover is non-nil it fires while
// the pointer rests over the row (useful to close sibling submenus).
func MenuItem(c *ui.Context, pal Palette, key string, icon *ui.SVG, label, shortcut string, onHover func()) bool {
	row := ui.ButtonBase(c.Key(key)).
		FillWidth().
		Padding(7, 10).
		Radius(9).
		Justify(ui.SpaceBetween).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Label(label)
	if row.Hovered() {
		if onHover != nil {
			onHover()
		}
		row.Background(pal.SurfaceHover)
	}
	row.Transition(HoverTransition)
	ApplyPressScale(row, 0.985)
	row.Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(14).TextColor(pal.TextSecondary)
			}
			ui.Text(c, label).FontSize(13).TextColor(pal.Text).SingleLine()
		})
		if shortcut != "" {
			ui.Text(c, shortcut).FontSize(12).TextColor(pal.TextMuted).SingleLine()
		}
	})
	return row.Clicked()
}

// MenuSubmenuTrigger renders a menu row with a trailing chevron that opens a
// child submenu on hover or click.
func MenuSubmenuTrigger(c *ui.Context, pal Palette, key string, icon, chevron *ui.SVG, label string, open *bool) {
	row := ui.ButtonBase(c.Key(key)).
		FillWidth().
		Padding(7, 10).
		Radius(9).
		Justify(ui.SpaceBetween).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Label(label)
	if row.Hovered() {
		*open = true
	}
	if *open || row.Hovered() {
		row.Background(pal.SurfaceActive)
	}
	row.Transition(HoverTransition)
	row.Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(14).TextColor(pal.TextSecondary)
			}
			ui.Text(c, label).FontSize(13).TextColor(pal.Text).SingleLine()
		})
		if chevron != nil {
			ui.Icon(c, chevron).FontSize(13).TextColor(pal.TextMuted)
		}
	})
	if row.Clicked() {
		*open = !*open
	}
}

// MenuDivider renders a 1px hairline separator spaced for menu sections.
func MenuDivider(c *ui.Context, pal Palette) {
	Divider(c, pal).Margin(4, 2)
}

// ColorSwatches renders a titled horizontal row of circular color swatches and
// returns the newly selected index (or -1 if unchanged this frame).
func ColorSwatches(c *ui.Context, pal Palette, title string, swatches []Swatch, selected int, noneIcon *ui.SVG) int {
	picked := -1
	ui.Column(c).FillWidth().Padding(4, 8, 6, 8).Gap(8).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(11).TextColor(pal.TextMuted).Padding(2, 2, 0, 2)
		}
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			for i, spec := range swatches {
				idx := i
				isSel := selected == idx
				sw := ui.ButtonBase(c.Key("swatch-"+spec.Name)).
					Size(20, 20).
					Radius(RadiusPill).
					Center().
					Cursor(ui.CursorPointer).
					Label(title + " " + spec.Name)
				if isSel {
					sw.Border(1.5, pal.Text)
				} else if sw.Hovered() {
					sw.Border(1.5, pal.BorderStrong)
				}
				sw.Transition(HoverTransition)
				hoverTarget := float32(1)
				if sw.Pressed() {
					hoverTarget = 0.92
				} else if sw.Hovered() {
					hoverTarget = 1.12
				}
				if s := sw.AnimateTo("sw-scale", hoverTarget, AnimSpring); s != 1 {
					sw.Scale(s, s)
				}
				sw.Children(func() {
					if spec.Color == ui.Transparent {
						if noneIcon != nil {
							ui.Icon(c, noneIcon).FontSize(14).TextColor(pal.TextMuted)
						}
					} else {
						dotSize := float32(14)
						if isSel {
							dotSize = 12
						}
						ui.Box(c).Size(dotSize, dotSize).Radius(RadiusPill).Background(spec.Color)
					}
				})
				if sw.Clicked() {
					picked = idx
				}
			}
		})
	})
	return picked
}
