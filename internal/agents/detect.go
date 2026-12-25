package agents

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Status is what was found on this Mac for one agent.
type Status struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Bin       string `json:"bin,omitempty"`
	Version   string `json:"version,omitempty"`
	Install   string `json:"install"`
	Docs      string `json:"docs"`
}

// Detector finds installed agents and caches the result.
type Detector struct {
	// PiBin overrides the pi executable (the daemon's --pi flag).
	PiBin string
	// Environ supplies the environment agents run in; nil uses LoginEnv.
	Environ func() []string

	mu    sync.Mutex
	env   []string
	found []Status
}

// List reports every supported agent. refresh looks again, for example after
// the user installed one.
func (d *Detector) List(ctx context.Context, refresh bool) []Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.load(ctx, refresh)
	return append([]Status(nil), d.found...)
}

// Resolve returns an installed agent's executable and environment.
func (d *Detector) Resolve(ctx context.Context, id string) (Agent, string, []string, error) {
	agent, ok := Lookup(id)
	if !ok {
		return Agent{}, "", nil, fmt.Errorf("unknown agent %q", id)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.load(ctx, false)
	bin := d.find(agent)
	if bin == "" {
		return Agent{}, "", nil, fmt.Errorf("%s is not installed. Install it with: %s", agent.Name, agent.Install)
	}
	return agent, bin, append([]string(nil), d.env...), nil
}

func (d *Detector) load(ctx context.Context, refresh bool) {
	if d.env == nil || refresh {
		environ := d.Environ
		if environ == nil {
			environ = LoginEnv
		}
		d.env = environ()
		d.found = nil
	}
	if d.found != nil {
		return
	}
	d.found = make([]Status, len(All))
	var wg sync.WaitGroup
	for i, a := range All {
		bin := d.find(a)
		d.found[i] = Status{ID: a.ID, Name: a.Name, Installed: bin != "", Bin: bin, Install: a.Install, Docs: a.Docs}
		if bin == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.found[i].Version = version(ctx, bin, d.env)
		}()
	}
	wg.Wait()
}

func (d *Detector) find(a Agent) string {
	if a.bin == "pi" && d.PiBin != "" {
		if abs, err := filepath.Abs(d.PiBin); err == nil && executable(abs) {
			return abs
		}
		return ""
	}
	for _, dir := range filepath.SplitList(lookup(d.env, "PATH")) {
		if !filepath.IsAbs(dir) {
			continue // agents start in the project; never resolve against it
		}
		if p := filepath.Join(dir, a.bin); executable(p) {
			return p
		}
	}
	return ""
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

var versionNumber = regexp.MustCompile(`\d+\.\d+[0-9A-Za-z.+-]*`)

func version(ctx context.Context, bin string, env []string) string {
	out := output(ctx, 6*time.Second, env, bin, "--version")
	return strings.TrimRight(versionNumber.FindString(string(out)), ".")
}

// output runs a short command in its own session: an interactive shell or CLI
// must never take over the terminal the daemon was started from.
func output(ctx context.Context, timeout time.Duration, env []string, bin string, args ...string) []byte {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	cmd.Dir = os.TempDir()
	cmd.WaitDelay = 500 * time.Millisecond
	detach(cmd)
	out, _ := cmd.Output()
	return out
}

const envMarker = "__PIDESIGNER_ENV__"

// LoginEnv returns the environment the user's terminal would give a CLI. Apps
// opened from Finder do not inherit it, so PATH entries from nvm, Homebrew or
// an installer (and variables such as API keys the CLIs read) would be missing.
func LoginEnv() []string {
	env := map[string]string{}
	merge := func(entries []string) {
		for _, e := range entries {
			k, v, ok := strings.Cut(e, "=")
			switch k {
			case "", "PWD", "OLDPWD", "SHLVL", "_": // describes that shell, not ours
				continue
			}
			if ok {
				env[k] = v
			}
		}
	}
	merge(os.Environ())
	daemonPath := env["PATH"]
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/zsh"
	}
	out := output(context.Background(), 6*time.Second, os.Environ(), shell, "-ilc", "printf "+envMarker+"; /usr/bin/env -0")
	if _, after, ok := bytes.Cut(out, []byte(envMarker)); ok {
		merge(strings.Split(string(after), "\x00"))
	}
	env["PATH"] = searchPath(env["PATH"], daemonPath)
	// Finder gives apps no locale; without one CLIs fall back to ASCII.
	if env["LANG"] == "" && env["LC_ALL"] == "" {
		env["LANG"] = "en_US.UTF-8"
	}
	return flatten(env)
}

// searchPath joins PATHs with the directories agent installers use.
func searchPath(paths ...string) string {
	if home, err := os.UserHomeDir(); err == nil {
		for _, dir := range []string{".local/bin", ".bun/bin", ".opencode/bin", ".pi/agent/bin", ".npm-global/bin"} {
			paths = append(paths, filepath.Join(home, dir))
		}
	}
	paths = append(paths, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin")
	seen := map[string]bool{}
	var out []string
	for _, dir := range filepath.SplitList(strings.Join(paths, string(filepath.ListSeparator))) {
		if dir != "" && !seen[dir] {
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return strings.Join(out, string(filepath.ListSeparator))
}

// flatten renders a child environment. A daemon started from inside a Claude
// Code session must not make the CLIs it opens believe they belong to that
// session, so its per-session variables are dropped; user settings stay.
func flatten(env map[string]string) []string {
	_, nested := env["CLAUDECODE"]
	out := make([]string, 0, len(env))
	for k, v := range env {
		if nested && (k == "CLAUDECODE" || strings.HasPrefix(k, "CLAUDE_")) && k != "CLAUDE_CONFIG_DIR" && !strings.HasPrefix(k, "CLAUDE_CODE_USE_") {
			continue
		}
		out = append(out, k+"="+v)
	}
	return out
}

func lookup(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v
		}
	}
	return ""
}
