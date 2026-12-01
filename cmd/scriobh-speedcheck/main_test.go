package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crueber/scriobh/internal/speedcheck"
)

// The nightly driver reads the exit code: 0 judged, 3 slow, 4 unknown. A usual time far above or far below any real
// measurement makes the verdict certain whatever the machine.
func TestTheExitCodeCarriesTheVerdict(t *testing.T) {
	dir := t.TempDir()
	ref := func(usual float64) string {
		p := filepath.Join(dir, fmt.Sprintf("ref-%v.json", usual))
		body := fmt.Sprintf(`{"schema": 1, "machines": {%q: {"usual_ms": %v}}}`, speedcheck.Machine(), usual)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		name string
		ref  string
		code int
		word string
	}{
		{"as fast as usual", ref(1e9), exitNormal, "verdict=normal"},
		{"slower than usual", ref(0.001), exitSlow, "verdict=slow"},
		{"no usual time", filepath.Join(dir, "missing.json"), exitUnknown, "verdict=unknown"},
	} {
		var out, errb bytes.Buffer
		if code := run([]string{"--reference", c.ref, "--rounds", "3"}, &out, &errb); code != c.code || !strings.Contains(out.String(), c.word) {
			t.Errorf("%s: exit %d, want %d; %s%s", c.name, code, c.code, out.String(), errb.String())
		}
	}
	var out, errb bytes.Buffer
	if code := run([]string{"--rounds", "1"}, &out, &errb); code != exitUsage {
		t.Errorf("a bad argument: exit %d", code)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"--reference", bad}, &out, &errb); code != exitError {
		t.Errorf("a broken reference file: exit %d", code)
	}
}

func TestRecordWritesThisMachineAndKeepsTheOthers(t *testing.T) {
	p := filepath.Join(t.TempDir(), "speed.json")
	if err := os.WriteFile(p, []byte(`{"schema": 1, "slow_ratio": 1.5, "machines": {"plan9/mips/1cpu": {"usual_ms": 7}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"--reference", p, "--rounds", "3", "--record", "--note", "test"}, &out, &errb); code != exitNormal {
		t.Fatalf("record: exit %d: %s", code, errb.String())
	}
	r, err := speedcheck.LoadReference(p)
	if err != nil {
		t.Fatal(err)
	}
	if e := r.Machines[speedcheck.Machine()]; !(e.UsualMS > 0) || e.Note != "test" {
		t.Errorf("this machine's entry: %+v", e)
	}
	if r.Machines["plan9/mips/1cpu"].UsualMS != 7 || r.Limit() != 1.5 {
		t.Errorf("the other machine or the limit was lost: %+v", r)
	}
}
