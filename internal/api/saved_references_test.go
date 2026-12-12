package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/akki/pidesigner/internal/knowledge"
)

func testAPIPreview(t *testing.T) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestSavedReferenceHTTPRoundTrip(t *testing.T) {
	mgr, err := knowledge.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Knowledge: mgr}
	raw, dataURL := testAPIPreview(t)

	body, _ := json.Marshal(map[string]string{
		"title": "Pricing table", "url": "https://example.com/pricing", "source": "Gallery", "note": "three tiers", "preview": dataURL,
	})
	w := httptest.NewRecorder()
	s.handleSavedReferences(w, httptest.NewRequest("POST", "/api/saved-references", bytes.NewReader(body)))
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var created knowledge.SavedReference
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Title != "Pricing table" || !created.HasPreview {
		t.Fatalf("unexpected created reference: %+v", created)
	}

	w = httptest.NewRecorder()
	s.handleSavedReferences(w, httptest.NewRequest("GET", "/api/saved-references", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"hasPreview":true`) || !strings.Contains(w.Body.String(), created.ID) {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}

	req := httptest.NewRequest("GET", "/api/saved-references/"+created.ID+"/preview", nil)
	req.SetPathValue("id", created.ID)
	w = httptest.NewRecorder()
	s.handleSavedReferencePreview(w, req)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), raw) {
		t.Fatalf("preview: %d %q %d bytes", w.Code, w.Header().Get("Content-Type"), w.Body.Len())
	}

	req = httptest.NewRequest("DELETE", "/api/saved-references/"+created.ID, nil)
	req.SetPathValue("id", created.ID)
	w = httptest.NewRecorder()
	s.handleSavedReferenceDelete(w, req)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"ok":true}` {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest("GET", "/api/saved-references/"+created.ID+"/preview", nil)
	req.SetPathValue("id", created.ID)
	w = httptest.NewRecorder()
	s.handleSavedReferencePreview(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("preview survived delete: %d", w.Code)
	}
	req = httptest.NewRequest("DELETE", "/api/saved-references/"+created.ID, nil)
	req.SetPathValue("id", created.ID)
	w = httptest.NewRecorder()
	s.handleSavedReferenceDelete(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("second delete: %d", w.Code)
	}
}

func TestSavedReferenceHTTPRejectsInvalidAndCrossOrigin(t *testing.T) {
	mgr, err := knowledge.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Knowledge: mgr}
	for _, url := range []string{"javascript:alert(1)", "http://example.com/insecure"} {
		body, _ := json.Marshal(map[string]string{"title": "x", "url": url})
		w := httptest.NewRecorder()
		s.handleSavedReferences(w, httptest.NewRequest("POST", "/api/saved-references", bytes.NewReader(body)))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("invalid url %q accepted: %d %s", url, w.Code, w.Body.String())
		}
	}

	var big bytes.Buffer
	if err := png.Encode(&big, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	truncated := big.Bytes()[:big.Len()*2/3]
	body, _ := json.Marshal(map[string]string{
		"title": "x", "url": "https://example.com", "preview": "data:image/png;base64," + base64.StdEncoding.EncodeToString(truncated),
	})
	w := httptest.NewRecorder()
	s.handleSavedReferences(w, httptest.NewRequest("POST", "/api/saved-references", bytes.NewReader(body)))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "incomplete") {
		t.Fatalf("truncated preview accepted: %d %s", w.Code, w.Body.String())
	}

	body, _ = json.Marshal(map[string]string{"title": "x", "url": "https://example.com", "extra": "no"})
	w = httptest.NewRecorder()
	s.handleSavedReferences(w, httptest.NewRequest("POST", "/api/saved-references", bytes.NewReader(body)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field accepted: %d", w.Code)
	}

	body, _ = json.Marshal(map[string]string{"title": "x", "url": "https://example.com"})
	req := httptest.NewRequest("POST", "/api/saved-references", bytes.NewReader(body))
	req.Header.Set("Origin", "https://foreign.example")
	w = httptest.NewRecorder()
	s.handleSavedReferences(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin save accepted: %d", w.Code)
	}

	req = httptest.NewRequest("DELETE", "/api/saved-references/../../state", nil)
	req.SetPathValue("id", "../../state")
	req.Header.Set("Origin", "https://foreign.example")
	w = httptest.NewRecorder()
	s.handleSavedReferenceDelete(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin delete accepted: %d", w.Code)
	}
}

func TestSavedReferenceRoutesRegistered(t *testing.T) {
	mgr, err := knowledge.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Knowledge: mgr}
	srv := httptest.NewServer(s.Routes())
	defer srv.Close()
	res, err := http.Get(srv.URL + "/api/saved-references")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("route status: %d", res.StatusCode)
	}
}
