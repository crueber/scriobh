#!/usr/bin/env bash
# Run one stage of the nightly workflow over a list of commits, one after the
# other, and fail at the end if any of them failed (a failure does not stop the
# rest: tonight's other branches still get their run).
#
#   scripts/nightly-run.sh STAGE "SHA:BRANCH SHA:BRANCH ..."
#
# STAGE is one of:
#   race   make test-race-core (the race detector on the concurrent packages)
#   plain  the whole plain `go test ./...` with the timing tests ON
#          (SCRIOBH_TIMING unset, TEST_PARALLEL=1, -count=1), internal/text first
#   bench  the performance gate (go run ./cmd/scriobh bench, 150k, 500k, 1M words)
#
# Each commit is fetched into its own directory under $NIGHTLY_WORK (default: a
# temporary one) and tested there with that commit's own Makefile and tests;
# only this driver, the Go toolchain and the job's tools come from the commit
# the workflow itself was started on (main, for the schedule). Reports go to
# $NIGHTLY_REPORTS (bench only).
#
# THE RUNNER'S SPEED. The timing tests and the bench hold absolute budgets, and the
# forge's runners share one label but not one speed (a job lands on whichever is free). Before and
# after each commit's stage this script runs scriobh-speedcheck (built from this
# checkout, never the commit's) against bench/runner-speed.json:
#   - slow before the stage: race and plain run with the timing tests off
#     (SCRIOBH_TIMING=off), so correctness is still checked;
#   - a failure with the runner slow before or after: plain runs the packages that
#     printed FAIL again with the timing tests off, race runs its target again that
#     way, and the bench counts a measured miss (it wrote its report); if that
#     passes, the commit's timing is NOT JUDGED tonight instead of failed;
#   - a timeout, a crash, a bench with no report, or a failure that remains with
#     the timing tests off is a failure, slow runner or not;
#   - a machine with no usual time in the reference file is judged as before.
# A night whose timing was not judged ends green, with a ::warning:: line per
# commit and a summary line saying so. It is not a pass of the budgets: a release
# needs a nightly that judged them. docs/OPERATIONS.md, "The runner's speed".
#
# Environment:
#   NIGHTLY_REMOTE   the repository to fetch from (default: this checkout's origin)
#   NIGHTLY_TOKEN    sent as an Authorization header when set
#   NIGHTLY_TIMEOUT  minutes allowed per commit (default 35 for race and plain, 25 for bench)
#   NIGHTLY_DRY_RUN  1: fetch and check out, print the commands, run nothing
#   NIGHTLY_SPEED_REFERENCE  the usual times (default: bench/runner-speed.json of this checkout)
#   NIGHTLY_SPEEDCHECK       a speed check program to use instead of building one (tests)
#   NIGHTLY_STAGE_CMD        a command to run instead of the stage (tests; it sees NIGHTLY_PHASE=run or
#                            rerun, NIGHTLY_TIMING=on or off and, for a plain rerun, NIGHTLY_RERUN_PKGS)
set -uo pipefail

stage="${1:-}"
list="${2:-}"
case "$stage" in
race | plain | bench) ;;
*) echo "usage: nightly-run.sh race|plain|bench \"SHA:BRANCH ...\"" >&2; exit 2 ;;
esac
if [ -z "$list" ]; then
  echo "nightly-run.sh: no branches to test; nothing to do"
  exit 0
fi

remote="${NIGHTLY_REMOTE:-$(git remote get-url origin)}"
git_remote=(git)
[ -z "${NIGHTLY_TOKEN:-}" ] || git_remote=(git -c "http.extraHeader=Authorization: token ${NIGHTLY_TOKEN}")
work="${NIGHTLY_WORK:-$(mktemp -d)}"
reports="${NIGHTLY_REPORTS:-$PWD/nightly-reports}"
dry="${NIGHTLY_DRY_RUN:-}"
case "$stage" in bench) default_timeout=25 ;; *) default_timeout=35 ;; esac
minutes="${NIGHTLY_TIMEOUT:-$default_timeout}"
mkdir -p "$reports"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
speed_ref="${NIGHTLY_SPEED_REFERENCE:-$root/bench/runner-speed.json}"

# GNU timeout is on the runner's Debian image; macOS has it as gtimeout or not at all.
if command -v timeout >/dev/null 2>&1; then
  with_timeout() { timeout --signal=TERM --kill-after=60s "${minutes}m" "$@"; }
elif command -v gtimeout >/dev/null 2>&1; then
  with_timeout() { gtimeout --signal=TERM --kill-after=60s "${minutes}m" "$@"; }
else
  with_timeout() { "$@"; }
fi

# The speed check, built once from this checkout (the commit under test may predate it).
speedcheck="${NIGHTLY_SPEEDCHECK:-}"
if [ -z "$speedcheck" ] && [ -z "$dry" ]; then
  mkdir -p "$work/.speedcheck"
  if (cd "$root" && go build -o "$work/.speedcheck/scriobh-speedcheck" ./cmd/scriobh-speedcheck); then
    speedcheck="$work/.speedcheck/scriobh-speedcheck"
  else
    echo "NOTICE: the speed check did not build; tonight's timing is judged as if the runner were as fast as usual"
  fi
fi

# speed WHEN: one reading; sets speed_verdict to normal, slow or unknown.
speed() {
  local line rc
  speed_verdict=unknown
  [ -n "$speedcheck" ] || return 0
  line="$("$speedcheck" --reference "$speed_ref" 2>&1)"
  rc=$?
  echo "speed $1: $line"
  case "$rc" in
  0) speed_verdict=normal ;;
  3) speed_verdict=slow ;;
  4) ;;
  *) echo "NOTICE: the speed check failed (exit $rc); the timing is judged as usual" ;;
  esac
}

# run_stage TAG TIMING, in the commit's directory. TIMING is on (the timing tests run) or off (SCRIOBH_TIMING=off).
run_stage() {
  local tag="$1" timing="$2"
  if [ -n "${NIGHTLY_STAGE_CMD:-}" ]; then
    NIGHTLY_PHASE=run NIGHTLY_TIMING="$timing" NIGHTLY_TAG="$tag" NIGHTLY_REPORTS="$reports" bash -c "$NIGHTLY_STAGE_CMD"
    return
  fi
  case "$stage" in
  race)
    # A commit that predates the target has nothing to run: say so and carry on.
    if ! grep -q '^test-race-core:' Makefile; then
      echo "NOTICE: this commit's Makefile has no test-race-core target; the race stage is skipped for it"
      return 0
    fi
    # Two packages at a time and two threads each: these tests do not need more, and a runner with four
    # vCPUs would otherwise run each package on four (GOMAXPROCS defaults to every CPU).
    (
      if [ "$timing" = off ]; then export SCRIOBH_TIMING=off; else unset SCRIOBH_TIMING; fi
      GOMAXPROCS=2 TEST_PARALLEL=2 with_timeout make test-race-core
    )
    ;;
  plain)
    # internal/text first, on a machine that has not been busy for this job: it
    # holds the tightest budget (a 2 MiB file of reference definitions in 1.5 s,
    # 0.85 s cool and 1.7 s warm). Then every other package. SCRIOBH_TIMING is
    # unset so the timing tests run (off on a slow runner: see the top of this file).
    (
      if [ "$timing" = off ]; then export SCRIOBH_TIMING=off; else unset SCRIOBH_TIMING; fi
      # One package at a time on two threads: the whole pass takes 11 minutes that way on a laptop with the
      # timing tests on and every budget held (internal/text 16 s), so nothing here needs a fourth core.
      export CI=true TEST_PARALLEL=1 GOMAXPROCS=2
      # Both passes run whatever the first one does: a miss in internal/text must
      # not hide the other packages. The exit status is the worse of the two.
      with_timeout bash -c '
        rc=0
        make editor-deps || exit 1
        go test -p 1 -timeout 30m -count=1 ./internal/text || rc=1
        pkgs="$(go list ./... | grep -v "/internal/text$")" || { echo "go list failed" >&2; exit 1; }
        test -n "$pkgs" || { echo "go list returned no packages" >&2; exit 1; }
        go test -p 1 -timeout 30m -count=1 $pkgs || rc=1
        exit $rc'
    )
    ;;
  bench)
    with_timeout go run ./cmd/scriobh bench --sizes 150k,500k,1m \
      --out "$reports/bench-report-$tag.json" --candidate "$reports/bench-baseline-candidate-$tag.json"
    ;;
  esac
}

# rerun_untimed TAG LOG, in the commit's directory: after a failure on a slow runner, what failed runs again with the
# timing tests off. Plain: the packages that printed FAIL (none found: a failure). Race: the whole target (about five
# minutes; its runs use -run filters that a package list would lose).
rerun_untimed() {
  local tag="$1" log="$2" pkgs
  case "$stage" in
  plain)
    pkgs="$(grep -E '^FAIL[[:space:]]+[^[:space:]]+' "$log" | awk '{print $2}' | sort -u | paste -sd ' ' -)"
    if [ -z "$pkgs" ]; then
      echo "the failure names no package; it stands"
      return 1
    fi
    echo "again with the timing tests off: $pkgs"
    if [ -n "${NIGHTLY_STAGE_CMD:-}" ]; then
      NIGHTLY_PHASE=rerun NIGHTLY_TIMING=off NIGHTLY_TAG="$tag" NIGHTLY_RERUN_PKGS="$pkgs" bash -c "$NIGHTLY_STAGE_CMD"
      return
    fi
    (
      export CI=true TEST_PARALLEL=1 GOMAXPROCS=2 SCRIOBH_TIMING=off
      # shellcheck disable=SC2086 # a list of package paths
      with_timeout go test -p 1 -timeout 30m -count=1 $pkgs
    )
    ;;
  race)
    echo "the race target again with the timing tests off"
    if [ -n "${NIGHTLY_STAGE_CMD:-}" ]; then
      NIGHTLY_PHASE=rerun NIGHTLY_TIMING=off NIGHTLY_TAG="$tag" bash -c "$NIGHTLY_STAGE_CMD"
      return
    fi
    run_stage "$tag" off
    ;;
  *) return 1 ;;
  esac
}

failed=()
not_judged=()
for item in $list; do
  sha="${item%%:*}"
  branch="${item#*:}"
  tag="$(printf '%s' "$branch" | tr -c 'A-Za-z0-9._-' '_')-${sha:0:7}"
  echo "::group::$stage: $branch ($sha)"
  dir="$work/$sha"
  if [ ! -d "$dir/.git" ]; then
    mkdir -p "$dir" && git init -q "$dir" &&
      git -C "$dir" remote add origin "$remote" &&
      "${git_remote[@]}" -C "$dir" fetch -q --depth 1 origin "$sha" &&
      git -C "$dir" checkout -q FETCH_HEAD || {
      echo "FAILED: could not fetch $sha of $branch"
      failed+=("$branch(fetch)")
      echo "::endgroup::"
      continue
    }
  fi
  started=$(date +%s)
  why=""
  if [ -n "$dry" ]; then
    echo "DRY RUN: would run stage $stage in $dir for $branch ($(git -C "$dir" log -1 --format=%h' '%s))"
    (cd "$dir" && grep -c '^test-race-core:' Makefile >/dev/null && echo "  Makefile has test-race-core" || echo "  Makefile has no test-race-core")
    rc=0
  else
    speed before
    before=$speed_verdict
    timing=on
    if [ "$before" = slow ] && [ "$stage" != bench ]; then
      timing=off
      echo "NOTICE: the runner is slower than usual; the timing tests are off for this stage"
    fi
    log="$work/$tag-$stage.log"
    rm -f "$reports/bench-report-$tag.json"
    (cd "$dir" && run_stage "$tag" "$timing") 2>&1 | tee "$log"
    rc=${PIPESTATUS[0]}
    speed after
    after=$speed_verdict
    if [ "$rc" -eq 0 ] && [ "$timing" = off ]; then
      why="the runner was slow before the stage, so the timing tests did not run; everything else passed"
    elif [ "$rc" -ne 0 ] && [ "$rc" -ne 124 ] && { [ "$before" = slow ] || [ "$after" = slow ]; }; then
      case "$stage" in
      bench)
        if [ -f "$reports/bench-report-$tag.json" ]; then
          rc=0
          why="the bench missed a budget while the runner was slower than usual"
        fi
        ;;
      race | plain)
        if [ "$timing" = on ]; then
          if (cd "$dir" && rerun_untimed "$tag" "$log"); then
            rc=0
            why="it failed with the timing tests on while the runner was slower than usual, and passes with them off"
          fi
        fi
        ;;
      esac
    fi
  fi
  echo "::endgroup::"
  echo "$stage $branch ($sha): exit $rc after $(( $(date +%s) - started )) s"
  if [ -n "$why" ]; then
    echo "::warning::nightly $stage, $branch: TIMING NOT JUDGED: $why"
    not_judged+=("$branch")
  fi
  if [ "$rc" -ne 0 ]; then
    [ "$rc" -eq 124 ] && echo "FAILED: $stage for $branch ran past ${minutes} minutes"
    failed+=("$branch")
  fi
  # Keep the disk: the next commit has its own directory and caches are shared.
  [ -n "$dry" ] || rm -rf "$dir"
done

if [ "${#not_judged[@]}" -gt 0 ]; then
  echo "nightly $stage: TIMING NOT JUDGED for: ${not_judged[*]} (the runner was slower than usual; the speed lines above say how much)"
fi
if [ "${#failed[@]}" -gt 0 ]; then
  echo "nightly $stage: FAILED for: ${failed[*]}"
  exit 1
fi
if [ "${#not_judged[@]}" -gt 0 ]; then
  echo "nightly $stage: no failures, but the timing was not judged for every branch"
  exit 0
fi
echo "nightly $stage: all passed"
