#!/usr/bin/env bash
# Run EvoCode-Bench (UniPat-AI, arXiv 2605.24110), unmodified, under one context strategy.
#
#   bash benchmarks/live/run_evocode.sh <arm> [task] [model]
#
# arms (ADR-016 names in brackets):
#   compact       [A] one continuous Claude Code session, native auto-compaction (the benchmark's protocol)
#   clear         [B] Watcher; at a round boundary with context >= WATCHER_CLEAR_AT tokens: "checkpoint", then a fresh session
#   early_compact [C] no Watcher; same rule, but `/compact` in the session and continue it
#   clear_nonote  [D] no Watcher; same rule, then a fresh session with nothing carried over
#   watcher       continuous + Watcher (checkpoint note fed to the compaction summarizer and restored after it)
#   fresh         new conversation every round, no notes (floor)
#
# task:  a directory name under data/EvoCodeBench (default: the pilot task)
# model: default claude-sonnet-5-5 (ADR-018)
# Claude Code's default auto-compact window is used (400K for Sonnet/Opus 5.5 in 2.1.346) unless
# COMPACT_WINDOW is set (Target 3 only: COMPACT_WINDOW=200000). WATCHER_CLEAR_AT defaults to 90000 (ADR-017).
# Every arm stops processes the agent left running at the end of each round (watcher_agent.ReapingClaudeCode):
# the graders only kill processes whose command line contains /app/, so a leftover dev server fails every later round.
# The agent runs on the Claude subscription (CLAUDE_CODE_OAUTH_TOKEN from `claude setup-token`); no API key is used.
set -euo pipefail

ARM="${1:?usage: run_evocode.sh <compact|clear|early_compact|clear_nonote|watcher|fresh|resume_break|newsession_note|newsession_nonote> [task] [model]}"
TASK="${2:-theme_d10_w8_ml_ai_mlops_security_patch_hardening}"
MODEL="${3:-claude-sonnet-5-5}"
export WATCHER_CLEAR_AT="${WATCHER_CLEAR_AT:-90000}"
WINDOW_ENV=()
WTAG=""
if [ -n "${COMPACT_WINDOW:-}" ]; then WINDOW_ENV=(--ae "CLAUDE_CODE_AUTO_COMPACT_WINDOW=$COMPACT_WINDOW"); WTAG="-w${COMPACT_WINDOW}"; fi

REPO="$(cd "$(dirname "$0")/../.." && pwd)"
BENCH="$REPO/benchmarks/datasets/EvoCodeBench"
OUT="$REPO/benchmarks/datasets/evocode-runs"   # gitignored; summaries go to benchmarks/results/
export PATH="$PATH:$HOME/.local/bin:/c/Users/$USERNAME/.local/bin:/c/Users/$USERNAME/AppData/Local/Programs/DockerDesktop/resources/bin"
export PYTHONWARNINGS=ignore PYTHONUTF8=1 PYTHONIOENCODING=utf-8   # Harbor's progress UI crashes on cp1252 consoles

user_env() {  # read a Windows user-level env var when the shell doesn't have it
  command -v powershell.exe >/dev/null && powershell.exe -NoProfile -Command "[Environment]::GetEnvironmentVariable('$1','User')" | tr -d '\r'
}
[ -n "${CLAUDE_CODE_OAUTH_TOKEN:-}" ] || CLAUDE_CODE_OAUTH_TOKEN="$(user_env CLAUDE_CODE_OAUTH_TOKEN)"
[ -n "${CLAUDE_CODE_OAUTH_TOKEN:-}" ] || { echo "CLAUDE_CODE_OAUTH_TOKEN not set (run: claude setup-token)" >&2; exit 1; }
export CLAUDE_CODE_OAUTH_TOKEN CLAUDE_FORCE_OAUTH=1
unset ANTHROPIC_API_KEY

case "$ARM" in
  compact) AGENT=(--agent watcher_agent:ReapingClaudeCode --resume-trajectory) ;;
  watcher) AGENT=(--agent watcher_agent:WatcherClaudeCode --resume-trajectory) ;;
  clear)   AGENT=(--agent watcher_agent:WatcherClearClaudeCode --resume-trajectory) ;;
  early_compact) AGENT=(--agent watcher_agent:EarlyCompactClaudeCode --resume-trajectory) ;;
  clear_nonote)  AGENT=(--agent watcher_agent:NoNoteClearClaudeCode --resume-trajectory) ;;
  fresh)   AGENT=(--agent watcher_agent:ReapingClaudeCode) ;;
  # Target 2: break of BREAK_SECONDS (default 3720) at the first round boundary with context >= BREAK_AT (default 120000)
  resume_break)      AGENT=(--agent watcher_agent:ResumeAfterBreakClaudeCode --resume-trajectory) ;;
  newsession_note)   AGENT=(--agent watcher_agent:NewSessionNoteClaudeCode --resume-trajectory) ;;
  newsession_nonote) AGENT=(--agent watcher_agent:NewSessionNoNoteClaudeCode --resume-trajectory) ;;
  # Fork mode: one shared run, then every arm continues from its end state (watcher_agent.py "Fork mode").
  #   SOURCE_STOP_AFTER=<k-1> bash run_evocode.sh fork_source <task>
  #   RESTORE_FROM=<source job>/<trial>/steps/round-<k-1>/agent BREAK_ROUND=<k> bash run_evocode.sh fork_R|fork_N|fork_N0 <task>
  fork_source) AGENT=(--agent watcher_agent:ForkSourceClaudeCode --resume-trajectory) ;;
  fork_R)      AGENT=(--agent watcher_agent:ForkResumeClaudeCode --resume-trajectory) ;;
  fork_N)      AGENT=(--agent watcher_agent:ForkNoteClaudeCode --resume-trajectory) ;;
  fork_N0)     AGENT=(--agent watcher_agent:ForkNoNoteClaudeCode --resume-trajectory) ;;
  *) echo "unknown arm: $ARM" >&2; exit 1 ;;
esac
TIMEOUT=()
case "$ARM" in  # the break happens inside one agent phase (task limit 1800s); same limit for all three arms
  resume_break|newsession_note|newsession_nonote|fork_R|fork_N|fork_N0)
    export BREAK_AT="${BREAK_AT:-120000}" BREAK_SECONDS="${BREAK_SECONDS:-3720}"
    TIMEOUT=(--agent-timeout-multiplier "${TIMEOUT_MULT:-3.5}") ;;  # longer breaks (staggered fork_R) need more
esac
export PYTHONPATH="$REPO/benchmarks/live/harbor_agent${PYTHONPATH:+:$PYTHONPATH}"
case "$ARM" in
  fork_source) [ -n "${SOURCE_STOP_AFTER:-}" ] || { echo "fork_source needs SOURCE_STOP_AFTER=<k-1>" >&2; exit 1; }
               export SOURCE_STOP_AFTER ;;
  fork_R|fork_N|fork_N0)
    [ -n "${RESTORE_FROM:-}" ] && [ -n "${BREAK_ROUND:-}" ] || { echo "$ARM needs RESTORE_FROM and BREAK_ROUND" >&2; exit 1; }
    [ -f "$RESTORE_FROM/snapshot.tgz" ] || { echo "no snapshot.tgz in $RESTORE_FROM" >&2; exit 1; }
    export RESTORE_FROM="$(cygpath -w "$RESTORE_FROM" 2>/dev/null || echo "$RESTORE_FROM")" BREAK_ROUND ;;
esac
mkdir -p "$OUT"

# Target 2 breaks wait in real time inside one agent phase. On 2026-12-13 the PC entered Modern Standby during
# the wait; Harbor's deadline then killed the step after ~13 h and the break round's instruction was lost (run
# invalid). Keep Windows from idle-sleeping while a break arm runs (lid close or the power button still sleeps it).
KEEPAWAKE_PID=""
case "$ARM" in
  resume_break|newsession_note|newsession_nonote|fork_R|fork_N|fork_N0)
    if command -v powershell.exe >/dev/null; then
      powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(cygpath -w "$REPO/benchmarks/live/keep_awake.ps1")" >/dev/null 2>&1 &
      KEEPAWAKE_PID=$!
      trap '[ -n "$KEEPAWAKE_PID" ] && kill "$KEEPAWAKE_PID" 2>/dev/null' EXIT
    fi ;;
esac

cd "$BENCH"
harbor run --yes \
  -p "data/EvoCodeBench/$TASK" \
  "${AGENT[@]}" \
  -m "anthropic/$MODEL" \
  "${WINDOW_ENV[@]}" \
  "${TIMEOUT[@]}" \
  --agent-setup-timeout-multiplier "${SETUP_MULT:-3}" \
  -e docker -k 1 -n 1 \
  -o "$OUT" --job-name "${ARM}${WTAG}-${MODEL}-${TASK:6:12}-$(date +%Y%m%d-%H%M%S)"
