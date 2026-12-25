# Agent terminal verification

2026-12-25, macOS arm64.

- `go test -race ./internal/agents ./internal/terminal ./internal/app ./internal/api`: detection, launch arguments, login environment, PTY replay/resize/exit, paste sanitising, project exclusivity, foreign-origin refusal, version recording.
- `node scripts/review-terminal.cjs`: fixture CLI through the real daemon and Chrome. Fails on a bundle that miscompiles xterm.js mode queries.
- Real CLIs through the daemon, one-line brief:

| CLI | Result |
|---|---|
| omp 19.8.9, pi 1.11.0 | Built the page; preview updated |
| Copilot 1.0.129 | Ran, then waited at its own file permission prompt |
| Claude Code 2.1.358 | Opened with the prompt; not run to completion |
| opencode 2.6.7 | Opened with the prompt; not run to completion |
| Codex, Antigravity `agy` | Not installed; arguments follow vendor docs and are untested |

## Built-in pi chat removed

pi now opens in the terminal like every other CLI. `scripts/review-terminal.cjs` also covers: a picked element sent to the terminal, activity labels, and pi building a second project while another agent is open.
