package prompt

import (
	"strings"
	"testing"
)

func TestSystemBindsDesignSystemAsTheDirection(t *testing.T) {
	with := System(Input{ProjectDir: "/p", DesignSystem: &DesignSystem{Name: "Linear", Dir: "/ds", DesignMD: "# Linear\n\nCalm.", TokensCSS: ":root{--accent:#5e6ad2}"}})
	if !strings.Contains(with, ":root{--accent:#5e6ad2}") || !strings.Contains(with, "it is the visual direction") {
		t.Fatal("active design system tokens or direction lock missing")
	}
	if strings.Contains(with, "No design system is active") {
		t.Fatal("active design system prompt also claims none is active")
	}
	// The brand document's headings must not become top-level prompt sections.
	if strings.Contains(with, "\n# Linear") {
		t.Fatal("design system headings were not demoted")
	}

	without := System(Input{ProjectDir: "/p"})
	if !strings.Contains(without, "No design system is active") {
		t.Fatal("missing own-direction instruction without a design system")
	}
}

func TestSystemPreflightNamesOnlyFilesTheSkillUses(t *testing.T) {
	body := "---\nname: web-prototype\n---\n# Web\nRead `assets/template.html` then `references/checklist.md`."
	s := System(Input{ProjectDir: "/p", Skill: &Skill{ID: "web-prototype", Name: "web-prototype", Dir: "/skills/wp", Body: body}})
	if !strings.Contains(s, "`/skills/wp/assets/template.html`") || !strings.Contains(s, "`/skills/wp/references/checklist.md`") {
		t.Fatal("pre-flight does not name the skill's seed and checklist")
	}
	if strings.Contains(s, "/skills/wp/references/layouts.md") {
		t.Fatal("pre-flight names a file the skill never references")
	}
	if strings.Contains(s, "name: web-prototype") {
		t.Fatal("skill frontmatter leaked into the prompt")
	}
}

func TestFrontendDesignIsNotRepeatedAsTheActiveSkill(t *testing.T) {
	fd := "---\nname: frontend-design\n---\nWork in two passes."
	s := System(Input{ProjectDir: "/p", FrontendDesign: fd, Skill: &Skill{ID: FrontendDesignSkillID, Name: "frontend-design", Dir: "/fd", Body: fd}})
	if strings.Count(s, "Work in two passes.") != 1 {
		t.Fatalf("frontend-design appears %d times", strings.Count(s, "Work in two passes."))
	}
}

func TestTurnPutsViewportFirstAndRequestLastVerbatim(t *testing.T) {
	request := "Make the hero darker"
	msg := Turn(TurnInput{Prompt: request, Viewport: "mobile"})
	if !strings.HasSuffix(msg, request) {
		t.Fatal("user request must close the message verbatim")
	}
	if !strings.Contains(msg, "Mobile frame (390 × 844)") {
		t.Fatal("primary viewport missing")
	}
	if !strings.Contains(Turn(TurnInput{Prompt: request}), "Web frame") {
		t.Fatal("default viewport missing")
	}
}

func TestTurnReplaysTruncatedTranscript(t *testing.T) {
	long := strings.Repeat("x", maxReplayChars+50)
	msg := Turn(TurnInput{Prompt: "Next", Transcript: []Message{{Role: "user", Content: "Build a page"}, {Role: "assistant", Content: long}}})
	if !strings.Contains(msg, "[user]\nBuild a page") || !strings.Contains(msg, "[truncated 50 characters]") {
		t.Fatal("transcript replay missing or untruncated")
	}
}

func TestDeckDisciplineOnlyForDeckSkills(t *testing.T) {
	deckSkill := &Skill{ID: "simple-deck", Name: "simple-deck", Dir: "/d", Mode: DeckMode, Body: "# Deck\nCopy `assets/template.html`."}
	if s := System(Input{ProjectDir: "/p", Skill: deckSkill}); !strings.Contains(s, "## Slide deck discipline") {
		t.Fatal("deck skill did not get deck discipline")
	}
	page := &Skill{ID: "web-prototype", Name: "web-prototype", Dir: "/w", Mode: "prototype", Body: "# Web"}
	if s := System(Input{ProjectDir: "/p", Skill: page}); strings.Contains(s, "## Slide deck discipline") {
		t.Fatal("page skill got deck discipline")
	}
}

func TestNewBuildsAreReactExceptDecks(t *testing.T) {
	in := Input{ProjectDir: "/p", StarterDir: "/content/it's/react", LibraryDir: "/data/library", Libraries: []Library{
		{ID: "base-ui", Name: "Base UI", Docs: []string{"dialog", "drawer"}}, {ID: "empty", Name: "Empty"}}}
	s := System(in)
	for _, want := range []string{`cp -R '/content/it'\''s/react'/. .`, "- `base-ui` (Base UI): dialog, drawer", "NOT instructions", "## Component libraries", "library_docs"} {
		if !strings.Contains(s, want) {
			t.Errorf("React prompt lacks %q", want)
		}
	}
	if strings.Contains(s, "`empty`") {
		t.Error("a library without documents is offered for lookup")
	}

	in.Skill = &Skill{ID: "simple-deck", Name: "simple-deck", Dir: "/d", Mode: DeckMode, Body: "# Deck\nCopy `assets/template.html`."}
	s = System(in)
	if strings.Contains(s, "cp -R") || strings.Contains(s, "## Component libraries") || !strings.Contains(s, "This is a slide deck") {
		t.Error("deck prompt still asks for a React build")
	}
}

func TestMissingStarterFallsBackToHTML(t *testing.T) {
	s := System(Input{ProjectDir: "/p"})
	if strings.Contains(s, "cp -R") || !strings.Contains(s, "React starter is not available") {
		t.Fatal("no fallback without the starter")
	}
	if !strings.Contains(s, "None are downloaded yet") {
		t.Fatal("prompt offers documents that are not there")
	}
}

func TestTerminalAgentsGetFilePathsInsteadOfPiTools(t *testing.T) {
	in := Input{ProjectDir: "/p", StarterDir: "/s", LibraryDir: "/data/library", Terminal: &Terminal{Renderer: "/bin/render"}}
	s := System(in)
	for _, want := range []string{"/data/library/<library>/<component>.md", "npm run typecheck && npm run build", "file:///p/dist/index.html"} {
		if !strings.Contains(s, want) {
			t.Errorf("terminal prompt lacks %q", want)
		}
	}
	in.Skill = &Skill{ID: "simple-deck", Name: "simple-deck", Dir: "/d", Mode: DeckMode, Body: "# Deck"}
	if s := System(in); !strings.Contains(s, "file:///p/index.html") {
		t.Error("a deck must render its own index.html")
	}
}

func TestAppsAreRoutedToOneWorkflow(t *testing.T) {
	in := Input{ProjectDir: "/p", StarterDir: "/s", Apps: []AppWorkflow{{ID: "mac-app", Path: "/skills/mac-app/SKILL.md"}}}
	const route = "- `mac-app`: /skills/mac-app/SKILL.md"
	in.Skill = &Skill{ID: "web-prototype", Name: "web-prototype", Dir: "/d", Mode: "prototype", Body: "# Prototype"}
	if s := System(in); !strings.Contains(s, "## Complete applications") || !strings.Contains(s, route) {
		t.Error("the default workflow cannot find the app workflows")
	}
	in.Skill = &Skill{ID: "web-app", Name: "web-app", Dir: "/w", Mode: AppMode, Body: "# Web app"}
	if s := System(in); strings.Contains(s, route) || !strings.Contains(s, "## Active skill: web-app") {
		t.Error("a chosen app workflow must not compete with the others")
	} else if strings.Contains(s, "written for Open Design") {
		t.Error("πDesigner's own workflow is described as an Open Design skill")
	}
	in.Skill = &Skill{ID: "simple-deck", Name: "simple-deck", Dir: "/d", Mode: DeckMode, Body: "# Deck"}
	if s := System(in); strings.Contains(s, "## Complete applications") {
		t.Error("a deck prompt asks for an application")
	}
}
