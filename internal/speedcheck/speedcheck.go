// Package speedcheck measures how fast the machine is right now, so that the nightly run can tell a slow runner from
// slow code.
//
// The timing tests and the bench hold absolute budgets, and the forge's runners share one label but differ in speed by
// two times and more (docs/OPERATIONS.md, "The runner's speed"). Before and after each nightly stage, the driver
// (scripts/nightly-run.sh) runs a fixed workload and compares its time with this class of machine's usual time, kept
// in bench/runner-speed.json. On a runner much slower than usual a missed budget says nothing about the code, so the
// driver reports the night's timing as not judged instead of failed; correctness is still checked.
//
// The workload uses the standard library only and none of Scríobh's code: a change to Scríobh must never change what
// "usual" means. It is the kind of work the budgets measure (scanning text, hashing, maps, sorting, regular
// expressions, many small allocations) on two threads, the GOMAXPROCS the nightly tests run at. It does not measure
// the disk.
package speedcheck

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Schema is the version of the reference file's layout.
const Schema = 1

// DefaultSlowRatio is how much slower than usual the machine may be before its timing is not judged, when the
// reference file does not say.
const DefaultSlowRatio = 1.35

// Machine names this class of machine the way the bench does (internal/bench.MachineID): os/arch/cpu count.
func Machine() string {
	return fmt.Sprintf("%s/%s/%dcpu", runtime.GOOS, runtime.GOARCH, runtime.NumCPU())
}

// Result is one measurement: the median and the fastest of the rounds, in milliseconds.
type Result struct {
	Machine  string    `json:"machine"`
	MedianMS float64   `json:"median_ms"`
	BestMS   float64   `json:"best_ms"`
	Rounds   []float64 `json:"rounds_ms"`
	Sum      uint64    `json:"sum"` // the workload's checksum: the same on every machine and every run
}

// Measure runs the workload once to warm up, then rounds times, and returns the median and the fastest round.
func Measure(rounds int) Result {
	if rounds < 1 {
		rounds = 1
	}
	in := corpus()
	sum := work(in) // warm-up: page faults, the regexp's first compile of its machine, the heap's first growth
	times := make([]float64, rounds)
	for i := range times {
		start := time.Now()
		if s := work(in); s != sum {
			panic("speedcheck: the workload is not deterministic")
		}
		times[i] = float64(time.Since(start).Microseconds()) / 1000
	}
	sorted := append([]float64(nil), times...)
	sort.Float64s(sorted)
	return Result{Machine: Machine(), MedianMS: sorted[len(sorted)/2], BestMS: sorted[0], Rounds: times, Sum: sum}
}

// The words the text is made of, with the punctuation and Markdown a manuscript has.
var vocabulary = []string{
	"the", "tide", "was", "going", "out", "beneath", "her,", "and", "she", "did", "not", "look", "at", "it.",
	"Wenna", "kept", "*the*", "book", "for", "thirty-one", "years;", "nobody", "asked", "**her**", "to.", "Six",
	"feet", "two,", "falling.", "“Ask", "Isak,”", "said", "[the", "note](#a).", "gauge", "quay", "estuary",
	"January", "brass", "numbers", "screwed", "to", "a", "post", "of", "black", "oak", "—", "slack", "water",
}

// corpus is about 6 MB of deterministic text in paragraphs (a xorshift generator with a fixed seed).
func corpus() []byte {
	var b bytes.Buffer
	x := uint64(20261201)
	next := func() uint64 { x ^= x << 13; x ^= x >> 7; x ^= x << 17; return x }
	for b.Len() < 6_000_000 {
		n := 40 + int(next()%80)
		for i := 0; i < n; i++ {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(vocabulary[next()%uint64(len(vocabulary))])
		}
		b.WriteString("\n\n")
	}
	return b.Bytes()
}

var inline = regexp.MustCompile(`\*\*[^*]+\*\*|\*[^*]+\*|\[[^\]]+\]\([^)]+\)|\x{201c}[^\x{201d}]*\x{201d}`)

// work is one round: two halves on two goroutines, each scanning, counting, sorting, matching and hashing its half,
// with the small allocations that make the garbage collector work. It returns a checksum so none of it can be
// optimised away.
func work(in []byte) uint64 {
	mid := bytes.IndexByte(in[len(in)/2:], '\n') + len(in)/2
	parts := [][]byte{in[:mid], in[mid:]}
	sums := make([]uint64, len(parts))
	var wg sync.WaitGroup
	for i, p := range parts {
		wg.Add(1)
		go func(i int, p []byte) {
			defer wg.Done()
			sums[i] = half(p)
		}(i, p)
	}
	wg.Wait()
	return sums[0]*31 + sums[1]
}

func half(p []byte) uint64 {
	// Words and their counts.
	counts := map[string]int{}
	words := 0
	start := -1
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == ' ' || p[i] == '\n' {
			if start >= 0 {
				counts[string(p[start:i])]++
				words++
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	// The distinct words, sorted, then every word's position as text (many small strings).
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out bytes.Buffer
	for i := 0; i < words; i += 3 {
		out.WriteString(strconv.Itoa(i))
		out.WriteByte(',')
	}
	// Inline Markdown, the way a renderer finds it.
	marks := inline.FindAllIndex(p, -1)
	// Paragraphs, each copied and hashed.
	h := sha256.New()
	for _, para := range bytes.Split(p, []byte("\n\n")) {
		c := append([]byte(nil), para...)
		h.Write(c)
	}
	h.Write(out.Bytes())
	for _, k := range keys {
		h.Write([]byte(k))
	}
	d := h.Sum(nil)
	return binary.LittleEndian.Uint64(d) ^ uint64(words) ^ uint64(len(marks))<<32 ^ uint64(len(keys))<<48
}

// Entry is one class of machine's usual time.
type Entry struct {
	UsualMS  float64 `json:"usual_ms"`
	Recorded string  `json:"recorded,omitempty"`
	Note     string  `json:"note,omitempty"`
}

// Reference is bench/runner-speed.json: each class of machine's usual time, and how much slower than that a machine
// may be before its timing is not judged.
type Reference struct {
	Schema    int              `json:"schema"`
	SlowRatio float64          `json:"slow_ratio,omitempty"`
	Machines  map[string]Entry `json:"machines"`
}

// LoadReference reads a reference file. A file that does not exist is an empty reference, not an error: every
// machine is then unknown and judged as before.
func LoadReference(path string) (*Reference, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Reference{Schema: Schema, Machines: map[string]Entry{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var r Reference
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if r.Schema != Schema {
		return nil, fmt.Errorf("%s: schema %d, this program reads %d", path, r.Schema, Schema)
	}
	if r.Machines == nil {
		r.Machines = map[string]Entry{}
	}
	for k, e := range r.Machines {
		if !(e.UsualMS > 0) {
			return nil, fmt.Errorf("%s: %s has no usual_ms", path, k)
		}
	}
	if r.SlowRatio != 0 && !(r.SlowRatio > 1) {
		return nil, fmt.Errorf("%s: slow_ratio must be more than 1, not %v", path, r.SlowRatio)
	}
	return &r, nil
}

// Limit is the slow ratio in force.
func (r *Reference) Limit() float64 {
	if r.SlowRatio > 1 {
		return r.SlowRatio
	}
	return DefaultSlowRatio
}

// The verdicts.
const (
	Normal  = "normal"  // as fast as usual, or slower by less than the limit: the timing is judged
	Slow    = "slow"    // slower than usual by more than the limit: the timing is not judged
	Unknown = "unknown" // no usual time for this class of machine: the timing is judged, as before there was a check
)

// Verdict compares a measurement with this class of machine's usual time. It returns the verdict and the ratio (0 when
// the machine is unknown).
func (r *Reference) Verdict(res Result) (string, float64) {
	e, ok := r.Machines[res.Machine]
	if !ok {
		return Unknown, 0
	}
	ratio := res.MedianMS / e.UsualMS
	if ratio > r.Limit() {
		return Slow, ratio
	}
	return Normal, ratio
}

// Record sets this class of machine's usual time.
func (r *Reference) Record(res Result, note string) {
	if r.Machines == nil {
		r.Machines = map[string]Entry{}
	}
	r.Schema = Schema
	r.Machines[res.Machine] = Entry{UsualMS: res.MedianMS, Recorded: time.Now().UTC().Format(time.RFC3339), Note: note}
}

// Save writes the reference file.
func (r *Reference) Save(path string) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}
