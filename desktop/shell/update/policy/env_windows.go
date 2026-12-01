package policy

import "golang.org/x/sys/windows"

// localAppData is FOLDERID_LocalAppData, as dirs-sys reads it (SHGetKnownFolderPath), not the variable.
func localAppData() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
}

func markersBase() (string, error) { return localAppData() }

func cacheBase() (string, error) { return localAppData() }
