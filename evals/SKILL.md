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
  --scenario <book-crud|bookstore-nested|bookstore-triage|aep-assertions|enterprise-catalog> \
  --trials <1|3> \
  --out-md evals/results/latest.md \
  --out-json evals/results/latest.json
```

Optional flags:
- `--model <model>`: Pin a specific model supported by the chosen harness.
- `--modalities rest,aepcli,aep-mcp`: Run a subset of modalities (defaults to all three).
- `--measure-baseline=true` (default): Runs a bare no-tool probe (`"Reply with just the word OK."`) to measure the fixed harness system-prompt token baseline and automatically emits a **Token Usage Analysis** table in the generated Markdown report. Pass `--measure-baseline=false` to skip.
- `--timeout 3m`: Per-trial timeout.

## Updating `evals/REPORT.md` and Reporting Results

After `aep-eval` finishes:
1. Each generated `--out-md` file already contains:
   - Run metadata (**Date**, **Model**, **Harness**, **Harness Version**, **Scenario**, **Trials**)
   - The modality comparison table (Pass Rate, Accuracy, Total/In/Cache/Out Tokens, Tool Calls, HTTP Calls/Errors, Latency)
   - The **Token Usage Analysis** section (fixed harness baseline, delta vs. baseline per modality, cache tokens, tool-call round-trips, and summary observations).
2. If updating the consolidated [REPORT.md](REPORT.md) across multiple scenarios, include:
   - Run metadata table (**Date**, **Model**, **Harness**, **Harness Version**, **Trials**)
   - Per-scenario comparison tables linking to each raw JSON/Markdown artifact in `evals/results/`
   - The **Token Usage Breakdown & Analysis** table (fixed harness baseline, modality schema surface sizes, delta vs. baseline, tool calls, cache reads, output tokens) and key takeaways.
3. Present the summary table and key observations directly to the user, calling out any failed checks (`grade.checks` where `passed == false`), HTTP error counts, and what drove input/cache/output token differences.
4. If a harness returns `0` tokens (e.g., due to a CLI output schema change), inspect `raw_stderr` or run a single modality with the harness CLI directly to check its JSON event format and update the corresponding parser in `evals/internal/harness/`.
