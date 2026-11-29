#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

DO_RESET=0
for arg in "$@"; do
  case "$arg" in
    --reset) DO_RESET=1 ;;
    --setup) ;;
  esac
done

BREW_PREFIX="$(brew --prefix 2>/dev/null || echo /opt/homebrew)"
LOCAL_BIN="$HOME/.local/bin"
SHIM_DIR="$LOCAL_BIN/watcher-shims"
LAB_DIR="$HOME/watcher-macos-lab"

mkdir -p "$LOCAL_BIN" "$SHIM_DIR"

# 1. Install watcher binary into ~/.local/bin (and brew bin if writable)
WATCHER_SRC="$REPO_ROOT/bin/watcher"
if [ ! -f "$WATCHER_SRC" ]; then
  echo "==> $WATCHER_SRC not found; building native macOS watcher binary..."
  (cd "$REPO_ROOT" && go build -v -o "$WATCHER_SRC" ./cmd/watcher)
fi

cp -f "$WATCHER_SRC" "$LOCAL_BIN/watcher.tmp.$$"
chmod +x "$LOCAL_BIN/watcher.tmp.$$"
mv -f "$LOCAL_BIN/watcher.tmp.$$" "$LOCAL_BIN/watcher"

if [ -n "$BREW_PREFIX" ] && [ -w "$BREW_PREFIX/bin" ]; then
  ln -sf "$LOCAL_BIN/watcher" "$BREW_PREFIX/bin/watcher"
fi

# Strip any old watcher-shims from PATH before checking for real macOS CLIs
CLEAN_PATH="$(printf '%s' "$PATH" | tr ':' '\n' | { grep -v "watcher-shims" || true; } | paste -s -d ':' -)"
export PATH="$LOCAL_BIN:/Applications/cmux.app/Contents/Resources/bin:$BREW_PREFIX/bin:$CLEAN_PATH"

# 2. Install & start real cmux (manaflow-ai/cmux) with CMUX_SOCKET_MODE=allowAll
echo "==> Installing manaflow-ai/cmux via Homebrew..."
export HOMEBREW_NO_AUTO_UPDATE=1
export HOMEBREW_NO_INSTALL_CLEANUP=1
brew tap manaflow-ai/cmux || true
brew install --cask cmux || true
if [ -d /Applications/cmux.app ]; then
  sudo xattr -dr com.apple.quarantine /Applications/cmux.app 2>/dev/null || true
fi

CMUX_CLI="/Applications/cmux.app/Contents/Resources/bin/cmux"
if [ -x "$CMUX_CLI" ]; then
  ln -sf "$CMUX_CLI" "$LOCAL_BIN/cmux"
  if [ -n "$BREW_PREFIX" ] && [ -w "$BREW_PREFIX/bin" ]; then
    ln -sf "$CMUX_CLI" "$BREW_PREFIX/bin/cmux"
  fi
else
  echo "Warning: cmux CLI not found at $CMUX_CLI"
fi

export CMUX_SOCKET_MODE=allowAll
CMUX_ONLINE=0
if [ -x /Applications/cmux.app/Contents/MacOS/cmux ]; then
  echo "==> Launching /Applications/cmux.app with CMUX_SOCKET_MODE=allowAll..."
  CMUX_SOCKET_MODE=allowAll nohup /Applications/cmux.app/Contents/MacOS/cmux >/tmp/cmux.log 2>&1 &
  for _ in $(seq 1 15); do
    if CMUX_SOCKET_MODE=allowAll cmux list-workspaces --json >/dev/null 2>&1; then
      CMUX_ONLINE=1
      break
    fi
    sleep 1
  done
fi

if [ "$CMUX_ONLINE" = "1" ]; then
  echo "✓ cmux Unix socket is online and responding to CLI commands."
else
  echo "Warning: cmux Unix socket did not respond within 15s (headless macOS VM display/Metal constraints may prevent GUI launch)."
  if [ -f /tmp/cmux.log ]; then
    echo "--- /tmp/cmux.log (tail) ---"
    tail -n 30 /tmp/cmux.log || true
    echo "----------------------------"
  fi
fi

# 3. Initialize $HOME/watcher-macos-lab test workspace
mkdir -p "$LAB_DIR"
if [ "$DO_RESET" = "1" ] || [ ! -d "$LAB_DIR/.watcher" ]; then
  rm -rf "$LAB_DIR/.watcher" "$LAB_DIR/.git" "$LAB_DIR/.gemini" "$LAB_DIR/AGENTS.md" "$LAB_DIR/CLAUDE.md"
  cd "$LAB_DIR"
  git init -q
  git config user.email "macos-test@watcher.dev"
  git config user.name "macOS Tester"

  watcher init >/dev/null
  watcher topic new "Zero Diff Symlinks" --parent core-architecture >/dev/null || true
  watcher topic new "Multiplexer Integrations" >/dev/null || true
  watcher switch core-architecture >/dev/null

  git add .
  git commit -q -m "chore: initial macos cmux lab"
fi

# 4. Create conversational macOS AI agent shims in ~/.local/bin/watcher-shims
has_native_cli() {
  local cmd="$1"
  local found
  found="$(PATH="$CLEAN_PATH" command -v "$cmd" 2>/dev/null || true)"
  if [ -n "$found" ]; then
    return 0
  fi
  return 1
}

for AGENT in claude agy gemini codex copilot; do
  if ! has_native_cli "$AGENT"; then
    TMP_SHIM="$SHIM_DIR/${AGENT}.tmp.$$"
    cat > "$TMP_SHIM" <<'SHIM_EOF'
#!/usr/bin/env bash
AGENT_NAME="$(basename "$0")"
export PATH="$HOME/.local/bin:/Applications/cmux.app/Contents/Resources/bin:/opt/homebrew/bin:$PATH"
export CMUX_SOCKET_MODE="${CMUX_SOCKET_MODE:-allowAll}"

case "${1:-}" in
  --version|-V|-v|version)
    echo "${AGENT_NAME} 1.0.0 (watcher-macos-shim)"
    exit 0
    ;;
  --help|-h|help)
    echo "Usage: ${AGENT_NAME} [--resume <id> | --conversation <id>]"
    exit 0
    ;;
  mcp)
    exit 0
    ;;
  plugin)
    PLUGINS_DIR="$HOME/.gemini/config/plugins"
    mkdir -p "$PLUGINS_DIR"
    SUBCMD="${2:-}"
    case "$SUBCMD" in
      install|add)
        TARGET=""
        for arg in "${@:3}"; do
          if [[ "$arg" != -* ]]; then
            TARGET="$arg"
          fi
        done
        if [ -n "$TARGET" ]; then
          PNAME="$(basename "$TARGET")"
          if [ -d "$TARGET" ]; then
            cp -rf "$TARGET" "$PLUGINS_DIR/$PNAME"
          else
            mkdir -p "$PLUGINS_DIR/$PNAME"
          fi
          echo "Installed plugin ${PNAME}"
        fi
        exit 0
        ;;
      list|ls)
        ALL_ARGS=" $* "
        if [[ "$ALL_ARGS" == *" --json "* ]]; then
          ITEMS=""
          for d in "$PLUGINS_DIR"/*; do
            [ -d "$d" ] || continue
            b="$(basename "$d")"
            if [ -n "$ITEMS" ]; then
              ITEMS="${ITEMS},"
            fi
            ITEMS="${ITEMS}{\"name\":\"${b}\",\"enabled\":true}"
          done
          echo "[${ITEMS}]"
        else
          for d in "$PLUGINS_DIR"/*; do
            [ -d "$d" ] || continue
            basename "$d"
          done
        fi
        exit 0
        ;;
      uninstall|remove|rm)
        TARGET=""
        for arg in "${@:3}"; do
          if [[ "$arg" != -* ]]; then
            TARGET="$arg"
          fi
        done
        if [ -n "$TARGET" ]; then
          PNAME="$(basename "$TARGET")"
          rm -rf "${PLUGINS_DIR:?}/$PNAME"
        fi
        exit 0
        ;;
      *)
        exit 0
        ;;
    esac
    ;;
esac

TOPIC_ID="${WATCHER_TOPIC_ID:-$(watcher current 2>/dev/null || echo none)}"
TOPIC_FILE="${WATCHER_TOPIC_PATH:-.watcher/active/topic.md}"
SYMLINK_TARGET="$(readlink .watcher/active 2>/dev/null || echo not-a-symlink)"

SESSION_UUID="macos-${AGENT_NAME}-$(date +%s)"
if [ "${1:-}" = "--resume" ] || [ "${1:-}" = "--conversation" ]; then
  if [ -n "${2:-}" ]; then
    SESSION_UUID="${2}"
  fi
fi
TRANSCRIPT_DIR="$HOME/.claude/projects/macos-lab"
mkdir -p "$TRANSCRIPT_DIR"
TRANSCRIPT_FILE="$TRANSCRIPT_DIR/${SESSION_UUID}.jsonl"

append_turn() {
  local role="$1"
  local text="$2"
  local escaped
  escaped="$(printf '%s' "$text" | sed 's/\\/\\\\/g; s/"/\\"/g' | tr '\n' ' ')"
  printf '{"type":"%s","uuid":"%s","timestamp":"%s","message":{"role":"%s","content":"%s"}}\n' \
    "$role" "$SESSION_UUID" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$role" "$escaped" >> "$TRANSCRIPT_FILE"
  printf '{"transcript_path":"%s","cwd":"%s"}' "$TRANSCRIPT_FILE" "$(pwd)" | watcher statusline >/dev/null 2>&1 || true
}

echo ""
echo -e "\033[1;36m╭────────────────────────────────────────────────────────────────────╮\033[0m"
echo -e "\033[1;36m│\033[0m  🤖 \033[1m${AGENT_NAME}\033[0m (macOS Agent Session — Oriented to Watcher Topic)         \033[1;36m│\033[0m"
echo -e "\033[1;36m│\033[0m  • Active Topic:   \033[1;32m${TOPIC_ID}\033[0m"
echo -e "\033[1;36m│\033[0m  • POSIX Symlink:  \033[0;33m.watcher/active -> ${SYMLINK_TARGET}\033[0m"
echo -e "\033[1;36m│\033[0m  • Steering File:  \033[0;37m${TOPIC_FILE}\033[0m"
echo -e "\033[1;36m╰────────────────────────────────────────────────────────────────────╯\033[0m"
echo ""
echo -e "\033[0;90mChat naturally (e.g. \"hi there\", \"checkpoint our progress\", \"subtopic cmux IPC\", \"status\", or \"exit\"):\033[0m"
echo ""

TURN_COUNT=0
while true; do
  echo -e "$(watcher statusline </dev/null)"
  read -r -p "[$AGENT_NAME]> " USER_INPUT || break

  TRIMMED="$(printf '%s' "$USER_INPUT" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
  if [ -z "$TRIMMED" ]; then
    continue
  fi

  LOWER="$(printf '%s' "$TRIMMED" | tr '[:upper:]' '[:lower:]')"
  case "$LOWER" in
    exit|/exit|quit|/quit|q)
      echo -e "\033[0;90mClosing ${AGENT_NAME} session and syncing transcript to Watcher...\033[0m"
      break
      ;;
  esac

  TURN_COUNT=$((TURN_COUNT + 1))
  append_turn "user" "$TRIMMED"
  TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"

  if [[ "$LOWER" == *"checkpoint"* ]]; then
    MSG="$(printf '%s' "$TRIMMED" | /usr/bin/perl -pe 's/^.*?checkpoint[\s:,-]*//i')"
    if [ -z "$MSG" ]; then
      MSG="Checkpointed progress from macOS ${AGENT_NAME} session (turn ${TURN_COUNT})"
    fi
    OUT="$(watcher checkpoint -m "$MSG" --agent "$AGENT_NAME" 2>&1)"
    REPLY="✓ Recorded checkpoint on topic '${TOPIC_ID}': ${OUT}"
    echo -e "\n\033[1;32m${REPLY}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [[ "$LOWER" == subtopic* ]] || [[ "$LOWER" == *"create subtopic"* ]] || [[ "$LOWER" == *"new subtopic"* ]]; then
    SUB_NAME="$(printf '%s' "$TRIMMED" | /usr/bin/perl -pe 's/^(?:create |new )?subtopic[: ]*//i')"
    if [ -z "$SUB_NAME" ]; then
      SUB_NAME="macOS Subtopic ${TURN_COUNT}"
    fi
    OUT="$(watcher topic new "$SUB_NAME" --parent "$TOPIC_ID" 2>&1)"
    TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"
    REPLY="✓ Created and switched to subtopic '${SUB_NAME}' under '${TOPIC_ID}'."
    echo -e "\n\033[1;32m${OUT}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [[ "$LOWER" == "new topic"* ]] || [[ "$LOWER" == *"create topic"* ]]; then
    TOP_NAME="$(printf '%s' "$TRIMMED" | /usr/bin/perl -pe 's/^(?:create |new )?topic[: ]*//i')"
    if [ -z "$TOP_NAME" ]; then
      TOP_NAME="macOS Topic ${TURN_COUNT}"
    fi
    OUT="$(watcher topic new "$TOP_NAME" 2>&1)"
    TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"
    REPLY="✓ Created topic '${TOP_NAME}'."
    echo -e "\n\033[1;32m${OUT}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [[ "$LOWER" == switch* ]]; then
    TARGET_TOP="$(printf '%s' "$TRIMMED" | /usr/bin/perl -pe 's/^switch(?: topic)?(?: to)?[: ]*//i')"
    OUT="$(watcher switch "$TARGET_TOP" 2>&1 || true)"
    TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"
    REPLY="Switched active topic: ${OUT}"
    echo -e "\n\033[1;36m${OUT}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [ "$LOWER" = "status" ] || [ "$LOWER" = "git status" ]; then
    echo ""
    echo "--- POSIX Symlink (.watcher/active) ---"
    ls -ld .watcher/active
    echo "--- Git Zero-Diff Check (git status --short) ---"
    git status --short
    REPLY="Checked POSIX symlink and git zero-diff status on '${TOPIC_ID}'."
    append_turn "assistant" "$REPLY"
    echo ""

  elif [[ "$TRIMMED" == !* ]]; then
    SHELL_CMD="${TRIMMED#!}"
    eval "$SHELL_CMD" || true
    append_turn "assistant" "Executed shell command: $SHELL_CMD"

  else
    TITLE="$(grep -m1 '^title:' .watcher/active/topic.md 2>/dev/null | sed 's/title:[[:space:]]*//;s/"//g' || echo "$TOPIC_ID")"
    SYMLINK_NOW="$(readlink .watcher/active 2>/dev/null || echo none)"
    REPLY="Hello! I am ${AGENT_NAME} running in macOS. I have read '.watcher/active/topic.md' -> '${SYMLINK_NOW}' (Topic: ${TITLE}). You said: \"${TRIMMED}\". Ask me to 'checkpoint <summary>', 'subtopic <name>', 'status', or 'exit' to test returning to the Watcher TUI!"
    echo ""
    echo -e "\033[1;35m● ${AGENT_NAME}:\033[0m ${REPLY}"
    echo ""
    append_turn "assistant" "$REPLY"
  fi
done
SHIM_EOF
    chmod +x "$TMP_SHIM"
    mv -f "$TMP_SHIM" "$SHIM_DIR/$AGENT"
  fi
done

# Helper: cmux-status
cat > "$LOCAL_BIN/cmux-status" <<'EOF'
#!/usr/bin/env bash
export CMUX_SOCKET_MODE=allowAll
export CMUX_QUIET=1
export PATH="$HOME/.local/bin:/Applications/cmux.app/Contents/Resources/bin:/opt/homebrew/bin:$PATH"
echo "=== cmux workspaces ==="
cmux list-workspaces --json 2>&1 || true
echo ""
echo "=== cmux workspace-groups ==="
cmux workspace-group list --json 2>&1 || true
echo ""
echo "=== watcher mux_groups.json ==="
if [ -f "$HOME/watcher-macos-lab/.watcher/mux_groups.json" ]; then
  cat "$HOME/watcher-macos-lab/.watcher/mux_groups.json"
else
  echo "(none yet — launch a session from Watcher first)"
fi
EOF
chmod +x "$LOCAL_BIN/cmux-status"

# Helper: stop-lab
cat > "$LOCAL_BIN/stop-lab" <<'EOF'
#!/usr/bin/env bash
touch /tmp/watcher-stop-macos-lab
echo "Stopping interactive macOS lab cleanly..."
EOF
chmod +x "$LOCAL_BIN/stop-lab"

# 5. Configure shell environment (~/.zshenv and ~/.zshrc)
ZSHENV_MARKER="# >>> watcher-macos-lab >>>"
if [ ! -f "$HOME/.zshenv" ] || ! grep -qF "$ZSHENV_MARKER" "$HOME/.zshenv"; then
  cat >> "$HOME/.zshenv" <<EOF

$ZSHENV_MARKER
export CMUX_SOCKET_MODE=allowAll
export WATCHER_MUX=cmux
export CMUX_QUIET=1
export PATH="$HOME/.local/bin:$HOME/.local/bin/watcher-shims:/Applications/cmux.app/Contents/Resources/bin:$BREW_PREFIX/bin:\$PATH"
# <<< watcher-macos-lab <<<
EOF
fi

ZSHRC_MARKER="# >>> watcher-macos-lab-banner >>>"
if [ ! -f "$HOME/.zshrc" ] || ! grep -qF "$ZSHRC_MARKER" "$HOME/.zshrc"; then
  cat >> "$HOME/.zshrc" <<EOF

$ZSHRC_MARKER
export CMUX_SOCKET_MODE=allowAll
export WATCHER_MUX=cmux
export CMUX_QUIET=1
export PATH="$HOME/.local/bin:$HOME/.local/bin/watcher-shims:/Applications/cmux.app/Contents/Resources/bin:$BREW_PREFIX/bin:\$PATH"
cd "$HOME/watcher-macos-lab" 2>/dev/null || true
EOF
  cat >> "$HOME/.zshrc" <<'EOF'
if [[ $- == *i* ]]; then
  echo ""
  echo "================================================================"
  echo " 🍎 Watcher macOS + cmux Interactive Lab"
  echo "    Workspace: $HOME/watcher-macos-lab"
  echo "    Commands:  watcher      (launch Watcher TUI)"
  echo "               cmux-status  (inspect cmux workspaces/groups)"
  echo "               stop-lab     (end this CI session cleanly)"
  echo "================================================================"
  echo ""
fi
# <<< watcher-macos-lab-banner <<<
EOF
fi

echo "✓ macOS cmux lab setup complete in $LAB_DIR"
