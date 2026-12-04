package components

import "github.com/egoist/mygo/ui"

// Segmented renders Arc UI's muted pill track with a floating raised active
// thumb. Set stretch=true to fill the available width evenly (e.g. sidebar
// filter bars), or stretch=false to hug labels without truncating.
func Segmented(c *ui.Context, pal Palette, selected *int, stretch bool, labels ...string) {
	row := ui.Row(c).
		Padding(3).
		Gap(2).
		Radius(11).
		Background(pal.SurfaceMuted).
		Border(1, pal.BorderSubtle).
		AlignItems(ui.Center).
		Shrink(0)
	if stretch {
		row.FillWidth()
	}
	row.Children(func() {
		for i, lbl := range labels {
			active := *selected == i
			btn := ui.ButtonBase(c.Key(lbl)).
				Padding(4, 10).
				Radius(8).
				Justify(ui.Center).
				AlignItems(ui.Center).
				Cursor(ui.CursorPointer).
				Shrink(0).
				Label(lbl)
			if stretch {
				btn.Grow(1)
			}
			fg := pal.TextMuted
			if active {
				btn.Background(pal.Surface).
					Border(1, pal.BorderSubtle).
					Shadow(0, 1, 2, 0, pal.ShadowThumb)
				fg = pal.Text
			} else if btn.Hovered() {
				fg = pal.Text
			}
			btn.Children(func() {
				ui.Text(c, lbl).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
			})
			if btn.Clicked() {
				*selected = i
			}
		}
	})
}

// StatusPill renders a compact rounded pill badge with optional icon or spinner.
func StatusPill(c *ui.Context, bg, fg ui.Color, icon *ui.SVG, spinning bool, label string) {
	ui.Row(c).
		Padding(4, 9).
		Gap(5).
		Radius(RadiusPill).
		Background(bg).
		AlignItems(ui.Center).
		Shrink(0).
		Children(func() {
			if spinning {
				ui.Spinner(c).FontSize(11).TextColor(fg)
			} else if icon != nil {
				ui.Icon(c, icon).FontSize(12).TextColor(fg)
			}
			ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
		})
}

// Badge renders a tiny tinted pill label (such as a compact status tag).
func Badge(c *ui.Context, bg, fg ui.Color, label string) {
	ui.Box(c).
		Padding(2, 7).
		Radius(RadiusPill).
		Background(bg).
		Shrink(0).
		Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
		})
}

// Keycap renders a tiny tactile keyboard hint matching Arc UI's Approvals and Composer.
func Keycap(c *ui.Context, pal Palette, text string, inverted bool) {
	bg := pal.Surface
	fg := pal.TextMuted
	bd := pal.Border
	if inverted {
		bg = pal.PrimaryText.Alpha(0.14)
		fg = pal.PrimaryText
		bd = pal.PrimaryText.Alpha(0.24)
	}
	ui.Box(c).
		Padding(2, 5).
		Radius(5).
		Background(bg).
		Border(1, bd).
		Children(func() {
			ui.Text(c, text).Font(MonoFont).FontSize(11).TextColor(fg).SingleLine()
		})
}

// RemovableChip renders a dismissible monospace pill (e.g. quoted @file tags).
// Returns true when clicked to remove.
func RemovableChip(c *ui.Context, pal Palette, key, text string, closeIcon *ui.SVG) bool {
	chip := ui.ButtonBase(c.Key(key)).
		Padding(3, 9).
		Radius(RadiusPill).
		Background(pal.Surface).
		Border(1, pal.Border).
		Gap(6).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Label("Remove " + text)
	if chip.Hovered() {
		chip.Background(pal.SurfaceMuted).BorderColor(pal.BorderStrong)
	}
	chip.Children(func() {
		ui.Text(c, text).Font(MonoFont).FontSize(11).TextColor(pal.Text).SingleLine()
		if closeIcon != nil {
			ui.Icon(c, closeIcon).FontSize(11).TextColor(pal.TextMuted)
		}
	})
	return chip.Clicked()
}

// SearchInput renders an elevated single-line search field with a leading icon.
func SearchInput(c *ui.Context, pal Palette, value *string, placeholder string, searchIcon *ui.SVG) ui.Element {
	var in ui.Element
	ui.Row(c).
		Padding(6, 10).
		Gap(7).
		Radius(RadiusControl).
		Background(pal.Surface).
		Border(1, pal.Border).
		AlignItems(ui.Center).
		Children(func() {
			if searchIcon != nil {
				ui.Icon(c, searchIcon).FontSize(13).TextColor(pal.TextMuted)
			}
			in = ui.TextInputBase(c, value).
				Placeholder(placeholder).
				PlaceholderColor(pal.TextMuted).
				FontSize(12).
				TextColor(pal.Text).
				Grow(1)
		})
	return in
}

// TextField renders a crisp Arc-styled single-line text input suitable for
// dialogs and settings forms.
func TextField(c *ui.Context, pal Palette, key string, value *string, placeholder string) ui.Element {
	return ui.TextInputBase(c.Key(key), value).
		Placeholder(placeholder).
		PlaceholderColor(pal.TextMuted).
		Padding(8, 11).
		Radius(RadiusControl).
		Background(pal.Background).
		Border(1, pal.Border).
		FontSize(13).
		TextColor(pal.Text).
		FillWidth()
}

// Switch renders a calm monochrome pill toggle switch. Returns true when toggled.
func Switch(c *ui.Context, pal Palette, key string, value *bool, label string) bool {
	on := *value
	trackBg := pal.BorderStrong
	justify := ui.Start
	if on {
		trackBg = pal.PrimaryBg
		justify = ui.End
	}
	btn := ui.ButtonBase(c.Key(key)).
		Size(40, 22).
		Padding(3).
		Radius(RadiusPill).
		Background(trackBg).
		AlignItems(ui.Center).
		Justify(justify).
		Cursor(ui.CursorPointer).
		Shrink(0).
		Label(label)
	btn.Children(func() {
		ui.Box(c).
			Size(16, 16).
			Radius(RadiusPill).
			Background(pal.PrimaryText).
			Shadow(0, 1, 2, 0, pal.ShadowThumb)
	})
	if btn.Clicked() {
		*value = !on
		return true
	}
	return false
}

// NavItem renders a settings-sidebar navigation row with a crisp rounded pill
// surface when active.
func NavItem(c *ui.Context, pal Palette, key string, icon *ui.SVG, label string, active bool) bool {
	fg := pal.TextSecondary
	btn := ui.ButtonBase(c.Key(key)).
		FillWidth().
		Padding(8, 12).
		Radius(RadiusControl).
		Gap(10).
		AlignItems(ui.Center).
		Justify(ui.Start).
		Cursor(ui.CursorPointer).
		Label(label)
	if active {
		fg = pal.Text
		btn.Background(pal.Surface).
			Border(1, pal.Border).
			Shadow(0, 1, 2, 0, pal.ShadowSoft)
	} else {
		btn.Border(1, ui.Transparent)
		if btn.Hovered() {
			fg = pal.Text
			btn.Background(pal.SurfaceHover)
		}
	}
	btn.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(14).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(fg).SingleLine()
	})
	return btn.Clicked()
}

// SettingRow renders the two-column Arc Settings row: title + muted description
// on the left, control slot on the right, separated by a 1px bottom hairline.
func SettingRow(c *ui.Context, pal Palette, title, description string, control func()) {
	ui.Row(c).
		FillWidth().
		Padding(16, 0).
		Gap(24).
		BorderWidth(0, 0, 1, 0).
		BorderColor(pal.BorderSubtle).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(pal.Text)
				if description != "" {
					ui.Text(c, description).FontSize(12).TextColor(pal.TextMuted)
				}
			})
			ui.Row(c).AlignItems(ui.Center).Shrink(0).Children(control)
		})
}
