package components

import "github.com/egoist/mygo/ui"

// PrimaryButton renders Arc UI's signature solid monochrome primary CTA.
func PrimaryButton(c *ui.Context, pal Palette, label string, icon *ui.SVG) bool {
	btn := ui.ButtonBase(c).
		Padding(6, 13).
		Radius(RadiusControl).
		Background(pal.PrimaryBg).
		TextColor(pal.PrimaryText).
		Gap(6).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Shadow(0, 1, 2, 0, pal.ShadowSoft).
		Label(label)
	if btn.Hovered() {
		btn.Background(pal.PrimaryBg.Alpha(0.88))
	}
	btn.Transition(HoverTransition)
	ApplyPressScale(btn, 0.97)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(13).TextColor(pal.PrimaryText)
		}
		ui.Text(c, label).FontSize(12).FontWeight(400).TextColor(pal.PrimaryText).SingleLine()
	})
	return btn.Clicked()
}

// PrimaryKeycapButton renders a primary CTA with an embedded trailing keycap
// hint (e.g. "Approve ↵"). accessibleLabel overrides label for testing/a11y
// when multiple "Approve" buttons coexist.
func PrimaryKeycapButton(c *ui.Context, pal Palette, label, keycap, accessibleLabel string) bool {
	if accessibleLabel == "" {
		accessibleLabel = label
	}
	btn := ui.ButtonBase(c).
		Padding(6, 13).
		Radius(RadiusControl).
		Background(pal.PrimaryBg).
		TextColor(pal.PrimaryText).
		Gap(8).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Shadow(0, 1, 2, 0, pal.ShadowSoft).
		Label(accessibleLabel)
	if btn.Hovered() {
		btn.Background(pal.PrimaryBg.Alpha(0.88))
	}
	btn.Transition(HoverTransition)
	ApplyPressScale(btn, 0.97)
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(400).TextColor(pal.PrimaryText).SingleLine()
		Keycap(c, pal, keycap, true)
	})
	return btn.Clicked()
}

// SecondaryButton renders an elevated neutral button with a 1px hairline border.
func SecondaryButton(c *ui.Context, pal Palette, label string, icon *ui.SVG) bool {
	btn := ui.ButtonBase(c).
		Padding(6, 11).
		Radius(RadiusControl).
		Background(pal.Surface).
		Border(1, pal.Border).
		TextColor(pal.Text).
		Gap(6).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Shadow(0, 1, 2, 0, pal.ShadowSoft).
		Label(label)
	if btn.Hovered() {
		btn.Background(pal.SurfaceMuted).BorderColor(pal.BorderStrong)
	}
	btn.Transition(HoverTransition)
	ApplyPressScale(btn, 0.975)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(13).TextColor(pal.TextMuted)
		}
		ui.Text(c, label).FontSize(12).FontWeight(400).TextColor(pal.Text).SingleLine()
	})
	return btn.Clicked()
}

// GhostButton renders a quiet button that reveals a subtle fill on hover or
// when active is true.
func GhostButton(c *ui.Context, pal Palette, label string, icon *ui.SVG, textColor ui.Color, active bool) bool {
	if textColor == ui.Transparent {
		textColor = pal.TextMuted
	}
	btn := ui.ButtonBase(c).
		Padding(5, 9).
		Radius(RadiusControl).
		Gap(5).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Label(label)
	if active {
		btn.Background(pal.SurfaceActive)
		textColor = pal.Text
	} else if btn.Hovered() {
		btn.Background(pal.SurfaceHover)
		if textColor == pal.TextMuted {
			textColor = pal.Text
		}
	}
	btn.Transition(HoverTransition)
	ApplyPressScale(btn, 0.97)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(13).TextColor(textColor)
		}
		if label != "" {
			w := 300
			if active {
				w = 400
			}
			ui.Text(c, label).FontSize(12).FontWeight(w).TextColor(textColor).SingleLine()
		}
	})
	return btn.Clicked()
}

// IconButton renders a square icon-only ghost button with an explicit
// accessibility label.
func IconButton(c *ui.Context, pal Palette, label string, icon *ui.SVG, active bool) bool {
	fg := pal.TextMuted
	btn := ui.ButtonBase(c).
		Size(28, 28).
		Radius(8).
		Center().
		Cursor(ui.CursorPointer).
		Shrink(0).
		Label(label)
	if active {
		btn.Background(pal.SurfaceActive)
		fg = pal.Text
	} else if btn.Hovered() {
		btn.Background(pal.SurfaceHover)
		fg = pal.Text
	}
	btn.Transition(HoverTransition)
	ApplyPressScale(btn, 0.94)
	btn.Children(func() {
		ui.Icon(c, icon).FontSize(13).TextColor(fg).ContentTransition(ui.ContentTransition{})
	})
	return btn.Clicked()
}
