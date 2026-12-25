# React, libraries and application workflows: verification

Checked on macOS arm64 on 2026-12-25. No model inference was run for these checks; agents were fixture CLIs unless noted.

| Area | Evidence |
|---|---|
| Go | `go vet ./...`, `go test -race ./...` |
| UI | `npm test` (19 tests), `npx tsc --noEmit`, `npm run build` |
| Scripts | `node --test scripts/tests/*.test.cjs` (30), `python3 -m unittest discover -s scripts/tests -p '*_test.py'` |
| Native | `scripts/test-mac.sh`; `scripts/build-mac.sh` and `codesign --verify --deep --strict` |
| Terminals in a browser | `node scripts/review-terminal.cjs`, 8 of 8 |
| One version per request | `TestEachRequestKeepsOneVersion`, `TestReplaceUpdatesOnlyTheLatestVersion` |
| Refining several elements | Throwaway end-to-end script against a live Vite project, 15 of 15 in both Chrome and WebKit; source locations also checked by hand on a real React project |
| Application workflows | Throwaway script on an isolated daemon: each choice sets its preview frame, a chosen workflow is the only one in the instructions, the default workflow lists all four, no sideways scroll at 1024px |
| Starter helpers | `src/lib/app.ts` built from the starter and run in Chrome inside `sandbox="allow-scripts allow-forms"` and in a normal tab: no page errors; stored state and the route survive a reload in the normal tab |

Measured in that sandbox: `localStorage`, IndexedDB and `document.cookie` throw `SecurityError`, `confirm()` returns `false`, and hash navigation works. `internal/prompt/apps.md` relies on this.

Not covered: a real agent building an application with the new workflows, and the starter helpers in WebKit.
