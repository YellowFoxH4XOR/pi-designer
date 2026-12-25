#!/bin/sh
# Deterministic stand-in for an interactive agent CLI (claude, codex, …). Link
# it under the CLI's name on PATH. BUILD_PAGE writes a page, QUIT exits 3.
[ "$1" = "--version" ] && { echo "9.8.7 (fixture)"; exit 0; }
act() {
  case "$1" in *BUILD_PAGE*) printf '<!doctype html><title>Fixture</title><h1>Built in the terminal</h1>' > index.html; echo "WROTE index.html" ;; esac
  case "$1" in *QUIT*) exit 3 ;; esac
}
# Real CLIs probe the terminal first; an emulator that chokes shows nothing.
printf '\033[?2026$p'
echo "FIXTURE $(basename "$0") in $(basename "$PWD") tty=$(test -t 0 && echo yes) size=$(stty size)"
for arg in "$@"; do echo "ARG[$arg]"; done
act "$*"
trap 'echo "SIZE $(stty size)"' WINCH
while :; do
  if IFS= read -r line; then echo "GOT[$line]"; act "$line"
  else [ $? -gt 128 ] || exit 0; fi
done
