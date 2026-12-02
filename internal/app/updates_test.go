package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestUpdateSubtitleExplainsADevelopmentBuild(t *testing.T) {
	if mygo.Updater.Enabled() {
		t.Skip("this build can update itself")
	}
	if got := updateSubtitle(); !strings.Contains(got, "cannot update itself") {
		t.Fatalf("subtitle = %q, want it to say why this build cannot update", got)
	}
}

func TestAboutOffersUpdateChecks(t *testing.T) {
	a := newTestApp(t)
	a.router.Push("/settings")
	openSettingsTab(t, a, "About & Support")
	tt := ui.NewTester(a.view, 1000, 4000)
	tt.Frame()
	for _, text := range []string{"Check for updates", "Check automatically"} {
		if !tt.HasText(text) {
			t.Errorf("About & Support has no %q: %q", text, tt.Texts())
		}
	}
}
