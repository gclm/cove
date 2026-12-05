package components

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSegmentedAndButtons(t *testing.T) {
	selected := 0
	primaryClicks := 0
	secondaryClicks := 0
	chipRemoved := false

	pal := NewPalette(false)
	tester := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(UITheme(pal))
		ui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
			Segmented(c, pal, &selected, false, "Unified", "Split")
			if PrimaryButton(c, pal, "Confirm", nil) {
				primaryClicks++
			}
			if SecondaryButton(c, pal, "Cancel", nil) {
				secondaryClicks++
			}
			if !chipRemoved {
				if RemovableChip(c, pal, "chip-1", "@file.go", nil) {
					chipRemoved = true
				}
			}
		})
	}, 480, 320)

	if err := tester.Click("Split"); err != nil {
		t.Fatalf("click Split: %v", err)
	}
	if selected != 1 {
		t.Fatalf("expected selected 1, got %d", selected)
	}

	if err := tester.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	if primaryClicks != 1 {
		t.Fatalf("expected 1 primary click, got %d", primaryClicks)
	}

	if err := tester.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if secondaryClicks != 1 {
		t.Fatalf("expected 1 secondary click, got %d", secondaryClicks)
	}

	if err := tester.Click("Remove @file.go"); err != nil {
		t.Fatalf("click removable chip: %v", err)
	}
	if !chipRemoved {
		t.Fatalf("expected chipRemoved true")
	}
}

func TestMenuSubmenuAndColorSwatches(t *testing.T) {
	subOpen := false
	colorIdx := 0
	swatches := []Swatch{
		{Name: "None", Color: ui.Transparent},
		{Name: "Blue", Color: ui.Hex("#3B82F6")},
		{Name: "Green", Color: ui.Hex("#22C55E")},
	}
	pal := NewPalette(true)

	tester := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(UITheme(pal))
		ui.Box(c).Fill().Background(pal.Background).Children(func() {
			MenuCard(c, pal, "m", 16, 16, 220, 100).Children(func() {
				MenuSubmenuTrigger(c, pal, "sub", nil, nil, "More options", &subOpen)
				MenuDivider(c, pal)
				if picked := ColorSwatches(c, pal, "Color", swatches, colorIdx, nil); picked >= 0 {
					colorIdx = picked
				}
			})
		})
	}, 480, 320)

	if err := tester.Click("More options"); err != nil {
		t.Fatalf("click submenu trigger: %v", err)
	}
	if !subOpen {
		t.Fatalf("expected submenu open")
	}

	if err := tester.Click("Color Green"); err != nil {
		t.Fatalf("click green swatch: %v", err)
	}
	if colorIdx != 2 {
		t.Fatalf("expected colorIdx 2, got %d", colorIdx)
	}
}

func TestClampPosition(t *testing.T) {
	bounds := ui.Rect{W: 800, H: 600}
	x, y := ClampPosition(750, 520, 240, 300, 12, bounds)
	if x != 548 || y != 288 {
		t.Fatalf("expected clamped (548, 288), got (%v, %v)", x, y)
	}
}

func TestEmbeddedInterFontRegistered(t *testing.T) {
	found := false
	for _, f := range ui.FontFamilies() {
		if f.Name == "Inter" && f.Registered {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected embedded Inter font family to be registered")
	}
	th := UITheme(NewPalette(false))
	if th.Font != UIFont {
		t.Fatalf("expected UITheme.Font=%q, got %q", UIFont, th.Font)
	}
}

func TestSwitchAndNavItem(t *testing.T) {
	enabled := false
	activeNav := "general"
	pal := NewPalette(false)

	tester := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(UITheme(pal))
		ui.Column(c).Fill().Padding(16).Gap(10).Children(func() {
			if NavItem(c, pal, "nav-gen", nil, "General", activeNav == "general") {
				activeNav = "general"
			}
			if NavItem(c, pal, "nav-app", nil, "Appearance", activeNav == "appearance") {
				activeNav = "appearance"
			}
			SettingRow(c, pal, "Enable alerts", "Notify when an agent pauses.", func() {
				Switch(c, pal, "sw-alerts", &enabled, "Toggle alerts")
			})
		})
	}, 520, 320)

	if err := tester.Click("Appearance"); err != nil {
		t.Fatalf("click nav Appearance: %v", err)
	}
	if activeNav != "appearance" {
		t.Fatalf("expected activeNav appearance, got %q", activeNav)
	}

	if err := tester.Click("Toggle alerts"); err != nil {
		t.Fatalf("click switch: %v", err)
	}
	if !enabled {
		t.Fatalf("expected switch toggled true")
	}
	// Advance frames across spring animation to verify smooth settling without panics.
	tester.Advance(60 * time.Millisecond)
	tester.Advance(250 * time.Millisecond)
}

func TestSearchInputClearButton(t *testing.T) {
	query := "rate-limit"
	pal := NewPalette(false)

	tester := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(UITheme(pal))
		ui.Column(c).Fill().Padding(16).Children(func() {
			SearchInput(c, pal, &query, "Search...", nil)
		})
	}, 420, 140)

	if err := tester.Click("Clear search"); err != nil {
		t.Fatalf("click Clear search: %v", err)
	}
	if query != "" {
		t.Fatalf("expected query cleared, got %q", query)
	}
	if err := tester.Click("Clear search"); err == nil {
		t.Fatalf("expected Clear search button hidden when query is empty")
	}
}
