#!/usr/bin/env bash
set -euo pipefail
trap 'echo "===> ERROR: Smoke test failed at line $LINENO while executing command: $BASH_COMMAND"' ERR

BIN="${1:-$(pwd)/bin/watcher}"
if command -v cygpath >/dev/null 2>&1; then
  BIN="$(cygpath -u "$BIN")"
elif [[ "$BIN" != /* ]]; then
  BIN="$(pwd)/$BIN"
fi
if [ ! -x "$BIN" ]; then
  chmod +x "$BIN" 2>/dev/null || true
fi

WORK_DIR="$(mktemp -d)"
HOME_DIR="$(mktemp -d)"
trap 'rm -rf "$WORK_DIR" "$HOME_DIR"' EXIT
export HOME="$HOME_DIR"
export USERPROFILE="$HOME_DIR"

cd "$WORK_DIR"
git init -q
git config user.email "ci@watcher.dev"
git config user.name "Watcher CI"

# 1. Initialize workspace
"$BIN" init
test -f AGENTS.md
test -f CLAUDE.md
test -f .gemini/rules/watcher.md

git add .
git commit -q -m "chore: initial watcher workspace"

# 2. Create subtopic and additional topic ('core-architecture' is created by watcher init)
"$BIN" topic new "Zero Diff Symlinks" --parent core-architecture
"$BIN" topic new "Multiplexer Integrations"

# 3. Switch topics and verify POSIX symlinks on macOS/Linux
"$BIN" switch zero-diff-symlinks
ACTIVE_OUT="$("$BIN" current)"
echo "  -> Active topic output: $ACTIVE_OUT"
echo "$ACTIVE_OUT" | grep -q "zero-diff-symlinks"

if [ "${RUNNER_OS:-Unix}" != "Windows" ]; then
  if [ ! -L ".watcher/active" ]; then
    echo "FAIL: Expected .watcher/active to be a POSIX symlink!"
    exit 1
  fi
  LINK_TARGET="$(readlink .watcher/active)"
  echo "  -> Verified POSIX relative symlink: .watcher/active -> $LINK_TARGET"
fi

# 4. Record checkpoint & verify statusline (both direct and piped JSON telemetry)
"$BIN" checkpoint -m "Verified cross-platform CLI smoke test" --agent "ci-runner"
STATUSLINE="$("$BIN" statusline </dev/null)"
echo "  -> Statusline output: $STATUSLINE"
echo "$STATUSLINE" | grep -q "zero-diff-symlinks"

TELEMETRY_LINE="$(printf '{"context_window":{"used_percentage":50}}' | "$BIN" statusline)"
echo "$TELEMETRY_LINE" | grep -q "50%"

# 5. Verify Zero-Diff Git Steering Invariant
GIT_DIFF="$(git status --porcelain -- AGENTS.md CLAUDE.md .gemini/rules/watcher.md)"
if [ -n "$GIT_DIFF" ]; then
  echo "ERROR: Tracked steering files were dirtied:"
  echo "$GIT_DIFF"
  exit 1
fi
echo "  -> Verified Zero-Diff invariant on AGENTS.md, CLAUDE.md, and .gemini/rules/watcher.md"

# 6. Verify global rule installer in isolated HOME
"$BIN" install --global >/dev/null
test -f "$HOME_DIR/.claude/rules/watcher.md"
test -f "$HOME_DIR/.gemini/antigravity/rules/watcher.md"
test -f "$HOME_DIR/.claude/settings.json"
echo "  -> Verified global rule installation in isolated HOME ($HOME_DIR)"

# 7. Verify tmux topic & subtopic grouped windows (if tmux is installed)
if command -v tmux >/dev/null 2>&1; then
  TMUX_SOCKET_NAME="watcher-ci-$$"
  tmux -L "$TMUX_SOCKET_NAME" new-session -d -s main -n "cockpit"
  tmux -L "$TMUX_SOCKET_NAME" set-option -g remain-on-exit on >/dev/null
  TMUX_ENV="$(tmux -L "$TMUX_SOCKET_NAME" display-message -p '#{socket_path},#{pid},0')"
  export TMUX="$TMUX_ENV"

  "$BIN" launch true --tab --topic core-architecture
  "$BIN" launch true --tab --topic zero-diff-symlinks

  WINDOWS="$(tmux -L "$TMUX_SOCKET_NAME" list-windows -a -F '#{session_name}: #{window_name}')"
  tmux -L "$TMUX_SOCKET_NAME" kill-server 2>/dev/null || true
  unset TMUX
  echo "  -> Verified tmux grouped windows (topic + subtopic):"
  echo "$WINDOWS" | sed 's/^/     /'
  echo "$WINDOWS" | grep -q "core-architecture • true"
  echo "$WINDOWS" | grep -q "↳ zero-diff-symlinks • true"
fi
