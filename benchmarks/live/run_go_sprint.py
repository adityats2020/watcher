#!/usr/bin/env python3
"""
Tier 2 Live Graded Multi-Issue Coding Sprint (Docker-Free, Go Test Graded).

Runs 3 sequential, realistic engineering tasks on isolated clones of the `watcher` Go repo:
  - Condition A (native): Continues the same `agy` conversation across all 3 issues (--continue).
  - Condition B (watcher): Uses `watcher checkpoint` + fresh `agy` session per issue anchored on `topic.md`.

Grades every issue strictly via `go test ./...` and captures exact `agy --output-format json` receipts
(including real re-orientation tokens after Watcher resets).
"""

import argparse
import json
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Dict, Any, List


ISSUES: List[Dict[str, str]] = [
    {
        "id": "issue-1-topic-slug-helper",
        "prompt": (
            "In `internal/topic/model.go`, add a method `(t *Topic) IsArchived() bool` that returns true "
            "when `strings.EqualFold(strings.TrimSpace(t.Status), \"archived\")`, and add `TestTopicIsArchived` "
            "in `internal/topic/store_test.go`. Run `go test ./internal/topic/...` to verify."
        ),
        "test_pkg": "./internal/topic/...",
        "verify_file": "internal/topic/store_test.go",
        "verify_symbol": "TestTopicIsArchived",
    },
    {
        "id": "issue-2-checkpoint-count",
        "prompt": (
            "In `internal/checkpoint/mutator.go`, add a helper `(m *Mutator) CheckpointCount(t *topic.Topic) int` "
            "that safely returns `0` if `t == nil` or `len(t.Checkpoints)` otherwise, and add `TestCheckpointCount` "
            "in `internal/checkpoint/mutator_test.go`. Run `go test ./internal/checkpoint/...` to verify."
        ),
        "test_pkg": "./internal/checkpoint/...",
        "verify_file": "internal/checkpoint/mutator_test.go",
        "verify_symbol": "TestCheckpointCount",
    },
    {
        "id": "issue-3-wire-status",
        "prompt": (
            "In `cmd/watcher/main.go`, ensure `cmdStatus()` prints `(archived)` next to the topic status "
            "when `t.IsArchived()` is true, and verify the entire repo compiles and passes `go test ./...`."
        ),
        "test_pkg": "./...",
        "verify_file": "cmd/watcher/main.go",
        "verify_symbol": "IsArchived()",
    },
]


def run_cli(cli: str, work_dir: Path, prompt: str, cont: bool, use_watcher: bool) -> Dict[str, Any]:
    exe = shutil.which(cli) or cli
    stdin_data = None
    if cli == "claude":
        cmd = [exe, "-p", "-", "--output-format", "json", "--dangerously-skip-permissions"]
        stdin_data = prompt
        if not use_watcher:
            cmd.extend(["--setting-sources", "", "--disable-slash-commands"])
        if cont:
            cmd.append("--continue")
    else:
        cmd = [exe, f"-p={prompt}", "--output-format", "json", "--dangerously-skip-permissions"]
        if cont:
            cmd.append("--continue")

    proc = subprocess.run(cmd, cwd=str(work_dir), input=stdin_data, capture_output=True, text=True, encoding="utf-8", errors="ignore", timeout=240)
    if proc.returncode != 0:
        err_msg = (proc.stderr or proc.stdout or "").strip()[:240]
        raise RuntimeError(f"CLI '{cli}' failed (rc={proc.returncode}): {err_msg}")
    try:
        data = json.loads(proc.stdout)
        u = data.get("usage", {})
        return {
            "status": data.get("status", "SUCCESS" if not data.get("is_error") else "ERROR"),
            "num_turns": int(data.get("num_turns", 0) or 0),
            "input_tokens": int(u.get("input_tokens", 0) or 0),
            "cache_read_tokens": int(u.get("cache_read_tokens", 0) or u.get("cache_read_input_tokens", 0) or 0),
            "cache_creation_tokens": int(u.get("cache_creation_tokens", 0) or u.get("cache_creation_input_tokens", 0) or 0),
            "output_tokens": int(u.get("output_tokens", 0) or 0),
            "duration_seconds": float(data.get("duration_seconds", 0.0) or (data.get("duration_ms", 0.0) or 0.0) / 1000.0),
        }
    except json.JSONDecodeError:
        return {"status": "PARSE_ERROR", "num_turns": 0, "input_tokens": 0, "cache_read_tokens": 0, "cache_creation_tokens": 0, "output_tokens": 0, "duration_seconds": 0.0}


def grade_go_tests(work_dir: Path, pkg: str, verify_file: str = "", verify_symbol: str = "") -> bool:
    if verify_file and verify_symbol:
        target = work_dir / verify_file
        if not target.exists() or verify_symbol not in target.read_text(encoding="utf-8", errors="ignore"):
            return False
    proc = subprocess.run(["go", "test", pkg], cwd=str(work_dir), capture_output=True, text=True, timeout=120)
    return proc.returncode == 0


def main():
    parser = argparse.ArgumentParser(description="Graded 3-Issue Go Sprint on agy or claude")
    parser.add_argument("--cli", default="agy", choices=["agy", "claude"])
    parser.add_argument("--only", default="both", choices=["both", "native", "watcher"])
    parser.add_argument("--out", default="benchmarks/results/tier2_go_sprint.jsonl")
    args = parser.parse_args()

    repo_root = Path(__file__).resolve().parent.parent.parent
    watcher_bin = str((repo_root / "bin" / "watcher.exe").resolve())
    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    results = []
    if args.only != "both" and out_path.exists():
        # Preserve prior rows for the other condition when running --only
        for line in out_path.read_text(encoding="utf-8").splitlines():
            if line.strip():
                r = json.loads(line)
                if r.get("condition") != args.only:
                    results.append(r)

    pairs = [("native", False), ("watcher", True)]
    if args.only == "native":
        pairs = [("native", False)]
    elif args.only == "watcher":
        pairs = [("watcher", True)]

    for cond, use_watcher in pairs:
        with tempfile.TemporaryDirectory(prefix=f"go-sprint-{cond}-") as tmp:
            work_dir = Path(tmp) / "watcher"
            subprocess.run(["git", "clone", "-q", str(repo_root), str(work_dir)], check=True)

            if use_watcher:
                subprocess.run([watcher_bin, "init"], cwd=str(work_dir), capture_output=True)
                subprocess.run([watcher_bin, "topic", "new", "Go Sprint"], cwd=str(work_dir), capture_output=True)
                subprocess.run([watcher_bin, "switch", "--global", "go-sprint"], cwd=str(work_dir), capture_output=True)
            else:
                for p in ("AGENTS.md", "CLAUDE.md", "GEMINI.md"):
                    (work_dir / p).unlink(missing_ok=True)
                for d in (".watcher", ".gemini"):
                    shutil.rmtree(work_dir / d, ignore_errors=True)

            for idx, issue in enumerate(ISSUES):
                if use_watcher:
                    prompt = (
                        "Follow AGENTS.md and .watcher/active/topic.md. "
                        "After finishing, run `watcher checkpoint -m Completed-" + issue["id"] + "`.\n\n"
                        + issue["prompt"]
                    )
                    cont = False  # Fresh session per issue anchored on topic.md
                else:
                    prompt = issue["prompt"]
                    cont = idx > 0  # Native continues same conversation across issues

                info = run_cli(args.cli, work_dir, prompt, cont=cont, use_watcher=use_watcher)
                passed = grade_go_tests(work_dir, issue["test_pkg"], issue.get("verify_file", ""), issue.get("verify_symbol", ""))
                row = {"cli": args.cli, "issue_id": issue["id"], "condition": cond, "passed": passed, **info}
                results.append(row)
                print(
                    f"[{cond:7s}] {issue['id']:22s} | passed={passed} | "
                    f"in={info['input_tokens']} | cached={info['cache_read_tokens']} | out={info['output_tokens']} | {info['duration_seconds']:.1f}s"
                )

    with open(out_path, "w", encoding="utf-8") as f:
        for r in results:
            f.write(json.dumps(r) + "\n")

    for cond in ("native", "watcher"):
        sub = [r for r in results if r["condition"] == cond]
        if not sub:
            continue
        pass_rate = sum(1 for r in sub if r["passed"]) / len(sub) * 100.0
        tot_in = sum(r["input_tokens"] for r in sub)
        tot_cached = sum(r["cache_read_tokens"] for r in sub)
        tot_out = sum(r["output_tokens"] for r in sub)
        print(f"SUMMARY [{cond:7s}]: Pass Rate {pass_rate:.1f}% ({sum(1 for r in sub if r['passed'])}/{len(sub)}) | Fresh In {tot_in} | Cached {tot_cached} | Out {tot_out}")


if __name__ == "__main__":
    main()
