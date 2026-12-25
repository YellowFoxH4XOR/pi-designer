package api

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/akki/pidesigner/internal/content"
	"github.com/akki/pidesigner/internal/model"
	"github.com/akki/pidesigner/internal/preview"
	"github.com/akki/pidesigner/internal/store"
)

// fakeRenderer writes a stand-in PNG to --out and prints a renderer report.
const fakeRenderer = `#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  if [ "$1" = "--out" ]; then out="$2"; fi
  echo "$@" >> "$(dirname "$0")/args.log"
  shift
done
printf 'PNGDATA' > "$out"
echo '{"ok":true,"scrollWidth":1500,"scrollHeight":2400,"overflowX":true,"errors":["boom"],"brokenImages":[]}'
`

type designFixture struct {
	srv     *Server
	handler http.Handler
	proj    model.Project
	bin     string
}

func newDesignFixture(t *testing.T) designFixture {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	contentDir := filepath.Join(root, "content")
	if err := os.MkdirAll(filepath.Join(contentDir, "craft"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contentDir, "craft", "color.md"), []byte("# Color"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := content.Open(contentDir)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	renderer := filepath.Join(bin, "pidesigner-render")
	if err := os.WriteFile(renderer, []byte(fakeRenderer), 0o755); err != nil {
		t.Fatal(err)
	}
	proj := model.Project{ID: "proj-design", Name: "Design", Slug: "design", Dir: filepath.Join(root, "projects", "design"), CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := os.MkdirAll(proj.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(proj.Dir, "index.html"), []byte("<h1>hi</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateProject(proj); err != nil {
		t.Fatal(err)
	}
	srv := &Server{
		Store: st, Catalog: cat, Hub: preview.NewHub(), ProjectRoot: filepath.Join(root, "projects"),
		Runner: NewRunner(st, cat, nil, RunnerConfig{RenderDir: filepath.Join(root, "renders"), Renderer: renderer}),
	}
	return designFixture{srv: srv, handler: srv.Routes(), proj: proj, bin: bin}
}

func (f designFixture) do(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequest(method, path, &buf))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestRenderPageReturnsReportImageAndServableRender(t *testing.T) {
	f := newDesignFixture(t)
	code, out := f.do(t, "POST", "/api/projects/proj-design/render", map[string]any{"viewport": "mobile", "fullPage": true, "wait": 500})
	if code != http.StatusOK {
		t.Fatalf("render status %d: %v", code, out)
	}
	if out["path"] != "index.html" || out["width"].(float64) != 390 || out["preview"] != "/preview/proj-design/index.html" {
		t.Fatalf("render metadata = %v", out)
	}
	report := out["report"].(map[string]any)
	if report["overflowX"] != true || len(report["errors"].([]any)) != 1 {
		t.Fatalf("report = %v", report)
	}
	img := out["image"].(map[string]any)
	if data, _ := base64.StdEncoding.DecodeString(img["data"].(string)); img["mimeType"] == "image/png" && string(data) != "PNGDATA" {
		t.Fatalf("inline image = %v", img)
	}
	render := out["render"].(string)
	if !strings.HasSuffix(render, "-mobile-full.png") {
		t.Fatalf("render name %q does not match the served pattern", render)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequest("GET", render, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "PNGDATA" {
		t.Fatalf("serve render: %d %q", rec.Code, rec.Body.String())
	}
	args, _ := os.ReadFile(filepath.Join(f.bin, "args.log"))
	for _, want := range []string{"--width 390", "--height 844", "--full-page", "--wait 500"} {
		if !strings.Contains(strings.ReplaceAll(string(args), "\n", " "), want) {
			t.Fatalf("renderer args %q missing %q", args, want)
		}
	}
}

func TestRenderPageConfinesPathsToTheProject(t *testing.T) {
	f := newDesignFixture(t)
	outside := filepath.Join(filepath.Dir(f.proj.Dir), "outside.html")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.proj.Dir, "link.html")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../outside.html", "link.html", "missing.html", "style.css"} {
		if code, out := f.do(t, "POST", "/api/projects/proj-design/render", map[string]any{"path": path}); code != http.StatusBadRequest {
			t.Errorf("render %q = %d %v, want 400", path, code, out)
		}
	}
	if code, _ := f.do(t, "POST", "/api/projects/proj-design/render", map[string]any{"viewport": "tablet"}); code != http.StatusBadRequest {
		t.Errorf("unknown viewport accepted")
	}
}

func TestRenderPageRefusesWithoutRendererOrDuringDelete(t *testing.T) {
	f := newDesignFixture(t)
	f.srv.Runner.mu.Lock()
	f.srv.Runner.deleting[f.proj.ID] = true
	f.srv.Runner.mu.Unlock()
	if code, _ := f.do(t, "POST", "/api/projects/proj-design/render", map[string]any{}); code != http.StatusServiceUnavailable {
		t.Fatalf("render during delete = %d", code)
	}
	f.srv.Runner.cfg.Renderer = ""
	if code, out := f.do(t, "POST", "/api/projects/proj-design/render", map[string]any{}); code != http.StatusServiceUnavailable || !strings.Contains(out["error"].(string), "pidesigner-render") {
		t.Fatalf("render without renderer = %d %v", code, out)
	}
}

func TestCraftDocResolvesOnlyIndexedGuides(t *testing.T) {
	f := newDesignFixture(t)
	if code, out := f.do(t, "GET", "/api/craft/color", nil); code != http.StatusOK || out["content"] != "# Color" {
		t.Fatalf("craft doc = %d %v", code, out)
	}
	for _, name := range []string{"..%2F..%2Fsecret.md", "missing"} {
		if code, _ := f.do(t, "GET", "/api/craft/"+name, nil); code != http.StatusNotFound {
			t.Errorf("craft %q = %d, want 404", name, code)
		}
	}
}

func TestWriteFileDecodesBase64Assets(t *testing.T) {
	f := newDesignFixture(t)
	raw := []byte{0x89, 'P', 'N', 'G', 0x00, 0xff}
	code, out := f.do(t, "PUT", "/api/projects/proj-design/file", map[string]any{"path": "img/a.png", "content": base64.StdEncoding.EncodeToString(raw), "encoding": "base64"})
	if code != http.StatusOK {
		t.Fatalf("write = %d %v", code, out)
	}
	if got, _ := os.ReadFile(filepath.Join(f.proj.Dir, "img", "a.png")); !bytes.Equal(got, raw) {
		t.Fatalf("written bytes = %v", got)
	}
	if code, _ := f.do(t, "PUT", "/api/projects/proj-design/file", map[string]any{"path": "b.png", "content": "%%%", "encoding": "base64"}); code != http.StatusBadRequest {
		t.Fatalf("invalid base64 = %d", code)
	}
	if code, _ := f.do(t, "PUT", "/api/projects/proj-design/file", map[string]any{"path": "c.txt", "content": "x", "encoding": "latin1"}); code != http.StatusBadRequest {
		t.Fatalf("unknown encoding = %d", code)
	}
}

func TestReactAppsRenderAndExportTheirBuiltPage(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	f := newDesignFixture(t)
	files := map[string]string{
		"package.json": `{"devDependencies":{"vite":"8"}}`,
		"src/App.tsx":  "export default () => null",
		"node_modules/.bin/vite": `#!/usr/bin/env node
const fs = require('fs');
if (fs.readFileSync('src/App.tsx', 'utf8').includes('BROKEN')) { console.error('Unexpected token in src/App.tsx'); process.exit(1); }
fs.mkdirSync('dist', { recursive: true });
fs.writeFileSync('dist/index.html', '<p>built</p>');
`,
	}
	for name, body := range files {
		file := filepath.Join(f.proj.Dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, page := range []string{"", "index.html", "dist/index.html"} {
		code, body := f.do(t, "POST", "/api/projects/"+f.proj.ID+"/render", map[string]any{"path": page})
		if code != http.StatusOK || body["path"] != "dist/index.html" {
			t.Fatalf("render %q: %d %v", page, code, body)
		}
	}

	req := httptest.NewRequest("GET", "/api/projects/"+f.proj.ID+"/export", nil)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range zr.File {
		names = append(names, file.Name)
	}
	got := strings.Join(names, " ")
	if !strings.Contains(got, "/dist/index.html") || !strings.Contains(got, "/src/App.tsx") || strings.Contains(got, "node_modules") {
		t.Fatalf("export contains %s", got)
	}

	app := filepath.Join(f.proj.Dir, "src/App.tsx")
	if err := os.WriteFile(app, []byte("BROKEN"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(app, later, later); err != nil {
		t.Fatal(err)
	}
	code, body := f.do(t, "POST", "/api/projects/"+f.proj.ID+"/render", map[string]any{})
	if code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(body["error"]), "Unexpected token") {
		t.Fatalf("broken app: %d %v", code, body)
	}
}
