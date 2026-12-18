#!/usr/bin/env python3
"""
Hard SWE-bench Verified Long-Session Benchmark (Django 4.2/5.0, 1-4 hour tasks).

Compares two real multi-turn agent workflows on official SWE-bench Verified issues
graded with official `test_patch` + Django `tests/runtests.py` (zero Docker):

  1. `native_continuous`: Single continuous autonomous session solving the issue end-to-end (1200s budget).
  2. `checkpoint_clear`: Two-phase workflow with `/clear` between phases (600s + 600s = 1200s budget):
       - Phase 1 (Explore & Plan): Investigate root cause & edge cases, write concise findings
         and plan to `.watcher/active/topic.md`, run `watcher checkpoint` (no source edits).
       - `/clear`: Start a fresh session (drops all Phase 1 file-read/grep bloat).
       - Phase 2 (Implement & Verify): Read `.watcher/active/topic.md`, implement fix, run tests.

Workspaces are materialized via `git archive <base_commit>` + fresh `git init` so future
gold commits are never present in `.git`. Every token and second from Phase 1 + Phase 2
is billed to `checkpoint_clear`.
"""

import argparse
import io
import json
import os
import re
import shutil
import subprocess
import tarfile
import tempfile
import time
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

DEFAULT_TASKS = [
    "django__django-16631",
    "django__django-16560",
    "django__django-16263",
    "django__django-15957",
]


def est_cost_usd(cli: str, inp: int, cached: int, cache_write: int, out: int) -> float:
    if cli == "claude":
        return (
            (inp / 1_000_000.0) * 3.00
            + (cache_write / 1_000_000.0) * 3.75
            + (cached / 1_000_000.0) * 0.30
            + (out / 1_000_000.0) * 15.00
        )
    return (
        (inp / 1_000_000.0) * 1.25
        + (cache_write / 1_000_000.0) * 1.25
        + (cached / 1_000_000.0) * 0.3125
        + (out / 1_000_000.0) * 10.00
    )


def sanitized_env(root: Path, work_dir: Optional[Path] = None) -> Dict[str, str]:
    """Strip parent Watcher session env vars and prepend freshly built bin/ to PATH."""
    env = dict(os.environ)
    env.pop("WATCHER_SESSION_ID", None)
    env.pop("WATCHER_TOPIC_PATH", None)
    bin_dir = str((root / "bin").resolve())
    env["PATH"] = bin_dir + os.pathsep + env.get("PATH", "")
    if work_dir is not None:
        env["PYTHONPATH"] = str(work_dir)
    return env


def test_files_and_modules(test_patch: str) -> Tuple[List[str], List[str]]:
    files: List[str] = []
    mods: List[str] = []
    for m in re.finditer(r"^diff --git a/(tests/.+?) b/", test_patch, re.M):
        fpath = m.group(1)
        if fpath not in files:
            files.append(fpath)
        if fpath.endswith(".py"):
            mod = fpath[len("tests/") : -3].replace("/", ".")
            if mod.endswith(".__init__"):
                mod = mod[: -len(".__init__")]
            if mod not in mods:
                mods.append(mod)
    return files, mods


def _extract_json(stdout: str) -> Dict[str, Any]:
    try:
        return json.loads(stdout)
    except json.JSONDecodeError:
        for line in reversed([l.strip() for l in stdout.splitlines() if l.strip()]):
            if line.startswith("{"):
                try:
                    return json.loads(line)
                except json.JSONDecodeError:
                    continue
        raise RuntimeError(f"Invalid JSON from CLI. Tail: {stdout[-300:]}")


def run_agent(cli: str, root: Path, work_dir: Path, prompt: str, use_watcher: bool, timeout: int = 600) -> Dict[str, Any]:
    exe = shutil.which(cli) or cli
    if cli == "claude":
        cmd = [exe, "-p", "-", "--output-format", "json", "--dangerously-skip-permissions"]
        if not use_watcher:
            cmd.extend(["--setting-sources", "", "--disable-slash-commands"])
        stdin_data = prompt
    else:
        cmd = [
            exe,
            "--input-format", "stream-json",
            "--output-format", "stream-json",
            "--dangerously-skip-permissions",
        ]
        if not use_watcher:
            cmd.append("--disable-slash-commands")
        stdin_data = json.dumps({"event": "user", "message": {"role": "user", "content": prompt}}) + "\n"

    env = sanitized_env(root, work_dir)
    t0 = time.monotonic()
    proc = None
    for attempt in range(3):
        proc = subprocess.run(
            cmd,
            cwd=str(work_dir),
            env=env,
            input=stdin_data,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="ignore",
            timeout=timeout,
        )
        if proc.returncode == 0:
            break
        err_msg = (proc.stderr or proc.stdout or "").strip()[:300]
        if attempt < 2 and any(k in err_msg.lower() for k in ("failed to start conversation", "429", "rate limit", "overloaded", "529", "503")):
            time.sleep(5 * (attempt + 1))
            continue
        raise RuntimeError(f"CLI '{cli}' failed (rc={proc.returncode}): {err_msg}")
    assert proc is not None
    wall_s = time.monotonic() - t0

    if cli == "agy":
        data = None
        for line in reversed([l.strip() for l in proc.stdout.splitlines() if l.strip()]):
            if line.startswith("{"):
                try:
                    obj = json.loads(line)
                    if obj.get("event") == "result" and isinstance(obj.get("result"), dict):
                        data = obj["result"]
                        break
                except json.JSONDecodeError:
                    continue
        if data is None:
            raise RuntimeError(f"agy stream-json missing result event. Tail: {proc.stdout[-300:]}")
    else:
        data = _extract_json(proc.stdout)

    if data.get("is_error") or data.get("status") == "ERROR":
        raise RuntimeError(f"CLI '{cli}' error: {str(data.get('error') or data.get('result') or '')[:300]}")

    u = data.get("usage", {})
    exact_cost: Optional[float] = None
    if data.get("total_cost_usd") is not None:
        try:
            exact_cost = float(data["total_cost_usd"])
        except (TypeError, ValueError):
            exact_cost = None

    return {
        "num_turns": int(data.get("num_turns", 0) or 0),
        "input_tokens": int(u.get("input_tokens", 0) or 0),
        "cache_read_tokens": int(u.get("cache_read_tokens", 0) or u.get("cache_read_input_tokens", 0) or 0),
        "cache_creation_tokens": int(u.get("cache_creation_tokens", 0) or u.get("cache_creation_input_tokens", 0) or 0),
        "output_tokens": int(u.get("output_tokens", 0) or 0),
        "duration_seconds": round(float(data.get("duration_seconds", 0.0) or (data.get("duration_ms", 0.0) or 0.0) / 1000.0 or wall_s), 2),
        "exact_cost_usd": exact_cost,
    }


def grade_official_swebench(work_dir: Path, py_exe: Path, test_patch: str, test_files: List[str], mods: List[str]) -> Tuple[bool, str]:
    if test_files:
        subprocess.run(["git", "checkout", "--", *test_files], cwd=str(work_dir), capture_output=True)
    ap = subprocess.run(
        ["git", "apply", "--whitespace=nowarn", "-"],
        cwd=str(work_dir),
        input=test_patch,
        text=True,
        encoding="utf-8",
        capture_output=True,
    )
    if ap.returncode != 0:
        return False, f"test_patch apply failed: {ap.stderr.strip()[:200]}"
    env = {**os.environ, "PYTHONPATH": str(work_dir)}
    try:
        proc = subprocess.run(
            [str(py_exe), "tests/runtests.py", "--parallel=1", "-v", "0", *mods],
            cwd=str(work_dir),
            env=env,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="ignore",
            timeout=240,
        )
    except subprocess.TimeoutExpired:
        return False, "official test suite timed out after 240s"
    tail = (proc.stderr or proc.stdout).strip()[-240:]
    return proc.returncode == 0, tail


def prepare_workspace(src_repo: Path, dst_dir: Path, base_commit: str) -> None:
    """Export base_commit cleanly via git archive (no promisor issues, zero future gold-commit leakage)."""
    dst_dir.mkdir(parents=True, exist_ok=True)
    arch = subprocess.run(
        ["git", "-C", str(src_repo), "archive", "--format=tar", base_commit],
        capture_output=True,
        check=True,
    )
    with tarfile.open(fileobj=io.BytesIO(arch.stdout), mode="r:") as tf:
        tf.extractall(path=str(dst_dir), filter="data")
    subprocess.run(["git", "init", "-q"], cwd=str(dst_dir), check=True)
    subprocess.run(["git", "config", "user.email", "bench@local"], cwd=str(dst_dir), check=True)
    subprocess.run(["git", "config", "user.name", "bench"], cwd=str(dst_dir), check=True)
    subprocess.run(["git", "add", "-A"], cwd=str(dst_dir), check=True)
    subprocess.run(["git", "commit", "-q", "-m", f"base {base_commit}"], cwd=str(dst_dir), check=True)


def atomic_write_jsonl(path: Path, rows: List[Dict[str, Any]]) -> None:
    tmp = path.with_suffix(".jsonl.tmp")
    with open(tmp, "w", encoding="utf-8") as f:
        for r in rows:
            f.write(json.dumps(r) + "\n")
    tmp.replace(path)


def main():
    parser = argparse.ArgumentParser(description="Hard SWE-bench Verified Long-Session Runner (Django)")
    parser.add_argument("--cli", default="agy", choices=["agy", "claude"])
    parser.add_argument("--tasks", nargs="+", default=DEFAULT_TASKS)
    parser.add_argument("--limit", type=int, default=4)
    parser.add_argument("--out", default="benchmarks/results/tier2_swebench_long.jsonl")
    args = parser.parse_args()

    root = Path(__file__).resolve().parent.parent.parent
    src_repo = root / "benchmarks" / "datasets" / "repos" / "django"
    py_exe = root / "benchmarks" / "datasets" / "django_venv" / "Scripts" / "python.exe"
    watcher_bin = str((root / "bin" / "watcher.exe").resolve())
    data = {r["instance_id"]: r for r in json.loads((root / "benchmarks" / "datasets" / "swebench_verified_full.json").read_text(encoding="utf-8"))}

    target_ids = args.tasks[: args.limit]
    out_path = Path(args.out)
    if not out_path.is_absolute():
        out_path = root / out_path
    out_path.parent.mkdir(parents=True, exist_ok=True)

    other_rows: List[Dict[str, Any]] = []
    results: List[Dict[str, Any]] = []
    done_pairs = set()
    if out_path.exists():
        existing = [json.loads(l) for l in out_path.read_text(encoding="utf-8").splitlines() if l.strip()]
        for r in existing:
            if r.get("cli") == args.cli:
                results.append(r)
                done_pairs.add((r["instance_id"], r["arm"]))
            else:
                other_rows.append(r)
        if done_pairs:
            print(f"Resuming {out_path} ({args.cli}): {len(done_pairs)} task-arms already completed.", flush=True)

    for idx, iid in enumerate(target_ids):
        item = data[iid]
        test_files, mods = test_files_and_modules(item["test_patch"])
        test_cmd_hint = f'$env:PYTHONPATH="."; & "{py_exe}" tests/runtests.py --parallel=1 -v 0 {" ".join(mods)}'

        # Arm 1: Native Continuous Session (1200s budget)
        if (iid, "native_continuous") not in done_pairs:
            with tempfile.TemporaryDirectory(prefix=f"swe-nat-{iid}-", ignore_cleanup_errors=True) as tmp:
                w = Path(tmp) / "django"
                prepare_workspace(src_repo, w, item["base_commit"])
                prompt_nat = (
                    f"Solve this Django issue in the current repository.\n\n"
                    f"Issue description:\n{item['problem_statement']}\n\n"
                    f"To run the relevant Django tests in PowerShell on this machine, use:\n  {test_cmd_hint}\n\n"
                    f"Implement a clean fix in the Django source code and verify that the relevant tests pass."
                )
                u_nat = run_agent(args.cli, root, w, prompt_nat, use_watcher=False, timeout=1200)
                resolved_nat, tail_nat = grade_official_swebench(w, py_exe, item["test_patch"], test_files, mods)
                cost_nat = (
                    u_nat["exact_cost_usd"]
                    if u_nat["exact_cost_usd"] is not None and u_nat["exact_cost_usd"] > 0
                    else est_cost_usd(args.cli, u_nat["input_tokens"], u_nat["cache_read_tokens"], u_nat["cache_creation_tokens"], u_nat["output_tokens"])
                )
                results.append({
                    "cli": args.cli,
                    "benchmark": "SWE-bench_Verified",
                    "instance_id": iid,
                    "difficulty": item.get("difficulty", ""),
                    "arm": "native_continuous",
                    "resolved": resolved_nat,
                    "num_turns": u_nat["num_turns"],
                    "input_tokens": u_nat["input_tokens"],
                    "cache_read_tokens": u_nat["cache_read_tokens"],
                    "cache_creation_tokens": u_nat["cache_creation_tokens"],
                    "output_tokens": u_nat["output_tokens"],
                    "duration_seconds": u_nat["duration_seconds"],
                    "est_cost_usd": round(cost_nat, 5),
                    "grade_tail": "" if resolved_nat else tail_nat,
                })
                done_pairs.add((iid, "native_continuous"))
                atomic_write_jsonl(out_path, other_rows + results)
                print(
                    f"[{idx + 1}/{len(target_ids)}] {iid} [native_continuous] | "
                    f"resolved={resolved_nat} | turns={u_nat['num_turns']} | {u_nat['duration_seconds']:.0f}s | ${cost_nat:.4f}",
                    flush=True,
                )

        # Arm 2: Explore -> Checkpoint -> /clear -> Implement (600s + 600s = 1200s budget)
        if (iid, "checkpoint_clear") not in done_pairs:
            with tempfile.TemporaryDirectory(prefix=f"swe-chk-{iid}-", ignore_cleanup_errors=True) as tmp:
                w = Path(tmp) / "django"
                prepare_workspace(src_repo, w, item["base_commit"])
                w_env = sanitized_env(root, w)
                subprocess.run([watcher_bin, "init"], cwd=str(w), env=w_env, check=True, capture_output=True)
                subprocess.run([watcher_bin, "topic", "new", "--global", iid], cwd=str(w), env=w_env, check=True, capture_output=True)

                prompt_p1 = (
                    f"Phase 1 (Investigation & Plan ONLY — do NOT edit Django source files yet).\n\n"
                    f"Investigate this Django issue:\n{item['problem_statement']}\n\n"
                    f"1. Locate the exact files, classes, functions, and root cause.\n"
                    f"2. Write a concise, exact implementation plan (files, line numbers, edge cases, and design decisions) "
                    f"into `.watcher/active/topic.md`.\n"
                    f"3. Run `watcher checkpoint -m \"Root cause and implementation plan ready\"`.\n"
                    f"Do NOT modify any Django source files in this phase."
                )
                u_p1 = run_agent(args.cli, root, w, prompt_p1, use_watcher=True, timeout=600)
                dirty_p1 = subprocess.run(["git", "diff", "--name-only"], cwd=str(w), capture_output=True, text=True).stdout.strip().splitlines()

                prompt_p2 = (
                    f"Phase 2 (Implementation — fresh session after /clear).\n\n"
                    f"Read `.watcher/active/topic.md` for the root cause analysis and implementation plan for `{iid}`.\n"
                    f"Implement the fix cleanly in Django and verify in PowerShell using:\n  {test_cmd_hint}\n"
                )
                u_p2 = run_agent(args.cli, root, w, prompt_p2, use_watcher=True, timeout=600)
                resolved_chk, tail_chk = grade_official_swebench(w, py_exe, item["test_patch"], test_files, mods)

                tot_in = u_p1["input_tokens"] + u_p2["input_tokens"]
                tot_cr = u_p1["cache_read_tokens"] + u_p2["cache_read_tokens"]
                tot_cw = u_p1["cache_creation_tokens"] + u_p2["cache_creation_tokens"]
                tot_out = u_p1["output_tokens"] + u_p2["output_tokens"]
                tot_turns = u_p1["num_turns"] + u_p2["num_turns"]
                tot_dur = round(u_p1["duration_seconds"] + u_p2["duration_seconds"], 2)
                if u_p1["exact_cost_usd"] is not None and u_p2["exact_cost_usd"] is not None and (u_p1["exact_cost_usd"] + u_p2["exact_cost_usd"]) > 0:
                    cost_chk = u_p1["exact_cost_usd"] + u_p2["exact_cost_usd"]
                else:
                    cost_chk = est_cost_usd(args.cli, tot_in, tot_cr, tot_cw, tot_out)

                results.append({
                    "cli": args.cli,
                    "benchmark": "SWE-bench_Verified",
                    "instance_id": iid,
                    "difficulty": item.get("difficulty", ""),
                    "arm": "checkpoint_clear",
                    "resolved": resolved_chk,
                    "num_turns": tot_turns,
                    "phase1_turns": u_p1["num_turns"],
                    "phase2_turns": u_p2["num_turns"],
                    "phase1_dirty_files": dirty_p1,
                    "input_tokens": tot_in,
                    "cache_read_tokens": tot_cr,
                    "cache_creation_tokens": tot_cw,
                    "output_tokens": tot_out,
                    "duration_seconds": tot_dur,
                    "est_cost_usd": round(cost_chk, 5),
                    "grade_tail": "" if resolved_chk else tail_chk,
                })
                done_pairs.add((iid, "checkpoint_clear"))
                atomic_write_jsonl(out_path, other_rows + results)
                print(
                    f"[{idx + 1}/{len(target_ids)}] {iid} [checkpoint_clear ] | "
                    f"resolved={resolved_chk} | turns={u_p1['num_turns']}+{u_p2['num_turns']} | {tot_dur:.0f}s | ${cost_chk:.4f}",
                    flush=True,
                )

    print(f"\n=== SWE-bench Verified Hard Summary ({args.cli}) ===", flush=True)
    for arm in ("native_continuous", "checkpoint_clear"):
        sub = [r for r in results if r["arm"] == arm]
        if not sub:
            continue
        res_pct = sum(1 for r in sub if r["resolved"]) / len(sub) * 100.0
        tot_cost = sum(r["est_cost_usd"] for r in sub)
        tot_dur = sum(r["duration_seconds"] for r in sub)
        tot_t = sum(r["num_turns"] for r in sub)
        print(f"  {arm:20s}: Resolved {res_pct:5.1f}% ({sum(1 for r in sub if r['resolved'])}/{len(sub)}) | Turns={tot_t} | Time={tot_dur:.0f}s | Cost=${tot_cost:.4f}", flush=True)


if __name__ == "__main__":
    main()
