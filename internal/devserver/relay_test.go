package devserver

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestRelayAddsThePickerToPagesOnly(t *testing.T) {
	var upstreamHost string
	vite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHost = r.Host
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("ETag", `"page"`)
			_, _ = io.WriteString(w, "<body>app</body>")
		case "/src/App.tsx":
			w.Header().Set("Content-Type", "text/javascript")
			w.Header().Set("ETag", `"module"`)
			_, _ = io.WriteString(w, "app()")
		case "/hmr":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			_, b, _ := conn.Read(r.Context())
			_ = conn.Write(r.Context(), websocket.MessageText, append([]byte("update "), b...))
		}
	}))
	defer vite.Close()
	u, _ := url.Parse(vite.URL)
	port, _ := strconv.Atoi(u.Port())
	srv, l, err := newRelay(port, func(b []byte) []byte { return append(b, "<!--picker-->"...) })
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	defer srv.Close()
	base := "http://" + l.Addr().String()

	get := func(path, host, dest string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest("GET", base+path, nil)
		if host != "" {
			req.Host = host
		}
		if dest != "" {
			req.Header.Set("Sec-Fetch-Dest", dest)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header
	}
	if _, body, h := get("/", "", "iframe"); body != "<body>app</body><!--picker-->" || h.Get("ETag") != "" || upstreamHost != u.Host {
		t.Fatalf("page = %q %v, upstream host %q", body, h, upstreamHost)
	}
	if _, body, h := get("/src/App.tsx", "", "script"); body != "app()" || h.Get("ETag") != `"module"` {
		t.Fatalf("module = %q %v", body, h)
	}
	if _, body, _ := get("/", "", "empty"); strings.Contains(body, "picker") {
		t.Fatalf("HTML fetched by the app was changed: %q", body)
	}
	if code, body, _ := get("/", "evil.example", ""); code != http.StatusForbidden || strings.Contains(body, "app") {
		t.Fatalf("foreign host = %d %q", code, body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, strings.Replace(base, "http", "ws", 1)+"/hmr", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	_ = conn.Write(ctx, websocket.MessageText, []byte("App.tsx"))
	if _, b, err := conn.Read(ctx); err != nil || string(b) != "update App.tsx" {
		t.Fatalf("hot reload = %q, %v", b, err)
	}
}
