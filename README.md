# πDesigner

A **macOS desktop design workspace**, powered by a coding agent already installed on your Mac: pi, Claude Code, Codex, Antigravity, GitHub Copilot, omp or opencode. The agent works in its own terminal inside Studio, beside the live preview.

Describe an interface, choose a design system, and refine real project files in a live studio. Web, mobile, and desktop are **prototype preview sizes inside the Mac app**—not separate πDesigner clients.

## Open the Mac app

```bash
./scripts/build-mac.sh
open build/πDesigner.app
```

Build prerequisites: Xcode Command Line Tools, Go at the version declared in `go.mod` or newer, and Node/npm for building the embedded interface. At least one supported agent CLI must be installed separately and signed in; **Settings → Agent** lists the ones found, with an install command for the rest. New designs are React projects, so Node and npm must also be on your `PATH` when you use the app; without them the agent falls back to one self-contained HTML page. πDesigner looks for them through your login shell's `PATH`, so a Finder launch finds the same CLIs your terminal does.

The app targets Apple Silicon, macOS 13 or later. Download the **free, unnotarized DMG** from [GitHub Releases](https://github.com/YellowFoxH4XOR/pi-designer/releases/latest). Drag πDesigner into Applications. macOS may block the first launch; if you trust this release, use **System Settings → Privacy & Security → Open Anyway** after trying to open it. Do not disable Gatekeeper globally. Builds are ad-hoc signed, not Developer ID signed or notarized by Apple.

Publishing requires no paid Apple account or certificate: stable version tags build a `.dmg` and checksums. **Settings → App updates → Download latest release** opens the current release for manual installation. Automatic updates remain disabled without signing keys. Optional free Sparkle keys can enable verified in-app updates in a later build; they are independent of Apple notarization. Projects stay in Application Support. See [Release setup](docs/releases.md).

Optional local installation:

```bash
./scripts/build-mac.sh --install
```

This replaces `/Applications/πDesigner.app`. It does not modify your agents' or your editor's configuration.

## The workspace

- **Home:** a prompt-first composer with eight workflows (Prototype, Web app, iPhone app, Android app, Mac app, Motion design, Slide deck and Website clone), device target, and design-system selection. An app workflow sets the matching preview size.
- **Projects:** searchable local projects, recent work, and persistent conversations.
- **Design systems:** the complete bundled catalog, category/search filters, actual guidelines, CSS tokens, and component fixtures. Grid specimens are illustrative; inspect a system for its exact content.
- **Skills:** inspect the installed workflow instructions and choose one for a new project.
- **Studio:** the agent's terminal on the left; Preview/Code and the artifact on the right. Type in the terminal or send from the composer. **History** keeps the prompts you sent from πDesigner. Edit and save source files, rename a project, change its design system, or start another conversation.
- **Refine elements:** in the live preview choose **Refine**, then click up to nine elements (or Tab to a control and press Enter); pick one again to remove it. They are numbered in the preview and above the composer, so an instruction can say "make 1 bigger and match 2 to 3". Each one's file, viewport and location go with your message; in a React app that is the source file and line that created it. **Done**, Escape or typing in the composer ends picking.
- **Export:** choose **Current files → Export current project** for a ZIP of saved source and assets, including manual edits. Select a numbered version to download that snapshot instead. Live exports omit hidden files, dependency trees and caches; non-portable files such as symlinks are reported rather than silently followed. Save draft edits and let the agent finish before exporting current files.
- **Agent picker:** click the agent in Home or Studio to choose which installed CLI builds the next design. Models, thinking levels and sign-in belong to the CLI: change them in its terminal.
- **Settings:** the installed agents and how to add others, local project path, the MCP configuration for your editor, and design references that sync automatically with Sync now and Restore previous. πDesigner never reads or stores model credentials.

Prototype preview sizes are 1440×900 (web), 1280×800 (desktop), and 390×844 (mobile). The iframe retains that real CSS viewport and scales to the canvas. CSS-only edits update in place; structural changes reload the preview.

A React project is previewed live through its own Vite dev server, which πDesigner starts and stops itself, so edits appear without a rebuild. πDesigner also builds the project before it saves a version, exports or renders, so those always hold the finished page.

## Building applications

Choose an app workflow on Home, or stay on Prototype and name the platform in your brief; the agent then picks the workflow itself.

| Workflow | What it follows |
|---|---|
| **Web app** | Navigation, lists, detail views, forms and settings, with patterns for 12 kinds of product such as dashboards, boards, CRM, inbox, store and editor |
| **iPhone app** | iOS conventions: tab bar, push navigation, sheets, large titles, 44pt targets |
| **Android app** | Material 3: navigation bar, app bars, floating action button, snackbars, 48dp targets |
| **Mac app** | macOS conventions: sidebar, toolbar, keyboard shortcuts, multi-selection, context menus, undo |

The agent is asked for whole journeys rather than single screens: data you can create, edit and delete, empty, loading and error states, and no controls that do nothing.

What to expect:

- **They are working React prototypes, not installable apps.** Nothing is compiled for the App Store, Google Play or macOS.
- **There is no server.** Sign-in, payments and other people's activity are simulated.
- **Saved data resets when the preview reloads.** The preview sandbox blocks browser storage. The starter's `useStoredState` falls back to memory there and saves normally when the exported page is opened in a browser.

The Mac app supports desktop content windows from 900×620 upward. There is no phone/tablet application or hosted browser product.

## How the design agent works

πDesigner gives every agent the same instructions, written to `<project>/.pidesigner/instructions.md`. They ask for a fast build: brief in, prototype out. There are no clarifying questions, no reference study, no design-source selection, no concept comparison and no critique or jury loop.

1. **Build immediately.** The agent plans three to five short steps and reads the active skill's required template files. Every brief is treated as complete: unspecified details get sensible defaults, stated in the summary.
2. **Compose silently, write once.** The agent decides hierarchy and the primary interaction without a written plan, then writes a complete React app in one batch: real copy, the selected design system's tokens in `src/index.css`, working at 390px. New builds start from `content/starters/react` (React, TypeScript, Vite, Tailwind, Base UI, Motion, Sonner, cmdk, NumberFlow, and small helpers for stored state and routes), which builds to one self-contained `dist/index.html`. Slide decks, website clones and existing HTML projects keep their own stack. An app workflow, or the one the agent picks from the brief, adds that platform's rules. The general-purpose `web-prototype` seed is a minimal document baseline: no required hero, serif display face, feature grid, CTA sequence, or closed section menu. Explicit reference matches and intentionally selected fixed-format workflows retain their structure.
3. **Look once.** The agent builds and type-checks the app, then the bundled WebKit renderer screenshots the built page and reports measured overflow, script errors and broken images. pi calls it through the `render_preview` tool; the other CLIs run the renderer as a command. The agent fixes only P0 failures (build and type errors, overflow, script errors, broken images, clipped text).
4. **Deliver.** A short summary in the terminal. πDesigner saves one version per request and keeps it up to date while the agent works; your next prompt starts a new one.

Slide decks (`simple-deck`) additionally get deck discipline: keep the seed's navigation framework, one idea per slide, density limits, and computed chart bars.

Reopening a conversation continues the same CLI session where the CLI supports it (Claude Code, Copilot, omp, pi, opencode). The others start fresh and get the earlier prompts replayed.

Use a new conversation after updating generation guidance so an existing session's earlier design decisions do not anchor the next task. Local refinements preserve the current design; a request for a new direction reopens composition.

The instructions are built in `internal/prompt`; launch arguments for each CLI are in `internal/agents`. πDesigner never disables a CLI's permission prompts. pi has none: it edits files and runs commands without asking, and there is no extra filesystem sandbox.

pi starts with `--no-approve`, so project-local `.pi/` settings and extensions written into a project folder never load, and with `--no-mcp`, so none of your MCP servers start inside design sessions. Your global pi configuration is unchanged. πDesigner's own pi tools (`todo_write`, `library_docs`, `render_preview`) live in `internal/agentext/pidesigner.ts` and load with `--extension`.

## Design quality

Agents are held to an Awwwards bar: a one-sentence concept, one signature moment, typography and art-directed imagery over decoration, choreographed motion, and usability intact (`content/craft/award-grade.md`). People and objects are never drawn from primitive shapes. Every agent gets a playbook of the component libraries it builds with, plus their current documentation on disk to check before using a component: pi through `library_docs`, the other CLIs by reading the files (see `docs/design-reference-updates.md`). Motion pieces expose `window.pdSeek(ms)` so the renderer can inspect key beats.

Model choice matters most: use a strong model, chosen in the agent's own terminal.

## Observable work and Mac activity

- **The terminal is the record:** plans, tool calls, permission prompts and answers appear exactly as the CLI prints them. πDesigner does not parse or summarize them.
- **Open agents:** project labels, the Activity control, the menu bar and the optional notch panel show which projects have an agent open. A CLI gives no reliable signal that it has finished a turn or is waiting for you, so πDesigner says only that it is open and sends no "finished" notifications.
- **One agent per project:** deleting a project or restoring a version needs its terminal closed first.
- **Menu bar/notch:** the native controller reads the daemon independently of WebKit. The optional top-centre panel stays below the menu bar/camera area and can open a project or close its terminal. Disable it in Settings if desired; the menu-bar item remains.

App display/bundle names change to πDesigner; the existing bundle identifier, `pidesigner` binaries, MCP names, preferences and data directory remain compatible. No project migration or credential copying is needed.

## Local data and execution

```text
~/Library/Application Support/PiDesigner/
  pidesigner.db       projects, conversations, prompts and version records
  projects/          actual project files
  sessions/          pi session files, one directory per conversation
  renders/           previews the agent rendered, per project
  versions/          saved versions of each project
  knowledge/         synced design references and component documentation
  agent/             πDesigner's pi extension (rewritten at startup)
  preferences.json   the chosen agent
  runtime.json       current private loopback endpoint for MCP discovery
  .daemon.lock       exclusive ownership of this data directory (not deleted on shutdown)
```

Projects from versions with the built-in pi chat keep their conversation text, readable under **History**. Their old run records stay in the database but are no longer shown.

Only one daemon may own a data directory. A second instance fails before opening the database or replacing discovery. A failed project-file cleanup retains its database row and slug for retry; a new project cannot reuse a directory while deletion is in progress.

Restoring a version first saves any current edits into version history, validates all target paths and blob hashes, and stages the target plus a backup before changing project files. Write/delete failures trigger rollback. If rollback fails, the error identifies a retained recovery directory under `versions/<projectID>/.restore-*` containing `before/`, `after/`, and `recovery.json`. Symlink and file/directory conflicts are refused rather than followed or overwritten. This is not a crash-atomic filesystem transaction; recovery after abrupt termination is manual.

The native AppKit/WKWebView shell launches a bundled Go daemon on an available loopback port. The daemon launches the chosen CLI in a pseudo-terminal; it does not call a model provider itself. Closing or minimizing the workspace keeps the daemon and open agents running. The menu bar and optional notch panel remain available in the background. Explicit Quit closes the daemon pipe and shuts down the agent process trees.

The internal HTTP server is local-only implementation infrastructure for the app and MCP server. Bind addresses and request Hosts must be loopback; foreign and opaque browser Origins are rejected for API and WebSocket requests. Native HTTP/MCP clients without an Origin remain supported. These checks protect the browser boundary, not against other processes already running as your user.

Project HTTP/MCP file operations and preview serving use rooted filesystem handles; links escaping the configured project root are rejected, and file deletion cannot remove that root. Embedded and standalone preview documents both have a response-level sandbox without same-origin privileges. Read-only preview asset requests have narrowly scoped opaque-origin support for scripts, modules, styles, fonts, and media; that exception never grants API access. These restrictions do not sandbox the separately launched agent.

## Connect a coding editor

1. Open πDesigner.
2. Open **Settings → Connect your editor**.
3. Copy the generated MCP configuration into your editor’s MCP settings.

Both executables are bundled in the app. The configuration points to a runtime discovery file, so the editor follows the Mac app after a port change or restart. Generate the configuration after moving the app to its permanent location. Keep the app running while using MCP.

The MCP server supports project/file reading and writing, artifact retrieval, skills/design-system discovery, craft and reference guides, and rendering a page to check it. An omitted `project` uses the project currently open in Studio; explicit project IDs or names override that selection. Leaving Studio clears the default, and calls without a selection return an actionable error rather than choosing an arbitrary project. The selection is daemon-session state, not persisted across restarts. The editor's own agent does the designing: it edits the files through MCP. `pidesigner-mcp --print-config --client pi` prints the config for `~/.pi/agent/mcp.json`.

`get_artifact` returns canonical project-relative keys in `files`. Each value is `{ "encoding": "utf-8" | "base64", "content": "...", "mimeType": "..." }`: text is UTF-8, binary assets are base64, and decoding preserves the original bytes. HTML references resolve against the entry document's directory (or the project root for leading `/`); missing local dependencies return an error instead of an incomplete bundle. Resource-read failures use top-level JSON-RPC errors, and `search_files.limit` is honored.


`list_skills` and the skill resources include runnable design-template workflows such as `web-prototype`, matching the workflows πDesigner can actually load. Existing project skill IDs do not need migration.

No account, billing, cloud-model proxy, image generation, or video-generation workflow is part of this app.

## Branding and design

The app is **πDesigner**, using the Greek letter π in its name. Its independent designer-tool mark is a deep-ink pen nib drawing a Bézier curve on an ivory artboard, inside a vermilion tile—not another πDesk-style π icon. The same vector drives the Dock, favicon and workspace brand; a monochrome nib identifies the menu bar and the native activity panel uses the app icon. pi is identified by the official pi logo (`ui/public/pi.svg`, vendored unchanged from can1357/oh-my-pi `assets/icon.svg`, MIT) on its native dark tile. Locally bundled marks identify the other agents.

- `PRODUCT.md`: confirmed product scope and constraints.
- `DESIGN.md` and `.impeccable/design.json`: implemented design tokens and component rules.
- `docs/design-reference-updates.md`: design references and component documentation.
- `docs/react-apps-verification.md`: checks behind React projects, app workflows and Refine.
- `docs/design-review.md`: the initial redesign's verification, critique and audit (historical).
- `mac/ASSETS.md`: icon source and generation provenance.

## Developer checks

```bash
go test -race ./...
go vet ./...
(cd ui && npm test && npx tsc --noEmit && npm run build)
node --test scripts/tests/*.test.cjs
go build -o bin/pidesigner ./cmd/pidesigner
node scripts/review-terminal.cjs        # agents in Studio, fixture CLI in a real browser
python3 -m unittest discover -s scripts/tests -p '*_test.py'
./scripts/test-mac.sh                   # macOS: native models/updater and real signature tests
./scripts/build-mac.sh
./scripts/package-mac.sh --development # unnotarized smoke DMG
codesign --verify --deep --strict build/πDesigner.app
```

The browser helper `scripts/review-ui.cjs` connects to the daemon URL in the JSON file supplied by `PIDESIGNER_REVIEW_META` (default `/tmp/pidesigner-design-review.json`). Use an isolated test daemon. The helper creates and edits its own labeled fixture; it never deletes a supplied project ID or rewrites the metadata file, leaves preferences unchanged, and restores the previous active-project selection. Its fixture remains afterward. It starts no agent and needs `playwright-core` (`PLAYWRIGHT_PACKAGE` to override) and system Chrome (`CHROME_PATH` to override).


`scripts/port-content.sh` validates and stages a complete upstream catalog before replacement, preserving separately vendored/local skills, πDesigner's web-clone adaptations, and the locally adapted general-purpose prototype skill, seed, layouts, and checklist. πDesigner's own app workflows and `content/starters` are never touched. Other upstream resources continue updating.

Native WebKit snapshots can be taken without capturing the desktop or other applications:

```bash
build/πDesigner.app/Contents/MacOS/pidesigner-app \
  --capture /tmp/pidesigner-home.png \
  --capture-width 1280 --capture-height 800
```

The terminal review uses `playwright-core` and system Chrome with a fixture CLI, not a model provider.

Developer-only environment overrides: `PIDESIGNER_DATA_DIR`, `PIDESIGNER_PI_BIN`, and `PIDESIGNER_PREFERENCES_SUITE` isolate native smoke tests. Normal launches continue using the existing data root and the `pi` found on your `PATH`.

### Generation verification — 2026-10-23

- Go race tests, vet, content-import safety tests (including local prototype preservation and first import), and the signed Mac build passed. After the screenshot-recovery change, the affected prompt/API/app tests and app build passed again.
- Two isolated live briefs used `anthropic/claude-haiku-5-5` with high thinking and the same Shadcn system. Mend produced session selection beside a local booking form; Margin produced a filtered collection and a separate single-column reader. These demonstrate different task structures under shared brand constraints, not a guarantee of diverse output for every brief.
- Browser checks exercised booking, confirmation and release; filtering, opening a story, changing actual text size from 16px to 24px, and returning with filters preserved. Both artifacts fit 1440px and 390px without horizontal overflow; no page-script exceptions were recorded.
- The initial grouped renderer results lost image attachments when omp shortened tool output. Saved PNG paths now let the agent recover the actual image. A separate live RPC smoke used one render, read the saved PNG, correctly described the visible two-column arrangement, and settled successfully.
- Limits: Mend's generation run succeeded; Margin wrote its final response but did not settle and was canceled when the isolated daemon shut down. The artifacts were inspected by the browser, but this is not a claim that both full agent critique loops completed. A mechanical scan also reported a 4.48:1 helper-text contrast advisory in Mend and the brand-pinned Geist font in both samples. Temporary smoke projects were removed.


## Source layout

```text
mac/                     native AppKit/WKWebView shell and bundle metadata
cmd/pidesigner/          internal Go daemon executable
cmd/pidesigner-mcp/      stateless stdio MCP bridge
mac/Render/              pidesigner-render: offscreen WebKit renderer for render_preview
internal/app/            daemon lifecycle and native runtime discovery
internal/api/            project/catalog APIs and agent terminals
internal/prompt/         design-agent prompt: charter, workflow protocol, craft, applications, libraries
internal/agents/         supported agent CLIs: detection and launch arguments
internal/terminal/       pseudo-terminal sessions and their WebSocket
internal/agentext/       pi extension providing todo_write, library_docs and render_preview
internal/devserver/      Vite dev servers, live-preview relay and production builds
internal/preview/        static preview, reload events and the element picker
internal/versions/       saved versions and restore
internal/knowledge/      synced design references and component documentation
internal/store/          SQLite persistence
internal/content/        design-system and skill catalog
internal/project/        project file manager
ui/                      embedded Preact interface
content/                 bundled design systems, skills, templates, craft laws, React starter
scripts/                 local builds, icon generation, review helpers
```

## Content provenance

`content/` is vendored from the local reference checkout. Package manifests retain source information; upstream licenses on individual skills are retained. `content/skills/frontend-design` is Anthropic's Apache-2.0 skill from `claude-plugins-official`, kept verbatim with its `LICENSE.txt`. The four app workflows are πDesigner's own; their pattern notes adapt Open Design templates (Apache-2.0), and the iOS, macOS and Android guides beside them are unmodified copies from [platform-design-skills](https://github.com/ehmo/platform-design-skills) (MIT, licence included). Component documentation is downloaded to your data folder, not shipped. The protocol text in `internal/prompt` adapts Open Design's design charter (Apache-2.0). Design-system names and brands belong to their respective owners. This repository’s local usage does not imply their endorsement or grant trademark rights.
