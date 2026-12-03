# Tier 2 Track 3: Antigravity App Apples-to-Apples Protocol

Because **Antigravity App** is a desktop GUI application, it cannot be driven inside headless Docker containers. Use this 3-step protocol to capture exact, apples-to-apples token and cost receipts for the same canary tasks run in `agy` CLI and `watcher + agy`:

1. **Run the Task in Antigravity App**:
   - Open a **New Conversation** in Antigravity App on the target repository.
   - Paste the exact same task prompt used in `harbor_agy_agent.py` (using Antigravity App's native Artifacts & Rules workflow, without Watcher).
   - Verify tests pass (Pass/Fail quality gate).

2. **Extract Exact Token Telemetry**:
   Locate the conversation's `transcript.jsonl` under `~/.gemini/antigravity/brain/<conversation-id>/.system_generated/logs/transcript.jsonl` and run:
   ```bash
   watcher stats --transcript ~/.gemini/antigravity/brain/<conversation-id>/.system_generated/logs/transcript.jsonl --agent agy-app --json > benchmarks/results/app_canary_<task>.json
   ```

3. **Compare**:
   Re-run `python benchmarks/generate_report.py` to merge `app_canary_*.json` into `docs/BENCHMARK_REPORT.md`.
