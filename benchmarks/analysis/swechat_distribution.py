"""Session-shape distribution from the public SWE-chat dataset (SALT-NLP/SWE-chat).

Computes count-weighted vs token- and cost-weighted percentiles of session shape
(prompts, API calls, duration, tokens) and multi-session task chains.
Published data only — never local transcripts.

Usage: python benchmarks/analysis/swechat_distribution.py [--data benchmarks/datasets/swe-chat] [--json out.json]
"""
import argparse
import json

import numpy as np
import pandas as pd

# Relative Anthropic price ratios (per input-token unit): base input 1, cache write 1.25,
# cache read 0.1, output 5. Only ratios matter for weighting.
W_IN, W_CW, W_CR, W_OUT = 1.0, 1.25, 0.1, 5.0
PCTS = [50, 75, 90, 99]


def wpct(values, weights, q):
    v, w = np.asarray(values, float), np.asarray(weights, float)
    m = ~np.isnan(v) & (w > 0)
    v, w = v[m], w[m]
    o = np.argsort(v)
    v, cw = v[o], np.cumsum(w[o])
    return float(v[np.searchsorted(cw, q / 100 * cw[-1])])


def load(data):
    s = pd.read_parquet(f"{data}/sessions.parquet")
    s = s[(s.kind.fillna("") == "") & (s.prompt_count > 0)].copy()
    for p in ["input_tokens", "cache_creation_tokens", "cache_read_tokens", "output_tokens"]:
        s[p] = s[p] + s["subagent_" + p]
    s["total_input"] = s.input_tokens + s.cache_creation_tokens + s.cache_read_tokens
    s["cost_units"] = (W_IN * s.input_tokens + W_CW * s.cache_creation_tokens
                       + W_CR * s.cache_read_tokens + W_OUT * s.output_tokens)
    s["duration_min"] = s.duration_seconds / 60
    s["calls_per_prompt"] = s.api_call_count / s.prompt_count
    return s


def shape(s):
    metrics = ["prompt_count", "api_call_count", "calls_per_prompt", "duration_min", "total_input", "cost_units"]
    out = {"sessions": int(len(s))}
    for wname, w in [("by_session", np.ones(len(s))), ("by_tokens", s.total_input), ("by_cost", s.cost_units)]:
        out[wname] = {m: {f"p{q}": wpct(s[m], w, q) for q in PCTS} for m in metrics}
    # Concentration: share of cost from the longest sessions.
    srt = s.sort_values("prompt_count", ascending=False)
    cum = srt.cost_units.cumsum() / srt.cost_units.sum()
    out["cost_share_top"] = {f"top{p}pct_sessions": float(cum.iloc[max(int(len(s) * p / 100) - 1, 0)]) for p in [5, 10, 25]}
    out["cost_share_by_prompts"] = {
        b: float(s.loc[s.prompt_count.between(lo, hi), "cost_units"].sum() / s.cost_units.sum())
        for b, (lo, hi) in {"1-3": (1, 3), "4-7": (4, 7), "8-15": (8, 15), "16-40": (16, 40), "41+": (41, 10**9)}.items()
    }
    out["session_share_by_prompts"] = {
        b: float(s.prompt_count.between(lo, hi).mean())
        for b, (lo, hi) in {"1-3": (1, 3), "4-7": (4, 7), "8-15": (8, 15), "16-40": (16, 40), "41+": (41, 10**9)}.items()
    }
    return out


def chains(s, gap_hours):
    """Consecutive sessions by the same user on the same repo+branch, started within gap_hours."""
    d = s[s.user_id.fillna("") != ""].sort_values("created_at").copy()
    d["prev"] = d.groupby(["user_id", "repo_id", "branch"]).created_at.shift()
    d["new"] = d.prev.isna() | ((d.created_at - d.prev) > pd.Timedelta(hours=gap_hours))
    d["chain"] = d.new.cumsum()
    c = d.groupby("chain").agg(n=("session_id", "size"), cost=("cost_units", "sum"), prompts=("prompt_count", "sum"))
    return {
        "gap_hours": gap_hours,
        "chains": int(len(c)),
        "sessions_per_chain_p50_by_chain": wpct(c.n, np.ones(len(c)), 50),
        "sessions_per_chain_p50_by_cost": wpct(c.n, c.cost, 50),
        "sessions_per_chain_p90_by_cost": wpct(c.n, c.cost, 90),
        "share_chains_multi_session": float((c.n > 1).mean()),
        "share_cost_in_multi_session_chains": float(c.cost[c.n > 1].sum() / c.cost.sum()),
        "prompts_per_chain_p50_by_cost": wpct(c.prompts, c.cost, 50),
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", default="benchmarks/datasets/swe-chat")
    ap.add_argument("--json")
    a = ap.parse_args()
    s = load(a.data)
    res = {"all": shape(s), "claude_code": shape(s[s.agent == "Claude Code"]),
           "chains": [chains(s, g) for g in (4, 12, 24)],
           "manual_clear_compact": _slash(a.data)}
    print(json.dumps(res, indent=1))
    if a.json:
        with open(a.json, "w") as f:
            json.dump(res, f, indent=1)


def _slash(data):
    e = pd.read_parquet(f"{data}/context_events.parquet")
    e = e[e.event_type == "slash_command"]
    return {n: {"events": int((e.name == n).sum()), "sessions": int(e[e.name == n].session_id.nunique())}
            for n in ["clear", "compact", "context"]}


if __name__ == "__main__":
    main()
