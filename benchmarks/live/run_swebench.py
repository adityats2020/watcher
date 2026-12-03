#!/usr/bin/env python3
"""
Tier 2 Live Coding Benchmark: Real SWE-bench Verified Tasks (Docker-Free Pure Python).

Evaluates:
  - Condition A (native): `agy` CLI on the checked-out SWE-bench Verified repo
  - Condition B (watcher): `watcher init` + `topic.md` + `agy` CLI

Grades strictly using the official SWE-bench `test_patch` + `pytest`, and captures
exact token/cache/turn/duration receipts from `agy --output-format json`.
"""

import argparse
import json
import re
import subprocess
import tempfile
from pathlib import Path
from typing import Dict, Any, List


def ensure_cached_repo(repo: str, cache_dir: Path) -> Path:
    slug = repo.replace("/", "__")
    repo_dir = cache_dir / slug
    if not repo_dir.exists():
        repo_dir.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(
            ["git", "clone", f"https://github.com/{repo}.git", str(repo_dir)],
            check=True,
            capture_output=True,
            text=True,
        )
    return repo_dir


def extract_test_files_from_patch(test_patch: str) -> List[str]:
    files = re.findall(r"^diff --git a/(.+?) b/", test_patch, flags=re.MULTILINE)
    return list(dict.fromkeys(files))


def grade_workspace(work_dir: Path, test_patch: str) -> bool:
    patch_file = work_dir / ".swebench_test.patch"
    patch_file.write_text(test_patch, encoding="utf-8")
    apply_proc = subprocess.run(
        ["git", "apply", "--whitespace=nowarn", str(patch_file)],
        cwd=str(work_dir),
        capture_output=True,
        text=True,
    )
    patch_file.unlink(missing_ok=True)
    if apply_proc.returncode != 0:
        return False

    test_files = extract_test_files_from_patch(test_patch)
    cmd = ["python", "-m", "pytest", "-q"] + (test_files if test_files else [])
    env = {"PYTHONPATH": str(work_dir)}
    import os
    merged_env = os.environ.copy()
    merged_env.update(env)
    test_proc = subprocess.run(cmd, cwd=str(work_dir), env=merged_env, capture_output=True, text=True, timeout=120)
    return test_proc.returncode == 0


def run_agy_task(work_dir: Path, prompt: str, use_watcher: bool, instance_id: str, watcher_bin: str) -> Dict[str, Any]:
    if use_watcher:
        subprocess.run([watcher_bin, "init"], cwd=str(work_dir), capture_output=True)
        subprocess.run([watcher_bin, "topic", "new", instance_id], cwd=str(work_dir), capture_output=True)
        slug = re.sub(r"[^a-z0-9]+", "-", instance_id.lower()).strip("-")
        subprocess.run([watcher_bin, "switch", "--global", slug], cwd=str(work_dir), capture_output=True)
        full_prompt = (
            "Follow AGENTS.md and .watcher/active/topic.md. "
            "Record key decisions/progress with `watcher checkpoint`.\n\n"
            f"Issue:\n{prompt}\n\nFix this issue in the repository."
        )
        cmd = ["agy", f"-p={full_prompt}", "--output-format", "json", "--dangerously-skip-permissions"]
    else:
        full_prompt = f"Issue:\n{prompt}\n\nFix this issue in the repository."
        cmd = ["agy", f"-p={full_prompt}", "--output-format", "json", "--dangerously-skip-permissions", "--disable-slash-commands"]

    proc = subprocess.run(cmd, cwd=str(work_dir), capture_output=True, text=True, encoding="utf-8", errors="ignore", timeout=300)
    if proc.returncode != 0:
        return {"status": "ERROR", "num_turns": 0, "input_tokens": 0, "cache_read_tokens": 0, "output_tokens": 0, "duration_seconds": 0.0}

    try:
        data = json.loads(proc.stdout)
        usage = data.get("usage", {})
        return {
            "status": data.get("status", "UNKNOWN"),
            "num_turns": int(data.get("num_turns", 0) or 0),
            "input_tokens": int(usage.get("input_tokens", 0) or 0),
            "cache_read_tokens": int(usage.get("cache_read_tokens", 0) or 0),
            "output_tokens": int(usage.get("output_tokens", 0) or 0),
            "duration_seconds": float(data.get("duration_seconds", 0.0) or 0.0),
        }
    except json.JSONDecodeError:
        return {"status": "PARSE_ERROR", "num_turns": 0, "input_tokens": 0, "cache_read_tokens": 0, "output_tokens": 0, "duration_seconds": 0.0}


def main():
    parser = argparse.ArgumentParser(description="Run SWE-bench Verified pure-Python canary on agy")
    parser.add_argument("--dataset", default="benchmarks/datasets/swebench_verified_sample.json")
    parser.add_argument("--limit", type=int, default=4)
    parser.add_argument("--out", default="benchmarks/results/tier2_swebench.jsonl")
    args = parser.parse_args()

    tasks = json.loads(Path(args.dataset).read_text(encoding="utf-8"))
    # Prefer psf/requests & pallets/flask for fast pure-Python local grading
    tasks = [t for t in tasks if t["repo"] in ("psf/requests", "pallets/flask")][: args.limit]

    cache_dir = Path("benchmarks/datasets/repos")
    out_path = Path(args.out)
    out_path.parent.mkdir(parents=True, exist_ok=True)

    watcher_bin = str(Path("bin/watcher.exe").resolve()) if Path("bin/watcher.exe").exists() else "watcher"
    results = []
    for idx, t in enumerate(tasks, 1):
        iid = t["instance_id"]
        repo_cache = ensure_cached_repo(t["repo"], cache_dir)

        for cond, use_watcher in [("native", False), ("watcher", True)]:
            with tempfile.TemporaryDirectory(prefix=f"swe-{iid}-{cond}-") as tmp:
                work_dir = Path(tmp) / "repo"
                subprocess.run(["git", "clone", "-q", str(repo_cache), str(work_dir)], check=True)
                subprocess.run(["git", "checkout", "-q", t["base_commit"]], cwd=str(work_dir), check=True)

                run_info = run_agy_task(work_dir, t["problem_statement"], use_watcher, iid, watcher_bin)
                resolved = grade_workspace(work_dir, t["test_patch"])

                row = {
                    "instance_id": iid,
                    "repo": t["repo"],
                    "condition": cond,
                    "resolved": resolved,
                    **run_info,
                }
                results.append(row)
                print(
                    f"[{idx}/{len(tasks)}] {iid} [{cond:7s}] | "
                    f"resolved={resolved} | turns={row['num_turns']} | "
                    f"in={row['input_tokens']} | cached={row['cache_read_tokens']} | out={row['output_tokens']}"
                )

    with open(out_path, "w", encoding="utf-8") as f:
        for r in results:
            f.write(json.dumps(r) + "\n")

    for cond in ("native", "watcher"):
        sub = [r for r in results if r["condition"] == cond]
        pass_rate = sum(1 for r in sub if r["resolved"]) / len(sub) * 100.0 if sub else 0.0
        tot_in = sum(r["input_tokens"] for r in sub)
        tot_cached = sum(r["cache_read_tokens"] for r in sub)
        print(f"SUMMARY [{cond:7s}]: Resolved {pass_rate:.1f}% ({sum(1 for r in sub if r['resolved'])}/{len(sub)}) | Input {tot_in} | Cached {tot_cached}")


if __name__ == "__main__":
    main()
