# AEP Modality Eval Suite (`evals/`)

Benchmark suite measuring **token usage**, **accuracy**, and **efficiency** of AI coding agents interacting with an AEP-compliant API server across three modalities:

1. **`rest`** — Calling the HTTP REST API directly (e.g., via `curl`) using the server's `/openapi.json`.
2. **`aepcli`** — Using the dynamically generated [aepcli](../aepcli) CLI pointed at `/openapi.json`.
3. **`aep-mcp`** — Using the [aep-mcp-server](../aep-mcp-server) MCP stdio server pointed at `/openapi.json`.

> **Latest Results**: See [REPORT.md](REPORT.md) for the latest benchmark comparison tables, run metadata (date, model, harness, version), and token usage breakdown.

## How It Works

For every `(modality, trial)` pair, `aep-eval`:
1. Boots a fresh, ephemeral in-memory [aepbase](../aepbase) server on a random localhost port, seeded with the scenario's resource definitions.
2. Wraps `aepbase` with a **recording HTTP middleware** that logs every request/response made by the agent (excluding setup and grader inspection).
3. Creates a fresh empty temporary working directory so the agent cannot read `aep-monorepo` source code or `AGENTS.md`.
4. Invokes the user's locally authenticated agent harness (`agy`, `claude`, `codex`, or `pi`) so evaluations run on the user's own quota—no separate API keys required.
5. Parses the harness's structured JSON/NDJSON stream for the resolved **model name**, **token usage** (input, cache read/write, output, total), **turns**, **tool calls**, and **latency**.
6. Grades accuracy deterministically (0–100% + strict pass/fail):
   - **50% Final Server State**: Direct inspection of `aepbase` (updated fields intact, deleted resource returns 404, no stray resources).
   - **30% Lifecycle HTTP Trace**: Confirms `Create`, `List`, `Update`, `Delete`, and final `List` were actually executed against the server.
   - **20% Final Output**: Verifies the agent's final JSON summary matches ground truth.

## Quick Start

From the monorepo root:

```bash
# Run with Antigravity (agy) on the default book-crud scenario
just eval --harness agy --trials 1

# Run with Claude Code on a specific model and save results
just eval --harness claude --model sonnet --scenario book-crud --trials 3 \
  --out-md evals/results/claude-sonnet.md \
  --out-json evals/results/claude-sonnet.json

# Run nested resource hierarchy scenario (publisher -> book)
just eval --harness agy --scenario bookstore-nested --trials 1
```

### Supported Harnesses

| Harness | CLI Flag | Underlying Command |
| :--- | :--- | :--- |
| Antigravity | `--harness agy` | `agy -p --output-format stream-json --dangerously-skip-permissions --disable-slash-commands` |
| Claude Code | `--harness claude` | `claude -p --output-format stream-json --verbose --dangerously-skip-permissions --strict-mcp-config` |
| OpenAI Codex | `--harness codex` | `codex exec --json --full-auto --skip-git-repo-check` |
| Pi | `--harness pi` | `pi -p --mode json --no-session` |

### Built-In Scenarios

Run `bazel run //evals/cmd/aep-eval -- --list-scenarios` to list all scenarios:

- `book-crud`: Flat `book` resource lifecycle (create 2, list, update 1, delete 1, list).
- `bookstore-nested`: Nested `publisher` → `book` lifecycle (create publisher, create 2 books, list, update 1, delete 1, list).
- `bookstore-triage`: Branching data-dependent lifecycle with server-generated publisher IDs and conditional CRUD over pre-seeded books.
- `aep-assertions`: Precision stress test covering AEP-160 CEL filtering, AEP-158 multi-page pagination, AEP-134 merge-patch null-clearing, AEP-156 singleton resources, AEP-136/AEP-151 async custom-method LRO polling, and AEP-135 `?force=true` cascade deletes.
- `enterprise-catalog`: 25-resource multi-domain scale benchmark (~592 KB OpenAPI) testing API discovery and token efficiency across a task touching 4 of 25 resources.

## Offline Unit Tests

All unit tests (recording server, deterministic grader, harness stream parsers, reporter, and mock end-to-end runner) run offline with zero model quota:

```bash
bazel test //evals/...
```

## Agent Skill

See [SKILL.md](SKILL.md) for step-by-step instructions that allow an AI coding agent to run this eval suite and produce a comparison table on your behalf.
