"""Package the Target 2 run logs for reproduction (trimmed, no account files).

Reads the job names from benchmarks/results/tier2_target2_claude.jsonl (plus any --extra jobs), copies only
the files audit_target2.py and a reader need, and writes one .tar.gz per job plus SHA256SUMS:

  job/{config,result}.json, trial/{config,result}.json, trial.log
  steps/round-k/verifier/{reward.txt,test-stdout.txt}
  steps/round-k/agent/{claude-code*.txt, break.txt, session-resume.txt, reaped.txt, snapshot.time,
                       usage-limit.txt, watcher-topic.md, watcher-setup.txt}
  steps/round-k/agent/sessions/projects/<p>/<session>.jsonl  -- only the lines that are new in round k

Harbor copies the whole session file into every round's folder; keeping only each round's new lines
preserves "first round that holds a call" (how audit_target2.py assigns calls to rounds) at a fraction of
the size. Left out: per-round /app snapshots (snapshot.tgz), Claude Code's own config/account files
(.claude.json*, remote-settings, policy-limits, plugin caches) and trajectory.json (same calls as the
session files). --verify reruns the audit on the packaged copy and on the original and compares the output.

  python benchmarks/analysis/package_runs.py --out <dir> [--runs DIR] [--extra JOB ...] [--verify]
"""
import argparse
import hashlib
import json
import re
import shutil
import subprocess
import sys
import tarfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
RESULTS = HERE.parent / "results" / "tier2_target2_claude.jsonl"
RUNS = HERE.parent / "datasets" / "evocode-runs"
AGENT_FILES = ["break.txt", "restore.txt", "fork.txt", "session-resume.txt", "reaped.txt", "snapshot.time", "usage-limit.txt",
               "watcher-topic.md", "watcher-setup.txt"]
SECRET = re.compile(r"sk-ant-[A-Za-z0-9_-]{8,}|CLAUDE_CODE_OAUTH_TOKEN=\S+")


def rnum(p: Path) -> int:
    return int(p.name.split("-")[1])


def copy(src: Path, dst: Path):
    if src.exists():
        dst.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(src, dst)


def package(job: Path, out: Path) -> Path:
    dst = out / job.name
    if dst.exists():
        shutil.rmtree(dst)
    for f in ("config.json", "result.json"):
        copy(job / f, dst / f)
    trial = next(job.glob("theme*"))
    tdst = dst / trial.name
    for f in ("config.json", "result.json", "trial.log"):
        copy(trial / f, tdst / f)
    seen: dict[str, set[str]] = {}
    for st in sorted(trial.glob("steps/round-*"), key=rnum):
        sd = tdst / "steps" / st.name
        for f in ("reward.txt", "test-stdout.txt"):
            copy(st / "verifier" / f, sd / "verifier" / f)
        for f in list(st.glob("agent/claude-code*.txt")) + [st / "agent" / n for n in AGENT_FILES]:
            copy(f, sd / "agent" / f.name)
        for f in sorted(st.glob("agent/sessions/projects/*/*.jsonl")):
            lines = f.read_text(encoding="utf-8", errors="replace").splitlines()
            old = seen.setdefault(f.name, set())
            new = [ln for ln in lines if ln not in old]
            old.update(new)
            if new:
                p = sd / "agent" / "sessions" / "projects" / f.parent.name / f.name
                p.parent.mkdir(parents=True, exist_ok=True)
                p.write_text("\n".join(new) + "\n", encoding="utf-8")
    for f in dst.rglob("*"):
        if f.is_file() and SECRET.search(f.read_text(encoding="utf-8", errors="replace")):
            sys.exit(f"secret-like string in {f}; not packaging")
    return dst


def audit(jobs: list[str], warm: bool) -> str:
    cmd = [sys.executable, str(HERE / "audit_target2.py"), *jobs] + (["--warm"] if warm else [])
    return subprocess.run(cmd, capture_output=True, text=True, check=False).stdout


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", required=True)
    ap.add_argument("--extra", nargs="*", default=[], help="more job names (e.g. qualifier runs)")
    ap.add_argument("--verify", action="store_true")
    ap.add_argument("--runs", default=str(RUNS), help="Harbor jobs dir (default benchmarks/datasets/evocode-runs)")
    a = ap.parse_args()
    runs = Path(a.runs)
    out = Path(a.out).resolve()
    out.mkdir(parents=True, exist_ok=True)
    cells = [json.loads(ln) for ln in RESULTS.read_text(encoding="utf-8").splitlines() if ln.strip()]
    jobs = {c["arms"][arm]["job"] for c in cells for arm in c["arms"]} | set(a.extra)
    staged = out / "staged"
    if sys.platform == "win32":  # session paths inside job folders pass the 260-char MAX_PATH
        staged = Path("\\\\?\\" + str(staged))
    for j in sorted(jobs):
        package(runs / j, staged)
    if a.verify:
        bad = 0
        for c in cells:
            names = [c["arms"][arm]["job"] for arm in ("R", "N", "N0") if arm in c["arms"]]
            warm = bool(c.get("warm_control"))
            orig = audit([str(runs / n) for n in names], warm)
            pack = audit([str(staged / n) for n in names], warm)
            same = orig.replace(str(runs), "") == pack.replace(str(staged), "")
            bad += not same
            print(f"{'SAME' if same else 'DIFF'}  {c['cell']}")
        if bad:
            sys.exit(f"{bad} cell(s) differ after trimming")
    sums = []
    for j in sorted(jobs):
        tgz = out / f"{j}.tar.gz"
        with tarfile.open(tgz, "w:gz") as t:
            t.add(staged / j, arcname=j)
        sums.append(f"{hashlib.sha256(tgz.read_bytes()).hexdigest()}  {tgz.name}")
    (out / "SHA256SUMS").write_text("\n".join(sums) + "\n")
    shutil.rmtree(staged)
    total = sum(f.stat().st_size for f in out.glob("*.tar.gz"))
    print(f"{len(jobs)} jobs, {total / 1e6:.1f} MB in {out}")


if __name__ == "__main__":
    main()
