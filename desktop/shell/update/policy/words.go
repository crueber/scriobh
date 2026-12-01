package policy

import (
	"path/filepath"
)

// The words. Each returns a title and a body, as update_policy.rs has them.

// WhereTheSwitchIs is where the person finds the switch: the macOS application menu has one beside Check for Updates…,
// and the Help menu on every system has the pair.
const WhereTheSwitchIs = "the Help menu"

func FirstRunQuestion(host string) (string, string) {
	return "Check for updates automatically?",
		"Scríobh can look at " + host + " about once a day to see whether a newer version is out. That check is the same request for everyone: it does not say who you are, what you have written, or which version you have. GitHub sees your internet address and the time, as any website does. If there is a newer version, Scríobh downloads the file for your kind of computer, which tells GitHub which kind that is and which version it is getting. Nothing is installed until you choose Restart to Update. You can change this in " + WhereTheSwitchIs + "."
}

func ManualQuestion(host string) (string, string) {
	return "Check for updates?",
		"Scríobh will ask " + host + " (and GitHub's release servers) whether a newer version is out. The request is the same for everyone: it does not say who you are, what you have written, or which version you have. To have it check by itself, turn on Check for Updates Automatically in " + WhereTheSwitchIs + "."
}

func DownloadQuestion(current, version string) (string, string) {
	return "Version " + Shown(version, 40, false) + " is available",
		"You have " + Shown(current, 40, false) + ". Scríobh can download it now, in the background, and check it against the key built into the app. It is installed only when you choose Restart to Update."
}

func DownloadedNotice(version string) (string, string) {
	return "Scríobh " + Shown(version, 40, false) + " has been downloaded",
		"It is checked and waiting. Choose Restart to Update in the menu when you are ready; nothing is installed until you do."
}

func DownloadingNotice(version string) (string, string) {
	return "Scríobh " + Shown(version, 40, false) + " is downloading",
		"It is downloaded in the background. When it is ready the menu says Restart to Update, and nothing is installed until you choose it."
}

func UpToDate() (string, string) {
	return "Scríobh is up to date", "There is no newer version."
}

func CheckFailed() (string, string) {
	return "Could not check for updates",
		"The update server did not answer, or its answer could not be read. Nothing was changed."
}

func DownloadFailedText() (string, string) {
	return "The update was not installed",
		"The download failed or its signature did not match. Nothing was changed."
}

func NoPackageForThisComputer(version string) (string, string) {
	return "Version " + Shown(version, 40, false) + " exists",
		"A newer version exists, but it has no download for this computer yet. Nothing was changed."
}

// NewerExistsButNotByItself is what a .deb install, an Arch package or an install of unknown kind is told.
func NewerExistsButNotByItself(version string, howToGetIt bool) (string, string) {
	extra := ""
	if howToGetIt {
		extra = " The release page has the files."
	}
	return "Scríobh " + Shown(version, 40, false) + " is available",
		"This copy of Scríobh does not update itself: it was installed with a package manager (or in a way that has no safe way to replace itself), so install the new version the way you installed this one." + extra + " Nothing was changed."
}

func CannotReplace(loc Location, bundle string) (string, string) {
	var why string
	switch loc {
	case OnADiskImage:
		why = "Scríobh is running from a disk image, which cannot be updated."
	case Translocated:
		why = "macOS is running this copy from a temporary place (it was opened straight from Downloads), which cannot be updated."
	default:
		why = "Scríobh is in a folder you cannot change (" + filepath.Dir(bundle) + "), so it cannot replace itself there."
	}
	return "Scríobh cannot update from here",
		why + " Move Scríobh to the Applications folder, open it from there, and update. Nothing was changed."
}

func RestartQuestion(version string, mac bool) (string, string) {
	keychain := ""
	if mac {
		keychain = "\n\nAfter the update macOS asks once for your login password, so Scríobh can open the key that protects saved AI and Git credentials. Choose Always Allow. (If you choose Deny, Scríobh says so; choose Restart in its window and allow it then. Your writing is not affected.)"
	}
	return "Restart to update to " + Shown(version, 40, false) + "?",
		"Scríobh will save your writing, close, install the new version and open again." + keychain
}

func UnconfirmedText(why Unconfirmed) (string, string) {
	var reason string
	switch why {
	case UnconfirmedTextLeft:
		reason = "A page says it still holds text it could not save."
	case UnconfirmedTimedOut:
		reason = "A page did not answer within ten seconds."
	case UnconfirmedPageGone:
		reason = "A page closed before it answered."
	case NobodyListening:
		reason = "Scríobh cannot reach the page you are writing in (its window may be hidden)."
	default:
		reason = "Scríobh could not ask its pages to save."
	}
	return "Scríobh could not confirm that your writing is saved",
		reason + " If you go on, a copy of unsaved text is kept on this computer and Scríobh offers it back when you open the same chapter after the restart, but only if the app opens at the same local address as before, which it usually does and cannot promise. To be sure, keep writing, wait until the chapter says Saved, and update again."
}

func CannotReplaceAppImage(p AppImageProblem) (string, string) {
	why := "The AppImage file, or the folder it is in, is one you cannot change, so Scríobh cannot replace it."
	if p == NotRunAsAnAppImage {
		why = "Scríobh was not started from its AppImage file, so there is no file for it to replace."
	}
	return "Scríobh cannot update from here",
		why + " Download the new AppImage yourself from the release page, or move this one to a folder you own. Nothing was changed."
}

func InstallFailed(version, releases string) (string, string) {
	extra := ""
	if releases != "" {
		extra = " You can download it from " + releases + "."
	}
	return "The update could not be installed",
		"Scríobh " + Shown(version, 40, false) + " could not replace this version, so this version is still the one that is installed. Nothing was lost." + extra
}

// NotSetUp is what a build with no update source says (updater.rs, not_set_up).
func NotSetUp() (string, string) {
	return "Updates are not set up in this build",
		"This copy of Scríobh was built without an update source, so it cannot look for a newer version. Nothing was contacted."
}
