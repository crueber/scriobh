package repocheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// scripts/nightly-run.sh measures the runner's speed before and after each stage (scriobh-speedcheck) and does not
// fail a night whose only misses are timing misses on a runner slower than usual: the runner's speed varies two to
// four times between nights, and the budgets are absolute. This runs the driver against a scratch repository with the
// speed check and the stage replaced by stand-ins (NIGHTLY_SPEEDCHECK, NIGHTLY_STAGE_CMD) and checks the verdict for
// each shape of night: what it runs, whether it fails, and whether it says the timing was not judged.
func TestTheNightlyDriverJudgesTimingOnlyOnARunnerAsFastAsUsual(t *testing.T) {
	for _, tool := range []string{"git", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	root := repoRoot(t)
	script := filepath.Join(root, "scripts", "nightly-run.sh")

	// A remote with one commit on main.
	remote := t.TempDir()
	gitIn := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = remote
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	gitIn("init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(remote, "Makefile"), []byte("test-race-core:\n\ttrue\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn("add", "Makefile")
	gitIn("commit", "-q", "-m", "one")
	sha := gitIn("rev-parse", "HEAD")

	// The stand-ins. The speed check answers from a list, one line per reading. The stage logs each call and does what
	// the case's environment says.
	bin := t.TempDir()
	speedcheck := filepath.Join(bin, "speedcheck")
	writeExec(t, speedcheck, `#!/usr/bin/env bash
v="$(head -n 1 "$FAKE_SPEEDS")"; tail -n +2 "$FAKE_SPEEDS" > "$FAKE_SPEEDS.next"; mv "$FAKE_SPEEDS.next" "$FAKE_SPEEDS"
echo "speedcheck machine=test verdict=${v:-unknown}"
case "$v" in normal) exit 0 ;; slow) exit 3 ;; *) exit 4 ;; esac
`)
	stage := filepath.Join(bin, "stage")
	writeExec(t, stage, `#!/usr/bin/env bash
echo "$NIGHTLY_PHASE:$NIGHTLY_TIMING:${NIGHTLY_RERUN_PKGS:-}" >> "$FAKE_CALLS"
if [ "$NIGHTLY_PHASE" = run ]; then
  [ -z "${FAKE_FAILPKG:-}" ] || printf 'FAIL\t%s\t1.0s\n' "$FAKE_FAILPKG"
  [ -z "${FAKE_REPORT:-}" ] || echo '{}' > "$NIGHTLY_REPORTS/bench-report-$NIGHTLY_TAG.json"
  exit "${FAKE_RUN_RC:-0}"
fi
exit "${FAKE_RERUN_RC:-0}"
`)

	type night struct {
		name    string
		stage   string
		speeds  string // before, after
		env     []string
		code    int
		calls   string // the stage's calls, phase:timing:packages, one per line
		judged  bool   // false: the output says TIMING NOT JUDGED
		failure bool   // the output says FAILED
	}
	pkg := "git.example/x/internal/text"
	for _, n := range []night{
		{name: "a pass on a normal runner", stage: "plain", speeds: "normal normal", code: 0, calls: "run:on:", judged: true},
		{name: "a miss on a normal runner fails", stage: "plain", speeds: "normal normal",
			env: []string{"FAKE_RUN_RC=1", "FAKE_FAILPKG=" + pkg}, code: 1, calls: "run:on:", judged: true, failure: true},
		{name: "a miss once the runner slowed, passing untimed, is not judged", stage: "plain", speeds: "normal slow",
			env: []string{"FAKE_RUN_RC=1", "FAKE_FAILPKG=" + pkg}, code: 0, calls: "run:on:\nrerun:off:" + pkg},
		{name: "a failure that remains untimed fails", stage: "plain", speeds: "normal slow",
			env: []string{"FAKE_RUN_RC=1", "FAKE_FAILPKG=" + pkg, "FAKE_RERUN_RC=1"}, code: 1, calls: "run:on:\nrerun:off:" + pkg, judged: true, failure: true},
		{name: "a failure naming no package fails", stage: "plain", speeds: "slow slow",
			env: []string{"FAKE_RUN_RC=1"}, code: 1, calls: "run:off:", judged: true, failure: true},
		{name: "slow before: the timing tests are off and a pass is not judged", stage: "plain", speeds: "slow normal", code: 0, calls: "run:off:"},
		{name: "slow before and a failure untimed fails", stage: "plain", speeds: "slow slow",
			env: []string{"FAKE_RUN_RC=1", "FAKE_FAILPKG=" + pkg}, code: 1, calls: "run:off:", judged: true, failure: true},
		{name: "a timeout on a slow runner still fails", stage: "plain", speeds: "normal slow",
			env: []string{"FAKE_RUN_RC=124", "FAKE_FAILPKG=" + pkg}, code: 1, calls: "run:on:", judged: true, failure: true},
		{name: "an unknown machine is judged as before", stage: "plain", speeds: "unknown unknown",
			env: []string{"FAKE_RUN_RC=1", "FAKE_FAILPKG=" + pkg}, code: 1, calls: "run:on:", judged: true, failure: true},
		{name: "a race miss on a slow runner, passing untimed, is not judged", stage: "race", speeds: "normal slow",
			env: []string{"FAKE_RUN_RC=1"}, code: 0, calls: "run:on:\nrerun:off:"},
		{name: "the bench on a slow runner keeps its timing on, and a pass is a pass", stage: "bench", speeds: "slow slow",
			env: []string{"FAKE_REPORT=1"}, code: 0, calls: "run:on:", judged: true},
		{name: "a bench miss on a slow runner is not judged", stage: "bench", speeds: "normal slow",
			env: []string{"FAKE_RUN_RC=1", "FAKE_REPORT=1"}, code: 0, calls: "run:on:"},
		{name: "a bench that wrote no report fails, slow runner or not", stage: "bench", speeds: "slow slow",
			env: []string{"FAKE_RUN_RC=1"}, code: 1, calls: "run:on:", judged: true, failure: true},
		{name: "a bench miss on a normal runner fails", stage: "bench", speeds: "normal normal",
			env: []string{"FAKE_RUN_RC=1", "FAKE_REPORT=1"}, code: 1, calls: "run:on:", judged: true, failure: true},
	} {
		t.Run(n.name, func(t *testing.T) {
			dir := t.TempDir()
			speeds := filepath.Join(dir, "speeds")
			calls := filepath.Join(dir, "calls")
			if err := os.WriteFile(speeds, []byte(strings.ReplaceAll(n.speeds, " ", "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", script, n.stage, sha+":main")
			cmd.Dir = root
			cmd.Env = append(os.Environ(),
				"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
				"NIGHTLY_REMOTE=file://"+remote, "NIGHTLY_WORK="+filepath.Join(dir, "work"), "NIGHTLY_REPORTS="+filepath.Join(dir, "reports"),
				"NIGHTLY_SPEEDCHECK="+speedcheck, "NIGHTLY_STAGE_CMD=bash "+stage,
				"FAKE_SPEEDS="+speeds, "FAKE_CALLS="+calls)
			cmd.Env = append(cmd.Env, n.env...)
			out, err := cmd.CombinedOutput()
			code := 0
			if ee, ok := err.(*exec.ExitError); ok {
				code = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(calls)
			text := string(out)
			if code != n.code {
				t.Errorf("exit %d, want %d", code, n.code)
			}
			if strings.TrimSpace(string(got)) != n.calls {
				t.Errorf("the stage was called as\n%s\nwant\n%s", got, n.calls)
			}
			if notJudged := strings.Contains(text, "TIMING NOT JUDGED"); notJudged == n.judged {
				t.Errorf("TIMING NOT JUDGED said: %v, want %v", notJudged, !n.judged)
			}
			if !n.judged && !strings.Contains(text, "::warning::") {
				t.Errorf("a night whose timing was not judged has no ::warning:: line")
			}
			if failed := strings.Contains(text, "FAILED for: main"); failed != n.failure {
				t.Errorf("FAILED said: %v, want %v", failed, n.failure)
			}
			if strings.Count(text, "speed before:") != 1 || strings.Count(text, "speed after:") != 1 {
				t.Errorf("the speed was not read once before and once after the stage")
			}
			if t.Failed() {
				t.Logf("output:\n%s", text)
			}
		})
	}
}

func writeExec(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
}
