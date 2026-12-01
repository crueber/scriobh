// Command scriobh-speedcheck measures how fast this machine is right now and compares it with this class of
// machine's usual time (bench/runner-speed.json). The nightly driver, scripts/nightly-run.sh, runs it before and after
// each stage; see internal/speedcheck and docs/OPERATIONS.md, "The runner's speed".
//
//	scriobh-speedcheck [--reference bench/runner-speed.json] [--rounds 9] [--procs 2]
//	scriobh-speedcheck --record [--note "why"] [--reference ...]
//
// It prints one line, `speedcheck machine=... median_ms=... usual_ms=... ratio=... limit=... verdict=...`, and exits
// 0 when the machine is about as fast as usual, 3 when it is slower than usual by more than the limit, 4 when the
// reference has no usual time for this class of machine, 1 on an error and 2 on a bad argument. With --record it
// measures three times and writes the median as this class of machine's usual time, leaving the other machines.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"

	"github.com/crueber/scriobh/internal/speedcheck"
)

// Exit codes.
const (
	exitNormal  = 0
	exitError   = 1
	exitUsage   = 2
	exitSlow    = 3
	exitUnknown = 4
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("scriobh-speedcheck", flag.ContinueOnError)
	fl.SetOutput(stderr)
	ref := fl.String("reference", "bench/runner-speed.json", "the file of usual times per class of machine")
	rounds := fl.Int("rounds", 9, "rounds to measure (the median is the result)")
	procs := fl.Int("procs", 2, "GOMAXPROCS while measuring (the nightly tests run at 2)")
	record := fl.Bool("record", false, "write this machine's usual time into the reference file")
	note := fl.String("note", "", "with --record: why this time is the usual one")
	if err := fl.Parse(args); err != nil || fl.NArg() > 0 || *rounds < 3 || *procs < 1 {
		fmt.Fprintln(stderr, "usage: scriobh-speedcheck [--reference FILE] [--rounds N>=3] [--procs N] [--record [--note TEXT]]")
		return exitUsage
	}
	runtime.GOMAXPROCS(*procs)
	r, err := speedcheck.LoadReference(*ref)
	if err != nil {
		fmt.Fprintln(stderr, "scriobh-speedcheck:", err)
		return exitError
	}
	if *record {
		var all []speedcheck.Result
		for i := 0; i < 3; i++ {
			all = append(all, speedcheck.Measure(*rounds))
		}
		sort.Slice(all, func(i, j int) bool { return all[i].MedianMS < all[j].MedianMS })
		res := all[1]
		r.Record(res, *note)
		if err := r.Save(*ref); err != nil {
			fmt.Fprintln(stderr, "scriobh-speedcheck:", err)
			return exitError
		}
		fmt.Fprintf(stdout, "speedcheck machine=%s usual_ms=%.1f recorded in %s (three measurements: %.1f, %.1f, %.1f ms)\n",
			res.Machine, res.MedianMS, *ref, all[0].MedianMS, all[1].MedianMS, all[2].MedianMS)
		return exitNormal
	}
	res := speedcheck.Measure(*rounds)
	verdict, ratio := r.Verdict(res)
	usual := "none"
	if e, ok := r.Machines[res.Machine]; ok {
		usual = fmt.Sprintf("%.1f", e.UsualMS)
	}
	fmt.Fprintf(stdout, "speedcheck machine=%s median_ms=%.1f best_ms=%.1f usual_ms=%s ratio=%.2f limit=%.2f verdict=%s\n",
		res.Machine, res.MedianMS, res.BestMS, usual, ratio, r.Limit(), verdict)
	switch verdict {
	case speedcheck.Slow:
		return exitSlow
	case speedcheck.Unknown:
		return exitUnknown
	}
	return exitNormal
}
