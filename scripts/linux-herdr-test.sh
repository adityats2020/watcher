#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export PATH="$HOME/.local/bin:$HOME/.local/bin/watcher-shims:$HOME/.herdr/bin:$HOME/.cargo/bin:$PATH"

LAB_DIR="$HOME/watcher-linux-lab"

# Check Window 1 PID lock FIRST before touching workspace or running setup
HERDR_UI_ALIVE=0
if [ -f /tmp/watcher-herdr-ui.pid ]; then
  EXISTING_PID="$(cat /tmp/watcher-herdr-ui.pid 2>/dev/null || true)"
  if [ -n "$EXISTING_PID" ] && [ "$EXISTING_PID" != "$$" ] && kill -0 "$EXISTING_PID" 2>/dev/null; then
    HERDR_UI_ALIVE=1
  fi
fi

if [ "$HERDR_UI_ALIVE" == "1" ]; then
  # Case A (Window 2): Herdr UI is ALREADY running in Window 1.
  # Never pass --reset here (preserve Window 1's active workspace & Herdr server!).
  bash "$SCRIPT_DIR/linux-interactive-test.sh" --setup-only
  rm -f /tmp/watcher-herdr-redirected
  cd "$LAB_DIR"
  echo "================================================================"
  echo " 🔗 Herdr UI is already open in Window 1"
  echo "    Launching Watcher Cockpit here — any session you start"
  echo "    will automatically open in Herdr's sidebar and shift focus!"
  echo "================================================================"
  sleep 1
  watcher
  if [ -f /tmp/watcher-herdr-redirected ]; then
    TARGET_GROUP="$(cat /tmp/watcher-herdr-redirected)"
    rm -f /tmp/watcher-herdr-redirected
    echo ""
    echo -e "\033[1;32m✓ Opened session in Herdr sidebar workspace '${TARGET_GROUP}' and shifted focus!\033[0m"
    exit 42
  fi
  exit 0
fi

# Case B (Window 1): Primary Herdr TUI window
bash "$SCRIPT_DIR/linux-interactive-test.sh" "$@" --setup-only

# Refresh PATH and install Herdr natively in WSL2 if missing
export PATH="$HOME/.local/bin:$HOME/.local/bin/watcher-shims:$HOME/.herdr/bin:$HOME/.cargo/bin:$PATH"
if ! command -v herdr >/dev/null 2>&1; then
  echo "==> Installing Herdr for Linux (https://herdr.dev/install.sh)..."
  curl -fsSL https://herdr.dev/install.sh | sh
  hash -r
fi

if ! command -v herdr >/dev/null 2>&1; then
  echo "Error: 'herdr' binary still not found in PATH after installation."
  echo "Checked: $HOME/.local/bin, $HOME/.herdr/bin, $HOME/.cargo/bin"
  exit 1
fi

DO_RESET=0
for arg in "$@"; do
  if [ "$arg" == "--reset" ]; then
    DO_RESET=1
  fi
done

printf "%s|%s|%s|%s\n" "${WATCHER_WT_HWND:-}" "${WATCHER_WT_TAB_IDX:-}" "${WMUX_WORKSPACE_ID:-}" "${WMUX_SURFACE_ID:-}" > /tmp/watcher-herdr-host-window

herdr server start >/dev/null 2>&1 || true

if [ "$DO_RESET" == "1" ]; then
  rm -f "$LAB_DIR/.watcher/mux_groups.json"
  # Create a fresh workspace in persistent $LAB_DIR FIRST, then close all stale/broken saved workspaces
  CREATED_JSON="$(herdr workspace create --cwd "$LAB_DIR" --label "cockpit" --focus 2>/dev/null || true)"
  NEW_WS_ID="$(printf '%s\n' "$CREATED_JSON" | grep -oE '"workspace_id"[[:space:]]*:[[:space:]]*"[^"]+"' | head -n1 | cut -d'"' -f4 || true)"
  ALL_WS_JSON="$(herdr workspace list 2>/dev/null || true)"
  if [ -n "$NEW_WS_ID" ] && [ -n "$ALL_WS_JSON" ]; then
    for OLD_ID in $(printf '%s\n' "$ALL_WS_JSON" | grep -oE '"workspace_id"[[:space:]]*:[[:space:]]*"[^"]+"' | cut -d'"' -f4 || true); do
      if [ -n "$OLD_ID" ] && [ "$OLD_ID" != "$NEW_WS_ID" ]; then
        herdr workspace close "$OLD_ID" >/dev/null 2>&1 || true
      fi
    done
  fi
else
  WS_LIST="$(herdr workspace list 2>/dev/null || true)"
  if [ -z "$WS_LIST" ] || ! echo "$WS_LIST" | grep -q "$LAB_DIR"; then
    herdr workspace create --cwd "$LAB_DIR" --label "cockpit" --focus >/dev/null 2>&1 || true
  fi
fi

echo "================================================================"
echo " 🐧 Launching Watcher Interactive Linux Lab in Herdr (WSL2)"
echo "    Workspace: $LAB_DIR"
echo "    Herdr:     $(command -v herdr) ($(herdr --version 2>/dev/null || echo 'installed'))"
echo "    Exit UI:   Press Ctrl+b then q (detach), or run 'herdr server stop'"
echo ""
echo " How to test Herdr + Watcher:"
echo "  1. Inside the Herdr shell pane, run:  watcher"
echo "  2. Highlight 'Core Architecture' -> press Enter or [s] -> launch an AI agent."
echo "     -> Left sidebar workspace renames to 'core-architecture'!"
echo "  3. Open another window/tab in PowerShell & re-run start-herdr-test.ps1"
echo "     -> Launches Watcher outside Herdr, routes session into Window 1's Herdr"
echo "        sidebar, and automatically shifts focus back to Window 1!"
echo "================================================================"
sleep 1

echo "$$" > /tmp/watcher-herdr-ui.pid
cd "$LAB_DIR"
exec herdr
