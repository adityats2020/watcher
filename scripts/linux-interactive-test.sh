#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(pwd)"
LINUX_BIN="$REPO_ROOT/bin/watcher-linux-amd64"

DO_RESET=0
SETUP_ONLY=0
for arg in "$@"; do
  case "$arg" in
    --reset) DO_RESET=1 ;;
    --setup-only) SETUP_ONLY=1 ;;
  esac
done

if [ ! -f "$LINUX_BIN" ]; then
  echo "Error: $LINUX_BIN not found. Run .\scripts\start-linux-test.ps1 to build it first."
  exit 1
fi

# 1. Atomically install watcher into ~/.local/bin so running binaries in other windows are never truncated
mkdir -p "$HOME/.local/bin"
cp -f "$LINUX_BIN" "$HOME/.local/bin/watcher.tmp.$$"
chmod +x "$HOME/.local/bin/watcher.tmp.$$"
mv -f "$HOME/.local/bin/watcher.tmp.$$" "$HOME/.local/bin/watcher"

# Strip any old watcher-shims from PATH before checking for real Linux CLIs
CLEAN_PATH="$(echo "$PATH" | tr ':' '\n' | grep -v "watcher-shims" | paste -sd ':' -)"
export PATH="$HOME/.local/bin:$CLEAN_PATH"

# 2. Persistent Linux test workspace in $HOME/watcher-linux-lab (with /tmp/watcher-linux-lab symlink)
#    so reboot/temp cleanups or resets NEVER delete the CWD inode under saved Herdr/tmux workspaces.
LAB_DIR="$HOME/watcher-linux-lab"
mkdir -p "$LAB_DIR"
if [ ! -L /tmp/watcher-linux-lab ]; then
  if [ -d /tmp/watcher-linux-lab ]; then
    rm -rf /tmp/watcher-linux-lab 2>/dev/null || true
  fi
  ln -s "$LAB_DIR" /tmp/watcher-linux-lab 2>/dev/null || true
fi

if [ "$DO_RESET" == "1" ] || [ ! -d "$LAB_DIR/.watcher" ]; then
  rm -rf "$LAB_DIR/.watcher" "$LAB_DIR/.git" "$LAB_DIR/.gemini" "$LAB_DIR/AGENTS.md" "$LAB_DIR/CLAUDE.md"
  cd "$LAB_DIR"
  git init -q
  git config user.email "linux-test@watcher.dev"
  git config user.name "Linux Tester"

  watcher init >/dev/null
  watcher topic new "Zero Diff Symlinks" --parent core-architecture >/dev/null || true
  watcher topic new "Multiplexer Integrations" >/dev/null || true
  watcher switch core-architecture >/dev/null

  git add .
  git commit -q -m "chore: initial linux test workspace"
else
  cd "$LAB_DIR"
  rm -rf "$LAB_DIR/.watcher/topics/architecture-decisions"
  if [ ! -d "$LAB_DIR/.watcher/topics/core-architecture/subtopics/zero-diff-symlinks" ]; then
    watcher topic new "Zero Diff Symlinks" --parent core-architecture >/dev/null 2>&1 || true
  fi
fi

# 3. Create conversational Linux AI agent shims atomically in ~/.local/bin/watcher-shims
#    for any agent CLI not natively installed as a Linux ELF/script binary in WSL.
SHIM_DIR="$HOME/.local/bin/watcher-shims"
mkdir -p "$SHIM_DIR"

has_native_linux_cli() {
  local cmd="$1"
  local found
  found="$(PATH="$CLEAN_PATH" command -v "$cmd" 2>/dev/null || true)"
  # Ignore Windows /mnt/c binaries since they cannot run inside /tmp ext4 paths
  if [ -n "$found" ] && [[ "$found" != /mnt/* ]] && [[ "$found" != *.exe ]] && [[ "$found" != *.cmd ]]; then
    return 0
  fi
  return 1
}

for AGENT in claude agy gemini codex copilot; do
  if ! has_native_linux_cli "$AGENT"; then
    TMP_SHIM="$SHIM_DIR/${AGENT}.tmp.$$"
    cat > "$TMP_SHIM" <<'SHIM_EOF'
#!/usr/bin/env bash
AGENT_NAME="$(basename "$0")"
export PATH="$HOME/.local/bin:$PATH"

# Handle non-interactive probe & plugin management subcommands cleanly (e.g. Herdr agent/plugin detection)
case "${1:-}" in
  --version|-V|-v|version)
    echo "${AGENT_NAME} 1.0.0 (watcher-linux-shim)"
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

# Prepare a real JSONL transcript file so Watcher TUI records & previews conversation turns!
SESSION_UUID="linux-${AGENT_NAME}-$(date +%s)"
if [ "${1:-}" == "--resume" ] || [ "${1:-}" == "--conversation" ]; then
  if [ -n "${2:-}" ]; then
    SESSION_UUID="${2}"
  fi
fi
TRANSCRIPT_DIR="$HOME/.claude/projects/linux-lab"
mkdir -p "$TRANSCRIPT_DIR"
TRANSCRIPT_FILE="$TRANSCRIPT_DIR/${SESSION_UUID}.jsonl"

append_turn() {
  local role="$1"
  local text="$2"
  # Escape quotes and backslashes for JSONL
  local escaped
  escaped="$(printf '%s' "$text" | sed 's/\\/\\\\/g; s/"/\\"/g' | tr '\n' ' ')"
  printf '{"type":"%s","uuid":"%s","timestamp":"%s","message":{"role":"%s","content":"%s"}}\n' \
    "$role" "$SESSION_UUID" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$role" "$escaped" >> "$TRANSCRIPT_FILE"
  # Sync transcript to Watcher via statusline telemetry
  printf '{"transcript_path":"%s","cwd":"%s"}' "$TRANSCRIPT_FILE" "$(pwd)" | watcher statusline >/dev/null 2>&1 || true
}

echo ""
echo -e "\033[1;36m╭────────────────────────────────────────────────────────────────────╮\033[0m"
echo -e "\033[1;36m│\033[0m  🤖 \033[1m${AGENT_NAME}\033[0m (WSL2 Linux Agent Session — Oriented to Watcher Topic)  \033[1;36m│\033[0m"
echo -e "\033[1;36m│\033[0m  • Active Topic:   \033[1;32m${TOPIC_ID}\033[0m"
echo -e "\033[1;36m│\033[0m  • POSIX Symlink:  \033[0;33m.watcher/active -> ${SYMLINK_TARGET}\033[0m"
echo -e "\033[1;36m│\033[0m  • Steering File:  \033[0;37m${TOPIC_FILE}\033[0m"
echo -e "\033[1;36m╰────────────────────────────────────────────────────────────────────╯\033[0m"
echo ""
echo -e "\033[0;90mChat naturally (e.g. \"hi there\", \"checkpoint our progress\", \"subtopic Linux PTY\", \"status\", or \"exit\"):\033[0m"
echo ""

TURN_COUNT=0
while true; do
  echo -e "$(watcher statusline </dev/null)"
  read -r -p "[$AGENT_NAME]> " USER_INPUT || break

  TRIMMED="$(echo "$USER_INPUT" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
  if [ -z "$TRIMMED" ]; then
    continue
  fi

  LOWER="$(echo "$TRIMMED" | tr '[:upper:]' '[:lower:]')"
  case "$LOWER" in
    exit|/exit|quit|/quit|q)
      echo -e "\033[0;90mClosing ${AGENT_NAME} session and syncing transcript to Watcher...\033[0m"
      break
      ;;
  esac

  TURN_COUNT=$((TURN_COUNT + 1))
  append_turn "user" "$TRIMMED"
  TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"

  # Route natural language Watcher actions or conversational responses
  if [[ "$LOWER" == *"checkpoint"* ]]; then
    MSG="${TRIMMED#*checkpoint}"
    MSG="$(echo "$MSG" | sed 's/^[[:space:]:,-]*//')"
    if [ -z "$MSG" ]; then
      MSG="Checkpointed progress from Linux ${AGENT_NAME} session (turn ${TURN_COUNT})"
    fi
    OUT="$(watcher checkpoint -m "$MSG" --agent "$AGENT_NAME" 2>&1)"
    REPLY="✓ Recorded checkpoint on topic '${TOPIC_ID}': ${OUT}"
    echo -e "\n\033[1;32m${REPLY}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [[ "$LOWER" == subtopic* ]] || [[ "$LOWER" == *"create subtopic"* ]] || [[ "$LOWER" == *"new subtopic"* ]]; then
    SUB_NAME="$(echo "$TRIMMED" | sed -E 's/^(create |new )?subtopic[: ]*//i')"
    if [ -z "$SUB_NAME" ]; then
      SUB_NAME="Linux Subtopic ${TURN_COUNT}"
    fi
    OUT="$(watcher topic new "$SUB_NAME" --parent "$TOPIC_ID" 2>&1)"
    TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"
    REPLY="✓ Created and switched to subtopic '${SUB_NAME}' under '${TOPIC_ID}'."
    echo -e "\n\033[1;32m${OUT}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [[ "$LOWER" == "new topic"* ]] || [[ "$LOWER" == *"create topic"* ]]; then
    TOP_NAME="$(echo "$TRIMMED" | sed -E 's/^(create |new )?topic[: ]*//i')"
    if [ -z "$TOP_NAME" ]; then
      TOP_NAME="Linux Topic ${TURN_COUNT}"
    fi
    OUT="$(watcher topic new "$TOP_NAME" 2>&1)"
    TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"
    REPLY="✓ Created topic '${TOP_NAME}'."
    echo -e "\n\033[1;32m${OUT}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [[ "$LOWER" == switch* ]]; then
    TARGET_TOP="$(echo "$TRIMMED" | sed -E 's/^switch( topic)?( to)?[: ]*//i')"
    OUT="$(watcher switch "$TARGET_TOP" 2>&1 || true)"
    TOPIC_ID="$(watcher current 2>/dev/null || echo "$TOPIC_ID")"
    REPLY="Switched active topic: ${OUT}"
    echo -e "\n\033[1;36m${OUT}\033[0m\n"
    append_turn "assistant" "$REPLY"

  elif [ "$LOWER" == "status" ] || [ "$LOWER" == "git status" ]; then
    echo ""
    echo "--- POSIX Symlink (.watcher/active) ---"
    ls -ld .watcher/active
    echo "--- Git Zero-Diff Check (git status --short) ---"
    git status --short
    REPLY="Checked POSIX symlink and git zero-diff status on '${TOPIC_ID}'."
    append_turn "assistant" "$REPLY"
    echo ""

  elif [[ "$TRIMMED" == !* ]]; then
    # Allow running raw Linux shell commands with !<cmd>
    SHELL_CMD="${TRIMMED#!}"
    eval "$SHELL_CMD" || true
    append_turn "assistant" "Executed shell command: $SHELL_CMD"

  else
    # Natural conversational AI response grounded in .watcher/active/topic.md
    TITLE="$(grep -m1 '^title:' .watcher/active/topic.md 2>/dev/null | sed 's/title:[[:space:]]*//;s/"//g' || echo "$TOPIC_ID")"
    SYMLINK_NOW="$(readlink .watcher/active 2>/dev/null || echo none)"
    REPLY="Hello! I am ${AGENT_NAME} running in your WSL2 Linux environment. I have read '.watcher/active/topic.md' -> '${SYMLINK_NOW}' (Topic: ${TITLE}). You said: \"${TRIMMED}\". Ask me to 'checkpoint <summary>', 'subtopic <name>', 'status', or 'exit' to test returning to the Watcher TUI!"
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
export PATH="$SHIM_DIR:$PATH"

if [ "$SETUP_ONLY" == "1" ]; then
  exit 0
fi

# 4. Write a dedicated tmux config for the Linux test lab
TMUX_CONF="/tmp/watcher-linux-tmux.conf"
cat > "$TMUX_CONF" <<'EOF'
set -g mouse on
setw -g aggressive-resize on
set -g set-titles on
set -g set-titles-string "🐧 📁 #{?@watcher_group,#{@watcher_group},#S} │ #W"
set -g default-terminal "screen-256color"
set -g status-position bottom
set -g status-interval 2
set -g status-style "bg=#0f172a,fg=#e2e8f0"
set -g status-left-length 45
set -g status-left "#[fg=#8b5cf6,bold] 🐧 #[fg=#10b981,bold]📁 #{?@watcher_group,#{@watcher_group},#S} #[fg=#475569]│ "
set -g status-right-length 90
set -g status-right "#(~/.local/bin/watcher statusline --compact </dev/null) #[fg=#475569]│ #[fg=#94a3b8]%H:%M "
set -g window-status-format "#[fg=#94a3b8] #I:#W "
set -g window-status-current-format "#[bg=#1e293b,fg=#06b6d4,bold] #I:#W "
EOF

echo "================================================================"
echo " 🐧 Launching Watcher Interactive Linux Lab in WSL2"
echo "    Workspace: $LAB_DIR (real Linux ext4 filesystem)"
echo "    Multiplexer: Herdr (hc) if running, or tmux 3.4 fallback"
echo "    Navigation: Use ← / → arrows to collapse/expand topic trees!"
echo "================================================================"

if [ -n "${HC_TERMINAL_ID:-}" ] || [ -n "${HERDR_SESSION:-}" ]; then
  cd "$LAB_DIR"
  export PATH="$HOME/.local/bin:$SHIM_DIR:$PATH"
  exec watcher
fi

COCKPIT_CMD="cd '$LAB_DIR' && export PATH='$HOME/.local/bin:$SHIM_DIR:$PATH' && clear && watcher; echo ''; echo '✓ Exited Watcher TUI cleanly to Linux shell. Run \"watcher\" to reopen or \"exit\" to leave the lab.'; exec bash"

# Check if another terminal tab is ALREADY attached to watcher-linux-lab
ACTIVE_CLIENTS="$(tmux -L watcher-linux-lab list-clients 2>/dev/null || true)"
if [ -z "$ACTIVE_CLIENTS" ]; then
  # No terminal is currently attached: clean up any stale detached tmux server and start fresh
  tmux -L watcher-linux-lab kill-server 2>/dev/null || true
  rm -f "$LAB_DIR/.watcher/mux_groups.json" /tmp/watcher-tmux-redirected /tmp/watcher-tmux-focus-target
fi

rm -f /tmp/watcher-tmux-redirected /tmp/watcher-tmux-focus-target

# Use the exact Windows Terminal tab index detected by start-linux-test.ps1 (or fallback to client count)
WT_TAB_IDX="${WATCHER_WT_TAB_IDX:-}"
if [ -z "$WT_TAB_IDX" ]; then
  WT_TAB_IDX=0
  if [ -n "$ACTIVE_CLIENTS" ]; then
    WT_TAB_IDX="$(echo "$ACTIVE_CLIENTS" | wc -l | tr -d ' ')"
  fi
fi

LAUNCH_SESS="launchpad-$$"
tmux -L watcher-linux-lab -f "$TMUX_CONF" new-session -s "$LAUNCH_SESS" -n "cockpit" "$COCKPIT_CMD" \; \
  set-environment -g PATH "$HOME/.local/bin:$SHIM_DIR:$PATH" \; \
  set-option @watcher_group "cockpit" \; \
  set-option @watcher_wmux_ws "${WMUX_WORKSPACE_ID:-}" \; \
  set-option @watcher_wmux_surf "${WMUX_SURFACE_ID:-}" \; \
  set-option @watcher_wt_idx "$WT_TAB_IDX" \; \
  set-option @watcher_wt_hwnd "${WATCHER_WT_HWND:-}" || true

# If Watcher redirected this launch into an existing tmux topic session in another tab/window:
# Quit Watcher in this tab and output the target tab's host coordinates so PowerShell shifts focus across windows!
if [ -f /tmp/watcher-tmux-redirected ]; then
  TARGET_GROUP="$(cat /tmp/watcher-tmux-redirected)"
  rm -f /tmp/watcher-tmux-redirected
  TARGET_WS="$(tmux -L watcher-linux-lab show-options -t "=$TARGET_GROUP" -v @watcher_wmux_ws 2>/dev/null || true)"
  TARGET_SURF="$(tmux -L watcher-linux-lab show-options -t "=$TARGET_GROUP" -v @watcher_wmux_surf 2>/dev/null || true)"
  TARGET_WT_IDX="$(tmux -L watcher-linux-lab show-options -t "=$TARGET_GROUP" -v @watcher_wt_idx 2>/dev/null || echo 0)"
  TARGET_WT_HWND="$(tmux -L watcher-linux-lab show-options -t "=$TARGET_GROUP" -v @watcher_wt_hwnd 2>/dev/null || true)"
  echo "${TARGET_GROUP}|${TARGET_WS}|${TARGET_SURF}|${TARGET_WT_IDX}|${TARGET_WT_HWND}" > /tmp/watcher-tmux-focus-target
  echo ""
  echo -e "\033[1;32m✓ Moved session into existing tmux topic group '${TARGET_GROUP}' and shifted focus!\033[0m"
  exit 42
fi
