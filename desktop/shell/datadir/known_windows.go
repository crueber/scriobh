//go:build windows

package datadir

import "golang.org/x/sys/windows"

func localAppData() (string, bool) {
	p, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	return p, err == nil && p != ""
}
