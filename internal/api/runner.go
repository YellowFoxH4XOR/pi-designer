package api

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/akki/pidesigner/internal/agents"
	"github.com/akki/pidesigner/internal/content"
	"github.com/akki/pidesigner/internal/devserver"
	"github.com/akki/pidesigner/internal/model"
	"github.com/akki/pidesigner/internal/prompt"
	"github.com/akki/pidesigner/internal/store"
	"github.com/akki/pidesigner/internal/terminal"
	"github.com/akki/pidesigner/internal/versions"
)

// Runner owns the agent terminals and keeps other work on a project's files out
// while one is open.
type Runner struct {
	store   *store.Store
	catalog *content.Catalog
	cfg     RunnerConfig
	hub     FileChangeNotifier

	mu           sync.Mutex
	wg           sync.WaitGroup
	shuttingDown bool
	active       map[string]bool // projects held by a terminal
	deleting     map[string]bool
	restoring    map[string]bool

	// builds is canceled at shutdown so an app build cannot delay it.
	builds     context.Context
	stopBuilds context.CancelFunc
}

// RunnerConfig locates the agent's persistent state and design tools.
type RunnerConfig struct {
	// SessionDir holds what πDesigner keeps per conversation, including pi's
	// session: SessionDir/<conversation id>/pi/.
	SessionDir string
	// RenderDir stores preview renders, one subdirectory per project.
	RenderDir string
	// Extension is πDesigner's pi extension (todo_write, library_docs, render_preview).
	Extension string
	// Renderer is the pidesigner-render executable; empty disables
	// render_preview.
	Renderer string
	// Versions keeps a snapshot of the project as agents edit it; nil disables
	// version history.
	Versions *versions.Store
	// DevServers is stopped before a deleted project's files are removed; nil
	// when live app previews are disabled.
	DevServers *devserver.Manager
	// Agents finds the agent CLIs that can run in a terminal.
	Agents *agents.Detector
	// Terminals runs them, at most one per project.
	Terminals *terminal.Manager
}

// FileChangeNotifier is notified when an agent changes project files.
type FileChangeNotifier interface {
	NotifyProjectChanged(projectID string)
}

// NewRunner creates a Runner.
func NewRunner(st *store.Store, cat *content.Catalog, hub FileChangeNotifier, cfg RunnerConfig) *Runner {
	builds, stopBuilds := context.WithCancel(context.Background())
	return &Runner{
		store:      st,
		catalog:    cat,
		cfg:        cfg,
		hub:        hub,
		active:     map[string]bool{},
		deleting:   map[string]bool{},
		restoring:  map[string]bool{},
		builds:     builds,
		stopBuilds: stopBuilds,
	}
}

// Shutdown closes every terminal and waits until its last changes are saved.
func (r *Runner) Shutdown() {
	r.mu.Lock()
	r.shuttingDown = true
	r.stopBuilds()
	r.mu.Unlock()
	if r.cfg.Terminals != nil {
		r.cfg.Terminals.StopAll()
	}
	r.wg.Wait() // finish writes before the app closes SQLite
}

// systemPrompt composes the project's design instructions for a CLI.
func (r *Runner) systemPrompt(proj model.Project, term prompt.Terminal) (string, error) {
	in := prompt.Input{
		ProjectDir:     proj.Dir,
		FrontendDesign: readFile(filepath.Join(r.catalog.Root, "skills", prompt.FrontendDesignSkillID, "SKILL.md")),
		CraftDir:       filepath.Join(r.catalog.Root, "craft"),
		CraftDocs:      r.catalog.CraftIndex(),
		RenderPreview:  r.cfg.Renderer != "" && r.cfg.Extension != "" && term.PiTools,
		Terminal:       &term,
	}

	if r.catalog.Knowledge != nil {
		in.KnowledgeDir = r.catalog.Knowledge.Dir
		in.KnowledgeDocs = r.catalog.Knowledge.Docs()
		in.KnowledgeHints = map[string]string{}
		for _, src := range r.catalog.Knowledge.Sources {
			in.KnowledgeHints[src.ID+".md"] = src.UseFor
		}
	}

	for _, sk := range r.catalog.Skills() {
		if sk.Mode == prompt.AppMode {
			in.Apps = append(in.Apps, prompt.AppWorkflow{ID: sk.ID, Path: filepath.Join(sk.Path, "SKILL.md")})
		}
	}

	in.StarterDir = r.catalog.Starter("react")
	if r.catalog.Libraries != nil {
		in.LibraryDir = r.catalog.Libraries.Dir
		for _, lib := range r.catalog.Libraries.Status() {
			in.Libraries = append(in.Libraries, prompt.Library{ID: lib.ID, Name: lib.Name, Note: lib.Note, Docs: lib.Ready})
		}
	}

	if dsID := proj.DesignSystemID; dsID != "" {
		ctx, err := r.catalog.DesignSystemContext(dsID)
		if err != nil {
			return "", fmt.Errorf("design system: %w", err)
		}
		name := ctx.Name
		if ds, ok := r.catalog.DesignSystem(dsID); ok && ds.Name != "" {
			name = ds.Name
		}
		in.DesignSystem = &prompt.DesignSystem{
			Name:           name,
			Dir:            ctx.Dir,
			DesignMD:       ctx.DesignMD,
			TokensCSS:      ctx.TokensCSS,
			UsageMD:        ctx.UsageMD,
			ComponentsHTML: ctx.ComponentHx,
		}
	}

	if proj.SkillID != "" {
		in.Skill = r.resolveSkill(proj.SkillID)
	}

	return prompt.System(in), nil
}

// resolveSkill finds a workflow skill among skills and design templates;
// both are directories with a SKILL.md.
func (r *Runner) resolveSkill(id string) *prompt.Skill {
	sk, ok := r.catalog.Skill(id)
	if !ok {
		return nil
	}
	body := readFile(filepath.Join(sk.Path, "SKILL.md"))
	if body == "" {
		return nil
	}
	return &prompt.Skill{ID: id, Name: sk.Name, Dir: sk.Path, Mode: sk.Mode, Body: body}
}

// hasSession reports whether pi already stores a session in a
// conversation's session directory ("<timestamp>_<uuid>.jsonl" files).
func hasSession(dir string) bool {
	matches, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	return len(matches) > 0
}

// maxReplayMessages bounds the transcript replayed into a new session.
const maxReplayMessages = 24

func replayMessages(messages []model.Message) []prompt.Message {
	if len(messages) > maxReplayMessages {
		messages = messages[len(messages)-maxReplayMessages:]
	}
	out := make([]prompt.Message, 0, len(messages))
	for _, m := range messages {
		if m.Role == model.RoleUser || m.Role == model.RoleAssistant {
			out = append(out, prompt.Message{Role: m.Role, Content: m.Content})
		}
	}
	return out
}

// renderFileName matches the PNG names the extension writes.
var renderFileName = regexp.MustCompile(`^[0-9]+-(web|desktop|mobile)(-full|-s[0-9]+|-t[0-9]+)?\.png$`)

// RenderFile resolves a render image of a project, or "" when the name is not
// a render the extension could have written.
func (r *Runner) RenderFile(projectID, name string) string {
	if !renderFileName.MatchString(name) || r.cfg.RenderDir == "" {
		return ""
	}
	return filepath.Join(r.cfg.RenderDir, projectID, name)
}

func readFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
