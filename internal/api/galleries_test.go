package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/akki/pidesigner/internal/knowledge"
)

type galleryResponseBody struct {
	Galleries   []knowledge.Gallery `json:"galleries"`
	RefreshedAt string              `json:"refreshedAt"`
}

const apiGalleryPage = `<html><body><ul>
<li data-row><a href="https://www.awwwards.com/?ref=mkdir.directory" aria-label="Awwwards, rank 1, opens in a new tab">Awwwards</a></li>
<li data-row><a href="https://recent.design/?ref=mkdir.directory" aria-label="Recent, rank 8, opens in a new tab">Recent</a></li>
</ul></body></html>`

func TestReferenceGalleryRoutes(t *testing.T) {
	mgr, err := knowledge.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, apiGalleryPage)
	}))
	defer server.Close()
	mgr.GalleryURL = server.URL + "/"
	mgr.Client = server.Client()

	s := &Server{Knowledge: mgr}
	mux := s.Routes()

	read := func(method, path, origin string) (int, galleryResponseBody, string) {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1"+path, nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		var body galleryResponseBody
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		return w.Code, body, w.Body.String()
	}

	code, body, raw := read("GET", "/api/reference-galleries", "")
	if code != 200 || body.Galleries == nil || len(body.Galleries) != 0 || body.RefreshedAt != "" {
		t.Fatalf("initial GET: %d %s", code, raw)
	}
	if code, _, raw := read("POST", "/api/reference-galleries/refresh", "https://foreign.example"); code != 403 {
		t.Fatalf("foreign refresh: %d %s", code, raw)
	}
	code, body, raw = read("POST", "/api/reference-galleries/refresh", "")
	if code != 200 || len(body.Galleries) != 2 || body.RefreshedAt == "" || body.Galleries[0].URL != "https://www.awwwards.com/" {
		t.Fatalf("refresh: %d %s", code, raw)
	}

	// A failed refresh is reported, and the last snapshot survives for GET.
	mgr.Client = &http.Client{Transport: stubTransport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("offline")
	})}
	code, _, raw = read("POST", "/api/reference-galleries/refresh", "")
	if code != http.StatusBadGateway {
		t.Fatalf("offline refresh: %d %s", code, raw)
	}
	code, body, _ = read("GET", "/api/reference-galleries", "")
	if code != 200 || len(body.Galleries) != 2 || body.RefreshedAt == "" {
		t.Fatalf("snapshot after failed refresh: %d %+v", code, body)
	}
}

func TestReferenceGalleryUnavailable(t *testing.T) {
	s := &Server{}
	mux := s.Routes()
	for _, tc := range []struct{ method, path string }{{"GET", "/api/reference-galleries"}, {"POST", "/api/reference-galleries/refresh"}} {
		req := httptest.NewRequest(tc.method, "http://127.0.0.1"+tc.path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body.String())
		}
	}
}
