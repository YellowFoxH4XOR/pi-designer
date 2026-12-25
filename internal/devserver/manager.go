package devserver

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// State is where a project's live app preview stands.
type State string

const (
	StateNone     State = "none"     // the project has no Vite app
	StateWaiting  State = "waiting"  // dependencies are not installed yet
	StateStarting State = "starting" // the dev server is booting
	StateRunning  State = "running"  // URL serves the app
	StateFailed   State = "failed"   // the dev server could not start or exited
)

// Status is the JSON the API reports for a project.
type Status struct {
	State   State  `json:"state"`
	URL     string `json:"url,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// WaitingMessage is shown until the agent has run npm install.
const WaitingMessage = "Waiting for dependencies (npm install)"

const tailLines = 40

// Manager runs at most one dev server per project. Set the exported tuning
// fields before the first Status call.
type Manager struct {
	// ReadyTimeout bounds how long a started server may take to accept
	// connections (default 20s).
	ReadyTimeout time.Duration
	// IdleTimeout stops a server nobody has asked about (default 5m).
	IdleTimeout time.Duration
	// RetryAfter is the minimum gap before a failed server is started again
	// (default 5s).
	RetryAfter time.Duration
	// ReapInterval is how often idle servers are looked for (default 30s).
	ReapInterval time.Duration
	// Rewrite adjusts the HTML pages a live app serves; nil leaves them alone.
	Rewrite func([]byte) []byte
	// Now is the clock; time.Now when nil.
	Now func() time.Time

	mu       sync.Mutex
	servers  map[string]*server
	closed   bool
	reaping  bool
	stopReap chan struct{}
}

// NewManager returns a Manager with the default timings.
func NewManager() *Manager {
	return &Manager{servers: map[string]*server{}, stopReap: make(chan struct{})}
}

type server struct {
	root, dir string
	url       string
	cmd       *exec.Cmd
	relay     *http.Server // serves url in front of vite
	tail      *tailBuffer
	exited    chan struct{} // closed once the process has been reaped
	// Guarded by Manager.mu.
	state     State
	failure   string
	stopping  bool
	lastQuery time.Time
	failedAt  time.Time
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func orDefault(d, def time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return def
}

// Status reports the project's live preview, starting its dev server when the
// app is ready and none is running. root is the project directory. Every call
// counts as activity for the idle reaper.
func (m *Manager) Status(projectID, root string) Status {
	det, err := Detect(root)

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Status{State: StateFailed, Message: "πDesigner is shutting down"}
	}
	s := m.servers[projectID]
	if err != nil || det.Dir == "" || (s != nil && (s.root != root || s.dir != det.Dir)) {
		if s != nil {
			m.detachLocked(projectID, s)
		}
		if err != nil || det.Dir == "" {
			return Status{State: StateNone}
		}
		s = nil
	}
	now := m.now()
	if s != nil {
		s.lastQuery = now
		retry := s.state == StateFailed && det.Ready && now.Sub(s.failedAt) >= orDefault(m.RetryAfter, 5*time.Second)
		if !retry {
			return s.statusLocked()
		}
		m.detachLocked(projectID, s)
	}
	if !det.Ready {
		return Status{State: StateWaiting, Dir: det.Dir, Message: WaitingMessage}
	}
	s = m.startLocked(projectID, root, det.Dir, now)
	return s.statusLocked()
}

func (s *server) statusLocked() Status {
	st := Status{State: s.state, Dir: s.dir}
	switch s.state {
	case StateStarting:
		st.Message = "Starting the app preview…"
	case StateRunning:
		st.URL = s.url
	case StateFailed:
		st.Message = "The app preview stopped"
		st.Error = s.failure
	}
	return st
}

// startLocked launches the dev server and records it, failed when it cannot
// be launched, so a broken project is retried no more than once per RetryAfter.
func (m *Manager) startLocked(projectID, root, dir string, now time.Time) *server {
	s := &server{root: root, dir: dir, state: StateStarting, lastQuery: now, tail: &tailBuffer{max: tailLines}, exited: make(chan struct{})}
	m.servers[projectID] = s
	fail := func(err error) *server {
		s.state, s.failure, s.failedAt = StateFailed, err.Error(), now
		close(s.exited)
		return s
	}

	port, err := freeLoopbackPort()
	if err != nil {
		return fail(fmt.Errorf("could not find a free port: %w", err))
	}
	appDir := filepath.Join(root, filepath.FromSlash(dir))
	bin := filepath.Join(appDir, "node_modules", ".bin", "vite")
	cmd := exec.Command(bin, "--host", "127.0.0.1", "--port", strconv.Itoa(port), "--strictPort", "--cors")
	cmd.Dir = appDir
	cmd.Env = devEnv(os.Environ(), filepath.Join(appDir, "node_modules", ".bin"))
	cmd.Stdout, cmd.Stderr = s.tail, s.tail
	// Vite shuts itself down when its stdin reaches EOF, so stdin must stay
	// an open pipe rather than /dev/null. exec closes it when the process is
	// reaped.
	if _, err := cmd.StdinPipe(); err != nil {
		return fail(err)
	}
	// Tools Vite spawned may hold the output pipes after it exits.
	cmd.WaitDelay = time.Second
	setProcessGroup(cmd)
	relay, listener, err := newRelay(port, m.Rewrite)
	if err != nil {
		return fail(fmt.Errorf("could not open the app preview: %w", err))
	}
	if err := cmd.Start(); err != nil {
		listener.Close()
		return fail(fmt.Errorf("could not start vite: %w", err))
	}
	s.cmd = cmd
	s.relay = relay
	s.url = "http://" + listener.Addr().String() + "/"
	go relay.Serve(listener)
	m.startReaperLocked()

	go m.reap(s, cmd)
	go m.awaitReady(s, port)
	return s
}

// reap waits for the process and records an unplanned exit.
func (m *Manager) reap(s *server, cmd *exec.Cmd) {
	err := cmd.Wait()
	s.relay.Close()
	m.mu.Lock()
	defer m.mu.Unlock()
	close(s.exited)
	if s.stopping || s.state == StateFailed {
		return
	}
	s.state, s.failedAt = StateFailed, m.now()
	s.failure = s.tail.String()
	if s.failure == "" {
		s.failure = "vite exited: " + exitText(err)
	}
}

func exitText(err error) string {
	if err == nil {
		return "exit status 0"
	}
	return err.Error()
}

// awaitReady promotes the server to running once it accepts connections.
func (m *Manager) awaitReady(s *server, port int) {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	deadline := time.NewTimer(orDefault(m.ReadyTimeout, 20*time.Second))
	defer deadline.Stop()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		if c, err := net.DialTimeout("tcp", addr, 250*time.Millisecond); err == nil {
			c.Close()
			m.mu.Lock()
			if s.state == StateStarting && !s.stopping {
				s.state = StateRunning
			}
			m.mu.Unlock()
			return
		}
		select {
		case <-s.exited:
			return
		case <-deadline.C:
			m.mu.Lock()
			if s.state == StateStarting && !s.stopping {
				s.state, s.failedAt = StateFailed, m.now()
				s.failure = strings.TrimSpace("vite did not start listening in time.\n" + s.tail.String())
				killProcessGroup(s.cmd)
			}
			m.mu.Unlock()
			return
		case <-tick.C:
		}
	}
}

// detachLocked forgets the server and kills its process group without
// waiting for it to be reaped.
func (m *Manager) detachLocked(projectID string, s *server) {
	if m.servers[projectID] == s {
		delete(m.servers, projectID)
	}
	s.stopping = true
	if s.cmd != nil {
		killProcessGroup(s.cmd)
	}
}

// Stop kills the project's dev server, if any, and waits for it to exit.
func (m *Manager) Stop(projectID string) {
	m.mu.Lock()
	s := m.servers[projectID]
	if s != nil {
		m.detachLocked(projectID, s)
	}
	m.mu.Unlock()
	waitExit(s)
}

// StopAll stops every dev server and refuses new ones. Call it at shutdown.
func (m *Manager) StopAll() {
	m.mu.Lock()
	var all []*server
	for id, s := range m.servers {
		m.detachLocked(id, s)
		all = append(all, s)
	}
	if !m.closed {
		m.closed = true
		close(m.stopReap)
	}
	m.mu.Unlock()
	for _, s := range all {
		waitExit(s)
	}
}

func waitExit(s *server) {
	if s == nil {
		return
	}
	select {
	case <-s.exited:
	case <-time.After(5 * time.Second):
	}
}

// startReaperLocked starts the idle reaper once.
func (m *Manager) startReaperLocked() {
	if m.reaping {
		return
	}
	m.reaping = true
	interval := orDefault(m.ReapInterval, 30*time.Second)
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-m.stopReap:
				return
			case <-t.C:
				m.reapIdle()
			}
		}
	}()
}

func (m *Manager) reapIdle() {
	idle := orDefault(m.IdleTimeout, 5*time.Minute)
	m.mu.Lock()
	now := m.now()
	var stale []*server
	for id, s := range m.servers {
		if now.Sub(s.lastQuery) >= idle {
			m.detachLocked(id, s)
			stale = append(stale, s)
		}
	}
	m.mu.Unlock()
	for _, s := range stale {
		waitExit(s)
	}
}

// freeLoopbackPort asks the kernel for an unused loopback port.
func freeLoopbackPort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// devEnv is the dev server's environment: the daemon's, with the project's
// own tool directory first on PATH, no browser launch and no colour codes in
// the output tail.
func devEnv(base []string, binDir string) []string {
	out := make([]string, 0, len(base)+3)
	path := binDir
	for _, kv := range base {
		switch {
		case strings.HasPrefix(kv, "PATH="):
			path = binDir + string(os.PathListSeparator) + strings.TrimPrefix(kv, "PATH=")
		case strings.HasPrefix(kv, "BROWSER="), strings.HasPrefix(kv, "NO_COLOR="), strings.HasPrefix(kv, "FORCE_COLOR="):
		default:
			out = append(out, kv)
		}
	}
	return append(out, "PATH="+path, "BROWSER=none", "NO_COLOR=1")
}

// tailBuffer keeps the last max lines written to it.
type tailBuffer struct {
	max     int
	mu      sync.Mutex
	lines   []string
	partial []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.partial = append(t.partial, p...)
	for {
		i := bytes.IndexByte(t.partial, '\n')
		if i < 0 {
			break
		}
		t.add(string(t.partial[:i]))
		t.partial = t.partial[i+1:]
	}
	if len(t.partial) > 4096 { // a line with no end: keep it bounded
		t.add(string(t.partial))
		t.partial = nil
	}
	return len(p), nil
}

func (t *tailBuffer) add(line string) {
	line = strings.TrimRight(line, "\r")
	if len(line) > 1000 {
		line = line[:1000] + "…"
	}
	t.lines = append(t.lines, line)
	if len(t.lines) > t.max {
		t.lines = append(t.lines[:0], t.lines[len(t.lines)-t.max:]...)
	}
}

// String returns the retained lines, including a trailing unterminated one.
func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := t.lines
	if len(t.partial) > 0 {
		lines = append(append([]string(nil), lines...), strings.TrimRight(string(t.partial), "\r"))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
