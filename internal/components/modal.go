package components

import "github.com/egoist/mygo/ui"

// Modal renders an Arc-styled centered modal dialog with a dimmed backdrop,
// hairline border, and soft floating shadow. Pressing Escape closes *open via
// DialogBase's overlay shortcut stack so nested dropdown overlays dismiss first.
func Modal(c *ui.Context, pal Palette, open *bool, width float32, title string, body func()) {
	if !*open {
		return
	}
	ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.28)).Center().Transition(ModalBackdropTransition)
		panel.
			Width(width).
			Padding(18).
			Radius(RadiusPanel).
			Background(pal.Surface).
			Border(1, pal.Border).
			Shadow(0, 16, 40, 0, pal.ShadowSoft).
			Transition(ModalPanelTransition).
			Children(func() {
				ui.Column(c).FillWidth().Gap(12).Children(func() {
					if title != "" {
						ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(pal.Text)
					}
					if body != nil {
						body()
					}
				})
			})
	})
}
