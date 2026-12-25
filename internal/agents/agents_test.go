package agents

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func launch() Launch {
	return Launch{Prompt: "Build a page", Instructions: "/p/.pidesigner/instructions.md", ConversationID: "conv_1", SessionDir: "/s/conv_1", ReadDirs: []string{"/App Support/content"}}
}

func args(t *testing.T, id string, l Launch) []string {
	t.Helper()
	a, ok := Lookup(id)
	if !ok {
		t.Fatalf("no agent %q", id)
	}
	return a.Args(l)
}

func TestEveryAgentGetsThePromptAndInstructions(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, a := range All {
		got := a.Args(launch())
		last := got[len(got)-1]
		if !strings.HasSuffix(last, "Build a page") {
			t.Errorf("%s: prompt is not the final argument: %q", a.ID, got)
		}
		inFlags := strings.Contains(strings.Join(got[:len(got)-1], " "), "instructions.md")
		if inFlags == strings.HasPrefix(last, Preamble) {
			t.Errorf("%s: instructions must arrive exactly once: %q", a.ID, got)
		}
		empty := launch()
		empty.Prompt = ""
		if joined := strings.Join(a.Args(empty), " "); strings.Contains(joined, Preamble) || strings.HasSuffix(joined, "prompt") {
			t.Errorf("%s: opening without a prompt passed %q", a.ID, joined)
		}
	}
}

func TestNoAgentIsStartedWithItsPermissionPromptsDisabled(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, a := range All {
		for _, arg := range a.Args(launch()) {
			for _, bad := range []string{"dangerously", "yolo", "auto-approve", "allow-all", "bypassPermissions", "full-access"} {
				if strings.Contains(arg, bad) {
					t.Errorf("%s is started with %q", a.ID, arg)
				}
			}
		}
	}
}

func TestClaudeResumesOnlyASessionThatExists(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	first := args(t, "claude", launch())
	if first[0] != "--session-id" {
		t.Fatalf("first launch = %q", first)
	}
	dir := filepath.Join(config, "projects", "-p")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, first[1]+".jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if next := args(t, "claude", launch()); next[0] != "--resume" || next[1] != first[1] {
		t.Fatalf("second launch = %q", next)
	}
	other := launch()
	other.ConversationID = "conv_2"
	if got := args(t, "claude", other); got[1] == first[1] {
		t.Fatal("two conversations share a session")
	}
}

func TestDetectorFindsOnlyInstalledExecutables(t *testing.T) {
	bin := t.TempDir()
	fixture, err := os.ReadFile("../../scripts/fixtures/agent-cli.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), fixture, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "codex"), fixture, 0o644); err != nil { // not executable
		t.Fatal(err)
	}
	d := &Detector{Environ: func() []string { return []string{"PATH=relative:" + bin + ":/usr/bin:/bin"} }}
	find := func(id string) Status {
		list := d.List(context.Background(), false)
		return list[slices.IndexFunc(list, func(s Status) bool { return s.ID == id })]
	}
	if s := find("claude"); !s.Installed || s.Version != "9.8.7" || s.Bin != filepath.Join(bin, "claude") {
		t.Fatalf("claude = %+v", s)
	}
	if s := find("codex"); s.Installed {
		t.Fatalf("codex = %+v", s)
	}
	if _, _, _, err := d.Resolve(context.Background(), "codex"); err == nil || !strings.Contains(err.Error(), "npm install -g @openai/codex") {
		t.Fatalf("missing agent error = %v", err)
	}
	if err := os.Chmod(filepath.Join(bin, "codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	d.List(context.Background(), true)
	if s := find("codex"); !s.Installed {
		t.Fatal("checking again did not find a newly installed agent")
	}
}

func TestLoginEnvironmentComesFromTheShellWithoutNestedSessionMarkers(t *testing.T) {
	shell := filepath.Join(t.TempDir(), "shell")
	script := "#!/bin/sh\necho 'noise from a profile'\nexport PATH=/from/profile:$PATH FROM_PROFILE='a=b\nc'\neval \"$2\"\n"
	if err := os.WriteFile(shell, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", shell)
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("LANG", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "outer")
	t.Setenv("CLAUDE_CODE_USE_BEDROCK", "1")
	env := LoginEnv()
	if p := lookup(env, "PATH"); !strings.HasPrefix(p, "/from/profile:/usr/bin:/bin:") {
		t.Fatalf("PATH = %q", p)
	}
	if lookup(env, "FROM_PROFILE") != "a=b\nc" || lookup(env, "LANG") == "" || lookup(env, "CLAUDE_CODE_USE_BEDROCK") != "1" {
		t.Fatalf("environment = %q", env)
	}
	if lookup(env, "CLAUDECODE") != "" || lookup(env, "CLAUDE_CODE_SESSION_ID") != "" {
		t.Fatal("nested session markers reached the agent")
	}
	t.Setenv("SHELL", "/nonexistent")
	if p := lookup(LoginEnv(), "PATH"); !strings.Contains(p, "/opt/homebrew/bin") {
		t.Fatalf("fallback PATH = %q", p)
	}
}
