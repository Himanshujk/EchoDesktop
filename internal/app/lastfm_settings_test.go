package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The Settings redesign once dropped the Last.fm card, leaving no way to connect.
func TestSettingsOffersLastFM(t *testing.T) {
	a := newTestApp(t)
	a.router.Push("/settings")
	openSettingsTab(t, a, "Desktop & Shortcuts")
	tt := ui.NewTester(a.view, 1000, 4000)
	tt.Frame()
	// "Scrobbling" is the card's own row label; the tab's subtitle only says "Last.fm".
	if !tt.HasText("Scrobbling") {
		t.Fatalf("no Last.fm card on the Desktop & Shortcuts tab: %q", tt.Texts())
	}
}
