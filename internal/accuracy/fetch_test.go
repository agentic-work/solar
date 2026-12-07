package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeTransport answers every request with serve; no test reaches the network.
type fakeTransport struct {
	serve func(*http.Request) (*http.Response, error)
}

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f.serve(r) }

func fakeFetcher(interval time.Duration, serve func(*http.Request) (*http.Response, error)) fetcher {
	return fetcher{client: &http.Client{Transport: fakeTransport{serve}}, interval: interval}
}

// body is a response body that counts Close calls and can fail on Read.
type body struct {
	r       io.Reader
	readErr error
	closed  *int
}

func (b *body) Read(p []byte) (int, error) {
	if b.readErr != nil {
		return 0, b.readErr
	}
	return b.r.Read(p)
}

func (b *body) Close() error {
	*b.closed++
	return nil
}

func response(status int, b io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: status, Body: b, Header: http.Header{}}
}

// replay serves each cached response from testdata at the URL it was fetched
// from, and 404 for any other URL, so a request the harness no longer makes
// the same way fails the fetch.
type replay struct {
	byURL    map[string][]byte
	urls     []string // requested, in order
	agents   []string
	closed   int
	afterReq func()
}

func newReplay(t *testing.T) *replay {
	t.Helper()
	rp := &replay{byURL: map[string][]byte{}}
	for _, e := range mustManifest(t) {
		b, err := readCached(testDir, e)
		if err != nil {
			t.Fatal(err)
		}
		rp.byURL[e.URL] = b
	}
	return rp
}

func (rp *replay) serve(r *http.Request) (*http.Response, error) {
	u := r.URL.String()
	rp.urls = append(rp.urls, u)
	rp.agents = append(rp.agents, r.Header.Get("User-Agent"))
	if rp.afterReq != nil {
		rp.afterReq()
	}
	b, ok := rp.byURL[u]
	if !ok {
		return response(http.StatusNotFound, &body{r: strings.NewReader("no such URL"), closed: &rp.closed}), nil
	}
	return response(http.StatusOK, &body{r: bytes.NewReader(b), closed: &rp.closed}), nil
}

// A fetch requests every job in order, with the harness's User-Agent, and
// writes each response byte for byte with a manifest entry that records its
// name, source, URL, size and fetch time.
func TestFetchAllWritesResponsesAndManifest(t *testing.T) {
	rp := newReplay(t)
	dir := filepath.Join(t.TempDir(), "cache")
	var log strings.Builder
	if err := fetchAll(context.Background(), fakeFetcher(time.Nanosecond, rp.serve), dir, &log); err != nil {
		t.Fatal(err)
	}
	js := jobs()
	if len(rp.urls) != len(js) {
		t.Fatalf("%d requests, want %d", len(rp.urls), len(js))
	}
	for i, j := range js {
		if rp.urls[i] != j.url {
			t.Errorf("request %d: %s, want %s", i, rp.urls[i], j.url)
		}
		if want := "solar-accuracy/1.0 (github.com/agentic-work/solar)"; rp.agents[i] != want {
			t.Errorf("request %d: User-Agent %q, want %q", i, rp.agents[i], want)
		}
	}
	if rp.closed != len(js) {
		t.Errorf("%d response bodies closed, want %d", rp.closed, len(js))
	}
	if want := fmt.Sprintf("fetch %2d %s\n", 1, js[0].file); !strings.HasPrefix(log.String(), want) {
		t.Errorf("log starts %q, want %q", log.String()[:min(len(log.String()), 60)], want)
	}
	if n := strings.Count(log.String(), "\n"); n != len(js) {
		t.Errorf("log has %d lines, want %d", n, len(js))
	}
	got, err := loadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := mustManifest(t)
	if len(got) != len(want) {
		t.Fatalf("manifest has %d entries, want %d", len(got), len(want))
	}
	for i, e := range got {
		w := want[i]
		if e.File != w.File || e.Source != w.Source || e.URL != w.URL || e.Bytes != w.Bytes {
			t.Errorf("entry %d = %+v, want %+v (apart from the fetch time)", i, e, w)
		}
		if _, err := time.Parse(time.RFC3339, e.FetchedUTC); err != nil {
			t.Errorf("entry %d: fetch time: %v", i, err)
		}
		b, err := readCached(dir, e)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(b, rp.byURL[e.URL]) {
			t.Errorf("%s: written bytes differ from the response", e.File)
		}
	}
}

// The manifest a fetch writes has the format of the one in testdata.
func TestWriteManifestMatchesCachedFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := writeManifest(path, mustManifest(t)); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(testDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("rewritten manifest differs from testdata/manifest.json")
	}
}

// Cancelling (Ctrl-C) stops a fetch before its next request and leaves no
// manifest that would describe a partial cache.
func TestFetchAllStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rp := newReplay(t)
	rp.afterReq = cancel
	dir := t.TempDir()
	err := fetchAll(ctx, fakeFetcher(time.Hour, rp.serve), dir, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(rp.urls) != 1 {
		t.Errorf("%d requests after cancelling, want 1", len(rp.urls))
	}
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("manifest.json after a cancelled fetch: %v", err)
	}
}

var (
	errTransport = errors.New("connection refused")
	errRead      = errors.New("connection reset")
)

// A failed request stops the fetch with an error naming the file it was for.
func TestFetchAllReportsRequestFailures(t *testing.T) {
	long := strings.Repeat("x", 300) + "TAIL"
	first := jobs()[0].file
	cases := []struct {
		name    string
		serve   func(*http.Request) (*http.Response, error)
		wantErr error
		wantMsg string
	}{
		{"transport", func(*http.Request) (*http.Response, error) { return nil, errTransport }, errTransport, ""},
		{"body", func(*http.Request) (*http.Response, error) {
			return response(http.StatusOK, &body{readErr: errRead, closed: new(int)}), nil
		}, errRead, ""},
		{"status", func(*http.Request) (*http.Response, error) {
			return response(http.StatusBadGateway, &body{r: strings.NewReader(long), closed: new(int)}), nil
		}, nil, first + ": HTTP 502: " + strings.Repeat("x", 300)},
	}
	for _, c := range cases {
		err := fetchAll(context.Background(), fakeFetcher(time.Nanosecond, c.serve), t.TempDir(), io.Discard)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.HasPrefix(err.Error(), first+": ") {
			t.Errorf("%s: %q does not name %s", c.name, err, first)
		}
		if c.wantErr != nil && !errors.Is(err, c.wantErr) {
			t.Errorf("%s: err = %v, want it to wrap %v", c.name, err, c.wantErr)
		}
		if c.wantMsg != "" && err.Error() != c.wantMsg {
			t.Errorf("%s: err = %q, want %q (the body cut at 300 bytes)", c.name, err, c.wantMsg)
		}
	}
}

// A cache directory, response file or manifest that cannot be written fails
// the fetch.
func TestFetchAllReportsWriteFailures(t *testing.T) {
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	blocked := func(name string) string { // a cache dir where name is a directory
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	for name, dir := range map[string]string{
		"cache dir is a file":    notADir,
		"response path is a dir": blocked(jobs()[len(jobs())-1].file),
		"manifest path is a dir": blocked("manifest.json"),
	} {
		rp := newReplay(t)
		if err := fetchAll(context.Background(), fakeFetcher(time.Nanosecond, rp.serve), dir, io.Discard); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestFetchOneRejectsBadURL(t *testing.T) {
	called := false
	f := fakeFetcher(time.Nanosecond, func(*http.Request) (*http.Response, error) {
		called = true
		return nil, errTransport
	})
	if _, err := fetchOne(context.Background(), f.client, "https://example.org/\x7f"); err == nil {
		t.Error("a URL with a control character was accepted")
	}
	if called {
		t.Error("a request was sent for an invalid URL")
	}
}

// The live fetcher keeps to the spacing the services ask for and gives up on
// a request that hangs.
func TestLiveFetcherIsPolite(t *testing.T) {
	if liveFetcher.interval < 3*time.Second {
		t.Errorf("interval %v, want at least 3s", liveFetcher.interval)
	}
	if liveFetcher.client.Timeout != 90*time.Second {
		t.Errorf("timeout %v, want 90s", liveFetcher.client.Timeout)
	}
}

func TestRun(t *testing.T) {
	var want strings.Builder
	if err := report(&want, testDir); err != nil {
		t.Fatal(err)
	}
	refetched := filepath.Join(t.TempDir(), "cache")
	empty := t.TempDir()
	failing := fakeFetcher(time.Nanosecond, func(*http.Request) (*http.Response, error) { return nil, errTransport })
	cases := []struct {
		name               string
		args               []string
		f                  fetcher
		want               int
		wantOut, wantErrIn string
	}{
		{"report", []string{"--testdata", testDir}, failing, 0, want.String(), ""},
		{"help", []string{"-h"}, failing, 0, "", "-testdata"},
		{"bad flag", []string{"--bogus"}, failing, 2, "", "flag provided but not defined: -bogus"},
		{"no cache", []string{"--testdata", empty}, failing, 1, "", "no cache in " + empty},
		// The cache is intact, so a run that went on to report would succeed.
		{"fetch fails", []string{"--fetch", "--testdata", copyCache(t)}, failing, 1, "", "fetch: "},
		{"fetch then report", []string{"--fetch", "--testdata", refetched},
			fakeFetcher(time.Nanosecond, newReplay(t).serve), 0, want.String(), "fetch 44 "},
	}
	for _, c := range cases {
		var out, errb strings.Builder
		if got := run(c.args, &out, &errb, c.f); got != c.want {
			t.Errorf("%s: status %d, want %d (stderr %q)", c.name, got, c.want, errb.String())
		}
		if got := withoutFetchTimes(out.String()); got != withoutFetchTimes(c.wantOut) {
			t.Errorf("%s: stdout = %q, want %q", c.name, got[:min(len(got), 200)], c.wantOut[:min(len(c.wantOut), 200)])
		}
		if !strings.Contains(errb.String(), c.wantErrIn) {
			t.Errorf("%s: stderr %q lacks %q", c.name, errb.String(), c.wantErrIn)
		}
	}
}

// copyCache copies testdata to a temporary directory.
func copyCache(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(testDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(testDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// withoutFetchTimes drops the report line that states when the cache was
// fetched, the one line a re-fetch changes.
func withoutFetchTimes(report string) string {
	lines := strings.Split(report, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "Reference cache: ") {
			lines[i] = "Reference cache: (fetch times)"
		}
	}
	return strings.Join(lines, "\n")
}

// main runs os.Args through run, against the live fetcher, and exits with its
// status. Neither case here fetches.
func TestMainExitsWithStatusOfRun(t *testing.T) {
	for _, c := range []struct {
		args   []string
		want   int
		prefix string
	}{
		{[]string{"accuracy", "--testdata", testDir}, 0, "## Solar accuracy report\n"},
		{[]string{"accuracy", "--testdata", t.TempDir()}, 1, ""},
	} {
		stdout, stderr := redirect(t, &os.Stdout), redirect(t, &os.Stderr)
		oldArgs, oldExit := os.Args, exit
		got := -1
		os.Args, exit = c.args, func(code int) { got = code }
		main()
		os.Args, exit = oldArgs, oldExit
		out, _ := stdout(), stderr()
		if got != c.want {
			t.Errorf("%v: exit status %d, want %d", c.args, got, c.want)
		}
		if !strings.HasPrefix(out, c.prefix) {
			t.Errorf("%v: stdout starts %q, want %q", c.args, out[:min(len(out), 40)], c.prefix)
		}
	}
}

// redirect points *f at a temporary file until the returned function is
// called, which restores *f and returns what was written.
func redirect(t *testing.T, f **os.File) func() string {
	t.Helper()
	tmp, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	old := *f
	*f = tmp
	return func() string {
		*f = old
		b, err := os.ReadFile(tmp.Name())
		if err != nil {
			t.Fatal(err)
		}
		if err := tmp.Close(); err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}

// counted is a body of n zero bytes that records how many were read.
type counted struct {
	n, read int64
}

func (c *counted) Read(p []byte) (int, error) {
	if c.read >= c.n {
		return 0, io.EOF
	}
	k := min(int64(len(p)), c.n-c.read)
	clear(p[:k])
	c.read += k
	return int(k), nil
}

func (c *counted) Close() error { return nil }

// A response is read up to a fixed size and no further: a server, proxy or
// redirect target that streams a huge body cannot fill memory and then the
// cache directory. The largest real response is under 30 kB.
func TestFetchOneRefusesAnOversizedBody(t *testing.T) {
	serve := func(b *counted) *http.Client {
		return fakeFetcher(time.Nanosecond, func(*http.Request) (*http.Response, error) {
			return response(http.StatusOK, b), nil
		}).client
	}
	huge := &counted{n: 3 * maxResponseBytes}
	got, err := fetchOne(context.Background(), serve(huge), "https://example.org/")
	if err == nil || !strings.Contains(err.Error(), "larger than 4194304 bytes") {
		t.Errorf("a %d byte body: %d bytes returned, err = %v; want it refused", huge.n, len(got), err)
	}
	if huge.read != maxResponseBytes+1 {
		t.Errorf("read %d bytes of the oversized body, want to stop at %d", huge.read, maxResponseBytes+1)
	}
	// A failing status with an endless body is cut off the same way.
	huge = &counted{n: 3 * maxResponseBytes}
	client := fakeFetcher(time.Nanosecond, func(*http.Request) (*http.Response, error) {
		return response(http.StatusBadGateway, huge), nil
	}).client
	if _, err := fetchOne(context.Background(), client, "https://example.org/"); err == nil ||
		huge.read > maxResponseBytes+1 {
		t.Errorf("a 502 with a %d byte body: err = %v after reading %d bytes", huge.n, err, huge.read)
	}
	// The limit itself is allowed.
	exact := &counted{n: maxResponseBytes}
	if got, err := fetchOne(context.Background(), serve(exact), "https://example.org/"); err != nil ||
		len(got) != maxResponseBytes {
		t.Errorf("a body of exactly the limit: %d bytes, err = %v", len(got), err)
	}
	// Every cached response is far below it.
	man, err := loadManifest("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range man {
		if e.Bytes > maxResponseBytes/100 {
			t.Errorf("%s is %d bytes: the limit of %d leaves little room", e.File, e.Bytes, maxResponseBytes)
		}
	}
}
