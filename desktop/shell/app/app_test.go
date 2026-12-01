package app

import (
	"runtime"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/crueber/scriobh/desktop/shell/menuspec"
)

// Every accelerator the menus set is one Wails reads (an accelerator it cannot parse would leave the item without
// one and say so only in its log).
func TestEveryMenuChordIsOneWailsReads(t *testing.T) {
	chords := []string{menuspec.FullScreenChord(runtime.GOOS), menuspec.FullScreenChords[0], menuspec.FullScreenChords[1]}
	for _, a := range menuspec.Accelerators {
		chords = append(chords, a.Chord)
	}
	for _, c := range chords {
		if !wailsReads(c) {
			t.Errorf("Wails cannot read the accelerator %q", c)
		}
	}
}

func TestTheSidecarIsBesideTheShell(t *testing.T) {
	p := sidecarPath()
	want := "scriobh-desktop-server"
	if runtime.GOOS == "windows" {
		want += ".exe"
	}
	if len(p) < len(want) || p[len(p)-len(want):] != want {
		t.Fatalf("%q", p)
	}
}

// wailsReads is whether Wails parses the accelerator. Without a running application Wails' error report has nowhere to
// go and panics, which counts as not read.
func wailsReads(chord string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return application.NewMenuItem("x").SetAccelerator(chord).GetAccelerator() != ""
}
