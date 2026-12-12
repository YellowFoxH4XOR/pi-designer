package knowledge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Trimmed from the live https://mkdir.directory page: rows, tracking links,
// navigation and vote buttons all present.
const realGalleryMarkup = `<!doctype html><html><head><title>mkdir: curated web design inspiration directories</title></head><body>
<nav><a href="https://mkdir.directory/">mkdir</a><a href="https://github.com/example">GitHub</a></nav>
<ul>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div data-field class="-mx-16 flex items-center gap-8 px-16"><a href="https://www.awwwards.com/?ref=mkdir.directory" target="_blank" rel="noopener" aria-label="Awwwards, rank 1, opens in a new tab" data-umami-event="open-directory" data-umami-event-directory="awwwards" class="group"><span class="grid"><span class="[grid-area:1/1]">1</span></span><span class="truncate">Awwwards</span></a><button aria-label="Vote for Awwwards, 435 votes"><span>435</span></button></div></li>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div data-field class="-mx-16 flex items-center gap-8 px-16"><a href="https://bestdesignsonx.com/?ref=mkdir.directory" target="_blank" rel="noopener" aria-label="Best Designs on X, rank 2, opens in a new tab" data-umami-event="open-directory" data-umami-event-directory="best-designs-on-x" class="group"><span class="truncate">Best Designs on X</span></a></div></li>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div data-field class="-mx-16 flex items-center gap-8 px-16"><a href="https://klikkentheke.com/?ref=mkdir.directory" target="_blank" rel="noopener" aria-label="Klikkenthéke, rank 30, opens in a new tab" data-umami-event="open-directory" class="group"><span class="truncate">Klikkenthéke</span></a></div></li>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div><a href="javascript:alert(1)" aria-label="Bad Script, rank 3, opens in a new tab">Bad Script</a></div></li>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div><a href="http://insecure.example/" aria-label="Insecure, rank 4, opens in a new tab">Insecure</a></div></li>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div><a href="https://192.168.1.10/" aria-label="Private, rank 5, opens in a new tab">Private</a></div></li>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div><a href="https://user:pass@evil.example/" aria-label="Credentials, rank 6, opens in a new tab">Credentials</a></div></li>
<li data-row class="relative border-rule border-t py-4 first:border-t-0"><div><a href="https://www.awwwards.com/?ref=mkdir.directory" aria-label="Duplicate, rank 7, opens in a new tab">Duplicate</a></div></li>
</ul>
<footer><a href="https://www.edoardolunardi.dev/">maker</a></footer>
</body></html>`

func TestParseGalleryIndexUsesDirectoryRowsOnly(t *testing.T) {
	got, err := parseGalleryIndex([]byte(realGalleryMarkup))
	if err != nil {
		t.Fatal(err)
	}
	want := []Gallery{
		{Name: "Awwwards", URL: "https://www.awwwards.com/"},
		{Name: "Best Designs on X", URL: "https://bestdesignsonx.com/"},
		{Name: "Klikkenthéke", URL: "https://klikkentheke.com/"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("entries %+v; want %+v", got, want)
	}
}

func TestParseGalleryIndexRejectsFormatDrift(t *testing.T) {
	for name, page := range map[string]string{
		"no rows":           `<html><nav><a href="https://www.awwwards.com/" aria-label="Awwwards, rank 1, opens in a new tab">Awwwards</a></nav></html>`,
		"unclosed rows":     `<html><body><li data-row><a href="https://www.awwwards.com/" aria-label="Awwwards, rank 1, opens in a new tab">Awwwards</a></body></html>`,
		"missing rank aria": `<html><body><li data-row><a href="https://www.awwwards.com/">Awwwards</a></li></body></html>`,
		"error page":        `<html><body><h1>500 Internal Server Error</h1></body></html>`,
	} {
		if entries, err := parseGalleryIndex([]byte(page)); err == nil {
			t.Errorf("%s parsed as %+v", name, entries)
		}
	}
}

func TestRefreshGalleriesPersistsAndFallsBack(t *testing.T) {
	page := realGalleryMarkup
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, page)
	}))
	defer server.Close()
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Galleries(); len(got.Galleries) != 0 || got.Galleries == nil || got.RefreshedAt != "" {
		t.Fatalf("initial snapshot %+v", got)
	}
	m.GalleryURL = server.URL + "/"
	m.Client = server.Client()
	first, err := m.RefreshGalleries(context.Background())
	if err != nil || len(first.Galleries) != 3 || first.RefreshedAt == "" {
		t.Fatalf("refresh: %+v %v", first, err)
	}
	snapshotPath := filepath.Join(dir, gallerySnapshotFile)
	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(snapshotPath)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("snapshot permissions: %v %v", info, err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Galleries(); !reflect.DeepEqual(got, first) {
		t.Fatalf("restart snapshot %+v; want %+v", got, first)
	}

	// A changed page keeps the last complete snapshot and its timestamp.
	page = `<html><body><li data-row><a href="https://www.awwwards.com/">Awwwards</a></li></body></html>`
	if got, err := m.RefreshGalleries(context.Background()); err == nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("format drift: %+v %v", got, err)
	}
	if b, err := os.ReadFile(snapshotPath); err != nil || !reflect.DeepEqual(b, raw) {
		t.Fatalf("snapshot replaced after failure: %v", err)
	}

	m.Client = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("offline")
	})}
	if got, err := m.RefreshGalleries(context.Background()); err == nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("offline fallback: %+v %v", got, err)
	}
}

func TestRefreshGalleriesRejectsUnsafeOrigin(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.GalleryURL = "http://mkdir.directory/"
	m.Client = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("insecure origin fetched")
		return nil, errors.New("unreachable")
	})}
	if _, err := m.RefreshGalleries(context.Background()); err == nil {
		t.Fatal("insecure origin accepted")
	}
}

func TestRefreshGalleriesRefusesCrossOriginRedirect(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
	}))
	defer server.Close()
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.GalleryURL = server.URL + "/"
	m.Client = server.Client()
	if got, err := m.RefreshGalleries(context.Background()); err == nil || len(got.Galleries) != 0 {
		t.Fatalf("redirect accepted: %+v %v", got, err)
	}
}

func TestGalleryReadsDoNotWaitForNetwork(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	m.Client = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		close(started)
		<-release
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"text/html"}},
			Body:       io.NopCloser(strings.NewReader(realGalleryMarkup)),
		}, nil
	})}
	done := make(chan error, 1)
	go func() {
		_, err := m.RefreshGalleries(context.Background())
		done <- err
	}()
	<-started
	read := make(chan struct{})
	go func() {
		m.Galleries()
		m.List()
		close(read)
	}()
	select {
	case <-read:
	case <-time.After(2 * time.Second):
		t.Fatal("reads blocked during network fetch")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestCorruptGallerySnapshotDoesNotBlockOpen(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, gallerySnapshotFile), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Galleries(); got.Galleries == nil || len(got.Galleries) != 0 {
		t.Fatalf("corrupt snapshot %+v", got)
	}
}
