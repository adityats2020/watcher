"""Target 2 (ADR-014 / ADR-016) on agy: Resume after cache expiry vs Checkpoint + New Session vs Fresh (No Note).

Usage:
  python benchmarks/live/run_target2_agy.py [--wait-seconds 360]
"""
from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
OUT_JSONL = ROOT / "benchmarks" / "results" / "tier2_target2_agy.jsonl"

TASK_PHASE1 = """You are working in a Go module. Create `store.go` and `store_test.go` in package `kvstore`:
1. Implement an in-memory thread-safe `Store` with `Set(key, val string)`, `Get(key string) (string, bool)`, `Delete(key string) bool`, and `Keys() []string` (sorted).
2. Add `SetWithTTL(key, val string, ttl time.Duration)` where expired keys return `("", false)` on `Get` and are omitted from `Keys()`.
3. Write comprehensive unit tests in `store_test.go` and run `go test -v ./...` to verify everything passes.
4. Reply with a brief summary of what you built and the test result."""

TASK_PHASE2 = """Continue working in this Go module:
1. Add `Snapshot() map[string]string` (non-expired keys only) and `Restore(data map[string]string)` (replaces all keys) to `Store` in `store.go`.
2. Add unit tests for `Snapshot` and `Restore` in `store_test.go`, including a test that expired TTL keys are NOT included in `Snapshot`.
3. Run `go test -v ./...` and confirm all tests pass."""

CHECKPOINT_PROMPT = """Write a concise Watcher-style checkpoint note (under 1500 chars) summarizing:
- Goal & Requirements (including any constraints)
- Files created/modified and key symbols
- Verification command & result
- Exact next step
Output ONLY the markdown note."""


def run_agy(prompt: str, cwd: Path, resume_id: str | None = None, model: str | None = None) -> dict:
    cmd = ["agy", "-p", prompt, "--output-format", "json", "--dangerously-skip-permissions", "--disable-slash-commands"]
    if resume_id:
        cmd.extend(["--resume", resume_id])
    if model:
        cmd.extend(["--model", model])
    proc = subprocess.run(cmd, cwd=str(cwd), capture_output=True, text=True, timeout=300)
    if proc.returncode != 0:
        raise RuntimeError(f"agy failed ({proc.returncode}): {proc.stderr[:500]}")
    return json.loads(proc.stdout)


def run_go_test(cwd: Path) -> bool:
    proc = subprocess.run(["go", "test", "./..."], cwd=str(cwd), capture_output=True, text=True, timeout=60)
    return proc.returncode == 0


def setup_workspace(base: Path, large: bool = False) -> Path:
    ws = base / "kvstore"
    ws.mkdir(parents=True, exist_ok=True)
    (ws / "go.mod").write_text("module kvstore\n\ngo 1.22\n", encoding="utf-8")
    if large:
        # Add realistic ~75K-token reference spec/docs so Phase 1 reaches ~90K-100K context
        spec_lines = ["# KVStore Architecture & Compliance Reference\n"]
        for i in range(1, 601):
            spec_lines.append(
                f"## Requirement R-{i:03d}: Concurrency & Durability Invariant {i}\n"
                f"All key-value mutations for shard {i % 16} must preserve linearizability under concurrent "
                f"readers and writers, avoid lock-order inversions, and ensure TTL expiration is monotonic.\n"
            )
        (ws / "SPEC_REFERENCE.md").write_text("\n".join(spec_lines), encoding="utf-8")
    return ws


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--wait-seconds", type=int, default=3600, help="Seconds to wait for cache expiry before Phase 2")
    ap.add_argument("--model", type=str, default=None, help="Optional agy model ID")
    ap.add_argument("--large", action="store_true", help="Include ~75K-token SPEC_REFERENCE.md in Phase 1")
    args = ap.parse_args()

    OUT_JSONL.parent.mkdir(parents=True, exist_ok=True)

    with tempfile.TemporaryDirectory(prefix="target2_agy_") as tmp:
        tmp_path = Path(tmp)
        ws_p1 = setup_workspace(tmp_path / "p1", large=args.large)

        p1_prompt = TASK_PHASE1
        if args.large:
            p1_prompt = "First read `SPEC_REFERENCE.md` in full to understand the architecture constraints.\n\n" + TASK_PHASE1

        print("[Phase 1] Running initial session...")
        res_p1 = run_agy(p1_prompt, ws_p1, model=args.model)
        conv_id = res_p1["conversation_id"]
        p1_pass = run_go_test(ws_p1)
        print(f"  conv_id={conv_id} pass={p1_pass} usage={res_p1.get('usage')}")

        print("[Checkpoint] Generating checkpoint note from Phase 1...")
        res_chk = run_agy(CHECKPOINT_PROMPT, ws_p1, resume_id=conv_id, model=args.model)
        note = res_chk["response"]
        print(f"  note_len={len(note)} chars, chk_usage={res_chk.get('usage')}")

        # Snapshot workspace for N and N0
        ws_n = tmp_path / "arm_N" / "kvstore"
        ws_n0 = tmp_path / "arm_N0" / "kvstore"
        shutil.copytree(ws_p1, ws_n)
        shutil.copytree(ws_p1, ws_n0)

        if args.wait_seconds > 0:
            print(f"[Break] Waiting {args.wait_seconds}s for cache expiry...")
            time.sleep(args.wait_seconds)

        results = []

        # Arm R: Resume after break
        print("[Arm R] Resuming Phase 1 conversation...")
        res_r = run_agy(TASK_PHASE2, ws_p1, resume_id=conv_id, model=args.model)
        pass_r = run_go_test(ws_p1)
        print(f"  Arm R pass={pass_r} usage={res_r.get('usage')} dur={res_r.get('duration_seconds'):.1f}s")
        results.append({"arm": "R_resume", "pass": pass_r, "usage": res_r.get("usage"), "duration_s": res_r.get("duration_seconds")})

        # Arm N: Fresh session + checkpoint note
        print("[Arm N] Fresh session with checkpoint note...")
        prompt_n = f"## Prior Session Checkpoint\n{note}\n\n## Current Task\n{TASK_PHASE2}"
        res_n = run_agy(prompt_n, ws_n, model=args.model)
        pass_n = run_go_test(ws_n)
        print(f"  Arm N pass={pass_n} usage={res_n.get('usage')} dur={res_n.get('duration_seconds'):.1f}s")
        results.append({"arm": "N_new_with_note", "pass": pass_n, "usage": res_n.get("usage"), "duration_s": res_n.get("duration_seconds"), "chk_usage": res_chk.get("usage")})

        # Arm N0: Fresh session, no note
        print("[Arm N0] Fresh session without note...")
        res_n0 = run_agy(TASK_PHASE2, ws_n0, model=args.model)
        pass_n0 = run_go_test(ws_n0)
        print(f"  Arm N0 pass={pass_n0} usage={res_n0.get('usage')} dur={res_n0.get('duration_seconds'):.1f}s")
        results.append({"arm": "N0_new_no_note", "pass": pass_n0, "usage": res_n0.get("usage"), "duration_s": res_n0.get("duration_seconds")})

        record = {
            "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            "model": args.model or "default",
            "wait_seconds": args.wait_seconds,
            "phase1_pass": p1_pass,
            "phase1_usage": res_p1.get("usage"),
            "arms": results,
        }
        with OUT_JSONL.open("a", encoding="utf-8") as f:
            f.write(json.dumps(record) + "\n")
        print(f"[Done] Saved to {OUT_JSONL}")


if __name__ == "__main__":
    main()
