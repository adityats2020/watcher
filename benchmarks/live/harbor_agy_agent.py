"""
Tier 2 Track 2: Harbor BaseAgent Adapters for Antigravity (agy) & Watcher + agy.

Register these adapters with Harbor (`harbor run --agent-import-path ...`) to run
Terminal-Bench or SWE-bench Verified in local Docker containers and automatically
extract exact token/cache/cost receipts via `watcher stats --json`.
"""

import json
import subprocess
from pathlib import Path
from typing import Optional


class AgyNativeAgent:
    """Harbor-compatible adapter running native `agy` CLI without Watcher."""

    name = "agy-native"

    def __init__(self, model: str = "gemini-pro", **kwargs):
        self.model = model

    def run_task(self, workspace_dir: str, instruction: str, transcript_out: Optional[str] = None) -> dict:
        cmd = ["agy", "-p", instruction]
        proc = subprocess.run(cmd, cwd=workspace_dir, capture_output=True, text=True)
        metrics = {}
        if transcript_out and Path(transcript_out).exists():
            stats = subprocess.run(
                ["watcher", "stats", "--transcript", transcript_out, "--agent", "agy-cli", "--json"],
                cwd=workspace_dir,
                capture_output=True,
                text=True,
            )
            if stats.returncode == 0:
                metrics = json.loads(stats.stdout)
        return {"returncode": proc.returncode, "stdout": proc.stdout, "metrics": metrics}


class AgyWatcherAgent:
    """
    Harbor-compatible adapter running `watcher + agy`:
      1. Initializes `.watcher` + static `AGENTS.md` in the task container.
      2. Executes `agy` with `watcher hook pre-compact` and `internal/policy` resets.
      3. Extracts exact token/cost receipts via `watcher stats --json`.
    """

    name = "agy-watcher"

    def __init__(self, model: str = "gemini-pro", preset: str = "balanced", **kwargs):
        self.model = model
        self.preset = preset

    def run_task(self, workspace_dir: str, instruction: str, transcript_out: Optional[str] = None) -> dict:
        subprocess.run(["watcher", "init"], cwd=workspace_dir, check=False, capture_output=True)
        subprocess.run(
            ["watcher", "topic", "new", "Harbor Benchmark Task"],
            cwd=workspace_dir,
            check=False,
            capture_output=True,
        )
        subprocess.run(
            ["watcher", "switch", "--global", "harbor-benchmark-task"],
            cwd=workspace_dir,
            check=False,
            capture_output=True,
        )

        prompt = (
            "Follow AGENTS.md and .watcher/active/topic.md. "
            "Run `watcher checkpoint` at milestones.\n\n"
            f"Task:\n{instruction}"
        )
        proc = subprocess.run(["agy", "-p", prompt], cwd=workspace_dir, capture_output=True, text=True)

        metrics = {}
        if transcript_out and Path(transcript_out).exists():
            stats = subprocess.run(
                [
                    "watcher", "stats",
                    "--transcript", transcript_out,
                    "--agent", "agy-cli",
                    "--preset", self.preset,
                    "--json",
                ],
                cwd=workspace_dir,
                capture_output=True,
                text=True,
            )
            if stats.returncode == 0:
                metrics = json.loads(stats.stdout)
        return {"returncode": proc.returncode, "stdout": proc.stdout, "metrics": metrics}
