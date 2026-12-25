package devserver

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// buildingVite stands in for "vite build": it logs the call and writes the page.
const buildingVite = `#!/usr/bin/env node
const fs = require('fs');
fs.appendFileSync('builds.log', process.argv.slice(2).join(' ') + '\n');
fs.mkdirSync('dist', { recursive: true });
fs.writeFileSync('dist/index.html', '<p>built</p>');
const t = new Date(Date.now() + 5000);
fs.utimesSync('dist/index.html', t, t);
`

func TestBuildRunsOnlyWhenSourcesChanged(t *testing.T) {
	root, app := projectWithVite(t, buildingVite)
	write(t, root, "app/src/App.tsx", "export default () => null")
	log := filepath.Join(app, "builds.log")
	for range 2 {
		if err := Build(context.Background(), root); err != nil {
			t.Fatal(err)
		}
	}
	if n := countLines(t, log); n != 1 {
		t.Fatalf("built %d times, want 1", n)
	}
	if got := Entry(root); got != "app/dist/index.html" {
		t.Fatalf("entry = %q", got)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(app, "src", "App.tsx"), later, later); err != nil {
		t.Fatal(err)
	}
	if err := Build(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	if n := countLines(t, log); n != 2 {
		t.Fatalf("changed sources built %d times, want 2", n)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "build --base ./") {
		t.Fatalf("args: %s", b)
	}
}

func TestBuildFailureReportsTheLogAndKeepsTheLastPage(t *testing.T) {
	root, _ := projectWithVite(t, crashingVite)
	write(t, root, "app/dist/index.html", "<p>last good</p>")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(root, "app/dist/index.html"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := Build(context.Background(), root); err == nil || !strings.Contains(err.Error(), "cannot resolve ./missing") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "app/dist/index.html")); string(b) != "<p>last good</p>" {
		t.Fatalf("previous page lost: %q", b)
	}
}

func TestBuildStopsWithItsContext(t *testing.T) {
	root, _ := projectWithVite(t, "#!/usr/bin/env node\nsetInterval(() => {}, 1000);\n")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := Build(ctx, root); err == nil {
		t.Fatal("canceled build reported success")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("build outlived its context by %s", took)
	}
}

func TestBuildIgnoresOtherProjects(t *testing.T) {
	root := t.TempDir()
	write(t, root, "index.html", "<p>static</p>")
	if err := Build(context.Background(), root); err != nil || Entry(root) != "" {
		t.Fatalf("static project: %v %q", err, Entry(root))
	}
	write(t, root, "package.json", viteDev) // not installed yet
	if err := Build(context.Background(), root); err != nil {
		t.Fatal(err)
	}
}
