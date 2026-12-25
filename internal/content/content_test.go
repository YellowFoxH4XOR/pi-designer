package content

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestDesignSystemContextResolvesOnlyCatalogEntries(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "content")
	for dir, body := range map[string]string{
		filepath.Join(root, "design-systems", "calm"): "# Calm\n",
		filepath.Join(base, "outside"):                "# Outside\n",
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "DESIGN.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cat, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := cat.DesignSystemContext("calm")
	if err != nil || ctx.DesignMD != "# Calm\n" || ctx.Dir != filepath.Join(root, "design-systems", "calm") {
		t.Fatalf("catalog entry: %+v, %v", ctx, err)
	}
	for _, id := range []string{"../../outside", "../calm", "/etc"} {
		if ctx, err := cat.DesignSystemContext(id); err == nil {
			t.Fatalf("DesignSystemContext(%q) escaped the catalog: %+v", id, ctx)
		}
	}
}

// The vendored application workflows must load, and every reference they name
// must ship: a broken path would send the agent looking for a missing file.
func TestAppWorkflowsShipTheirReferences(t *testing.T) {
	c, err := Open("../../content")
	if err != nil {
		t.Fatal(err)
	}
	ref := regexp.MustCompile("`((?:\\.\\./[a-z-]+/)?references/[^`]+)`")
	for _, id := range []string{"web-app", "iphone-app", "android-app", "mac-app"} {
		sk, ok := c.Skill(id)
		if !ok || sk.Mode != "app" {
			t.Errorf("%s: loaded=%v mode=%q", id, ok, sk.Mode)
			continue
		}
		names := ref.FindAllStringSubmatch(readMaybe(filepath.Join(sk.Path, "SKILL.md")), -1)
		if len(names) == 0 {
			t.Errorf("%s names no references", id)
		}
		for _, m := range names {
			if readMaybe(filepath.Join(sk.Path, m[1])) == "" {
				t.Errorf("%s: %s is missing", id, m[1])
			}
		}
	}
}
