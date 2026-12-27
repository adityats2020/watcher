"""Harbor agent: stock Claude Code + Watcher checkpointing.

Agent-side configuration only. The benchmark's tasks, simulated user and verifiers are untouched.
What it adds on top of Harbor's built-in `claude-code` agent:
  1. The Linux `watcher` binary at /usr/local/bin/watcher.
  2. A repo-local Watcher hub in the task workdir with one active topic for the task.
     Scaffolded steering files are removed again and `.watcher/` is hidden through
     `.git/info/exclude`, so nothing Watcher writes enters the graded patch.
  3. Watcher's global steering rule (read from internal/steering/global.go, the text
     `watcher install --global` installs) appended to the system prompt. Harbor points
     CLAUDE_CONFIG_DIR at its logs dir, so ~/.claude rules would not load.
  4. Watcher's PreCompact / SessionStart / SessionEnd hooks in the Claude settings layer, as
     `watcher install --global` writes them. PreCompact checkpoints but prints nothing to the summarizer
     (soft mode); SessionStart injects the checkpoint note after a compaction, /clear or new session.

Classes (one per arm; the published study, docs/BENCHMARK_REPORT.md, uses the three Target 2 arms):
  ReapingClaudeCode           Base for every arm: stock Claude Code, stops leftover processes after each
                              round, resumes with `claude --resume <id>`, snapshots /app per round.
  ResumeAfterBreakClaudeCode  Target 2 arm R: real break of BREAK_SECONDS at the first round boundary with
                              context >= BREAK_AT, then `--resume` the same session.
  NewSessionNoteClaudeCode    Target 2 arm N: Watcher installed; "checkpoint" before the break (cache warm),
                              then a new session that starts from the note (SessionStart hook).
  NewSessionNoNoteClaudeCode  Target 2 arm N0: same break, then a new session with nothing carried over.

  Exploratory (ADR-016 Target 1 pilot, not in the report):
  WatcherClaudeCode       Continuous + Watcher: session continues, native compaction.
  WatcherClearClaudeCode  Checkpoint + clear at a round boundary once context >= WATCHER_CLEAR_AT.
  EarlyCompactClaudeCode  Same rule, `/compact` in the session instead (no Watcher).
  NoNoteClearClaudeCode   Same rule, fresh session with nothing carried over (no Watcher).

Use: harbor run ... --agent watcher_agent:WatcherClaudeCode  (with this folder on PYTHONPATH)
"""

from __future__ import annotations

import asyncio
import json
import os
import re
import shlex
from pathlib import Path
from typing import Any

from harbor.agents.installed.claude_code import ClaudeCode

_HERE = Path(__file__).resolve().parent
_REPO = _HERE.parents[2]
_BINARY = _HERE / "bin" / "watcher"
_REMOTE_BINARY = "/usr/local/bin/watcher"
_TOPIC = "benchmark-task"
# Files `watcher init` scaffolds into the repo; removed unless the task repo already tracks them.
_SCAFFOLDED = ["AGENTS.md", "CLAUDE.md", "GEMINI.md", ".gemini/rules/watcher.md", ".github/copilot-instructions.md"]


def global_rule() -> str:
    src = (_REPO / "internal" / "steering" / "global.go").read_text(encoding="utf-8")
    m = re.search(r"const GlobalWatcherRuleContent = `(.*?)`", src, re.S)
    if not m:
        raise RuntimeError("GlobalWatcherRuleContent not found in internal/steering/global.go")
    return m.group(1).strip()


def hook_settings() -> dict[str, Any]:
    def hook(event: str) -> list[dict[str, Any]]:
        return [{"hooks": [{"type": "command", "command": f"WATCHER_LOCAL=1 {_REMOTE_BINARY} hook {event} --agent claude"}]}]

    return {
        "hooks": {
            "PreCompact": hook("pre-compact"),
            "SessionStart": hook("session-start"),
            "SessionEnd": hook("session-end"),
        }
    }


# Processes the agent leaves running (e.g. a dev server started with `./server &`) survive into the
# grader, which runs in the same container. EvoCode-Bench's graders only kill processes whose command
# line contains /app/, so a leftover server holding the port fails every later round before any test
# runs. Every arm therefore stops processes started during the agent phase once that phase ends.
_SNAPSHOT_PIDS = "ls /proc | grep -E '^[0-9]+$' > /tmp/.harbor-pre-agent-pids"
_REAP_NEW_PIDS = (
    "[ -f /tmp/.harbor-pre-agent-pids ] || exit 0; "
    # Never kill this shell or its ancestors (the exec wrapper chain).
    "anc=\" $$ \"; a=$$; while [ \"$a\" -gt 1 ] 2>/dev/null; do a=$(awk '{print $4}' /proc/$a/stat 2>/dev/null || echo 1); anc=\"$anc$a \"; done; "
    "n=0; for p in $(ls /proc | grep -E '^[0-9]+$'); do "
    "  case \"$anc\" in *\" $p \"*) continue;; esac; "
    "  grep -qx \"$p\" /tmp/.harbor-pre-agent-pids && continue; "
    "  kill -9 \"$p\" 2>/dev/null && n=$((n+1)); "
    "done; echo \"reaped=$n\""
)


def context_tokens_from_tail(tail: str) -> int:
    """Context size at the end of a session: prompt tokens of its last main-thread model call."""
    for line in reversed(tail.splitlines()):
        try:
            d = json.loads(line)
        except json.JSONDecodeError:
            continue
        msg = d.get("message")
        if d.get("type") == "assistant" and not d.get("isSidechain") and isinstance(msg, dict) and isinstance(msg.get("usage"), dict):
            u = msg["usage"]
            return sum(int(u.get(k) or 0) for k in ("input_tokens", "cache_read_input_tokens", "cache_creation_input_tokens"))
    return 0


class ReapingClaudeCode(ClaudeCode):
    """Stock Claude Code with two harness fixes, applied identically in every arm:
    1. Stops processes left running by the agent when each agent phase ends (see _REAP_NEW_PIDS).
    2. Continues a session with `claude --resume <id>` instead of Harbor's `--continue`, which sometimes
       started a new session in the pilot. The session id is read inside the container and logged per
       step in session-resume.txt, so any break in continuity is visible."""

    _resume_session_id: str | None = None

    def build_cli_flags(self) -> str:
        flags = super().build_cli_flags()
        if self._resume_session_id:
            flags = f"{flags} --resume {shlex.quote(self._resume_session_id)}".strip()
        return flags

    async def latest_session(self, environment) -> tuple[str | None, int]:  # noqa: ANN001
        """(session id, context tokens) of the most recently written Claude Code session in the container."""
        projects = (self.environment_logs_dir / "sessions" / "projects").as_posix()
        r = await self.exec_as_agent(environment, command=f"ls -t {projects}/*/*.jsonl 2>/dev/null | head -1")
        path = (r.stdout or "").strip()
        if not path:
            return None, 0
        r = await self.exec_as_agent(environment, command=f"tail -n 400 {shlex.quote(path)}")
        return Path(path).stem, context_tokens_from_tail(r.stdout or "")

    async def log(self, environment, name: str, line: str) -> None:  # noqa: ANN001
        """Append a line to /logs/agent/<name> inside the container. Lines appended to the host-side logs_dir
        were lost after the first resumed step (Sonnet pilot: every step held round 2's copy), while files the
        container writes under /logs/agent reach every step folder."""
        logs = self.environment_logs_dir.as_posix()
        await self.exec_as_agent(
            environment, command=f"mkdir -p {logs} && echo {shlex.quote(line)} >> {logs}/{shlex.quote(name)}"
        )

    async def resume(self, instruction, environment, context) -> None:  # noqa: ANN001
        sid, tokens = await self.latest_session(environment)
        await self.log(environment, "session-resume.txt", f"resume_session={sid} context_tokens={tokens}")
        if not sid:
            await super().resume(instruction, environment, context)
            return
        self._resume_session_id = sid
        try:
            await self.run(instruction, environment, context)
        finally:
            self._resume_session_id = None

    async def run(self, instruction, environment, context) -> None:  # noqa: ANN001
        await self.exec_as_root(environment, command=_SNAPSHOT_PIDS)
        try:
            await super().run(instruction, environment, context)
        finally:
            result = await self.exec_as_root(environment, command=_REAP_NEW_PIDS)
            await self.log(environment, "reaped.txt", (getattr(result, "stdout", "") or "").strip())
            await self.save_snapshot(environment)
        await self.stop_if_usage_limit(environment)

    async def save_snapshot(self, environment) -> None:  # noqa: ANN001
        """Resumability: after every agent phase, save /app (the code the agent wrote) and the break marker to
        /logs/agent/snapshot.tgz. /logs/agent is copied into every step folder on the host, so each step keeps the
        state as of its end; the Claude session files are already there (logs/agent/sessions). A run cut short
        (usage limit, crash) can then be restored from its last good round instead of starting over."""
        logs = self.environment_logs_dir.as_posix()
        mark = _BREAK_MARK.lstrip("/")
        await self.exec_as_root(
            environment,
            command=f"cd / && tar czf {logs}/snapshot.tgz app $( [ -f /{mark} ] && echo {mark} ) 2>/dev/null; "
            f"date -u +%s > {logs}/snapshot.time; true",
        )

    async def stop_if_usage_limit(self, environment) -> None:  # noqa: ANN001
        """If Claude Code's result says the plan's usage limit was hit, stop the trial now: later rounds would
        only fail without the agent and the run could not be compared. Only result lines are checked (the agent's
        own output may mention 429s). The round is recorded in usage-limit.txt."""
        logs = self.environment_logs_dir.as_posix()
        r = await self.exec_as_agent(environment, command=f"grep '\"type\":\"result\"' {logs}/claude-code.txt 2>/dev/null | tail -3")
        for line in (r.stdout or "").splitlines():
            try:
                d = json.loads(line)
            except json.JSONDecodeError:
                continue
            text = json.dumps(d).lower()
            if d.get("is_error") and re.search(r"usage limit|hit your limit|limit reached|rate.?limit", text):
                await self.log(environment, "usage-limit.txt", f"usage limit hit: {str(d.get('result'))[:300]}")
                raise RuntimeError("Claude usage limit reached; run stopped (resume from the last snapshot)")


class WatcherClaudeCode(ReapingClaudeCode):
    def __init__(self, *args: Any, workdir: str = "/app", **kwargs: Any):
        self._workdir = workdir
        kwargs.setdefault("config", hook_settings())
        extra = kwargs.get("append_system_prompt")
        kwargs["append_system_prompt"] = global_rule() + (f"\n\n{extra}" if extra else "")
        super().__init__(*args, **kwargs)

    async def install(self, environment) -> None:  # noqa: ANN001 - Harbor BaseEnvironment
        await super().install(environment)
        if not _BINARY.is_file():
            raise RuntimeError(f"Linux watcher binary missing: {_BINARY} (GOOS=linux go build -o {_BINARY} ./cmd/watcher)")
        await environment.upload_file(_BINARY, _REMOTE_BINARY)
        await self.exec_as_root(environment, command=f"chmod 755 {_REMOTE_BINARY}")

        wd = shlex.quote(self._workdir)
        # Remove what `watcher init` scaffolds, but keep files the task itself ships (e.g. d10_w10's AGENTS.md,
        # which the first version deleted because /app is not a git repo): back them up before init, restore after.
        files = " ".join(shlex.quote(f) for f in _SCAFFOLDED)
        backup = f"pre=''; for f in {files}; do [ -e \"$f\" ] && pre=\"$pre $f\"; done; " \
                 f"[ -n \"$pre\" ] && tar czf /tmp/.pre-scaffold.tgz $pre; "
        cleanup = f"rm -f {files}; [ -f /tmp/.pre-scaffold.tgz ] && tar xzf /tmp/.pre-scaffold.tgz; " \
                  f"echo \"# task files kept: ${{pre:-none}}\" >> /tmp/watcher-setup-kept.txt"
        script = (
            f"set -eu; cd {wd}; export WATCHER_LOCAL=1; "
            f"if [ ! -d .watcher ]; then "
            f"  {backup}"
            f"  watcher init >/dev/null; "
            f"  watcher topic new {_TOPIC} >/dev/null; "
            f"  watcher switch {_TOPIC} --global >/dev/null; "
            f"  {cleanup}; "
            f"  rmdir .gemini/rules .gemini .github 2>/dev/null || true; "
            f"  if [ -d .git ]; then grep -qx '.watcher/' .git/info/exclude 2>/dev/null || echo '.watcher/' >> .git/info/exclude; fi; "
            f"fi; "
            f"{{ echo '# active topic'; readlink .watcher/active; head -5 .watcher/active/topic.md;"
            f"  echo '# git status (must be empty)'; git status --short 2>&1 || echo '(not a git repo)';"
            f"  cat /tmp/watcher-setup-kept.txt 2>/dev/null; }} > /tmp/watcher-setup.txt 2>&1"
        )
        await self.exec_as_agent(environment, command=script)

    async def run(self, instruction, environment, context) -> None:  # noqa: ANN001
        try:
            await super().run(instruction, environment, context)
        finally:
            # Evidence for the checkpoint capture rate: the topic as it stands when this step ends.
            logs = self.environment_logs_dir.as_posix()
            topic = f"{shlex.quote(self._workdir)}/.watcher/topics/{_TOPIC}/topic.md"
            await self.exec_as_agent(
                environment,
                command=f"mkdir -p {logs} && cp {topic} {logs}/watcher-topic.md 2>/dev/null; "
                f"cp /tmp/watcher-setup.txt {logs}/watcher-setup.txt 2>/dev/null; true",
            )


class WatcherClearClaudeCode(WatcherClaudeCode):
    """Checkpoint + clear arm. Run with --resume-trajectory; this class decides per step whether to
    continue the session or checkpoint and start fresh. Threshold: env WATCHER_CLEAR_AT (tokens)."""

    CHECKPOINT_MESSAGE = "checkpoint (I'm about to /clear)"

    async def resume(self, instruction, environment, context) -> None:  # noqa: ANN001
        clear_at = int(os.environ.get("WATCHER_CLEAR_AT", "0") or 0)
        _, tokens = await self.latest_session(environment)
        decision = "clear" if clear_at and tokens >= clear_at else "continue"
        await self.log(environment, "watcher-clear.txt", f"context_tokens={tokens} clear_at={clear_at} decision={decision}")
        if decision == "continue":
            await super().resume(instruction, environment, context)
            return
        # The user's checkpoint request, in the session being cleared. Its tokens count toward this arm.
        await super().resume(self.CHECKPOINT_MESSAGE, environment, context)
        # The fresh run below rewrites claude-code.txt; keep the checkpoint call's output (and its cost line).
        logs = self.environment_logs_dir.as_posix()
        await self.exec_as_agent(environment, command=f"cp {logs}/claude-code.txt {logs}/claude-code-checkpoint.txt 2>/dev/null; true")
        # Fresh session: Watcher's SessionStart hook restores the checkpoint note.
        await self.log(environment, "session-resume.txt", "fresh session after checkpoint")
        await self.run(instruction, environment, context)


def clear_threshold() -> int:
    return int(os.environ.get("WATCHER_CLEAR_AT", "0") or 0)


class EarlyCompactClaudeCode(ReapingClaudeCode):
    """Arm C: at a step boundary with context >= WATCHER_CLEAR_AT, run `/compact` in the session
    (what a user types instead of /clear), then continue the same session. No Watcher."""

    async def resume(self, instruction, environment, context) -> None:  # noqa: ANN001
        clear_at = clear_threshold()
        _, tokens = await self.latest_session(environment)
        decision = "compact" if clear_at and tokens >= clear_at else "continue"
        await self.log(environment, "watcher-clear.txt", f"context_tokens={tokens} clear_at={clear_at} decision={decision}")
        if decision == "compact":
            await super().resume("/compact", environment, context)
            logs = self.environment_logs_dir.as_posix()
            await self.exec_as_agent(environment, command=f"cp {logs}/claude-code.txt {logs}/claude-code-compact.txt 2>/dev/null; true")
        await super().resume(instruction, environment, context)


# ---- Target 2 (ADR-016/019): a break longer than the 1h prompt cache, then three ways to pick the work up. ----
# All three arms run the same continuous session until the first round boundary whose context is at or above
# BREAK_AT tokens. There they log the break start (epoch seconds) in /logs/agent/break.txt, wait BREAK_SECONDS
# of real time, and go on. Post-break cost = every model call from the break start on (summary script).
_BREAK_MARK = "/tmp/.harbor-break-done"


def break_settings() -> tuple[int, int]:
    return int(os.environ.get("BREAK_AT", "120000")), int(os.environ.get("BREAK_SECONDS", "3720"))


def break_round() -> int:
    """BREAK_ROUND=k: break at the boundary before round k whatever the context (fork mode; all arms pause at the
    same point). Unset or 0: the original rule, first boundary with context >= BREAK_AT."""
    return int(os.environ.get("BREAK_ROUND", "0") or 0)


class _BreakMixin:
    async def break_due(self, environment) -> tuple[bool, int]:  # noqa: ANN001
        r = await self.exec_as_agent(environment, command=f"test -f {_BREAK_MARK} && echo done || true")
        _, tokens = await self.latest_session(environment)
        if "done" in (r.stdout or ""):
            return False, tokens
        if break_round():
            return await current_round(self, environment) == break_round(), tokens
        return tokens >= break_settings()[0], tokens

    async def mark_break_start(self, environment, tokens: int, arm: str) -> None:  # noqa: ANN001
        await self.exec_as_agent(environment, command=f"touch {_BREAK_MARK}")
        r = await self.exec_as_agent(environment, command="date -u +%s")
        await self.log(environment, "break.txt",
                       f"break_start={(r.stdout or '').strip()} context_tokens={tokens} arm={arm} break_seconds={break_settings()[1]}")

    async def wait_out_break(self, environment) -> None:  # noqa: ANN001
        await asyncio.sleep(break_settings()[1])
        r = await self.exec_as_agent(environment, command="date -u +%s")
        await self.log(environment, "break.txt", f"break_end={(r.stdout or '').strip()}")


class ResumeAfterBreakClaudeCode(_BreakMixin, ReapingClaudeCode):
    """Target 2, arm R: after the break, `claude --resume` the same session (whole context re-sent, cache expired)."""

    async def resume(self, instruction, environment, context) -> None:  # noqa: ANN001
        due, tokens = await self.break_due(environment)
        if due:
            await self.mark_break_start(environment, tokens, "R")
            await self.wait_out_break(environment)
        await super().resume(instruction, environment, context)


class NewSessionNoteClaudeCode(_BreakMixin, WatcherClaudeCode):
    """Target 2, arm N: Watcher installed. Before the break the user says "checkpoint" (cache still warm);
    after it, a new session, where Watcher's SessionStart hook adds the checkpoint note."""

    async def resume(self, instruction, environment, context) -> None:  # noqa: ANN001
        due, tokens = await self.break_due(environment)
        if not due:
            await super().resume(instruction, environment, context)
            return
        await self.mark_break_start(environment, tokens, "N")
        await super().resume(WatcherClearClaudeCode.CHECKPOINT_MESSAGE, environment, context)
        logs = self.environment_logs_dir.as_posix()
        await self.exec_as_agent(environment, command=f"cp {logs}/claude-code.txt {logs}/claude-code-checkpoint.txt 2>/dev/null; true")
        await self.wait_out_break(environment)
        await self.log(environment, "session-resume.txt", "new session after break, Watcher note")
        await self.run(instruction, environment, context)


class NewSessionNoNoteClaudeCode(_BreakMixin, ReapingClaudeCode):
    """Target 2, arm N0: no Watcher; after the break, a new session with nothing carried over."""

    async def resume(self, instruction, environment, context) -> None:  # noqa: ANN001
        due, tokens = await self.break_due(environment)
        if not due:
            await super().resume(instruction, environment, context)
            return
        await self.mark_break_start(environment, tokens, "N0")
        await self.wait_out_break(environment)
        await self.log(environment, "session-resume.txt", "new session after break, no note")
        await self.run(instruction, environment, context)


class NoNoteClearClaudeCode(ReapingClaudeCode):
    """Arm D: at a step boundary with context >= WATCHER_CLEAR_AT, start a fresh session with nothing
    carried over (plain /clear). No Watcher."""

    async def resume(self, instruction, environment, context) -> None:  # noqa: ANN001
        clear_at = clear_threshold()
        _, tokens = await self.latest_session(environment)
        decision = "clear" if clear_at and tokens >= clear_at else "continue"
        await self.log(environment, "watcher-clear.txt", f"context_tokens={tokens} clear_at={clear_at} decision={decision}")
        if decision == "continue":
            await super().resume(instruction, environment, context)
            return
        await self.log(environment, "session-resume.txt", "fresh session, no note")
        await self.run(instruction, environment, context)


# ---- Fork mode (2026-12-26): every arm continues from ONE shared run, so the arms differ only after the break. ----
# Source: `fork_source` = WatcherClaudeCode (Watcher rule + hooks, so R and N share the same pre-break setup), one
# continuous session; SOURCE_STOP_AFTER=k-1 makes later rounds no-ops (no model calls). Its step folder
# steps/round-(k-1)/agent holds snapshot.tgz (/app incl. .watcher) and the session file.
# Forks: RESTORE_FROM=<that agent folder>, BREAK_ROUND=k. Rounds < k-1 are no-ops; at round k-1 the fork wipes /app,
# extracts the snapshot and copies the session files in (restore.txt logs the time); round k starts with the break.
# Launch the forks right after the source ends: the cache the source wrote is still warm, so N's checkpoint is a
# warm call (as for a real user), while R's resume after the 62-minute wait pays the real re-write.
# Verifier results of no-op rounds are meaningless and ignored (the audit starts at the break round).
_ROUND_FILE = "/tmp/.harbor-round"


async def current_round(agent, environment) -> int:  # noqa: ANN001
    r = await agent.exec_as_agent(environment, command=f"cat {_ROUND_FILE} 2>/dev/null || echo 0")
    try:
        return int((r.stdout or "0").strip() or 0)
    except ValueError:
        return 0


class _ForkMixin:
    """Counts rounds (outermost run/resume call only), makes skipped rounds no-ops, restores at RESTORE_ROUND."""

    _in_step = False

    async def _enter(self, environment) -> str:  # noqa: ANN001
        await self.exec_as_agent(environment, command=f"echo $(( $(cat {_ROUND_FILE} 2>/dev/null || echo 0) + 1 )) > {_ROUND_FILE}")
        k = await current_round(self, environment)
        stop = int(os.environ.get("SOURCE_STOP_AFTER", "0") or 0)
        src = os.environ.get("RESTORE_FROM", "")
        if stop and k > stop:
            return "skip"
        if src:
            restore_round = break_round() - 1
            if k < restore_round:
                return "skip"
            if k == restore_round:
                await self.restore(environment, Path(src))
                return "skip"
        return "run"

    async def _step(self, call, instruction, environment, context):  # noqa: ANN001
        if self._in_step:
            return await call(instruction, environment, context)
        self._in_step = True
        try:
            if await self._enter(environment) == "skip":
                await self.log(environment, "fork.txt", f"round={await current_round(self, environment)} skipped (no model call)")
                return None
            return await call(instruction, environment, context)
        finally:
            self._in_step = False

    async def run(self, instruction, environment, context):  # noqa: ANN001
        return await self._step(super().run, instruction, environment, context)

    async def resume(self, instruction, environment, context):  # noqa: ANN001
        return await self._step(super().resume, instruction, environment, context)

    remove_watcher_on_restore = False

    async def restore(self, environment, src: Path) -> None:  # noqa: ANN001
        snap = src / "snapshot.tgz"
        sessions = sorted((src / "sessions" / "projects").glob("*/*.jsonl"), key=lambda f: f.stat().st_size)
        if not snap.is_file() or not sessions:
            raise RuntimeError(f"RESTORE_FROM {src}: snapshot.tgz or session files missing")
        logs = self.environment_logs_dir.as_posix()
        owner = (await self.exec_as_root(environment, command="stat -c %U /app")).stdout.strip() or "root"
        await environment.upload_file(snap, "/tmp/restore.tgz")
        await self.exec_as_root(environment, command=(
            "set -e; find /app -mindepth 1 -delete; cd / && tar xzf /tmp/restore.tgz app; "
            f"chown -R {shlex.quote(owner)} /app"
            + ("; rm -rf /app/.watcher" if self.remove_watcher_on_restore else "")))
        for f in sessions:  # largest (the main session) last, so `ls -t` finds it first
            dest = f"{logs}/sessions/projects/{f.parent.name}/{f.name}"
            await self.exec_as_root(environment, command=f"mkdir -p {shlex.quote(dest.rsplit('/', 1)[0])}")
            await environment.upload_file(f, dest)
            await self.exec_as_root(environment, command=f"chown {shlex.quote(owner)} {shlex.quote(dest)}; touch {shlex.quote(dest)}")
        r = await self.exec_as_agent(environment, command="date -u +%s")
        sid, tokens = await self.latest_session(environment)
        await self.log(environment, "restore.txt", f"restore_time={(r.stdout or '').strip()} source={src.as_posix()} "
                                                    f"session={sid} context_tokens={tokens} watcher_removed={self.remove_watcher_on_restore}")


class ForkSourceClaudeCode(_ForkMixin, WatcherClaudeCode):
    """Shared pre-break run: Watcher installed, one continuous session, stops (no-ops) after SOURCE_STOP_AFTER."""


class ForkResumeClaudeCode(_ForkMixin, _BreakMixin, WatcherClaudeCode):
    """Fork arm R: same setup as the source (Watcher installed), `--resume` the same session after the break."""

    async def resume(self, instruction, environment, context):  # noqa: ANN001
        async def inner(ins, env, ctx):
            due, tokens = await self.break_due(env)
            if due:
                await self.mark_break_start(env, tokens, "R")
                await self.wait_out_break(env)
            return await WatcherClaudeCode.resume(self, ins, env, ctx)
        return await self._step(inner, instruction, environment, context)


class ForkNoteClaudeCode(_ForkMixin, NewSessionNoteClaudeCode):
    """Fork arm N: checkpoint with the cache still warm, break, new session that starts from the note."""


class ForkNoNoteClaudeCode(_ForkMixin, NewSessionNoNoteClaudeCode):
    """Fork arm N0: Watcher and its notes removed at restore (stock Claude Code); new session after the break."""

    remove_watcher_on_restore = True
