package install

import (
	"os"
	"os/exec"

	"golang.org/x/sys/windows"
)

// exit ends the program once the installer has started, as the plugin does (std::process::exit(0)); the installer
// restarts the app (/R).
var exit = os.Exit

func installNSIS(r Request) error {
	path, err := stageInstaller(r.Package, r.Version)
	if err != nil {
		return err
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	params, err := windows.UTF16PtrFromString(nsisParameters(r.Args))
	if err != nil {
		return err
	}
	// ShellExecuteW("open", …), not "runas": a per-user install never raises an elevation prompt.
	if err := windows.ShellExecute(0, verb, file, params, nil, windows.SW_SHOW); err != nil {
		return err
	}
	exit(0)
	return nil
}

func installApp(Request) error      { return ErrUnsupported }
func installAppImage(Request) error { return ErrUnsupported }

// Relaunch starts the program again with the same arguments (an ordinary restart; after an install the installer
// restarts the app itself). The caller exits.
func Relaunch(program string, args []string) error {
	return exec.Command(program, args...).Start()
}
