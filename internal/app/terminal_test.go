package app

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/akki/pidesigner/internal/model"
	"github.com/akki/pidesigner/internal/terminal"
)

func TestAgentTerminalOwnsTheProjectAndRecordsItsWork(t *testing.T) {
	fixture, err := filepath.Abs("../../scripts/fixtures/agent-cli.sh")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(fixture, filepath.Join(bin, "codex")); err != nil {
		t.Fatal(err)
	}
	a, err := Start(Options{DataDir: t.TempDir(), ContentDir: fixtureCatalog(t), PiBin: fixture,
		AgentEnviron: func() []string { return []string{"PATH=" + bin + ":/usr/bin:/bin"} }})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Shutdown(context.Background())

	var listed struct {
		Agents []struct {
			ID, Version string
			Installed   bool
		}
	}
	requestJSON(t, a.URL, "GET", "/api/agents", nil, &listed)
	found := map[string]bool{}
	for _, agent := range listed.Agents {
		found[agent.ID] = agent.Installed
	}
	if !found["codex"] || !found["pi"] || found["claude"] {
		t.Fatalf("agents = %+v", listed.Agents)
	}
	var prefs map[string]string
	if requestJSON(t, a.URL, "PUT", "/api/preferences", map[string]string{"agent": "codex"}, &prefs) != 200 || prefs["agent"] != "codex" {
		t.Fatalf("preferences = %v", prefs)
	}
	if requestJSON(t, a.URL, "PUT", "/api/preferences", map[string]string{"agent": "../sh"}, nil) != 400 {
		t.Fatal("an unknown agent was accepted")
	}

	var p struct {
		Project        model.Project `json:"project"`
		ConversationID string        `json:"conversationId"`
	}
	if requestJSON(t, a.URL, "POST", "/api/projects", map[string]string{"name": "Terminal"}, &p) != 201 {
		t.Fatal("create")
	}
	project := "/api/projects/" + p.Project.ID
	if requestJSON(t, a.URL, "POST", project+"/terminal", map[string]string{"agent": "claude", "prompt": "x"}, nil) != 409 {
		t.Fatal("started an agent that is not installed")
	}
	var status terminal.Status
	if code := requestJSON(t, a.URL, "POST", project+"/terminal", map[string]string{"agent": "codex", "prompt": "Make BUILD_PAGE", "viewport": "mobile"}, &status); code != 201 || status.State != "running" {
		t.Fatalf("start = %d %+v", code, status)
	}

	// A page from another origin must not reach the terminal.
	ws := "ws" + strings.TrimPrefix(a.URL, "http") + project + "/terminal/ws"
	for _, origin := range []string{"http://evil.example", "null", "http://127.0.0.1:1"} {
		if conn, _, err := websocket.Dial(context.Background(), ws, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {origin}}}); err == nil {
			conn.CloseNow()
			t.Fatalf("origin %q opened the terminal", origin)
		}
	}
	conn, _, err := websocket.Dial(context.Background(), ws, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {a.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	output := ""
	waitFor := func(want string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for !strings.Contains(output, want) {
			kind, b, err := conn.Read(ctx)
			if err != nil {
				t.Fatalf("waiting for %q: %v in %q", want, err, output)
			}
			if kind == websocket.MessageBinary {
				output += string(b)
			}
		}
	}
	waitFor("WROTE index.html")
	if !strings.Contains(output, "Mobile frame") || !strings.Contains(output, ".pidesigner/instructions.md") {
		t.Fatalf("opening message = %q", output)
	}
	stored, err := a.Store.GetProject(p.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	instructions, err := os.ReadFile(filepath.Join(stored.Dir, ".pidesigner", "instructions.md"))
	if err != nil || !strings.Contains(string(instructions), "Terminal session") {
		t.Fatalf("instructions: %v", err)
	}

	// Nothing else may change the files while the terminal is open.
	for _, blocked := range []struct{ method, path string }{{"POST", "/terminal"}, {"DELETE", ""}, {"POST", "/versions/1/restore"}} {
		body := map[string]string{"agent": "codex"}
		if code := requestJSON(t, a.URL, blocked.method, project+blocked.path, body, nil); code != 409 {
			t.Errorf("%s %s while the terminal is open = %d", blocked.method, blocked.path, code)
		}
	}
	var activity struct {
		Activities []struct {
			RunID, ProjectName, ConversationID, Status, Label string
			StartedAt                                         int64
		}
	}
	requestJSON(t, a.URL, "GET", "/api/activity", nil, &activity)
	if len(activity.Activities) != 1 || activity.Activities[0].ProjectName != "Terminal" || activity.Activities[0].Status != "running" || activity.Activities[0].Label != "Codex is open" || activity.Activities[0].ConversationID != p.ConversationID || activity.Activities[0].StartedAt == 0 {
		t.Fatalf("activity = %+v", activity)
	}

	if requestJSON(t, a.URL, "POST", project+"/terminal/prompt", map[string]string{"prompt": "make it blue"}, nil) != 202 {
		t.Fatal("follow-up")
	}
	waitFor("make it blue")
	messages, err := a.Store.ListMessages(p.ConversationID)
	if err != nil || len(messages) != 2 || messages[0].Content != "Make BUILD_PAGE" || messages[1].Content != "make it blue" {
		t.Fatalf("messages = %+v %v", messages, err)
	}

	if requestJSON(t, a.URL, "DELETE", project+"/terminal", nil, &status) != 200 || status.State != "exited" {
		t.Fatalf("stop = %+v", status)
	}
	if requestJSON(t, a.URL, "GET", "/api/activity", nil, &activity); len(activity.Activities) != 0 {
		t.Fatalf("activity after closing = %+v", activity)
	}
	var history struct {
		Versions []struct {
			Label string
			Files []string
		}
	}
	requestJSON(t, a.URL, "GET", project+"/versions", nil, &history)
	if len(history.Versions) != 1 || history.Versions[0].Label != "Codex" || strings.Join(history.Versions[0].Files, ",") != "index.html" {
		t.Fatalf("versions = %+v", history.Versions)
	}
	if got, _ := a.Store.GetProject(p.Project.ID); got.EntryFile != "index.html" {
		t.Fatalf("entry = %q", got.EntryFile)
	}
	// Reopening replays the earlier request to a CLI that cannot resume.
	if requestJSON(t, a.URL, "POST", project+"/terminal", map[string]string{"agent": "codex", "prompt": "again"}, &status) != 201 {
		t.Fatal("the project was not released")
	}
	requestJSON(t, a.URL, "DELETE", project+"/terminal", nil, nil)
	if code := requestJSON(t, a.URL, "DELETE", project, nil, nil); code != 200 {
		t.Fatalf("delete after closing = %d", code)
	}
}
