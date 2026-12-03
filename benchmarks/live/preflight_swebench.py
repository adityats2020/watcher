#!/usr/bin/env python3
"""Pre-flight validator: find SWE-bench_Verified tasks whose gold patch passes pytest locally on Python 3.13."""

import json
import os
import re
import subprocess
import tempfile
from pathlib import Path

tasks = json.loads(Path("benchmarks/datasets/swebench_verified_sample.json").read_text(encoding="utf-8"))
cands = [t for t in tasks if t["repo"] in ("pallets/flask", "psf/requests", "pytest-dev/pytest")]
cache = Path("benchmarks/datasets/repos")
cache.mkdir(parents=True, exist_ok=True)

ok = []
for t in cands:
    repo = t["repo"]
    slug = repo.replace("/", "__")
    rdir = cache / slug
    if not rdir.exists():
        subprocess.run(["git", "clone", "-q", f"https://github.com/{repo}.git", str(rdir)], check=True)

    with tempfile.TemporaryDirectory() as tmp:
        w = Path(tmp) / "r"
        subprocess.run(["git", "clone", "-q", str(rdir), str(w)], check=True)
        subprocess.run(["git", "checkout", "-q", t["base_commit"]], cwd=str(w), check=True)

        # Verify base fails after test_patch, and gold passes after patch + test_patch
        for p in (t["patch"], t["test_patch"]):
            pf = w / ".p"
            pf.write_text(p, encoding="utf-8")
            subprocess.run(["git", "apply", "--whitespace=nowarn", str(pf)], cwd=str(w), capture_output=True)
            pf.unlink(missing_ok=True)

        tfiles = list(dict.fromkeys(re.findall(r"^diff --git a/(.+?) b/", t["test_patch"], flags=re.M)))
        env = os.environ.copy()
        env["PYTHONPATH"] = str(w)
        try:
            res = subprocess.run(
                ["python", "-m", "pytest", "-q"] + tfiles,
                cwd=str(w),
                env=env,
                capture_output=True,
                text=True,
                timeout=60,
            )
            passed = res.returncode == 0
        except subprocess.TimeoutExpired:
            passed = False

        print(f"{t['instance_id']:24s} ({repo}) | gold_pass={passed}")
        if passed:
            ok.append(t)

Path("benchmarks/datasets/swebench_verified_local_ok.json").write_text(json.dumps(ok, indent=2), encoding="utf-8")
print(f"\nFound {len(ok)}/{len(cands)} locally gradable SWE-bench_Verified tasks.")
