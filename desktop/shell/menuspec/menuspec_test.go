package menuspec

import (
	"testing"

	"github.com/crueber/scriobh/internal/shortcuts"
)

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// menu.rs no_accelerator_is_a_chord_the_app_uses. The web app's chords are read from the registry itself
// (internal/shortcuts.DesktopChords), not from a copy, so a chord added there is checked here at once.
func TestNoAcceleratorIsAChordTheAppUses(t *testing.T) {
	app := shortcuts.DesktopChords()
	if len(app) < 20 {
		t.Fatalf("only %d chords from the registry: is DesktopChords still the list?", len(app))
	}
	used := map[string]bool{}
	for _, c := range app {
		used[asciiLower(c)] = true
	}
	for _, a := range Accelerators {
		if used[asciiLower(a.Chord)] {
			t.Errorf("%s uses %s, which the app uses", a.ID, a.Chord)
		}
	}
	for _, fs := range FullScreenChords {
		if used[asciiLower(fs)] {
			t.Errorf("full screen uses %s, which the app uses", fs)
		}
	}
}

// menu.rs accelerators_are_unique; the full screen chords are counted too.
func TestAcceleratorsAreUnique(t *testing.T) {
	seen := map[string]string{}
	all := append([]Accelerator{}, Accelerators...)
	all = append(all, Accelerator{FullScreen, FullScreenChords[0]}, Accelerator{FullScreen + " (not macOS)", FullScreenChords[1]})
	for _, a := range all {
		k := asciiLower(a.Chord)
		if other, ok := seen[k]; ok {
			t.Errorf("%s repeats %s of %s", a.ID, a.Chord, other)
		}
		seen[k] = a.ID
	}
	ids := map[string]bool{}
	for _, a := range Accelerators {
		if ids[a.ID] {
			t.Errorf("%s has two accelerators", a.ID)
		}
		ids[a.ID] = true
	}
	if Chord(Settings) != "CmdOrCtrl+," || Chord(Library) != "" || FullScreenChord("darwin") != "Ctrl+Cmd+F" || FullScreenChord("linux") != "F11" {
		t.Error("lookup")
	}
}

// app.rs zoom_moves_in_tenths_and_stays_in_range.
func TestZoomMovesInTenthsAndStaysInRange(t *testing.T) {
	if z := NextZoom(1.0, ZoomIn); z != 1.1 {
		t.Error(z)
	}
	if z := NextZoom(1.1, ZoomOut); z != 1.0 {
		t.Error(z)
	}
	if z := NextZoom(2.3, ZoomReset); z != 1.0 {
		t.Error(z)
	}
	z := 1.0
	for range 100 {
		z = NextZoom(z, ZoomIn)
	}
	if z != 3.0 {
		t.Error(z)
	}
	for range 100 {
		z = NextZoom(z, ZoomOut)
	}
	if z != 0.5 {
		t.Error(z)
	}
}
