# Contributing

Thanks for helping. The full standard is [docs/ENGINEERING.md](docs/ENGINEERING.md); this page is the short version.

## Set up

Install Go 1.27.4 (https://go.dev/dl/), the version CI pins. The module has no dependencies, so there is
nothing else to fetch:

```sh
go version   # go version go1.27.4 ...
```

The CI gate scripts in `scripts/ci/` need Node 24.

## Make a change

1. Write the failing test first, run it, and check it fails for the reason you expect.
2. Make it pass with the smallest change, then tidy with the tests green.
3. Fixing a bug? The test that reproduces it is part of the fix.
4. Run the checks for every area you touched:

```sh
bash scripts/check-coverage.sh                             # Go: tests with per-package coverage floors
bash scripts/check-mutation.sh                             # Go: mutation testing, fails below a score of 85%
test -z "$(gofmt -l .)" && go vet ./...                    # Go: format and vet
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...     # Go: static analysis
node --test --test-timeout=30000 "scripts/ci/*.test.mjs"   # the CI gate scripts
node --test --test-timeout=30000 "scripts/*.test.mjs"      # the mutation gate script
node scripts/ci/check-agent-content.mjs                    # policy: facts only for AI readers, no hidden text
node scripts/ci/check-line-length.mjs                      # 120 columns where a formatter does not wrap
```

Every package is held to 100% statement coverage (`scripts/check-coverage.sh`). Go has no exclusion pragma: a
statement no test can reach is dead, so it is deleted, with the proof in the change. A new test must be seen
failing against a deliberately broken implementation; the mutation gate (`scripts/check-mutation.sh`) checks the
same thing at scale.
A change to the accuracy harness reruns `go run ./internal/accuracy` and pastes its tables into
`docs/ACCURACY.md`.

## Rules that are easy to miss

- Never call a real AI model or agent CLI from a test. Use fakes.
- No sleeps in tests, no dependence on test order, fixed seeds for anything random.
- Comments explain why, not what.
- Copyright lines read exactly `Copyright (c) 2026 AgenticWork LLC`; a manifest's author field reads
  `AgenticWork LLC`. Commits carry no co-author trailers.

## Open a pull request

Fill in the template: Intent, AI assistance, Risk and Test evidence are checked by CI, and a bug fix names its
regression test. Keep pull requests small; one behaviour per change reviews best. The **6 release gate** check
must be green before merge.

Security problems go through [SECURITY.md](SECURITY.md), not a public issue.
