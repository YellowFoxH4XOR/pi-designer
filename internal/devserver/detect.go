// Package devserver runs a project's Vite dev server so the canvas can show a
// bundler-based app live, with hot module replacement, instead of the static
// files the preview hub serves.
//
// The daemon only ever starts the project's own node_modules/.bin/vite, bound
// to a free loopback port, in its own process group. It never installs
// dependencies: the agent runs npm install, and until it has the status is
// "waiting".
package devserver

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"strings"
)

// Detection is where a project's Vite app lives and whether it can start.
type Detection struct {
	// Dir is the slash-separated app directory relative to the project root:
	// "." for the root itself. Empty when the project has no Vite app.
	Dir string
	// Ready reports that <Dir>/node_modules/.bin/vite resolves to a file
	// inside the project root (a link that leaves the root does not count).
	Ready bool
}

// Detect finds the project's Vite app: the project root when its package.json
// depends on vite, otherwise the first direct child directory (alphabetically,
// skipping node_modules and dot directories) whose package.json does. All
// access is confined to the project root with os.Root.
func Detect(projectRoot string) (Detection, error) {
	root, err := os.OpenRoot(projectRoot)
	if err != nil {
		return Detection{}, err
	}
	defer root.Close()

	dir := ""
	if usesVite(root, ".") {
		dir = "."
	} else {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return Detection{}, err
		}
		for _, e := range entries { // sorted by name
			name := e.Name()
			// A symlinked directory reports as a link, not a directory, so
			// it is never followed out of the project.
			if !e.IsDir() || name == "node_modules" || strings.HasPrefix(name, ".") {
				continue
			}
			if usesVite(root, name) {
				dir = name
				break
			}
		}
	}
	if dir == "" {
		return Detection{}, nil
	}
	info, err := root.Stat(path.Join(dir, "node_modules", ".bin", "vite"))
	return Detection{Dir: dir, Ready: err == nil && info.Mode().IsRegular()}, nil
}

// usesVite reports whether dir/package.json lists vite as a dependency.
func usesVite(root *os.Root, dir string) bool {
	data, err := root.ReadFile(path.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Dependencies    map[string]json.RawMessage `json:"dependencies"`
		DevDependencies map[string]json.RawMessage `json:"devDependencies"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return false
	}
	_, dep := pkg.Dependencies["vite"]
	_, dev := pkg.DevDependencies["vite"]
	return dep || dev
}
