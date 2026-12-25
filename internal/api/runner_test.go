package api

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/akki/pidesigner/internal/project"
)

func TestRenderNamesCannotEscapeTheRenderDirectory(t *testing.T) {
	r := &Runner{cfg: RunnerConfig{RenderDir: "/data/renders"}}
	if got := r.RenderFile("proj_1", "1712345-mobile.png"); got != "/data/renders/proj_1/1712345-mobile.png" {
		t.Fatalf("valid render resolved to %q", got)
	}
	for _, name := range []string{"../pidesigner.db", "1-mobile.png/../../x", "x.png", "1-tablet.png"} {
		if got := r.RenderFile("proj_1", name); got != "" {
			t.Fatalf("%q resolved to %q", name, got)
		}
	}
}

func TestBuildArtifactResolvesNestedAndRootRelativeAssetsAndPreservesPNGBytes(t *testing.T) {
	root := t.TempDir()
	writeArtifactTestFile(t, root, "pages/deep/index.html", `<link href="theme.css?theme=dark#top"><link href="/assets/global.css?v=3"><script src="/scripts/app.js?module=1"></script><img src="../img/pixel.png?size=1#image"><a href="#section">section</a><img src="data:image/png;base64,AA=="><script src="https://cdn.example/app.js"></script><link href="//cdn.example/site.css">`)
	writeArtifactTestFile(t, root, "pages/deep/theme.css", `body{color:#222}`)
	writeArtifactTestFile(t, root, "theme.css", `body{color:red}`)
	writeArtifactTestFile(t, root, "assets/global.css", `body{margin:0}`)
	writeArtifactTestFile(t, root, "scripts/app.js", `console.log("ok")`)
	png := []byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10, 0, 0xff, 0x80}
	writeArtifactTestFile(t, root, "pages/img/pixel.png", string(png))

	bundle, err := BuildArtifact(project.New(root), "pages/deep/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if bundle.EntryFile != "pages/deep/index.html" {
		t.Fatalf("entry file = %q", bundle.EntryFile)
	}
	if got, ok := bundle.Files["pages/deep/theme.css"]; !ok || got.Content != `body{color:#222}` {
		t.Fatalf("nested sibling was not selected: %+v", got)
	}
	for _, name := range []string{"assets/global.css", "scripts/app.js", "pages/img/pixel.png"} {
		if _, ok := bundle.Files[name]; !ok {
			t.Errorf("artifact omitted %q", name)
		}
	}
	if len(bundle.Files) != 5 {
		t.Fatalf("artifact included unrelated or missing files: %v", bundle.Files)
	}

	encoded, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var roundTrip ArtifactBundle
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	entry := roundTrip.Files["pages/deep/index.html"]
	if entry.Encoding != "utf-8" || entry.MIMEType != "text/html" {
		t.Fatalf("HTML metadata = %+v", entry)
	}
	image := roundTrip.Files["pages/img/pixel.png"]
	if image.Encoding != "base64" || image.MIMEType != "image/png" {
		t.Fatalf("PNG metadata = %+v", image)
	}
	decoded, err := base64.StdEncoding.DecodeString(image.Content)
	if err != nil || string(decoded) != string(png) {
		t.Fatalf("PNG bytes did not round-trip: %x (%v)", decoded, err)
	}
}

func TestBuildArtifactReportsMissingEntryRelativeDependency(t *testing.T) {
	root := t.TempDir()
	writeArtifactTestFile(t, root, "pages/index.html", `<link href="theme.css?v=1">`)
	writeArtifactTestFile(t, root, "theme.css", `body{color:red}`)
	_, err := BuildArtifact(project.New(root), "pages/index.html")
	if err == nil || !strings.Contains(err.Error(), `pages/theme.css`) {
		t.Fatalf("missing nested dependency error = %v", err)
	}
}

func TestBuildArtifactIgnoresScriptCodeCommentsAndDataAttributes(t *testing.T) {
	root := t.TempDir()
	writeArtifactTestFile(t, root, "index.html", `<!-- <img src="old.png"> -->
<img data-src="lazy/missing.png" src="hero.png">
<script src="app.js"></script>
<script>const img = new Image(); img.src = "generated/missing.png"; el.innerHTML = '<a href="nope.html">';</script>`)
	writeArtifactTestFile(t, root, "hero.png", "png")
	writeArtifactTestFile(t, root, "app.js", "1")
	bundle, err := BuildArtifact(project.New(root), "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Files) != 3 {
		t.Fatalf("artifact files = %v", bundle.Files)
	}
	for _, name := range []string{"hero.png", "app.js"} {
		if _, ok := bundle.Files[name]; !ok {
			t.Errorf("artifact omitted %q", name)
		}
	}
}

func writeArtifactTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
