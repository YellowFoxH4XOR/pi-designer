// Package agents knows the coding-agent CLIs πDesigner can run in its built-in
// terminal: how to find them on this Mac and how to start each one. The CLIs
// keep their own sign-ins, models and permission prompts; πDesigner only
// launches them in the project directory.
package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// Agent is a supported CLI.
type Agent struct {
	ID   string
	Name string
	// bin is the executable name.
	bin string
	// Install is the vendor's documented install command.
	Install string
	Docs    string
	// readsInstructions reports that the CLI takes πDesigner's instructions
	// as a launch flag. The others are pointed at the file by their first
	// message (see Preamble).
	readsInstructions bool
	// resumes reports that a conversation always maps to the same CLI
	// session. The others start fresh and get the transcript replayed.
	resumes bool
	args    func(Launch) []string
}

// Launch describes one start of a CLI.
type Launch struct {
	// Prompt is the opening message; empty just opens the CLI.
	Prompt string
	// Instructions is the absolute path of πDesigner's instruction file.
	Instructions string
	// ConversationID selects the CLI session to continue.
	ConversationID string
	// SessionDir is the conversation's directory in πDesigner's data root.
	SessionDir string
	// Extension is πDesigner's pi extension; other CLIs ignore it.
	Extension string
	// ReadDirs hold skills, craft and design systems the agent may read.
	ReadDirs []string
}

// Pi is the one CLI that loads πDesigner's own tools.
const Pi = "pi"

// InstructionsPath is where the instructions live inside a project. It is in
// the project so sandboxed CLIs can read it without an extra permission.
const InstructionsPath = ".pidesigner/instructions.md"

// Preamble points CLIs without an instruction flag at the instruction file.
const Preamble = "Before anything else, read " + InstructionsPath + " in full and follow it for this whole session: it holds πDesigner's design instructions and this project's design system.\n\n"

// All lists the supported CLIs in display order.
var All = []Agent{
	{ID: "claude", Name: "Claude Code", bin: "claude", Install: "curl -fsSL https://claude.ai/install.sh | bash", Docs: "https://code.claude.com/docs", readsInstructions: true, resumes: true, args: claudeArgs},
	{ID: "codex", Name: "Codex", bin: "codex", Install: "npm install -g @openai/codex", Docs: "https://developers.openai.com/codex/cli", args: positional()},
	{ID: "antigravity", Name: "Antigravity", bin: "agy", Install: "curl -fsSL https://antigravity.google/cli/install.sh | bash", Docs: "https://antigravity.google/docs/cli", args: func(l Launch) []string {
		return withPrompt(nil, "--prompt-interactive", l.Prompt)
	}},
	{ID: "copilot", Name: "GitHub Copilot", bin: "copilot", Install: "npm install -g @github/copilot", Docs: "https://docs.github.com/copilot/concepts/agents/about-copilot-cli", resumes: true, args: func(l Launch) []string {
		return withPrompt([]string{"--session-id=" + sessionID("copilot", l.ConversationID)}, "--interactive", l.Prompt)
	}},
	{ID: "omp", Name: "omp", bin: "omp", Install: "bun install -g @oh-my-pi/pi-coding-agent", Docs: "https://omp.sh", readsInstructions: true, resumes: true, args: func(l Launch) []string {
		return withPrompt([]string{"--session-id=" + sessionID("omp", l.ConversationID), "--append-system-prompt=" + l.Instructions}, "", l.Prompt)
	}},
	{ID: Pi, Name: "pi", bin: "pi", Install: "curl -fsSL https://pi.dev/install.sh | sh", Docs: "https://pi.dev", readsInstructions: true, resumes: true, args: piArgs},
	{ID: "opencode", Name: "opencode", bin: "opencode", Install: "curl -fsSL https://opencode.ai/install | bash", Docs: "https://opencode.ai/docs", resumes: true, args: func(l Launch) []string {
		id := "ses_" + strings.ReplaceAll(sessionID("opencode", l.ConversationID), "-", "")
		return withPrompt([]string{"--session", id}, "--prompt", l.Prompt)
	}},
}

// Lookup returns the agent with an id.
func Lookup(id string) (Agent, bool) {
	for _, a := range All {
		if a.ID == id {
			return a, true
		}
	}
	return Agent{}, false
}

// ReadsInstructions reports whether the launch flags carry the instructions.
func (a Agent) ReadsInstructions() bool { return a.readsInstructions }

// Resumes reports whether a conversation continues the same CLI session.
func (a Agent) Resumes() bool { return a.resumes }

// Args builds the CLI's arguments.
func (a Agent) Args(l Launch) []string {
	if l.Prompt != "" && !a.readsInstructions {
		l.Prompt = Preamble + l.Prompt
	}
	return a.args(l)
}

func positional(args ...string) func(Launch) []string {
	return func(l Launch) []string { return withPrompt(args, "", l.Prompt) }
}

// withPrompt adds the opening message, after its flag when the CLI has one.
func withPrompt(args []string, flag, prompt string) []string {
	if prompt == "" {
		return args
	}
	if flag != "" {
		args = append(args, flag)
	}
	return append(args, prompt)
}

func claudeArgs(l Launch) []string {
	id := sessionID("claude", l.ConversationID)
	// --session-id refuses an id that exists and --resume one that does not.
	args := []string{"--session-id", id}
	if claudeHasSession(id) {
		args = []string{"--resume", id}
	}
	args = append(args, "--append-system-prompt-file", l.Instructions)
	if len(l.ReadDirs) > 0 {
		rules := make([]string, len(l.ReadDirs))
		for i, dir := range l.ReadDirs {
			rules[i] = "Read(/" + dir + "/**)" // a leading // is an absolute path
		}
		settings, _ := json.Marshal(map[string]any{"permissions": map[string]any{"allow": rules}})
		args = append(args, "--settings", string(settings))
	}
	return withPrompt(args, "", l.Prompt)
}

func claudeHasSession(id string) bool {
	root := os.Getenv("CLAUDE_CONFIG_DIR")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		root = filepath.Join(home, ".claude")
	}
	matches, _ := filepath.Glob(filepath.Join(root, "projects", "*", id+".jsonl"))
	return len(matches) > 0
}

// piArgs opens the conversation's persistent pi session, isolated from
// project-local and personal pi resources.
func piArgs(l Launch) []string {
	args := []string{"--no-approve", "--no-mcp", "--session-dir", filepath.Join(l.SessionDir, "pi"), "--continue",
		"--system-prompt", l.Instructions, "--no-skills", "--no-context-files"}
	if l.Extension != "" {
		args = append(args, "--extension", l.Extension)
	}
	return withPrompt(args, "", l.Prompt)
}

// sessionID derives a stable session id from a conversation, so reopening a
// conversation continues the CLI's own session without storing anything.
func sessionID(agent, conversation string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("pidesigner:"+agent+":"+conversation)).String()
}
