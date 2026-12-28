---
name: aep-modality-eval
description: Run the AEP modality evaluation suite (REST vs aepcli vs aep-mcp-server) using the user's current agent harness (agy, claude, codex, or pi) and report a token usage and accuracy comparison table.
---

# AEP Modality Eval Skill

Use this skill when the user asks to benchmark, evaluate, or compare token usage and accuracy across **REST**, **`aepcli`**, and **`aep-mcp-server`** for an LLM / coding agent.

## Prerequisites Check

Before running the live evals, verify the monorepo binaries are built and the target harness CLI is installed:

1. Build `aepcli`, `aep-lib-ts`, and `aep-mcp-server`:
   ```bash
   bazel build //aepcli/cmd/aepcli:aepcli
   (cd aep-lib-ts && npm install && npm run build)
   (cd aep-mcp-server && npm install && npm run build)
   ```
2. Detect which harness CLI is available on `PATH` (unless the user specified one):
   ```bash
   which agy claude codex pi
   ```
   Pick the harness the user is currently using (`agy` for Antigravity, `claude` for Claude Code, `codex` for Codex, `pi` for Pi).

## Running the Eval Suite

Run from the monorepo root via `just eval` (or directly via `bazel run //evals/cmd/aep-eval -- ...`):

```bash
just eval \
  --harness <agy|claude|codex|pi> \
  --scenario <book-crud|bookstore-nested|bookstore-triage> \
  --trials <1|3> \
  --out-md evals/results/latest.md \
  --out-json evals/results/latest.json
```

Optional flags:
- `--model <model>`: Pin a specific model supported by the chosen harness.
- `--modalities rest,aepcli,aep-mcp`: Run a subset of modalities (defaults to all three).
- `--timeout 3m`: Per-trial timeout.

## Reporting Results to the User

After `aep-eval` finishes:
1. Present the generated Markdown comparison table directly to the user, clearly stating the **Model**, **Harness**, **Scenario**, and **Trials**.
2. Call out key observations from the JSON report (`evals/results/latest.json`), especially:
   - Any modality that failed a check (`grade.checks` where `passed == false`) and why.
   - Token breakdown differences (uncached input vs cached vs output tokens).
   - HTTP error/retry counts (`http_error_calls`) across REST vs `aepcli` vs `aep-mcp`.
3. If a harness returns `0` tokens (e.g., due to a CLI output schema change), inspect `raw_stderr` or run a single modality with the harness CLI directly to check its JSON event format and update the corresponding parser in `evals/internal/harness/`.
