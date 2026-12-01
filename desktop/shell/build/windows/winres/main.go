// Command winres writes the Windows resources of the desktop app's shell into a .syso file that the Go linker puts
// into scriobh-desktop.exe (desktop/shell/scripts/build-windows.sh runs it, with the host's GOOS, and deletes the file
// after the build). It is its own module so that the shell's dependencies stay what the lockdown test allows: this
// tool is used at build time and nothing of it is in the app.
//
//	go run . -icon desktop/icons/icon.ico -version 2.7.0 -out ../../../cmd/scriobh-desktop/rsrc_windows_amd64.syso
//
// What it writes, as the Tauri shell's exe had (read from the released 2.6.1 one):
//   - the icon from icon.ico, as icon group 32512 (IDI_APPLICATION: the window class's icon, and the file's in
//     Explorer) and again as group 3 (where Wails loads its window and dialog icon from);
//   - a version resource in the neutral language: CompanyName "scriobh", FileDescription and ProductName "Scriobh",
//     LegalCopyright, FileVersion and ProductVersion the version as written, and the fixed versions its four numbers;
//   - a manifest: Common Controls 6 (Wails' task dialogs need it), per-monitor DPI awareness (v2, as Wails' own
//     manifest), and asInvoker.
package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	icon := flag.String("icon", "", "the .ico file")
	ver := flag.String("version", "", "the app's version, as written (2.7.0, or 2.7.0-rc.1)")
	out := flag.String("out", "", "the .syso file to write")
	arch := flag.String("arch", "amd64", "amd64 or arm64")
	flag.Parse()
	if err := run(*icon, *ver, *out, *arch); err != nil {
		fmt.Fprintln(os.Stderr, "winres:", err)
		os.Exit(1)
	}
}

// numeric is the version's four numbers: major.minor.patch.0, from the part before any pre-release or build suffix.
func numeric(v string) (string, error) {
	core := v
	if i := strings.IndexAny(core, "-+"); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return "", fmt.Errorf("the version %q is not major.minor.patch", v)
	}
	for _, p := range parts {
		if n, err := strconv.ParseUint(p, 10, 16); err != nil || n > 65535 {
			return "", fmt.Errorf("the version %q has a part that is not a number up to 65535", v)
		}
	}
	return core + ".0", nil
}

func run(iconPath, ver, out, arch string) error {
	if iconPath == "" || ver == "" || out == "" {
		return fmt.Errorf("-icon, -version and -out are required")
	}
	archs := map[string]winres.Arch{"amd64": winres.ArchAMD64, "arm64": winres.ArchARM64}
	a, ok := archs[arch]
	if !ok {
		return fmt.Errorf("unknown -arch %q", arch)
	}
	num, err := numeric(ver)
	if err != nil {
		return err
	}

	rs := winres.ResourceSet{}

	f, err := os.Open(iconPath)
	if err != nil {
		return err
	}
	ico, err := winres.LoadICO(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("%s: %w", iconPath, err)
	}
	for _, id := range []uint16{3, 32512} {
		if err := rs.SetIcon(winres.ID(id), ico); err != nil {
			return err
		}
	}

	var vi version.Info
	vi.SetFileVersion(num)
	vi.SetProductVersion(num)
	for k, v := range map[string]string{
		version.CompanyName:     "scriobh",
		version.FileDescription: "Scriobh",
		version.ProductName:     "Scriobh",
		version.LegalCopyright:  "Copyright (c) 2026 Christopher Rueber",
		version.FileVersion:     ver,
		version.ProductVersion:  ver,
	} {
		if err := vi.Set(version.LangNeutral, k, v); err != nil {
			return err
		}
	}
	rs.SetVersionInfo(vi)

	rs.SetManifest(winres.AppManifest{
		ExecutionLevel:      winres.AsInvoker,
		DPIAwareness:        winres.DPIPerMonitorV2,
		UseCommonControlsV6: true,
	})

	w, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := rs.WriteObject(w, a); err != nil {
		w.Close()
		os.Remove(out)
		return err
	}
	return w.Close()
}
