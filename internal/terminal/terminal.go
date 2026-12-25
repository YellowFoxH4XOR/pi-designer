// Package terminal runs one interactive program per project in a real
// pseudo-terminal and mirrors it to any number of WebSocket viewers. The
// program keeps running while no viewer is connected; a viewer that connects
// later is replayed the recent output.
package terminal

import (
	"errors"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
)

const (
	// maxScrollback bounds the output replayed to a new viewer.
	maxScrollback = 1 << 20
	// Start size until the first viewer reports its own.
	startCols, startRows = 100, 32
	// hangupGrace is how long a program may clean up after its terminal closes.
	hangupGrace = 2 * time.Second
	// pasteSettle separates a pasted prompt from the Enter that submits it:
	// CLIs treat an Enter arriving with the paste as part of the text.
	pasteSettle = 250 * time.Millisecond
)

var (
	ErrRunning = errors.New("a terminal is already open in this project")
	ErrClosed  = errors.New("πDesigner is shutting down")
	ErrExited  = errors.New("the terminal is not running")
)

// Options describes the program to run.
type Options struct {
	ProjectID      string
	ConversationID string
	Agent          string
	AgentName      string
	Dir            string
	Bin            string
	Args           []string
	Env            []string
}

// Status is a session as the UI sees it.
type Status struct {
	ProjectID      string    `json:"-"`
	State          string    `json:"state"` // none, running, exited
	Agent          string    `json:"agent,omitempty"`
	AgentName      string    `json:"agentName,omitempty"`
	ConversationID string    `json:"conversationId,omitempty"`
	StartedAt      time.Time `json:"startedAt,omitzero"`
	ExitCode       int       `json:"exitCode"`
}

// Manager owns the sessions, at most one per project.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*Session
	closed   bool
}

// NewManager creates an empty Manager.
func NewManager() *Manager { return &Manager{sessions: map[string]*Session{}} }

// Start runs a program for a project, replacing one that has exited.
func (m *Manager) Start(opts Options) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, ErrClosed
	}
	if s := m.sessions[opts.ProjectID]; s != nil && s.Running() {
		return nil, ErrRunning
	}
	s, err := start(opts)
	if err != nil {
		return nil, err
	}
	m.sessions[opts.ProjectID] = s
	return s, nil
}

// Get returns a project's running or last session, or nil.
func (m *Manager) Get(projectID string) *Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[projectID]
}

// Status describes a project's session.
func (m *Manager) Status(projectID string) Status {
	if s := m.Get(projectID); s != nil {
		return s.Status()
	}
	return Status{State: "none"}
}

// Forget drops the exited session of a deleted project.
func (m *Manager) Forget(projectID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.sessions[projectID]; s != nil && !s.Running() {
		delete(m.sessions, projectID)
	}
}

// Running describes the live terminals, newest first.
func (m *Manager) Running() []Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Status{}
	for _, s := range m.sessions {
		if s.Running() {
			out = append(out, s.Status())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	return out
}

// StopAll ends every session and refuses new ones.
func (m *Manager) StopAll() {
	m.mu.Lock()
	m.closed = true
	sessions := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, s := range sessions {
		wg.Go(s.Stop)
	}
	wg.Wait()
}

// Session is one program in a pseudo-terminal.
type Session struct {
	opts    Options
	started time.Time
	cmd     *exec.Cmd
	tty     *os.File
	done    chan struct{}

	writeMu sync.Mutex // keeps a paste and its Enter together
	input   requestReader

	mu       sync.Mutex
	output   []byte
	viewers  map[*viewer]struct{}
	viewed   bool
	exited   bool
	exitCode int
	requests int
}

func start(opts Options) (*Session, error) {
	cmd := exec.Command(opts.Bin, opts.Args...)
	cmd.Dir = opts.Dir
	cmd.Env = append(append([]string(nil), opts.Env...), "TERM=xterm-256color", "COLORTERM=truecolor", "PWD="+opts.Dir)
	// The child leads its own session, so its group id is its pid.
	tty, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: startCols, Rows: startRows})
	if err != nil {
		return nil, err
	}
	s := &Session{opts: opts, started: time.Now(), cmd: cmd, tty: tty, done: make(chan struct{}), viewers: map[*viewer]struct{}{}}
	go s.pump()
	return s, nil
}

// pump copies output to the scrollback and viewers until the program exits.
func (s *Session) pump() {
	buf := make([]byte, 32<<10)
	for {
		n, err := s.tty.Read(buf)
		if n > 0 {
			s.publish(append([]byte(nil), buf[:n]...))
		}
		if err != nil {
			break // the kernel revokes the terminal when its session leader exits
		}
	}
	_ = s.cmd.Wait()
	killGroup(s.cmd) // helpers the program left in the background
	_ = s.tty.Close()

	s.mu.Lock()
	s.exited = true
	s.exitCode = s.cmd.ProcessState.ExitCode()
	for v := range s.viewers {
		close(v.out)
	}
	s.viewers = map[*viewer]struct{}{}
	s.mu.Unlock()
	close(s.done)
}

func (s *Session) publish(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.output = append(s.output, b...)
	if len(s.output) > maxScrollback {
		// Drop a quarter at once instead of shifting on every write.
		s.output = append([]byte(nil), s.output[len(s.output)-maxScrollback*3/4:]...)
	}
	for v := range s.viewers {
		select {
		case v.out <- b:
		default: // too far behind; it reconnects and is replayed
			v.dropped = true
			close(v.out)
			delete(s.viewers, v)
		}
	}
}

// Running reports whether the program is still alive.
func (s *Session) Running() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// Done is closed once the program has exited.
func (s *Session) Done() <-chan struct{} { return s.done }

// Status describes the session.
func (s *Session) Status() Status {
	state := "running"
	if !s.Running() {
		state = "exited"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{ProjectID: s.opts.ProjectID, State: state, Agent: s.opts.Agent, AgentName: s.opts.AgentName, ConversationID: s.opts.ConversationID, StartedAt: s.started, ExitCode: s.exitCode}
}

// Stop hangs up the terminal, as closing a terminal window would, and kills
// what is left after a grace period.
func (s *Session) Stop() {
	if !s.Running() {
		return
	}
	hangup(s.cmd)
	select {
	case <-s.done:
	case <-time.After(hangupGrace):
		killGroup(s.cmd)
		<-s.done
	}
}

// Write sends raw keystrokes.
func (s *Session) Write(b []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.write(b)
}

func (s *Session) write(b []byte) error {
	if !s.Running() {
		return ErrExited
	}
	// Counted first, so work the program does in answer is never taken for
	// part of the previous request.
	if n := s.input.read(b); n > 0 {
		s.mu.Lock()
		s.requests += n
		s.mu.Unlock()
	}
	_, err := s.tty.Write(b)
	return err
}

// Requests counts what the user has asked for since the program started, from
// the composer or by typing. The prompt it was started with is not counted.
func (s *Session) Requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requests
}

// Submit types a prompt as one paste and presses Enter.
func (s *Session) Submit(prompt string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.write([]byte("\x1b[200~" + printable(prompt) + "\x1b[201~")); err != nil {
		return err
	}
	time.Sleep(pasteSettle)
	return s.write([]byte("\r"))
}

// printable removes control characters, so text from the page can neither end
// the paste early nor press keys in the CLI.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r >= 0x7f && r < 0xa0 {
			return -1
		}
		return r
	}, strings.ReplaceAll(s, "\r\n", "\n"))
}

// Resize sets the terminal size. Nonsense sizes from a hidden page are ignored.
func (s *Session) Resize(cols, rows int) {
	if cols < 20 || rows < 5 || cols > 1000 || rows > 1000 || !s.Running() {
		return
	}
	_ = pty.Setsize(s.tty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}
