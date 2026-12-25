package api

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/akki/pidesigner/internal/agents"
	"github.com/akki/pidesigner/internal/devserver"
	"github.com/akki/pidesigner/internal/model"
	"github.com/akki/pidesigner/internal/project"
	"github.com/akki/pidesigner/internal/prompt"
	"github.com/akki/pidesigner/internal/terminal"
	"github.com/akki/pidesigner/internal/versions"
)

// ErrTerminalOpen rejects work that would race an agent in a terminal: the
// CLI can write files at any moment while it is open.
var ErrTerminalOpen = errors.New("An agent terminal is open in this project. Close the terminal first.")

// How often project files are checked while a terminal is open, and how long
// they must stay unchanged before they are saved as a version. CLIs give no
// reliable end-of-turn signal, and some repaint while idle, so settled files
// are what marks a finished change.
var (
	terminalScanInterval = 2 * time.Second
	terminalSettle       = 8 * time.Second
)

// TerminalRequest opens an agent CLI in a project.
type TerminalRequest struct {
	Agent          string `json:"agent"`
	ConversationID string `json:"conversationId,omitempty"`
	Prompt         string `json:"prompt,omitempty"`
	Viewport       string `json:"viewport,omitempty"`
}

func (r *Runner) terminals() *terminal.Manager { return r.cfg.Terminals }

// StartTerminal opens an agent CLI in the project's terminal. The terminal
// holds the project, so a delete or a restore cannot work on the same files.
func (r *Runner) StartTerminal(ctx context.Context, proj model.Project, req TerminalRequest) (terminal.Status, error) {
	agent, bin, env, err := r.cfg.Agents.Resolve(ctx, req.Agent)
	if err != nil {
		return terminal.Status{}, err
	}
	conv, err := r.store.GetConversation(req.ConversationID)
	if err != nil || conv.ProjectID != proj.ID {
		return terminal.Status{}, fmt.Errorf("conversation does not belong to this project")
	}

	r.mu.Lock()
	switch {
	case r.shuttingDown:
		err = terminal.ErrClosed
	case r.deleting[proj.ID]:
		err = fmt.Errorf("this project is being deleted")
	case r.restoring[proj.ID]:
		err = fmt.Errorf("a version of this project is being restored")
	case r.active[proj.ID]:
		err = terminal.ErrRunning
	default:
		r.active[proj.ID] = true
		r.wg.Add(1)
	}
	r.mu.Unlock()
	if err != nil {
		return terminal.Status{}, err
	}
	release := func() {
		r.mu.Lock()
		delete(r.active, proj.ID)
		r.mu.Unlock()
		r.wg.Done()
	}

	session, err := r.openTerminal(proj, req, agent, bin, env)
	if err != nil {
		release()
		return terminal.Status{}, err
	}
	go func() {
		defer release()
		r.recordTerminal(proj.ID, agent.Name, session)
	}()
	return session.Status(), nil
}

func (r *Runner) openTerminal(proj model.Project, req TerminalRequest, agent agents.Agent, bin string, env []string) (*terminal.Session, error) {
	pm := project.New(proj.Dir)
	piTools := agent.ID == agents.Pi
	instructions, err := r.systemPrompt(proj, prompt.Terminal{PiTools: piTools, Renderer: r.cfg.Renderer})
	if err != nil {
		return nil, err
	}
	if err := pm.Write(agents.InstructionsPath, instructions); err != nil {
		return nil, fmt.Errorf("write design instructions: %w", err)
	}

	sessionDir := filepath.Join(r.cfg.SessionDir, req.ConversationID)
	launch := agents.Launch{
		Instructions:   filepath.Join(proj.Dir, filepath.FromSlash(agents.InstructionsPath)),
		ConversationID: req.ConversationID,
		SessionDir:     sessionDir,
		Extension:      r.cfg.Extension,
		ReadDirs:       r.readDirs(),
	}
	if piTools {
		env = append(env, "PIDESIGNER_RENDER_DIR="+filepath.Join(r.cfg.RenderDir, proj.ID), "PIDESIGNER_RENDERER="+r.cfg.Renderer)
		if r.catalog.Libraries != nil {
			env = append(env, "PIDESIGNER_LIBRARY_DIR="+r.catalog.Libraries.Dir)
		}
	}

	text := strings.TrimSpace(req.Prompt)
	started := filepath.Join(sessionDir, "terminal-"+agent.ID)
	if text != "" {
		turn := prompt.TurnInput{Prompt: text, Viewport: req.Viewport}
		// A CLI that has not worked in this conversation yet is told what was
		// asked before; one that resumes its own session already knows.
		if !agent.Resumes() || !exists(started) && !(piTools && hasSession(filepath.Join(sessionDir, "pi"))) {
			if messages, err := r.store.ListMessages(req.ConversationID); err == nil {
				turn.Transcript = replayMessages(messages)
			}
		}
		launch.Prompt = prompt.Turn(turn)
	}
	// Keep what the user has now restorable, whatever the agent does next.
	r.checkpoint(proj.ID, "Before "+agent.Name, 0)

	session, err := r.cfg.Terminals.Start(terminal.Options{
		ProjectID: proj.ID, ConversationID: req.ConversationID,
		Agent: agent.ID, AgentName: agent.Name,
		Dir: proj.Dir, Bin: bin, Args: agent.Args(launch), Env: env,
	})
	if err != nil {
		return nil, fmt.Errorf("%s could not start: %w", agent.Name, err)
	}
	if text != "" {
		if err := os.MkdirAll(sessionDir, 0o755); err == nil {
			_ = os.WriteFile(started, nil, 0o600)
		}
		r.saveTerminalPrompt(req.ConversationID, text)
	}
	_ = r.store.TouchProject(proj.ID)
	return session, nil
}

// StopTerminal closes the project's terminal and returns once its last changes
// are saved and the project is free for other work.
func (r *Runner) StopTerminal(projectID string) {
	session := r.cfg.Terminals.Get(projectID)
	if session == nil {
		return
	}
	session.Stop()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		r.mu.Lock()
		held := r.active[projectID]
		r.mu.Unlock()
		if !held {
			return
		}
	}
}

// SubmitTerminal types a prompt into the project's open terminal.
func (r *Runner) SubmitTerminal(proj model.Project, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Errorf("prompt is empty")
	}
	session := r.cfg.Terminals.Get(proj.ID)
	if session == nil || !session.Running() {
		return terminal.ErrExited
	}
	status := session.Status()
	sent := text
	// A CLI opened without a prompt has not been shown the instructions yet.
	started := filepath.Join(r.cfg.SessionDir, status.ConversationID, "terminal-"+status.Agent)
	if agent, ok := agents.Lookup(status.Agent); ok && !agent.ReadsInstructions() && !exists(started) {
		sent = agents.Preamble + text
	}
	if err := session.Submit(sent); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(started), 0o755); err == nil {
		_ = os.WriteFile(started, nil, 0o600)
	}
	r.saveTerminalPrompt(status.ConversationID, text)
	return nil
}

// saveTerminalPrompt keeps the user's side of the conversation. The answer
// lives in the CLI's own session.
func (r *Runner) saveTerminalPrompt(conversationID, text string) {
	_ = r.store.AppendMessage(model.Message{
		ID: newID("msg"), ConversationID: conversationID,
		Role: model.RoleUser, Content: text, CreatedAt: time.Now(),
	})
}

// recordTerminal keeps one version per request. It is saved when the project's
// files have changed and settled, updated while the agent goes on working (it
// pauses to look at renders), and saved once more when the terminal closes.
func (r *Runner) recordTerminal(projectID, agentName string, session *terminal.Session) {
	proj, err := r.store.GetProject(projectID)
	if err != nil {
		<-session.Done()
		return
	}
	ticker := time.NewTicker(terminalScanInterval)
	defer ticker.Stop()
	last := fingerprint(proj.Dir)
	saved, changedAt := last, time.Now()
	requests, version := session.Requests(), 0
	for {
		select {
		case <-session.Done():
			if session.Requests() != requests {
				version = 0
			}
			r.checkpoint(projectID, agentName, version)
			return
		case <-ticker.C:
			asked := session.Requests()
			now := fingerprint(proj.Dir)
			if asked != requests {
				// Finish the last request's version if its edits had not settled.
				// Otherwise it is already saved, and a change seen only now
				// belongs to the new request.
				if last != saved {
					r.checkpoint(projectID, agentName, version)
					saved, last = now, now
				}
				requests, version = asked, 0
			}
			if now != last {
				last, changedAt = now, time.Now()
				continue
			}
			if now != saved && time.Since(changedAt) >= terminalSettle {
				version = r.checkpoint(projectID, agentName, version)
				saved = now
			}
		}
	}
}

// checkpoint refreshes the entry file and records a version if files changed,
// updating version replace unless it is 0. It returns the version to update next.
func (r *Runner) checkpoint(projectID, label string, replace int) int {
	proj, err := r.store.GetProject(projectID)
	if err != nil {
		return replace
	}
	pm := project.New(proj.Dir)
	// An unfinished app may not build; its sources are still saved.
	_ = devserver.Build(r.builds, proj.Dir)
	if entry := pm.FindEntryFile(); entry != "" && entry != proj.EntryFile {
		proj.EntryFile = entry
		_ = r.store.UpdateProject(proj)
	}
	if r.cfg.Versions != nil {
		if v, created, err := r.cfg.Versions.Snapshot(proj.ID, pm, versions.Meta{Label: label, Entry: proj.EntryFile, Replace: replace}); err == nil && created {
			replace = v.N
		}
	}
	r.hub.NotifyProjectChanged(proj.ID)
	return replace
}

// fingerprint identifies the state of a project's files without reading them.
func fingerprint(dir string) string {
	h := fnv.New128a()
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", ".git", ".pi", ".pidesigner", "__pycache__":
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil {
			fmt.Fprintf(h, "%s\x00%d\x00%d\x00", path, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return hex.EncodeToString(h.Sum(nil))
}

// readDirs are the catalog directories the instructions refer to.
func (r *Runner) readDirs() []string {
	dirs := []string{}
	if root, err := filepath.Abs(r.catalog.Root); err == nil {
		dirs = append(dirs, root)
	}
	if r.catalog.Knowledge != nil {
		if dir, err := filepath.Abs(r.catalog.Knowledge.Dir); err == nil {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	list := []agents.Status{}
	if s.Runner.cfg.Agents != nil {
		list = s.Runner.cfg.Agents.List(r.Context(), r.URL.Query().Get("recheck") == "1")
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": list})
}

// terminalProject resolves the project of a terminal route.
func (s *Server) terminalProject(w http.ResponseWriter, r *http.Request) (model.Project, bool) {
	proj, _, ok := s.resolveProject(w, r)
	if !ok {
		return proj, false
	}
	if s.Runner.terminals() == nil || s.Runner.cfg.Agents == nil {
		writeErr(w, http.StatusServiceUnavailable, "Agent terminals are unavailable")
		return proj, false
	}
	return proj, true
}

func (s *Server) handleTerminal(w http.ResponseWriter, r *http.Request) {
	if proj, ok := s.terminalProject(w, r); ok {
		writeJSON(w, http.StatusOK, s.Runner.terminals().Status(proj.ID))
	}
}

func (s *Server) handleStartTerminal(w http.ResponseWriter, r *http.Request) {
	proj, ok := s.terminalProject(w, r)
	if !ok {
		return
	}
	var req TerminalRequest
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ConversationID == "" {
		id, err := s.latestConversation(proj.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.ConversationID = id
	}
	status, err := s.Runner.StartTerminal(r.Context(), proj, req)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, status)
}

func (s *Server) handleStopTerminal(w http.ResponseWriter, r *http.Request) {
	proj, ok := s.terminalProject(w, r)
	if !ok {
		return
	}
	s.Runner.StopTerminal(proj.ID)
	writeJSON(w, http.StatusOK, s.Runner.terminals().Status(proj.ID))
}

func (s *Server) handleTerminalPrompt(w http.ResponseWriter, r *http.Request) {
	proj, ok := s.terminalProject(w, r)
	if !ok {
		return
	}
	var req struct {
		Prompt string `json:"prompt"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.Runner.SubmitTerminal(proj, req.Prompt); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]bool{"sent": true})
}

// handleTerminalWS mirrors the project's terminal to a page.
func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	proj, ok := s.terminalProject(w, r)
	if !ok {
		return
	}
	session := s.Runner.terminals().Get(proj.ID)
	if session == nil {
		writeErr(w, http.StatusNotFound, "No terminal is open in this project")
		return
	}
	session.ServeWS(w, r)
}
