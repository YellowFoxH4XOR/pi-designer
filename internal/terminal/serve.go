package terminal

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

// viewer is one connected page.
type viewer struct {
	out     chan []byte
	dropped bool // guarded by Session.mu, set before out is closed
}

// Control frames are JSON text; terminal bytes travel as binary frames.
type control struct {
	Type string `json:"type"`
	// hello: no viewer has seen this session yet, so the page's terminal must
	// answer the capability queries in the replay. On later connections the
	// program already has its answers; repeating them would type garbage.
	Fresh bool `json:"fresh,omitempty"`
	// exit
	Code int `json:"code"`
	// resize (from the page)
	Cols int `json:"cols,omitempty"`
	Rows int `json:"rows,omitempty"`
}

// attach registers a viewer and returns the output so far.
func (s *Session) attach() (v *viewer, replay []byte, fresh bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v = &viewer{out: make(chan []byte, 512)}
	fresh = !s.viewed
	s.viewed = true
	if s.exited {
		close(v.out)
	} else {
		s.viewers[v] = struct{}{}
	}
	return v, append([]byte(nil), s.output...), fresh
}

func (s *Session) detach(v *viewer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.viewers, v)
}

// ServeWS mirrors the session: hello, the replay, "live", then live output
// until "exit". The page sends keystrokes and resizes.
func (s *Session) ServeWS(w http.ResponseWriter, r *http.Request) {
	// Keep the library's default same-origin Origin verification enabled.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20) // a large paste
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	v, replay, fresh := s.attach()
	defer s.detach(v)

	send := func(kind websocket.MessageType, b []byte) error {
		writeCtx, done := context.WithTimeout(ctx, 10*time.Second)
		defer done()
		return conn.Write(writeCtx, kind, b)
	}
	sendControl := func(c control) error {
		b, _ := json.Marshal(c)
		return send(websocket.MessageText, b)
	}
	if sendControl(control{Type: "hello", Fresh: fresh}) != nil ||
		send(websocket.MessageBinary, replay) != nil ||
		sendControl(control{Type: "live"}) != nil {
		return
	}

	go func() {
		defer cancel()
		for {
			kind, b, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageBinary {
				_ = s.Write(b)
				continue
			}
			var c control
			if json.Unmarshal(b, &c) == nil && c.Type == "resize" {
				s.Resize(c.Cols, c.Rows)
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case b, open := <-v.out:
			if open {
				if send(websocket.MessageBinary, b) != nil {
					return
				}
				continue
			}
			s.mu.Lock()
			dropped, code := v.dropped, s.exitCode
			s.mu.Unlock()
			if dropped {
				_ = conn.Close(websocket.StatusTryAgainLater, "fell behind")
				return
			}
			if sendControl(control{Type: "exit", Code: code}) == nil {
				_ = conn.Close(websocket.StatusNormalClosure, "")
			}
			return
		}
	}
}
