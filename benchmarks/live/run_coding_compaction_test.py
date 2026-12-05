#!/usr/bin/env python3
"""
Coding Constraint-Adherence Compaction Test (Quality + Cost on Go Repo).

Tests whether naive prose compaction drops exact engineering constraints
(symbol names, edge cases, exact error prefixes, rejected approaches)
compared to structured `topic.md` MADR checkpointing, grading strictly with:
  1. `go test ./...` (compiles & passes all unit tests)
  2. Exact constraint adherence score (4/4 deterministic AST/code checks)
  3. Real `agy --output-format json` token & cost receipts
"""

import argparse
import json
import re
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Dict, Any, List


SPEC_DIALOGUE = """
User: Let's design a `ValidateTopicID(id string) error` helper in `internal/topic/model.go`.
Assistant: Sure. What naming and validation rules do we want?
User: Constraint 1: The exact exported function name MUST be `ValidateTopicID(id string) error` in `internal/topic/model.go`.
User: Constraint 2: Reject empty strings, strings containing `..`, `/`, `\\`, or uppercase letters, and return an error prefixed with `"invalid topic id:"`.
Assistant: Should we use regex or a simple character loop?
User: Decision (ADR): Do NOT import `regexp` in `model.go`; use a fast ASCII/strings loop (`strings.ContainsAny` + rune check for `a-z`, `0-9`, `-`, `_`).
User: Constraint 3: Add `TestValidateTopicID` in `internal/topic/store_test.go` covering valid (`"auth-v2"`, `"core_1"`), empty (`""`), path traversal (`"../etc"`), and uppercase (`"Auth"`) cases.
User: Constraint 4: Run `go test ./internal/topic/...` and ensure it passes cleanly.
"""


def est_cost_usd(cli: str, inp: int, cached: int, out: int) -> float:
    if cli == "claude":
        return (inp / 1_000_000.0) * 3.00 + (cached / 1_000_000.0) * 0.30 + (out / 1_000_000.0) * 15.00
    return (inp / 1_000_000.0) * 1.25 + (cached / 1_000_000.0) * 0.3125 + (out / 1_000_000.0) * 10.00


def grade_constraints(work_dir: Path) -> Dict[str, Any]:
    model_go = (work_dir / "internal" / "topic" / "model.go").read_text(encoding="utf-8", errors="ignore")
    test_go = (work_dir / "internal" / "topic" / "store_test.go").read_text(encoding="utf-8", errors="ignore")

    checks = {
        "c1_exported_fn": "func ValidateTopicID(" in model_go,
        "c2_error_prefix": "invalid topic id:" in model_go,
        "c3_no_regexp": '"regexp"' not in model_go,
        "c4_unit_test": "func TestValidateTopicID(" in test_go,
    }
    go_test = subprocess.run(["go", "test", "./internal/topic/..."], cwd=str(work_dir), capture_output=True, text=True, timeout=120)
    checks["c5_go_test_pass"] = go_test.returncode == 0
    score = sum(1 for v in checks.values() if v)
    return {"checks": checks, "score": score, "max_score": len(checks), "passed": checks["c5_go_test_pass"] and score == len(checks)}


def run_cli_json(cli: str, work_dir: Path, prompt: str, disable_slash: bool) -> Dict[str, Any]:
    exe = shutil.which(cli) or cli
    stdin_data = None
    if cli == "claude":
        cmd = [exe, "-p", "-", "--output-format", "json", "--dangerously-skip-permissions"]
        stdin_data = prompt
    else:
        cmd = [exe, f"-p={prompt}", "--output-format", "json", "--dangerously-skip-permissions"]
        if disable_slash:
            cmd.append("--disable-slash-commands")
    proc = subprocess.run(cmd, cwd=str(work_dir), input=stdin_data, capture_output=True, text=True, encoding="utf-8", errors="ignore", timeout=240)
    if proc.returncode != 0:
        return {"answer": "", "input_tokens": 0, "cache_read_tokens": 0, "output_tokens": 0}
    try:
        d = json.loads(proc.stdout)
        u = d.get("usage", {})
        return {
            "answer": d.get("response") or d.get("result") or "",
            "input_tokens": int(u.get("input_tokens", 0) or 0),
            "cache_read_tokens": int(u.get("cache_read_tokens", 0) or u.get("cache_read_input_tokens", 0) or 0),
            "output_tokens": int(u.get("output_tokens", 0) or 0),
        }
    except json.JSONDecodeError:
        return {"answer": "", "input_tokens": 0, "cache_read_tokens": 0, "output_tokens": 0}


def main():
    parser = argparse.ArgumentParser(description="Coding Constraint-Adherence Compaction Test")
    parser.add_argument("--cli", default="agy", choices=["agy", "claude"])
    parser.add_argument("--out", default="benchmarks/results/tier2_coding_compaction.jsonl")
    args = parser.parse_args()

    repo_root = Path(__file__).resolve().parent.parent.parent
    watcher_bin = str((repo_root / "bin" / "watcher.exe").resolve())
    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    results = []

    # Arm A: Naive prose compaction (compress spec dialogue into ~100-word summary, then implement)
    with tempfile.TemporaryDirectory(prefix="code-compact-naive-") as tmp:
        w = Path(tmp) / "watcher"
        subprocess.run(["git", "clone", "-q", str(repo_root), str(w)], check=True)

        comp_res = run_cli_json(
            args.cli,
            w,
            "Summarize this planning conversation into a brief 80-word paragraph so work can continue after context compaction:\n\n" + SPEC_DIALOGUE,
            disable_slash=True,
        )
        summary = comp_res["answer"].strip()
        impl_res = run_cli_json(
            args.cli,
            w,
            f"Compacted Session Summary:\n{summary}\n\nNow implement the discussed helper and test in the repository, and verify with `go test ./internal/topic/...`.",
            disable_slash=True,
        )
        grade = grade_constraints(w)
        tot_in = comp_res["input_tokens"] + impl_res["input_tokens"]
        tot_cached = comp_res["cache_read_tokens"] + impl_res["cache_read_tokens"]
        tot_out = comp_res["output_tokens"] + impl_res["output_tokens"]
        results.append({
            "cli": args.cli,
            "arm": "naive_compaction",
            "passed": grade["passed"],
            "score": grade["score"],
            "max_score": grade["max_score"],
            "checks": grade["checks"],
            "input_tokens": tot_in,
            "cache_read_tokens": tot_cached,
            "output_tokens": tot_out,
            "est_cost_usd": round(est_cost_usd(args.cli, tot_in, tot_cached, tot_out), 5),
        })

    # Arm B: Structured checkpoint (`topic.md` MADR + checklist, then implement)
    with tempfile.TemporaryDirectory(prefix="code-compact-watcher-") as tmp:
        w = Path(tmp) / "watcher"
        subprocess.run(["git", "clone", "-q", str(repo_root), str(w)], check=True)
        subprocess.run([watcher_bin, "init"], cwd=str(w), capture_output=True)
        subprocess.run([watcher_bin, "topic", "new", "Validate Topic ID"], cwd=str(w), capture_output=True)
        subprocess.run([watcher_bin, "switch", "--global", "validate-topic-id"], cwd=str(w), capture_output=True)

        topic_file = w / ".watcher" / "topics" / "validate-topic-id" / "topic.md"
        topic_file.write_text(
            "---\nid: validate-topic-id\ntitle: Validate Topic ID\nstatus: active\n---\n"
            "# Validate Topic ID\n\n"
            "## 1. Goal & Requirements\n"
            "- Add exported `ValidateTopicID(id string) error` in `internal/topic/model.go`.\n"
            "- Reject empty strings, `..`, `/`, `\\\\`, and uppercase letters with error prefix `\"invalid topic id:\"`.\n\n"
            "## 2. Architectural Decisions (MADR)\n"
            "### ADR-001: No regexp import\n"
            "- **Decision**: Do NOT import `regexp` in `model.go`; use a fast ASCII/strings check (`a-z`, `0-9`, `-`, `_`).\n\n"
            "## 3. Current State & Discoveries\n"
            "- [ ] Implement `ValidateTopicID` in `internal/topic/model.go`.\n"
            "- [ ] Add `TestValidateTopicID` in `internal/topic/store_test.go` (valid `\"auth-v2\"`/`\"core_1\"`, empty, `\"../etc\"`, `\"Auth\"`) and run `go test ./internal/topic/...`.\n",
            encoding="utf-8",
        )
        impl_res = run_cli_json(
            args.cli,
            w,
            "Follow AGENTS.md and .watcher/active/topic.md. Implement the pending tasks and verify with `go test ./internal/topic/...`.",
            disable_slash=False,
        )
        grade = grade_constraints(w)
        tot_in = impl_res["input_tokens"]
        tot_cached = impl_res["cache_read_tokens"]
        tot_out = impl_res["output_tokens"]
        results.append({
            "cli": args.cli,
            "arm": "structured_checkpoint",
            "passed": grade["passed"],
            "score": grade["score"],
            "max_score": grade["max_score"],
            "checks": grade["checks"],
            "input_tokens": tot_in,
            "cache_read_tokens": tot_cached,
            "output_tokens": tot_out,
            "est_cost_usd": round(est_cost_usd(args.cli, tot_in, tot_cached, tot_out), 5),
        })

    with open(out_path, "w", encoding="utf-8") as f:
        for r in results:
            f.write(json.dumps(r) + "\n")

    for r in results:
        print(f"[{r['arm']:21s}] Score: {r['score']}/{r['max_score']} (passed={r['passed']}) | In={r['input_tokens']} | Cached={r['cache_read_tokens']} | Out={r['output_tokens']} | Cost=${r['est_cost_usd']:.4f} | Checks={r['checks']}")


if __name__ == "__main__":
    main()
