package api

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/akki/pidesigner/internal/model"
	"github.com/akki/pidesigner/internal/store"
	"github.com/akki/pidesigner/internal/terminal"
	"github.com/akki/pidesigner/internal/versions"
)

type quietHub struct{}

func (quietHub) NotifyProjectChanged(string) {}

func TestEachRequestKeepsOneVersion(t *testing.T) {
	interval, settle := terminalScanInterval, terminalSettle
	terminalScanInterval, terminalSettle = 20*time.Millisecond, 150*time.Millisecond
	defer func() { terminalScanInterval, terminalSettle = interval, settle }()

	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dir := filepath.Join(root, "p")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := st.CreateProject(model.Project{ID: "proj_1", Name: "P", Slug: "p", Dir: dir, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	history := &versions.Store{Root: filepath.Join(root, "versions")}
	terminals := terminal.NewManager()
	defer terminals.StopAll()
	r := NewRunner(st, nil, quietHub{}, RunnerConfig{Versions: history, Terminals: terminals})
	session, err := terminals.Start(terminal.Options{ProjectID: "proj_1", Dir: dir, Bin: "/bin/sleep", Args: []string{"60"}})
	if err != nil {
		t.Fatal(err)
	}
	recorded := make(chan struct{})
	go func() { r.recordTerminal("proj_1", "Claude Code", session); close(recorded) }()

	// Keep editing for longer than the settle time, then stop.
	time.Sleep(60 * time.Millisecond)
	for i := range 8 {
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte{byte('a' + i)}, 0o644); err != nil {
			t.Fatal(err)
		}
		time.Sleep(40 * time.Millisecond)
	}
	if all, _ := history.List("proj_1"); len(all) != 0 {
		t.Fatalf("saved %d versions in the middle of an edit", len(all))
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if all, _ := history.List("proj_1"); len(all) == 1 {
			if all[0].Label != "Claude Code" || !session.Running() {
				t.Fatalf("version = %+v", all[0])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("settled edits were not saved")
		}
		time.Sleep(20 * time.Millisecond)
	}
	page := filepath.Join(dir, "index.html")
	saved := func(count int, body string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			got, _, err := history.ReadFile("proj_1", count, "index.html")
			all, _ := history.List("proj_1")
			if err == nil && string(got) == body && len(all) == count {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%d versions, the last with %q; want %d with %q", len(all), got, count, body)
			}
		}
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(page, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The agent pauses to look at its work, then fixes it: still one request.
	write("fixed")
	saved(1, "fixed")
	// Approving a command is an answer, not a request.
	_ = session.Write([]byte("1\r"))
	write("approved")
	saved(1, "approved")
	// A new request keeps the finished design and starts another version.
	_ = session.Write([]byte("make it blue\r"))
	write("blue")
	saved(2, "blue")
	if got, _, _ := history.ReadFile("proj_1", 1, "index.html"); string(got) != "approved" {
		t.Fatalf("version 1 = %q after the next request", got)
	}
	// Edits that have not settled when the next request arrives are not lost.
	write("bluer")
	time.Sleep(2 * terminalScanInterval)
	_ = session.Write([]byte("now green\r"))
	saved(2, "bluer")
	write("green")
	time.Sleep(2 * terminalScanInterval)
	session.Stop()
	<-recorded
	saved(3, "green")
}
