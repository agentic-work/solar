#!/usr/bin/env bash
# Runs every test once with statement coverage and fails if a package falls below its floor. The floors are the
# coverage measured when they were set, which is now every statement; never lower one to make a change pass. Extra
# arguments go to go test (CI passes -race where the runner supports it).
set -euo pipefail

floors='github.com/agentic-work/solar 100.0
github.com/agentic-work/solar/cmd/sun 100.0
github.com/agentic-work/solar/internal/accuracy 100.0'

mkdir -p coverage
go test "$@" -count=1 -covermode=atomic -coverprofile=coverage/cover.out ./... | tee coverage/test.txt

# go test prints "ok  <package>  <time>  coverage: <n>% of statements" for each package with tests.
FLOORS="$floors" awk '
  BEGIN {
    n = split(ENVIRON["FLOORS"], rows, "\n")
    for (i = 1; i <= n; i++) { split(rows[i], f, " "); floor[f[1]] = f[2] }
  }
  $1 == "ok" && match($0, /coverage: [0-9.]+%/) {
    got[$2] = substr($0, RSTART + 10, RLENGTH - 11)
  }
  END {
    failed = 0
    for (pkg in floor) {
      if (!(pkg in got)) { printf "%s: no coverage reported (floor %s%%)\n", pkg, floor[pkg]; failed = 1; continue }
      verdict = (got[pkg] + 0 >= floor[pkg] + 0) ? "ok" : "BELOW FLOOR"
      if (verdict != "ok") failed = 1
      printf "%-48s %6s%%  floor %5s%%  %s\n", pkg, got[pkg], floor[pkg], verdict
    }
    exit failed
  }
' coverage/test.txt
