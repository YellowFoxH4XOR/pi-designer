# πDesigner activity and Mac background lifecycle

All work happens in an agent CLI running in a pseudo-terminal. πDesigner knows when a terminal is open and when files change. It does not know what the CLI is doing, and does not guess.

## Ownership

- `internal/terminal`: one PTY session per project: process group, scrollback replay, resize, paste sanitising, WebSocket.
- `internal/api/terminal.go`: start, prompt, close and status routes. An open terminal holds `Runner.active[projectID]`, which refuses restore, delete and a second terminal. Keeps one version per request, saved when files change and settle, updated until the next request, and on exit.
- `internal/api/activity.go`: `GET /api/activity`.
- `ui/src/activity.ts`, `ui/src/state.ts` (`useActivity`), `ui/src/components/Activity.tsx`: project labels and the Activity control.
- `mac/Sources/ActivityModels.swift`, `ActivityService.swift`, `ActivitySurface.swift`: native decoding, polling, menu bar and notch panel.
- `mac/Sources/main.swift`: the Quit guard, window, menus and the exact-origin preferences bridge.
- `mac/Sources/Daemon.swift`: owns the bundled daemon and its stdin parent-death guard.
- `internal/httpguard`: loopback Host and same-origin browser checks around the entire app handler, including WebSocket upgrades.
- `internal/app/data_lock.go`: exclusive data-directory ownership, held until HTTP drains and the store closes.

## API

`GET /api/activity` returns `{activities, projects}`. There is one activity per open terminal, newest first: `runId` (`terminal:<project>:<started ms>`), `projectId`, `projectName`, `conversationId`, `label` ("pi is open"), `model` (the agent's name), `startedAt`, and the constants `status: "running"`, `phase: "terminal"`, `attention: false`, which the Mac app's decoder expects. `projects` changes when the project list does. The browser polls every 1.5 seconds and the native controller every second.

## Mac behavior

Closing hides the workspace and retains source drafts; open agents keep running. Explicit Quit checks unsaved source and fetches current activity rather than relying on the last poll, names how many agent terminals will close, and checks again before quitting. The panel appears below the camera/menu-bar area while an agent is open and the workspace is not visible. "Close terminal" there calls `DELETE /api/projects/{id}/terminal`.

`ActivityService` still contains a notification queue for finished, failed and attention outcomes. No agent CLI reports those reliably, so nothing feeds it and Settings does not offer it.

## Verification

- Go: `internal/terminal`, `internal/agents`, `internal/app`, `internal/api`.
- `scripts/review-terminal.cjs`: real daemon and Chrome with a fixture CLI.
- `mac/Tests/main.swift`: native models and preferences.
