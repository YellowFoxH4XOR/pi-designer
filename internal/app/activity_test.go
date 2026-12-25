package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/akki/pidesigner/internal/model"
)

// startFixtureAgent boots a daemon whose Codex is the fixture CLI and has it
// build a page in a new project.
func startFixtureAgent(t *testing.T, data string) (*App, model.Project) {
	t.Helper()
	fixture, err := filepath.Abs("../../scripts/fixtures/agent-cli.sh")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(fixture, filepath.Join(bin, "codex")); err != nil {
		t.Fatal(err)
	}
	a, err := Start(Options{DataDir: data, ContentDir: fixtureCatalog(t),
		AgentEnviron: func() []string { return []string{"PATH=" + bin + ":/usr/bin:/bin"} }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Shutdown(context.Background()) })
	var p struct {
		Project model.Project `json:"project"`
	}
	if requestJSON(t, a.URL, "POST", "/api/projects", map[string]string{"name": "Fixture"}, &p) != 201 {
		t.Fatal("create")
	}
	if requestJSON(t, a.URL, "POST", "/api/projects/"+p.Project.ID+"/terminal", map[string]string{"agent": "codex", "prompt": "BUILD_PAGE"}, nil) != 201 {
		t.Fatal("open terminal")
	}
	page := filepath.Join(data, "projects", p.Project.Slug, "index.html")
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(15 * time.Millisecond) {
		if b, err := os.ReadFile(page); err == nil && len(b) > 0 {
			return a, p.Project
		}
		if time.Now().After(deadline) {
			t.Fatal("the fixture agent wrote no page")
		}
	}
}

func TestQuitSavesAnOpenTerminalsWork(t *testing.T) {
	data := t.TempDir()
	a, proj := startFixtureAgent(t, data)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	reopened, err := Start(Options{DataDir: data, ContentDir: fixtureCatalog(t)})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Shutdown(context.Background())
	var history struct {
		Versions []struct{ Label string }
	}
	requestJSON(t, reopened.URL, "GET", "/api/projects/"+proj.ID+"/versions", nil, &history)
	if len(history.Versions) != 1 || history.Versions[0].Label != "Codex" {
		t.Fatalf("versions after quit = %+v", history.Versions)
	}
	if got, err := reopened.Store.GetProject(proj.ID); err != nil || got.EntryFile != "index.html" {
		t.Fatalf("entry after quit = %+v %v", got, err)
	}
}
