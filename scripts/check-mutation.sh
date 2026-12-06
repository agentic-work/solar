#!/usr/bin/env bash
# Mutation testing: gremlins mutates the library, the CLI and the accuracy harness with every mutator it has (the
# optional ones are switched on) and runs each package's tests against each mutant. scripts/mutation-score.mjs then
# scores the run as detected / viable, counting timeouts as detected and not-covered mutants as undetected, and fails
# below the floor. examples/ has no tests, so it is not mutated. The report is reports/mutation/gremlins.json.
set -euo pipefail

floor=85

mkdir -p reports/mutation
go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.7.0 unleash \
  --invert-assignments --invert-bitwise --invert-bwassign --invert-logical --invert-loopctrl \
  --remove-self-assignments --exclude-files '^examples/' --output reports/mutation/gremlins.json . \
  > reports/mutation/gremlins.txt
tail -n 6 reports/mutation/gremlins.txt
node scripts/mutation-score.mjs --break "$floor" reports/mutation/gremlins.json
