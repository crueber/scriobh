//go:build windows

package opener

import (
	"golang.org/x/sys/windows"
)

// open is ShellExecuteW with the "open" verb, in this process: the address is not on any command line. (Compiled
// only; never run.)
func open(address string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
