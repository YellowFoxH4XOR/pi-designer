package devserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// buildTimeout bounds one production build.
const buildTimeout = 90 * time.Second

// buildLocks serializes builds of one app: they write the same dist directory.
var buildLocks sync.Map

// Entry is the built page of the project's Vite app relative to the project
// root, or "" when the project has no Vite app. The file may not exist yet.
func Entry(projectRoot string) string {
	det, err := Detect(projectRoot)
	if err != nil || det.Dir == "" {
		return ""
	}
	return path.Join(det.Dir, "dist", "index.html")
}

// Build runs the project's own vite build when its sources are newer than the
// built page, so renders, saved versions and exports show the current app. It
// does nothing for projects without an installed Vite app. A failed build
// keeps the previous output and returns the tail of the build log.
func Build(ctx context.Context, projectRoot string) error {
	det, err := Detect(projectRoot)
	if err != nil {
		return err
	}
	if det.Dir == "" || !det.Ready {
		return nil
	}
	appDir := filepath.Join(projectRoot, filepath.FromSlash(det.Dir))
	lock, _ := buildLocks.LoadOrStore(appDir, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !stale(appDir) {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	bin := filepath.Join(appDir, "node_modules", ".bin")
	out := &tailBuffer{max: tailLines}
	cmd := exec.CommandContext(ctx, filepath.Join(bin, "vite"), "build", "--base", "./", "--logLevel", "warn")
	cmd.Dir = appDir
	cmd.Env = devEnv(os.Environ(), bin)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = time.Second
	setProcessGroup(cmd)
	cmd.Cancel = func() error { killProcessGroup(cmd); return nil }
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("the app build took longer than %s", buildTimeout)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("the app does not build: %s", firstNonBlank(out.String(), err.Error()))
	}
	return nil
}

func firstNonBlank(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

var errStale = errors.New("stale")

// stale reports whether any source file is newer than the built page.
func stale(appDir string) bool {
	built, err := os.Stat(filepath.Join(appDir, "dist", "index.html"))
	if err != nil {
		return true
	}
	return filepath.WalkDir(appDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != appDir && (d.Name() == "node_modules" || d.Name() == "dist" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(built.ModTime()) {
			return errStale
		}
		return nil
	}) != nil
}
