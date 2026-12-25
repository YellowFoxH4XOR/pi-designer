package api

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/akki/pidesigner/internal/devserver"
	"github.com/akki/pidesigner/internal/model"
	"github.com/akki/pidesigner/internal/store"
)

const fakeVite = `#!/usr/bin/env node
const a = process.argv, port = Number(a[a.indexOf('--port') + 1]);
process.stdin.on('end', () => process.exit(0));
process.stdin.resume();
require('net').createServer((c) => c.end()).listen(port, '127.0.0.1');
`

func devServerFixture(t *testing.T, files map[string]string) (*Server, model.Project) {
	t.Helper()
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	proj := model.Project{ID: "proj-dev", Name: "Dev", Slug: "dev", Dir: filepath.Join(root, "dev"), CreatedAt: time.Now(), UpdatedAt: time.Now()}
	for rel, content := range files {
		p := filepath.Join(proj.Dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(proj.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateProject(proj); err != nil {
		t.Fatal(err)
	}
	dev := devserver.NewManager()
	t.Cleanup(dev.StopAll)
	srv := &Server{Store: st, ProjectRoot: root, DevServers: dev, Runner: NewRunner(st, nil, nil, RunnerConfig{DevServers: dev})}
	return srv, proj
}

func getDevServer(t *testing.T, srv *Server, id string) (int, devserver.Status) {
	t.Helper()
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, httptest.NewRequest("GET", "/api/projects/"+id+"/devserver", nil))
	var st devserver.Status
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	return rec.Code, st
}

func TestDevServerEndpointStates(t *testing.T) {
	srv, proj := devServerFixture(t, map[string]string{"index.html": "<p>static</p>"})
	if code, st := getDevServer(t, srv, proj.ID); code != 200 || st.State != devserver.StateNone {
		t.Fatalf("static project: %d %+v", code, st)
	}
	if code, _ := getDevServer(t, srv, "missing"); code != http.StatusNotFound {
		t.Fatalf("unknown project: %d", code)
	}

	srv, proj = devServerFixture(t, map[string]string{"app/package.json": `{"devDependencies":{"vite":"6"}}`})
	code, st := getDevServer(t, srv, proj.ID)
	if code != 200 || st.State != devserver.StateWaiting || st.Dir != "app" || st.Message == "" {
		t.Fatalf("project without node_modules: %d %+v", code, st)
	}
}

func TestDevServerEndpointRefusesDeletingProject(t *testing.T) {
	srv, proj := devServerFixture(t, map[string]string{"package.json": `{"devDependencies":{"vite":"6"}}`})
	srv.Runner.mu.Lock()
	srv.Runner.deleting[proj.ID] = true
	srv.Runner.mu.Unlock()
	if code, _ := getDevServer(t, srv, proj.ID); code != http.StatusConflict {
		t.Fatalf("status %d, want 409", code)
	}
}

func TestDeleteProjectStopsItsDevServer(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	srv, proj := devServerFixture(t, map[string]string{
		"package.json":           `{"devDependencies":{"vite":"6"}}`,
		"node_modules/.bin/vite": fakeVite,
	})
	var st devserver.Status
	for deadline := time.Now().Add(15 * time.Second); st.State != devserver.StateRunning; time.Sleep(20 * time.Millisecond) {
		_, st = getDevServer(t, srv, proj.ID)
		if time.Now().After(deadline) {
			t.Fatalf("dev server never ran: %+v", st)
		}
	}
	u, _ := url.Parse(st.URL)
	if err := srv.Runner.DeleteProject(proj); err != nil {
		t.Fatal(err)
	}
	if c, err := net.DialTimeout("tcp", u.Host, 200*time.Millisecond); err == nil {
		c.Close()
		t.Fatal("dev server survived project deletion")
	}
}
