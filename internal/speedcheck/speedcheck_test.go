package speedcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The workload is the same on every run and every machine: its checksum is fixed, so a change to it (which would
// change what every recorded usual time means) shows up here and needs the reference file re-recorded.
func TestTheWorkloadIsDeterministic(t *testing.T) {
	in := corpus()
	if len(in) < 6_000_000 {
		t.Fatalf("the corpus is %d bytes", len(in))
	}
	a, b := work(in), work(in)
	if a != b {
		t.Fatalf("two rounds gave %x and %x", a, b)
	}
	const want = uint64(0x7ba1ce39ae2f56d9)
	if a != want {
		t.Fatalf("the workload changed: checksum %#x, recorded %#x; re-record bench/runner-speed.json for every machine", a, want)
	}
}

func TestMeasureReportsTheMedianAndTheBest(t *testing.T) {
	res := Measure(3)
	if len(res.Rounds) != 3 || res.MedianMS <= 0 || res.BestMS <= 0 || res.BestMS > res.MedianMS {
		t.Fatalf("measure: %+v", res)
	}
	if res.Machine != Machine() || !strings.Contains(res.Machine, "cpu") {
		t.Fatalf("machine %q", res.Machine)
	}
}

func TestTheVerdictComparesWithThisMachinesUsualTime(t *testing.T) {
	r := &Reference{Schema: Schema, Machines: map[string]Entry{"linux/amd64/4cpu": {UsualMS: 200}}}
	for _, c := range []struct {
		machine string
		ms      float64
		want    string
	}{
		{"linux/amd64/4cpu", 150, Normal},    // faster than usual
		{"linux/amd64/4cpu", 270, Normal},    // 1.35 exactly: still judged
		{"linux/amd64/4cpu", 271, Slow},      // over the limit
		{"linux/amd64/4cpu", 600, Slow},      // a night like 1 December 2026
		{"darwin/arm64/16cpu", 900, Unknown}, // no usual time: judged as before
	} {
		got, ratio := r.Verdict(Result{Machine: c.machine, MedianMS: c.ms})
		if got != c.want {
			t.Errorf("%s at %v ms: %s (ratio %.2f), want %s", c.machine, c.ms, got, ratio, c.want)
		}
	}
	r.SlowRatio = 2
	if got, _ := r.Verdict(Result{Machine: "linux/amd64/4cpu", MedianMS: 390}); got != Normal {
		t.Errorf("with slow_ratio 2, 1.95 times usual is %s", got)
	}
}

func TestTheReferenceFile(t *testing.T) {
	dir := t.TempDir()
	missing, err := LoadReference(filepath.Join(dir, "none.json"))
	if err != nil || len(missing.Machines) != 0 || missing.Limit() != DefaultSlowRatio {
		t.Fatalf("a missing file is an empty reference: %+v %v", missing, err)
	}
	p := filepath.Join(dir, "speed.json")
	r := &Reference{Schema: Schema, SlowRatio: 1.5, Machines: map[string]Entry{"other/os/2cpu": {UsualMS: 50}}}
	r.Record(Result{Machine: "linux/amd64/4cpu", MedianMS: 210}, "a quiet night")
	if err := r.Save(p); err != nil {
		t.Fatal(err)
	}
	back, err := LoadReference(p)
	if err != nil {
		t.Fatal(err)
	}
	if back.Machines["linux/amd64/4cpu"].UsualMS != 210 || back.Machines["other/os/2cpu"].UsualMS != 50 || back.Limit() != 1.5 {
		t.Fatalf("round trip: %+v", back)
	}
	for name, body := range map[string]string{
		"schema":   `{"schema": 9, "machines": {}}`,
		"usual":    `{"schema": 1, "machines": {"x/y/1cpu": {"usual_ms": 0}}}`,
		"ratio":    `{"schema": 1, "slow_ratio": 0.5, "machines": {}}`,
		"not json": `{`,
	} {
		f := filepath.Join(dir, name+".json")
		if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadReference(f); err == nil {
			t.Errorf("%s: a bad reference file was accepted", name)
		}
	}
}
