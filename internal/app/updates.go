package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

// Updates come from mygo's updater plugin, registered in Run: it checks the GitHub releases named
// in mygo.json in the background, shows the release notes, downloads the signed update and
// relaunches into it. Only apps built with mygo's updates config can do this, with the public key
// that signs them, so a build made for another repo or key never accepts these releases.

func currentAppVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return "1.0.1"
}

func updateSubtitle() string {
	switch {
	case !mygo.Updater.Enabled():
		return "This build cannot update itself: a development build, or one installed by a package manager."
	case updater.AvailableVersion() != "":
		return fmt.Sprintf("Echo Music %s is available.", updater.AvailableVersion())
	case !updater.LastCheck().IsZero():
		return "Last checked " + updater.LastCheck().Format("Jan 2, 15:04") + "."
	}
	return "Checks the GitHub releases of this app."
}
