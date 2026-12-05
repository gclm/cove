package components

import "github.com/egoist/mygo/ui"

// Card creates a rounded elevated surface container with a 1px hairline border
// and resting shadow. Callers may chain layout modifiers before .Children(...).
func Card(c *ui.Context, pal Palette) ui.Element {
	return ui.Column(c).
		FillWidth().
		Radius(RadiusPanel).
		Background(pal.Surface).
		Border(1, pal.Border).
		Shadow(0, 1, 2, 0, pal.ShadowSoft)
}

// Inset creates a muted nested container used for parameter tables, tool
// details, and resolved summaries.
func Inset(c *ui.Context, pal Palette) ui.Element {
	return ui.Column(c).
		FillWidth().
		Radius(12).
		Background(pal.SurfaceMuted).
		Border(1, pal.BorderSubtle)
}

// ComposerSurface creates the floating rounded composer container pinned at
// the bottom of a chat workspace, subtly elevating its border when focused.
func ComposerSurface(c *ui.Context, pal Palette) ui.Element {
	el := ui.Column(c).
		FillWidth().
		Padding(12, 14, 10, 14).
		Gap(10).
		Radius(RadiusSurface).
		Background(pal.Surface).
		Border(1, pal.Border).
		Shadow(0, 6, 20, 0, pal.ShadowSoft).
		Transition(HoverTransition)
	if el.FocusWithin() {
		el.BorderColor(pal.BorderStrong).Shadow(0, 8, 26, 0, pal.ShadowSoft)
	}
	return el
}

// Divider renders a subtle 1px horizontal hairline separator.
func Divider(c *ui.Context, pal Palette) ui.Element {
	return ui.Box(c).FillWidth().Height(1).Background(pal.BorderSubtle)
}
