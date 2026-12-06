# Security

Please report vulnerabilities privately through GitHub's **Report a vulnerability** button on this repository
(Security tab), or by email to contact@gnomus.ai. Do not open a public issue for a security problem.

solar opens no port, starts no process and holds no credential; the library does no I/O. The parts most worth
attacking are the ones that read input. `cmd/sun/main.go` parses command-line flags, and rejects NaN, Inf,
out-of-range values, unknown zones and stray arguments (`TestErrors`, `TestEveryCommandRejectsBadInput` in
`cmd/sun/main_test.go`). `DayEvents` must return a coherent day, without panicking, for any instant, place and
zone (`FuzzDayEvents` and `TestDayEventsLongLocalDay` in `events_test.go`). `internal/accuracy/main.go` parses
cached API responses and rejects any whose size differs from `manifest.json` or whose header is malformed
(`internal/accuracy/accuracy_test.go`); it reaches the network only with `--fetch`.

Only the latest commit on `main` is supported. A fix lands with the test that reproduced the problem.

There are no release binaries, so there is no build provenance to verify: install from source with
`go install github.com/agentic-work/solar/cmd/sun@<version>`, which the Go checksum database verifies.
