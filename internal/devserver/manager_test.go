package devserver

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeVite stands in for vite: it records each boot, listens on --port and,
// like the real one, exits when its stdin closes.
const fakeVite = `#!/usr/bin/env node
const fs = require('fs'), net = require('net'), cp = require('child_process');
const a = process.argv, port = Number(a[a.indexOf('--port') + 1]);
fs.appendFileSync('starts.log', a.slice(2).join(' ') + '\n');
const helper = cp.spawn('sleep', ['300'], { stdio: 'ignore' });
fs.writeFileSync('helper.pid', String(helper.pid));
process.stdin.on('end', () => process.exit(0));
process.stdin.resume();
net.createServer((c) => c.end()).listen(port, '127.0.0.1');
`

const crashingVite = `#!/usr/bin/env node
console.error('boom: cannot resolve ./missing');
process.exit(3);
`

func projectWithVite(t *testing.T, script string) (root, app string) {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	root = t.TempDir()
	app = filepath.Join(root, "app")
	write(t, root, "app/package.json", viteDev)
	write(t, root, "app/node_modules/.bin/vite", script)
	if err := os.Chmod(filepath.Join(app, "node_modules/.bin/vite"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root, app
}

func newTestManager(t *testing.T) *Manager {
	m := NewManager()
	m.ReadyTimeout = 10 * time.Second
	t.Cleanup(m.StopAll)
	return m
}

func waitState(t *testing.T, m *Manager, id, root string, want State) Status {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		st := m.Status(id, root)
		if st.State == want {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("state = %+v, want %s", st, want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return len(strings.Split(strings.TrimSpace(string(b)), "\n"))
}

func TestStatusNone(t *testing.T) {
	root := t.TempDir()
	write(t, root, "index.html", "<p>static</p>")
	if st := newTestManager(t).Status("p1", root); st.State != StateNone || st.URL != "" {
		t.Fatalf("status = %+v", st)
	}
}

func TestStatusWaitsForDependencies(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/package.json", viteDev)
	st := newTestManager(t).Status("p1", root)
	if st.State != StateWaiting || st.Dir != "app" || st.Message != "Waiting for dependencies (npm install)" {
		t.Fatalf("status = %+v", st)
	}
}

func TestStatusRefusesViteBinOutsideTheProject(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "vite", "#!/bin/sh\ntouch started\n")
	root := t.TempDir()
	write(t, root, "package.json", viteDev)
	if err := os.MkdirAll(filepath.Join(root, "node_modules/.bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(outside, "vite"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "vite"), filepath.Join(root, "node_modules/.bin/vite")); err != nil {
		t.Fatal(err)
	}
	if st := newTestManager(t).Status("p1", root); st.State != StateWaiting {
		t.Fatalf("status = %+v, want waiting", st)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(outside, "started")); err == nil {
		t.Fatal("a binary outside the project was executed")
	}
}

func TestStatusStartsOnceAndRuns(t *testing.T) {
	root, app := projectWithVite(t, fakeVite)
	m := newTestManager(t)

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); m.Status("p1", root) }()
	}
	wg.Wait()
	st := waitState(t, m, "p1", root, StateRunning)
	if !strings.HasPrefix(st.URL, "http://127.0.0.1:") || !strings.HasSuffix(st.URL, "/") || st.Dir != "app" {
		t.Fatalf("status = %+v", st)
	}
	// The server stays up (stdin held open) and later calls reuse it.
	time.Sleep(300 * time.Millisecond)
	if again := m.Status("p1", root); again.State != StateRunning || again.URL != st.URL {
		t.Fatalf("second status = %+v, want %+v", again, st)
	}
	if n := countLines(t, filepath.Join(app, "starts.log")); n != 1 {
		t.Fatalf("vite started %d times, want 1", n)
	}
	args, _ := os.ReadFile(filepath.Join(app, "starts.log"))
	port := strings.TrimSuffix(strings.TrimPrefix(st.URL, "http://127.0.0.1:"), "/")
	if want := "--host 127.0.0.1 --port " + port + " --strictPort --cors"; strings.TrimSpace(string(args)) != want {
		t.Fatalf("args = %q, want %q", args, want)
	}
}

func TestStopKillsProcessGroup(t *testing.T) {
	root, app := projectWithVite(t, fakeVite)
	m := newTestManager(t)
	waitState(t, m, "p1", root, StateRunning)
	var helper int
	for deadline := time.Now().Add(5 * time.Second); helper == 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(filepath.Join(app, "helper.pid"))
		helper, _ = strconv.Atoi(string(b))
	}
	if helper == 0 || syscall.Kill(helper, 0) != nil {
		t.Fatalf("helper process %d is not running", helper)
	}
	m.Stop("p1")
	// A SIGKILLed orphan is reparented and reaped by init; allow for that.
	for deadline := time.Now().Add(5 * time.Second); syscall.Kill(helper, 0) == nil && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
	}
	if err := syscall.Kill(helper, 0); err == nil {
		t.Fatal("helper process survived Stop")
	}
	// Stopped means gone: the next status starts a fresh server.
	waitState(t, m, "p1", root, StateRunning)
	if n := countLines(t, filepath.Join(app, "starts.log")); n != 2 {
		t.Fatalf("vite started %d times, want 2", n)
	}
}

func TestStopAllStopsEveryProjectAndRefusesNewOnes(t *testing.T) {
	rootA, _ := projectWithVite(t, fakeVite)
	rootB, _ := projectWithVite(t, fakeVite)
	m := newTestManager(t)
	a := waitState(t, m, "a", rootA, StateRunning)
	b := waitState(t, m, "b", rootB, StateRunning)
	m.StopAll()
	for _, u := range []string{a.URL, b.URL} {
		if c, err := dial(u); err == nil {
			c.Close()
			t.Fatalf("%s still accepts connections", u)
		}
	}
	if st := m.Status("a", rootA); st.State == StateRunning || st.State == StateStarting {
		t.Fatalf("status after StopAll = %+v", st)
	}
}

func TestFailedStateCarriesOutputTailAndRetriesNoMoreThanOncePerInterval(t *testing.T) {
	root, app := projectWithVite(t, crashingVite)
	m := newTestManager(t)
	now := time.Now()
	var mu sync.Mutex
	m.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }

	st := waitState(t, m, "p1", root, StateFailed)
	if !strings.Contains(st.Error, "boom: cannot resolve ./missing") {
		t.Fatalf("error = %q, want the output tail", st.Error)
	}
	// Fix the project, but the failure is too fresh to retry.
	write(t, app, "node_modules/.bin/vite", fakeVite)
	if err := os.Chmod(filepath.Join(app, "node_modules/.bin/vite"), 0o755); err != nil {
		t.Fatal(err)
	}
	advance(2 * time.Second)
	if st := m.Status("p1", root); st.State != StateFailed {
		t.Fatalf("status = %+v, want failed within the retry interval", st)
	}
	advance(4 * time.Second)
	waitState(t, m, "p1", root, StateRunning)
}

func TestOutputTailKeepsOnlyTheLastLines(t *testing.T) {
	tb := &tailBuffer{max: 3}
	for _, l := range []string{"1\n", "2\n", "3\n", "4\n", "5\npartial"} {
		tb.Write([]byte(l))
	}
	if got := tb.String(); got != "3\n4\n5\npartial" {
		t.Fatalf("tail = %q", got)
	}
}

func TestIdleServersAreReaped(t *testing.T) {
	root, _ := projectWithVite(t, fakeVite)
	m := newTestManager(t)
	m.IdleTimeout = 150 * time.Millisecond
	m.ReapInterval = 30 * time.Millisecond
	st := waitState(t, m, "p1", root, StateRunning)
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := dial(st.URL)
		if err != nil {
			break
		}
		c.Close()
		if time.Now().After(deadline) {
			t.Fatal("idle dev server was not stopped")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestChangingTheAppDirectoryRestarts(t *testing.T) {
	root, _ := projectWithVite(t, fakeVite)
	m := newTestManager(t)
	first := waitState(t, m, "p1", root, StateRunning)
	// A Vite app at the root now takes precedence over the child.
	write(t, root, "package.json", viteDev)
	write(t, root, "node_modules/.bin/vite", fakeVite)
	if err := os.Chmod(filepath.Join(root, "node_modules/.bin/vite"), 0o755); err != nil {
		t.Fatal(err)
	}
	second := waitState(t, m, "p1", root, StateRunning)
	if second.Dir != "." || second.URL == first.URL {
		t.Fatalf("status = %+v, want a new server for the root app (was %+v)", second, first)
	}
}
