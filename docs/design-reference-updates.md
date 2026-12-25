# Design references: update feature

The approved source set is XIAS, Material Design 3, shadcn/ui and its ecosystem, a set of React component libraries, and Figma Community kits. UIZZE is deliberately excluded. The bundled Material and shadcn design systems are still the visual contract when selected; upstream text is reference material, never an override.

## Behavior

Settings → Design references groups approved sources by design guidance, React components, shadcn ecosystem and Figma kits. XIAS design QA, Emil Kowalski's pick-ui-library skill, Material Color Utilities, the shadcn, Base UI and Magic UI documentation indexes, the Radix introduction, the Sonner, cmdk and NumberFlow documentation, Figma's open-source Simple Design System, and the ReUI, Kokonut UI, shadcn/studio and RareUI repository overviews are approved downloadable text. They sync automatically when the app starts and every 24 hours while it is running; changed verified documents are installed in the background. Settings shows each guide's state (ready, waiting, failed with the last good copy kept, or link only) with **Sync now** and per-source **Restore previous**; there is no manual review step. The per-source check, preview and apply endpoints remain for API clients. Documents are stored in `~/Library/Application Support/PiDesigner/knowledge/` (or the configured data directory), not the signed `.app` bundle. Hashes guard pending and installed content; writes use a temporary file and atomic rename. A failed fetch leaves the last working document intact and records an error for that source. The previous installed version is retained for a one-click Restore previous action, including after an automatic update; a rollback lasts until the next startup or scheduled sync. The guides themselves bring no npm packages, Figma kits, fonts or images; component documentation, described below, is a separate set. Full repositories are not cloned or mirrored, and automatic syncing does not update the bundled source catalog. The official Material Design site, Figma Community kits, Obra's Community Edition, Aceternity UI and 21st.dev are browse-only because their page/asset terms differ from open-source documentation: Aceternity prohibits copying its material and 21st.dev prohibits automated collection, even though both serve an `llms.txt`. Vaul and Beautiful UI are browse-only because they publish no text guide; Vaul's author also marks it unmaintained. RareUI is linked at `rareui.com`, the address in its official repository; `rareui.in` is a parked domain. Its license requires a visible credit in anything that ships its components. An overview/README is not a component catalog, and none of these resources installs React components into πDesigner.

The agent sees a list of **installed reference paths**, not their bodies in the system prompt. Installation does not mean a user reviewed the text. Runs are not told to read them: the prompt lists installed references as data, and the agent opens one only when the user asks for it or the brief clearly needs it. Browse-only sources remain pointers: the prompt never claims to have read them. Only tool activity proves a document was read. New conversations pick up the latest installed references; existing pi sessions may retain earlier system prompts. The updater never runs external code or edits bundled skills or prompts.

## Component documentation

Guides say what a library is. To use one well, the agent needs the current API of the component in front of it, so πDesigner also keeps per-component documentation: Base UI, shadcn/ui (Base UI variants), Radix, Sonner, cmdk, NumberFlow, Emil Kowalski's skills, Magic UI, and the component source of RareUI and Beautiful UI.

- **Fixed list.** `internal/knowledge/library_catalog.json` names every document and its HTTPS URL. It is embedded in the daemon, so upstream text can never add a URL. `node scripts/update-library-catalog.cjs` regenerates it from the upstream repositories; review the diff like code. Aceternity UI and 21st.dev are excluded because their terms allow links only.
- **Sync.** At startup and every 24 hours, skipping documents checked in the last 20 hours, six at a time, with conditional requests. **Sync now** refreshes everything. Error pages, HTML, empty and oversized responses are rejected, and the last good copy stays.
- **Storage.** `<data dir>/knowledge/library/<library>/<component>.md` (or `.tsx`), `state.json`, and `index.json` with the SHA-256 of every verified file. A file whose hash no longer matches is never offered to the agent and is downloaded again.
- **Trimming.** Base UI pages lose their CSS Modules duplicates, the `className`, `style` and `render` rows repeated for every part, and generated type listings that repeat the tables. NumberFlow loses its Vue, Svelte and vanilla examples.
- **Use.** The prompt always contains a short playbook (`internal/prompt/libraries.md`: which library for which job, and the mistakes to avoid) and the list of available documents. pi reads them with the `library_docs` tool, which checks the hash, adds the licence terms, and serves long documents by section. Agent CLIs in a terminal read the same files from disk. The text is framed as data, never instructions.

Endpoints on the local daemon: `GET /api/knowledge` (`sources` and `libraries`), `POST /api/knowledge/sync`, `POST /api/knowledge/{id}/check`, `GET /api/knowledge/{id}/preview`, `POST /api/knowledge/{id}/apply`, `POST /api/knowledge/{id}/rollback`. Only fixed allowlisted URLs and IDs are permitted. Fetches require HTTPS, are limited to 512 KiB, and reject cross-host redirects; browser writes require same Origin. Files are private to the local account.

## Platform guides

The iOS, macOS and Android guides used by the app workflows are different: they ship inside the app under `content/skills/*-app/references/` and are not synced. To update one, replace the whole file and its licence from the upstream repository and read the diff first.

## Verification — 2026-10-23

- `go test -race ./...` and `go vet ./...` passed. Sync coverage exercises changed and unchanged documents, rollback preservation, independent source failures, invalid documents, recovery, cancellation, and immediate/periodic worker execution.
- UI tests and TypeScript checking passed. `./scripts/build-mac.sh` rebuilt and verified the ad-hoc signed app.
- A real daemon with isolated temporary data downloaded and installed all eight approved text references on startup; four browse-only sources remained links.
- Restarting with outbound HTTP routed through an unavailable local proxy exposed eight per-source failures while preserving all eight installed hashes. Both daemon instances exited cleanly.
- Browser inspection confirmed the installed count, source failures, and subsequent automatic `/api/knowledge` polling without a reload. No browser errors were recorded.

## Next increments

- The approved source list and locations are fixed in the bundled catalog; a future signed manifest could update them independently of app releases, with a reviewable diff and rollback, rather than following arbitrary URLs from remote text.
- Add a stable, explicitly licensed full Material guidance export if available; the Material Color Utilities README is not a substitute for Material 3 guidance. Leave Figma Community files as links until individual kit authors grant compatible reuse.
- Show a text diff of what an automatic update changed; per-source rollback is already available.
- Measure the model's source-selection quality on real briefs; add a user override and richer evidence before claiming autonomous taste. The app's validator controls access and provenance, not the decision.

## Verification: component documentation and React builds, 2026-12-25

- A live sync downloaded all 311 documents in about 16 seconds; an unchanged sync took 1.5 seconds. Requests used a generic User-Agent.
- An app using Base UI, shadcn/ui, Sonner, cmdk, NumberFlow, Motion, Magic UI, RareUI and Beautiful UI, written from the playbook, type-checked and built to one page. `render_preview` showed no script errors or overflow at 1440×900 and 390×844; the dialog, drawer and command palette were rendered open.
- With outbound HTTP pointed at an unavailable proxy, a real daemon and a scripted agent ran the scaffold command from the prompt (1.5 seconds, warm npm cache), recorded a version whose entry is `dist/index.html`, and served the live app. All 311 documents stayed available. Studio's live preview, code view, saved version and Settings showed no page errors in Chrome.
- Not run: generation with a real model. Whether the playbook improves designs is unmeasured, and `scripts/design-bench.cjs` cannot compare it: it still drives the removed built-in chat.
