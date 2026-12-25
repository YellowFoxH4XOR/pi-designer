# Repository Guidelines

## Project Overview
πDesigner is a local-first macOS design workspace. A user describes an interface, picks a workflow (prototype, web app, iPhone app, Android app, Mac app, motion, slide deck, website clone) and a design system, and refines real HTML project files in Studio. All generation is done by an agent CLI already installed on the Mac (pi, Claude Code, Codex, Antigravity, Copilot, omp, opencode), running in a terminal inside Studio. There is no built-in chat or RPC engine. The daemon never calls model providers or holds credentials. Mobile, web, and desktop are *preview frames* (390×844, 1440×900, 1280×800), not separate clients.

## Architecture & Data Flow
```
Preact UI (ui/src) ──HTTP JSON──▶ api.Server (internal/api)
                   ◀─WebSocket─▶ terminal (internal/terminal: PTY ⇄ xterm.js)
                   ◀──WebSocket preview (internal/preview: HTML reload, CSS hot-swap)
api.Runner ──▶ terminal.Manager: one agent CLI in a PTY per project (internal/agents builds its arguments)
            └─ pi also loads <DataDir>/agent/pidesigner-extension.ts → design tools
Swift shell (mac/) spawns daemon on port 0, hosts WKWebView, polls /api/activity for menu bar/notch
pidesigner-mcp (cmd/pidesigner-mcp) finds the daemon via <DataDir>/runtime.json (loopback only)
```
- **Startup:** `cmd/pidesigner/main.go` → `app.Start` (`internal/app/app.go`) acquires an exclusive `.daemon.lock` before opening SQLite or writing discovery. Startup rejects non-loopback bindings; shutdown drains HTTP and closes SQLite before releasing ownership. Do not unlink the lock file or introduce a second daemon for the same data root.
- **Sessions:** a conversation maps to one CLI session where the CLI can resume (`agents.Agent.Resumes`); pi's live in `sessions/<conversationID>/pi/`. Otherwise the transcript is replayed through `prompt.TurnInput.Transcript`. Conversations from the removed built-in chat stay readable under History; the `runs` tables are kept but unused.
- **Agent terminals:** Studio runs the chosen installed agent CLI (`internal/agents`: Claude Code, Codex, Antigravity `agy`, Copilot, omp, pi, opencode) in a real PTY (`internal/terminal`), mirrored to xterm.js over `GET /api/projects/{id}/terminal/ws`. No ACP or output parsing. CLIs are found through the user's login-shell environment. One terminal per project; it holds `Runner.active[projectID]`, so restore, delete and a second terminal are refused until it closes. Instructions are written to `<project>/.pidesigner/instructions.md` (hidden from file lists, versions and preview events) and passed by flag, or by `agents.Preamble` for CLIs without one. Never launch a CLI with its permission prompts disabled. A CLI gives no reliable end-of-turn signal, so versions are saved when files change and settle (`recordTerminal`), one per request, and on exit. `/api/activity` lists open terminals for project labels, the menu bar, the notch and the Mac quit guard; it says "open", never "finished". `ui/vite.config.ts` must keep `target: 'es2022'`: older targets miscompile xterm.js and blank the terminal.
- **Live app preview:** a project whose root or direct child directory has a `package.json` depending on `vite` is a bundler app, which static serving cannot render. `GET /api/projects/{id}/devserver` (`internal/devserver.Manager`, one per project) lazily runs the project's own `node_modules/.bin/vite --host 127.0.0.1 --port <free> --strictPort --cors` once it is installed (the agent runs `npm install`; the daemon never does), and the canvas iframes the returned loopback URL with the same sandbox. States: `none|waiting|starting|running|failed`. The daemon itself also runs `vite build` (`devserver.Build`, only when sources are newer than `dist/index.html`) before each saved version (`Runner.checkpoint`), exports and API renders, so versions, exports and static previews use the built page; `project.FindEntryFile` prefers it. Servers stop on idle (5 min), project delete and daemon shutdown. The canvas never loads Vite directly: a loopback relay (`internal/devserver/relay.go`) passes everything through, hot reload included, and adds the preview bridge to its pages, so the element picker works without touching project files. Picked elements are identified by page and selector (`ui/src/refinement.ts`); Studio owns the list and the page only draws the numbered outlines it is sent. For React apps the picker also reports where the element was created (`ui/src/app-source.ts` maps it to a project file and line). Safari's engine drops the stack frame of a component that returns the element directly, so those are found by component name; check picker changes in WebKit, not only Chrome.
- **Versions:** `internal/versions` stores content-addressed snapshots under `<DataDir>/versions/` as an agent works and around restores: one version per request (`terminal.Session.Requests`), saved when file changes settle or the terminal closes and updated in place (`Meta.Replace`) until the next request. The latest version can therefore change, so its files are served with an ETag, never as immutable. A restore snapshots current edits first, validates target paths and blobs, stages a backup, and rolls back on failure; `Runner.restoring` (checked when a terminal starts) keeps agents out while it mutates files. Crash recovery is manual, not transactional.
- **Prompting:** `internal/prompt/prompt.go` builds the instructions (embedded charter, `workflow.md`, craft, and deck files, plus the active skill, design system, and installed knowledge), ending with a terminal section that adapts the protocol to the CLI. Per-turn data (viewport, transcript replay) goes in `<turn-context>` in `Turn()`. `workflow.md` is a fast build protocol: no questions, reference study, source selection, concept comparison, critique or jury; keep it lean.
- **React by default:** new builds copy `content/starters/react` (exact pins and a lockfile; `vite-plugin-singlefile` makes `dist/index.html` self-contained). Decks keep their HTML seed, and existing or captured source keeps its stack. To change starter packages, edit `package.json`, run `npm install --package-lock-only` in a copy, and check `npm ci`, `tsc --noEmit` and `vite build` there.
- **Application workflows:** `content/skills/{web,iphone,android,mac}-app` are πDesigner's own skills (`od.mode: app`). Any skill with that mode is offered to the agent by path when the project runs a non-app workflow, so a brief alone reaches the right one. `internal/prompt/apps.md` holds what every application needs, including the preview sandbox limits: storage throws and `confirm()` does nothing, so the starter ships `src/lib/app.ts` (`useStoredState`, hash-based `useRoute`). The phone frame is the device: workflows must not draw one. The platform guides in `references/*-guidelines.md` are unmodified MIT copies from https://github.com/ehmo/platform-design-skills (`571fd52`); replace them whole, never edit them.
- **Component libraries:** `internal/prompt/libraries.md` is the always-on playbook; keep it short and only state what the upstream documentation says. `internal/knowledge/library.go` syncs the documents in the embedded `library_catalog.json` (regenerate with `node scripts/update-library-catalog.cjs`, then review the diff) to `<DataDir>/knowledge/library/`.
- **pi tools:** `internal/agentext/pidesigner.ts` is `//go:embed`-ed and rewritten atomically only when it changes. Tools: `todo_write` (3–5 user-facing steps), `library_docs` (one component's documentation from the synced library, hash-checked, served by section when long) and `render_preview` (budget 4; builds and type-checks a Vite app first, and a failed build costs no render). It is a pi extension: import `ExtensionAPI` from `@earendil-works/pi-coding-agent` and `Type` from `typebox` (pi supplies both). Keep the default `direct` exposure so the model calls tools by name. Other CLIs read the synced library files directly, run the project's own `typecheck` and `build` scripts, and run the bundled renderer as a command (`writeTerminal`).

## Key Directories
| Path | Purpose |
|---|---|
| `cmd/pidesigner/` | Daemon entry and flags |
| `cmd/pidesigner-mcp/` | MCP companion for editors |
| `internal/api/` | HTTP routes, `Runner`, terminals, activity, knowledge, project delete |
| `internal/httpguard/` | Full-handler loopback Host, Origin and browser Fetch Metadata checks |
| `internal/agents/` | Supported agent CLIs: detection, versions, launch arguments, session ids |
| `internal/terminal/` | PTY sessions, scrollback replay, terminal WebSocket |
| `internal/store/` | SQLite persistence (`modernc.org/sqlite`) |
| `internal/model/` | Persistence contracts |
| `internal/content/` | Scans `content/` for design systems, skills, and templates |
| `internal/knowledge/` | Allowlisted external design references (`Approved` list) and per-component library documentation (`library.go`) |
| `internal/devserver/` | Detects a project's Vite app and runs its dev server (loopback port, own process group, idle reaper) for the live canvas preview |
| `internal/preview/` | File-polling watcher hub and WebSocket broadcast |
| `internal/project/` | Project files accessed through `os.Root`; `Resolve` is a lexical path helper, not sufficient for secure I/O |
| `internal/versions/` | Content-addressed project snapshots; list, download, and restore version history |
| `ui/src/` | Preact app: `api.ts`, `state.ts` (`useActivity`), `agent-context.tsx`, `pages/`, `components/` (`TerminalView`) |
| `mac/Sources`, `mac/Render`, `mac/Tests` | AppKit shell, WebKit renderer CLI, native tests |
| `content/` | Vendored design systems, skills, design templates, craft, project starters |
| `scripts/` | Build, review harnesses, fixtures |

## Development Commands
```bash
./scripts/build-mac.sh                 # Go + UI + Swift → build/πDesigner.app (ad-hoc signed)
./scripts/build-mac.sh --install       # also replaces /Applications/πDesigner.app
./scripts/build.sh                     # Go binaries → bin/, UI only if ui/node_modules exists
(cd ui && npm ci && npm run build)     # UI → ui/dist
go run ./cmd/pidesigner --data ./data --content ./content --ui ./ui/dist --port 7457
(cd ui && npm run dev)                 # Vite on :5174, proxies /api and /preview to :7457
```
Daemon flags worth knowing: `--port 0` (free port), `--print-url` (emits `PIDESIGNER_READY <url>`), `--exit-on-stdin-close`, `--pi <path>`.

To restart the installed dev app: quit `build/πDesigner.app`, then `open build/πDesigner.app`. Before killing it, check `/api/activity` (URL in `runtime.json`) so you don't close an open agent.

## Code Conventions & Common Patterns
- **Go:** use `gofmt`. Dependencies are injected through exported struct fields (`api.Server{Store, Catalog, Knowledge, Runner, Hub, Versions, DevServers}`), not globals. Register routes in `Server.Routes()` as Go 1.22+ method patterns (`"DELETE /api/projects/{id}"`).
- **HTTP errors:** `writeErr(w, status, msg)` → `{"error": msg}`; success → `writeJSON`. Request decoding rejects unknown fields. Resolve the project with `s.resolveProject(w, r)` and return when `!ok`.
- **Errors:** wrap with `fmt.Errorf`. User-facing strings say "πDesigner" and the agent's own name, or "your agent" when it is not known.
- **Concurrency:** `Runner` maps (`active`, `deleting`, `restoring`) share `r.mu`, and `wg` gates shutdown. The preview `Hub` and each watcher have their own mutex and stop via `sync.Once`.
- **Persistence:** SQLite is the source of truth (WAL, foreign keys, one connection, Store mutex). Artifacts are plain files under `projects/<slug>`.
- **Security:** `httpguard.Protect` wraps the entire app handler. API/WS require same-origin browser requests; Origin-less native clients remain supported. Preview responses must retain their CSP sandbox without `allow-same-origin`, including when opened standalone. Opaque-origin CORS exceptions are only for read-only preview assets. Use `os.Root` operations, not lexical validation followed by unrestricted `os.*` calls; file deletion must reject the root.
- **Deletion:** retain the project row/slug until all filesystem cleanup succeeds. Errors leave the project reserved for retry, preventing create/delete path reuse races.
- **Artifacts:** `BuildArtifact` returns `files[path]` descriptors (`encoding`, `content`, `mimeType`), not raw strings. UTF-8 text and base64 binaries preserve bytes; resolve dependencies relative to the entry's directory or project root.
- **UI state:** `useActivity` polls `/api/activity` for open terminals and project-list changes. Keep `ui/src/api.ts` types in sync with Go JSON.
- **Editor saves:** completion belongs to a project/file/generation and the submitted content snapshot. Keep newer edits dirty; block file selection during saves and conversation selection during create/send transitions.
- **Untrusted content:** knowledge documents and skill text are framed as *data, not instructions* in prompts. Keep that framing when editing `prompt.go`.
- **Content additions:**
  - Design system: `content/design-systems/<id>/DESIGN.md`. Optional files: `manifest.json`, `tokens.css`, `USAGE.md`, `components.html`, `preview/`.
  - Skill (`od.mode: app` makes it an application workflow offered to every new build): `content/skills/<id>/SKILL.md` with `---` YAML frontmatter (`name`, `description`, `triggers`, `od.mode`). Invalid frontmatter silently excludes the skill.
  - Template: `content/design-templates/<id>/SKILL.md`. IDs must not collide with skill IDs.
  - Knowledge source: append to `knowledge.Approved` in `internal/knowledge/updates.go`. HTTPS only, 512 KiB cap, hash-checked, explicit apply and rollback. No `DocumentURL` means browse-only.
- Visual and UI changes must respect `DESIGN.md` (tokens, artifact boundary, accessibility, execution states) and `PRODUCT.md` scope.

## Important Files
- `cmd/pidesigner/main.go`: flags, default data dir (`~/.pidesigner` for the CLI, `~/Library/Application Support/PiDesigner` for the app)
- `internal/app/app.go`: wiring and lifecycle
- `internal/api/api.go`, `internal/api/runner.go`, `internal/api/versions.go`: API surface, project exclusivity and instructions, version history
- `internal/agents/agents.go`, `internal/agents/detect.go`: supported CLIs, launch arguments, detection; `internal/api/terminal.go`: terminal routes and version recording
- `internal/agentext/pidesigner.ts`: agent tools (edit here; the data-dir copy is overwritten)
- `internal/prompt/prompt.go`, `internal/prompt/workflow.md`, `apps.md`, `libraries.md`: agent instructions
- `content/skills/{web,iphone,android,mac}-app/`, `content/starters/react/`: application workflows and the project every new build copies
- `internal/devserver/`: `manager.go` (dev servers), `relay.go` (preview bridge), `build.go` (built page)
- `mac/Sources/Daemon.swift`: child daemon launch, PATH, `PIDESIGNER_PI_BIN` override
- `mac/Sources/AppUpdates.swift`: Sparkle updater, native update state and preferences. Keep installation behind signed feeds/archives and retain the app's termination guards. Never embed GitHub tokens or private signing keys in the app.
- Data dir layout: `.daemon.lock`, `pidesigner.db`, `projects/`, `sessions/`, `renders/`, `versions/`, `agent/`, `knowledge/`, `preferences.json`, `runtime.json`
- Docs: `README.md`, `docs/activity-architecture.md`, `docs/design-reference-updates.md`, `docs/react-apps-verification.md`, `docs/releases.md`. Other `docs/*-verification.md` and `*-review.md` files are dated records, not current behaviour

## Runtime/Tooling Preferences
- Go **1.26** (`go.mod`). npm with `ui/package-lock.json` (no Bun, no Node engine pin). Preact + Vite + TypeScript (strict, `noEmit`).
- macOS 13+ on arm64. Swift is compiled directly with `swiftc` by `build-mac.sh`; there is no SwiftPM or Xcode project.
- There is no ESLint, Prettier, or Makefile. `.github/workflows/checks.yml` runs Go/UI/script tests and a native macOS build/DMG smoke check on PRs and main. Stable `v*` tags use `.github/workflows/release.yml` to publish free, unnotarized DMGs without Apple credentials. Optional Sparkle signing keys enable verified update feeds; absent keys mean manual downloads only. See `docs/releases.md`.
- `bin/`, `build/`, `ui/dist/`, `ui/node_modules/`, and `data/` are generated and gitignored. `scripts/fetch-sparkle.sh` downloads a pinned, SHA-256-verified Sparkle distribution into `build/deps`; it is linked directly by `swiftc` (no SwiftPM).
- `main` is the default branch. Land changes through a PR (`gh pr create` → `gh pr merge --merge`).

## Testing & QA
```bash
go test -race ./... && go vet ./...
(cd ui && npm test && npx tsc --noEmit && npm run build)   # node --test ui/tests/*.test.cjs
node --test scripts/tests/*.test.cjs    # clone/import safety, E2E failure semantics, agent-tool (todo_write/library_docs/render_preview) behavior
python3 -m unittest discover -s scripts/tests -p '*_test.py'
./scripts/test-mac.sh                  # native models/updater and signature verification (macOS)
./scripts/package-mac.sh --development # smoke DMG from build/πDesigner.app (macOS)
go build -o bin/pidesigner ./cmd/pidesigner # browser review requires this generated binary
node scripts/review-terminal.cjs        # agent picker + terminals in a real browser, fixture CLI
codesign --verify --deep --strict build/πDesigner.app
```
- **Go tests:** `t.TempDir()` for the DB and files, `t.Setenv` for environment, `httptest` recorders, and custom `RoundTripper` stubs for outbound HTTP. App tests boot the real server on temp data.
- **Fixture agent:** `scripts/fixtures/agent-cli.sh`, linked under a CLI's name on `PATH`. `BUILD_PAGE` in a prompt writes a page; `QUIT` exits 3.
- **Browser reviews:** use `ui/node_modules/playwright-core` with system Chrome (`CHROME_PATH` to override). Output goes to `.impeccable/review/`.
- **Review safety:** `review-ui.cjs` leaves its own fixture, never deletes a supplied project ID or rewrites metadata/preferences, and restores the prior active selection. Use isolated daemon data.
- **Obsolete with the built-in chat:** `scripts/design-bench.cjs`, `review-activity.cjs`, `review-models.cjs`, `review-native-activity.cjs`, `e2e.sh` and `fixtures/pi-rpc.cjs` drive the removed `/chat` and `/api/runs` routes and fail against the current daemon.
- **Renderer:** `pidesigner-render` disables WebKit occlusion throttling so requestAnimationFrame, canvas and WebGL pages run; `--wait MS` lets a live page run, `--at MS` seeks animation clocks (prefers the page's `window.pdSeek`).
- There is no coverage threshold. Add tests for consumer-visible behavior (API contracts, terminal lifecycle, path confinement), and record verification evidence in `docs/*-verification.md` when changing activity/UI behavior.
