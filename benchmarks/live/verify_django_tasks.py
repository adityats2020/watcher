#!/usr/bin/env python3
"""Verify that official SWE-bench Verified Django hard tasks FAIL at base and PASS with gold patch locally."""
import json
import os
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
REPO = ROOT / "benchmarks" / "datasets" / "repos" / "django"
PY = ROOT / "benchmarks" / "datasets" / "django_venv" / "Scripts" / "python.exe"
DATA = ROOT / "benchmarks" / "datasets" / "swebench_verified_full.json"

TARGETS = [
    "django__django-16631",
    "django__django-16560",
    "django__django-16263",
    "django__django-15957",
    "django__django-15629",
]


def test_modules_from_patch(test_patch: str):
    mods = []
    for m in re.finditer(r"^diff --git a/tests/(.+?)\.py ", test_patch, re.M):
        mod = m.group(1).replace("/", ".")
        if mod.endswith(".__init__"):
            mod = mod[: -len(".__init__")]
        if mod not in mods:
            mods.append(mod)
    return mods


def run_django_tests(mods):
    cmd = [str(PY), "tests/runtests.py", "--parallel=1", "-v", "0", *mods]
    env = {**os.environ, "PYTHONPATH": str(REPO)}
    proc = subprocess.run(cmd, cwd=str(REPO), env=env, capture_output=True, text=True, timeout=180)
    return proc.returncode, (proc.stderr or proc.stdout).strip()[-240:]


def main():
    rows = {r["instance_id"]: r for r in json.loads(DATA.read_text(encoding="utf-8"))}
    verified = []
    for iid in TARGETS:
        r = rows[iid]
        mods = test_modules_from_patch(r["test_patch"])
        subprocess.run(["git", "checkout", "-f", r["base_commit"]], cwd=str(REPO), check=True, capture_output=True)
        subprocess.run(["git", "clean", "-fd"], cwd=str(REPO), check=True, capture_output=True)

        # 1. Base + test_patch -> expect FAIL
        subprocess.run(["git", "apply", "-"], cwd=str(REPO), input=r["test_patch"], text=True, check=True, capture_output=True)
        rc_base, tail_base = run_django_tests(mods)

        # 2. Base + gold patch + test_patch -> expect PASS
        subprocess.run(["git", "apply", "-"], cwd=str(REPO), input=r["patch"], text=True, check=True, capture_output=True)
        rc_gold, tail_gold = run_django_tests(mods)

        ok = (rc_base != 0) and (rc_gold == 0)
        print(f"{iid} | mods={mods} | base_rc={rc_base} | gold_rc={rc_gold} | VERIFIED={ok}", flush=True)
        if not ok:
            print(f"  base_tail: {tail_base[:160]}")
            print(f"  gold_tail: {tail_gold[:160]}")
        else:
            verified.append(iid)

    subprocess.run(["git", "checkout", "-f", "HEAD"], cwd=str(REPO), capture_output=True)
    subprocess.run(["git", "clean", "-fd"], cwd=str(REPO), capture_output=True)
    print(f"\nVerified {len(verified)}/{len(TARGETS)} tasks: {verified}")


if __name__ == "__main__":
    main()
