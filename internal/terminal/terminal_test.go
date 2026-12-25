package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func open(t *testing.T, m *Manager, script string) *Session {
	t.Helper()
	s, err := m.Start(Options{ProjectID: "p", Agent: "sh", Dir: t.TempDir(), Bin: "/bin/sh", Args: []string{"-c", script}, Env: []string{"PATH=/usr/bin:/bin"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return s
}

type page struct {
	t    *testing.T
	conn *websocket.Conn
	text string
	seen []control
}

func view(t *testing.T, s *Session) *page {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(s.ServeWS))
	t.Cleanup(srv.Close)
	conn, _, err := websocket.Dial(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return &page{t: t, conn: conn}
}

// until reads frames until done reports true.
func (p *page) until(what string, done func() bool) {
	p.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for !done() {
		kind, b, err := p.conn.Read(ctx)
		if err != nil {
			p.t.Fatalf("waiting for %s: %v; output %q", what, err, p.text)
		}
		if kind == websocket.MessageBinary {
			p.text += string(b)
			continue
		}
		var c control
		if err := json.Unmarshal(b, &c); err != nil {
			p.t.Fatal(err)
		}
		p.seen = append(p.seen, c)
	}
}

func (p *page) output(want string) {
	p.t.Helper()
	p.until(want, func() bool { return strings.Contains(p.text, want) })
}

func (p *page) control(kind string) control {
	p.t.Helper()
	var found control
	p.until(kind, func() bool {
		for _, c := range p.seen {
			if c.Type == kind {
				found = c
				return true
			}
		}
		return false
	})
	return found
}

func TestViewersShareAReplayedInteractiveTerminal(t *testing.T) {
	s := open(t, NewManager(), `test -t 0 && echo TTY; while read -r l; do echo "GOT[$l]"; [ "$l" = size ] && stty size; [ "$l" = bye ] && exit 7; done`)
	first := view(t, s)
	if !first.control("hello").Fresh {
		t.Fatal("the first viewer must answer the program's queries")
	}
	first.output("TTY")
	if err := first.conn.Write(context.Background(), websocket.MessageBinary, []byte("typed\r")); err != nil {
		t.Fatal(err)
	}
	first.output("GOT[typed]")

	second := view(t, s)
	if second.control("hello").Fresh {
		t.Fatal("a later viewer would answer old queries again")
	}
	second.output("GOT[typed]") // replayed
	if err := second.conn.Write(context.Background(), websocket.MessageText, []byte(`{"type":"resize","cols":132,"rows":40}`)); err != nil {
		t.Fatal(err)
	}
	if err := second.conn.Write(context.Background(), websocket.MessageBinary, []byte("size\r")); err != nil {
		t.Fatal(err)
	}
	first.output("40 132")
	if err := s.Write([]byte("bye\r")); err != nil {
		t.Fatal(err)
	}
	if first.control("exit").Code != 7 || second.control("exit").Code != 7 {
		t.Fatal("exit code was not reported")
	}
	late := view(t, s)
	late.output("GOT[bye]")
	if late.control("exit").Code != 7 || s.Status().State != "exited" {
		t.Fatalf("status = %+v", s.Status())
	}
}

func TestSubmittedTextCannotPressKeys(t *testing.T) {
	s := open(t, NewManager(), `stty -icrnl -icanon -echo min 1; echo READY; dd bs=1 count=28 2>/dev/null | od -An -c | tr -d ' \n'; echo; echo END`)
	p := view(t, s)
	p.output("READY")
	if err := s.Submit("one\r\ntwo\x1b[201~\x03\r" + "end"); err != nil {
		t.Fatal(err)
	}
	p.output("END")
	if want := `033[200~one\ntwo[201~end033[201~\r`; !strings.Contains(p.text, want) {
		t.Fatalf("program received %q, want %q", p.text, want)
	}
}

func TestOneTerminalPerProjectUntilItIsClosed(t *testing.T) {
	m := NewManager()
	// Ignores the hangup and leaves a child behind, like a CLI with a server.
	s := open(t, m, `trap '' HUP; sleep 60 & echo UP; wait; sleep 60`)
	view(t, s).output("UP")
	if _, err := m.Start(Options{ProjectID: "p", Bin: "/bin/sh"}); !errors.Is(err, ErrRunning) {
		t.Fatalf("second start = %v", err)
	}
	if got := m.Running(); len(got) != 1 || got[0].ProjectID != "p" {
		t.Fatalf("running = %v", got)
	}
	began := time.Now()
	m.StopAll()
	if s.Running() || time.Since(began) > hangupGrace+3*time.Second {
		t.Fatalf("stop left the program running or took %v", time.Since(began))
	}
	if err := s.Submit("x"); !errors.Is(err, ErrExited) {
		t.Fatalf("submit after exit = %v", err)
	}
	if _, err := m.Start(Options{ProjectID: "q", Bin: "/bin/sh"}); !errors.Is(err, ErrClosed) {
		t.Fatalf("start after shutdown = %v", err)
	}
}

func TestScrollbackKeepsTheNewestOutput(t *testing.T) {
	s := &Session{viewers: map[*viewer]struct{}{}}
	for range 40 {
		s.publish([]byte(strings.Repeat("x", 64<<10)))
	}
	s.publish([]byte("newest"))
	if len(s.output) > maxScrollback || !strings.HasSuffix(string(s.output), "newest") {
		t.Fatalf("scrollback is %d bytes", len(s.output))
	}
}
