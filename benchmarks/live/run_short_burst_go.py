#!/usr/bin/env python3
"""
Graded 1-Shot Short-Burst Coding Boundary Test (`go test` verified).

Tests 3 small, independent single-issue Go tasks (<15 turns, no /clear, no topic switch)
on isolated clones of `watcher`, graded strictly by `go test` + symbol verification,
measuring the exact token/cost overhead of checkpointing on short 1-shot tasks.
"""

import argparse
import json
import shutil
import subprocess
import tempfile
from pathlib import Path

from run_go_sprint import ISSUES, run_cli, grade_go_tests


def est_cost_usd(cli: str, inp: int, cached: int, cache_write: int, out: int) -> float:
    if cli == "claude":
        return (
            (inp / 1_000_000.0) * 3.00
            + (cache_write / 1_000_000.0) * 3.75
            + (cached / 1_000_000.0) * 0.30
            + (out / 1_000_000.0) * 15.00
        )
    return (inp / 1_000_000.0) * 1.25 + (cached / 1_000_000.0) * 0.3125 + (out / 1_000_000.0) * 10.00


def main():
    parser = argparse.ArgumentParser(description="Graded 1-Shot Short-Burst Go Test")
    parser.add_argument("--cli", default="agy", choices=["agy", "claude"])
    parser.add_argument("--out", default="benchmarks/results/tier2_short_burst_go.jsonl")
    args = parser.parse_args()

    repo_root = Path(__file__).resolve().parent.parent.parent
    watcher_bin = str((repo_root / "bin" / "watcher.exe").resolve())
    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    # Run first 2 independent 1-shot issues (non-dependent) + 1 standalone issue
    short_tasks = ISSUES[:2]
    results = []

    for cond, use_watcher in [("native", False), ("watcher", True)]:
        for issue in short_tasks:
            with tempfile.TemporaryDirectory(prefix=f"short-{cond}-") as tmp:
                w = Path(tmp) / "watcher"
                subprocess.run(["git", "clone", "-q", str(repo_root), str(w)], check=True)
                if use_watcher:
                    subprocess.run([watcher_bin, "init"], cwd=str(w), capture_output=True)
                    subprocess.run([watcher_bin, "topic", "new", issue["id"]], cwd=str(w), capture_output=True)
                    subprocess.run([watcher_bin, "switch", "--global", issue["id"]], cwd=str(w), capture_output=True)
                    prompt = (
                        "Follow AGENTS.md and .watcher/active/topic.md. "
                        "After finishing, run `watcher checkpoint -m Done`.\n\n" + issue["prompt"]
                    )
                else:
                    for p in ("AGENTS.md", "CLAUDE.md", "GEMINI.md"):
                        (w / p).unlink(missing_ok=True)
                    for d in (".watcher", ".gemini"):
                        shutil.rmtree(w / d, ignore_errors=True)
                    prompt = issue["prompt"]

                info = run_cli(args.cli, w, prompt, cont=False, use_watcher=use_watcher)
                passed = grade_go_tests(w, issue["test_pkg"], issue.get("verify_file", ""), issue.get("verify_symbol", ""))
                cost = est_cost_usd(args.cli, info["input_tokens"], info["cache_read_tokens"], info.get("cache_creation_tokens", 0), info["output_tokens"])
                row = {"cli": args.cli, "issue_id": issue["id"], "condition": cond, "passed": passed, "est_cost_usd": round(cost, 5), **info}
                results.append(row)
                print(f"[{cond:7s}] {issue['id']:25s} | passed={passed} | in={info['input_tokens']} | cached={info['cache_read_tokens']} | out={info['output_tokens']} | ${cost:.4f}", flush=True)

    with open(out_path, "w", encoding="utf-8") as f:
        for r in results:
            f.write(json.dumps(r) + "\n")


if __name__ == "__main__":
    main()
