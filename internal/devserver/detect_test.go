package devserver

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const viteDev = `{"devDependencies":{"vite":"^6.0.0"}}`

func TestDetect(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"none", map[string]string{"index.html": "<p>hi</p>"}, ""},
		{"root", map[string]string{"package.json": viteDev}, "."},
		{"dependencies", map[string]string{"package.json": `{"dependencies":{"vite":"6"}}`}, "."},
		{"child", map[string]string{"app/package.json": viteDev}, "app"},
		{"root wins over child", map[string]string{"package.json": viteDev, "app/package.json": viteDev}, "."},
		{"first child alphabetically", map[string]string{"web/package.json": viteDev, "site/package.json": viteDev}, "site"},
		{"non-vite root falls to child", map[string]string{"package.json": `{"dependencies":{"react":"19"}}`, "app/package.json": viteDev}, "app"},
		{"node_modules skipped", map[string]string{"node_modules/app/package.json": viteDev}, ""},
		{"dot dirs skipped", map[string]string{".cache/package.json": viteDev}, ""},
		{"grandchildren ignored", map[string]string{"a/b/package.json": viteDev}, ""},
		{"vite elsewhere in package.json ignored", map[string]string{"package.json": `{"scripts":{"dev":"vite"}}`}, ""},
		{"invalid package.json", map[string]string{"package.json": `{`}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range c.files {
				write(t, root, rel, content)
			}
			got, err := Detect(root)
			if err != nil {
				t.Fatal(err)
			}
			if got.Dir != c.want {
				t.Fatalf("Dir = %q, want %q", got.Dir, c.want)
			}
			if got.Ready {
				t.Fatal("Ready without node_modules/.bin/vite")
			}
		})
	}
}

func TestDetectReadyNeedsViteBin(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/package.json", viteDev)
	write(t, root, "app/node_modules/vite/bin/vite.js", "")
	if err := os.MkdirAll(filepath.Join(root, "app/node_modules/.bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if d, _ := Detect(root); d.Ready {
		t.Fatal("ready before the vite bin exists")
	}
	// npm installs .bin/vite as a relative link inside node_modules.
	if err := os.Symlink("../vite/bin/vite.js", filepath.Join(root, "app/node_modules/.bin/vite")); err != nil {
		t.Fatal(err)
	}
	if d, _ := Detect(root); d.Dir != "app" || !d.Ready {
		t.Fatalf("Detect = %+v, want ready app", d)
	}
}

func TestDetectRejectsViteBinEscapingTheRoot(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "vite", "#!/bin/sh\n")
	root := t.TempDir()
	write(t, root, "app/package.json", viteDev)
	if err := os.MkdirAll(filepath.Join(root, "app/node_modules/.bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "vite"), filepath.Join(root, "app/node_modules/.bin/vite")); err != nil {
		t.Fatal(err)
	}
	if d, _ := Detect(root); d.Dir != "app" || d.Ready {
		t.Fatalf("Detect = %+v, want app but not ready for a link leaving the project", d)
	}

	// A node_modules directory that is itself a link out of the project.
	root2 := t.TempDir()
	write(t, root2, "package.json", viteDev)
	write(t, outside, ".bin/vite", "#!/bin/sh\n")
	if err := os.Symlink(outside, filepath.Join(root2, "node_modules")); err != nil {
		t.Fatal(err)
	}
	if d, _ := Detect(root2); d.Dir != "." || d.Ready {
		t.Fatalf("Detect = %+v, want root but not ready for node_modules leaving the project", d)
	}
}

func TestDetectIgnoresChildDirectoryLinkedOutside(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "package.json", viteDev)
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "app")); err != nil {
		t.Fatal(err)
	}
	if d, _ := Detect(root); d.Dir != "" {
		t.Fatalf("Detect = %+v, want none", d)
	}
}
