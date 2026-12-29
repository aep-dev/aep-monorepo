# AEP Modality Eval Report — Google Gemini API (`gemini-4-hydrogen`)

Benchmark results comparing **token usage**, **accuracy**, **HTTP calls**, and **latency** across AEP's three agent interaction modalities using the direct Google Gemini Interactions API harness (`--harness gemini`):

- **`rest`** — Direct HTTP requests (`curl`) using `/openapi.json` via a single `run_shell` tool
- **`aepcli`** — Dynamically generated CLI (`//aepcli/cmd/aepcli:aepcli`) pointed at `/openapi.json` via `run_shell`
- **`aep-mcp`** — MCP stdio server (`aep-mcp-server/src/bin.js`) pointed at `/openapi.json`, bridged directly into Gemini function declarations (no shell tool)

> See [REPORT.md](REPORT.md) for the original Antigravity (`agy`) harness baseline report.

---

## Run Metadata

| Field | Value |
| :--- | :--- |
| **Date** | `2026-12-29` |
| **Model** | `gemini-4-hydrogen` |
| **Harness** | `gemini` (Direct Google Gemini Interactions API) |
| **Harness Version** | `interactions-v1` |
| **Trials per Modality** | `1` |
| **Fixed Harness Baseline** | `149` input tokens (system instruction + `run_shell` tool declaration) |
| **System Under Test** | Ephemeral in-memory `aepbase` (`//aepbase`) |

---

## Scenario Results

### 1. `book-crud` (Flat Resource Lifecycle)

Create 2 books (`dune`, `foundation`), list, partial-update `dune`, delete `foundation`, list again.
Artifacts: [book-crud-gemini.md](results/book-crud-gemini.md) | [book-crud-gemini.json](results/book-crud-gemini.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 28,358 (13,128 / 13,903 / 1,327) | 4 | 6 (0) | 18.9s |
| `aepcli` | 1/1 | 100.0% | 10,534 (9,576 / 0 / 958) | 6 | 6 (0) | 20.8s |
| `aep-mcp` | 1/1 | 100.0% | 16,298 (15,259 / 513 / 526) | 6 | 6 (0) | 17.9s |

### 2. `bookstore-nested` (Parent → Child Hierarchy)

Create `publisher` (`ace`), create 2 child `book`s under `ace`, list, update `dune`, delete `foundation`, list again.
Artifacts: [bookstore-nested-gemini.md](results/bookstore-nested-gemini.md) | [bookstore-nested-gemini.json](results/bookstore-nested-gemini.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 12,560 (9,592 / 1,489 / 1,479) | 3 | 7 (0) | 22.5s |
| `aepcli` | 1/1 | 100.0% | 23,197 (19,946 / 2,060 / 1,191) | 10 | 7 (0) | 33.3s |
| `aep-mcp` | 1/1 | 100.0% | 24,351 (18,620 / 5,082 / 649) | 7 | 7 (0) | 34.0s |

### 3. `bookstore-triage` (Branching, Data-Dependent Lifecycle)

Pre-seeded catalog with server-generated publisher IDs (`UserSettableId: false`) and 6 books across 2 publishers. Agent must list all resources, delete `out_of_print` books with `< 200` pages (keeping `>= 200`), promote the longest `draft` book, conditionally create a new `Gollancz` publisher + child book under its server-generated ID, and verify final state.
Artifacts: [bookstore-triage-gemini.md](results/bookstore-triage-gemini.md) | [bookstore-triage-gemini.json](results/bookstore-triage-gemini.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 99,441 (32,278 / 63,825 / 3,338) | 10 | 12 (0) | 41.3s |
| `aepcli` | 1/1 | 100.0% | 36,468 (21,399 / 12,507 / 2,562) | 10 | 12 (0) | 41.8s |
| `aep-mcp` | 1/1 | 100.0% | 40,163 (23,199 / 15,293 / 1,671) | 12 | 12 (0) | 29.7s |

---

## Token Usage Breakdown & Analysis

Unlike full coding-agent CLIs (where `agy` paid **15,780 input tokens** on Turn 1 for its system prompt and 56 built-in tools), the direct Gemini Interactions API harness starts at just **149 input tokens** (system instruction + 1 `run_shell` tool declaration). Removing the fixed harness tax isolates the true token footprint of each AEP modality:

| Cost Component | `rest` | `aepcli` | `aep-mcp` |
| :--- | :---: | :---: | :---: |
| **Fixed `gemini` API baseline** | ~149 tok | ~149 tok | ~149 tok *(plus MCP tool declarations)* |
| **Tool calls (`crud` / `nested` / `triage`)** | 4 / 3 / 10 | 6 / 10 / 10 | 6 / 7 / 12 *(zero discovery calls)* |
| **Uncached Input (`crud` / `nested` / `triage`)** | 13.1k / 9.6k / 32.3k | 9.6k / 19.9k / 21.4k | 15.3k / 18.6k / 23.2k |
| **Cache Read (`crud` / `nested` / `triage`)** | 13.9k / 1.5k / 63.8k | 0 / 2.1k / 12.5k | 0.5k / 5.1k / 15.3k |
| **Output + Thought (`crud` / `nested` / `triage`)** | 1.3k / 1.5k / 3.3k | 1.0k / 1.2k / 2.6k | **0.5k / 0.6k / 1.7k** |
| **Total Tokens (`crud` / `nested` / `triage`)** | 28.4k / **12.6k** / 99.4k | **10.5k** / 23.2k / **36.5k** | 16.3k / 24.4k / 40.2k |

> Note: Output tokens for the Gemini Interactions API include `total_thought_tokens` alongside `total_output_tokens` so `(In + Cache + Out)` matches `total_tokens`.

### Key Takeaways

1. **100% accuracy across all 9 trials (0 HTTP errors)**: `gemini-4-hydrogen` achieved 100.0% on every modality and scenario with zero failed HTTP calls.
2. **Without a 15.8k-token harness prefix, `aepcli` and `aep-mcp` decisively beat `rest` on complex branching tasks**:
   - On `bookstore-triage`, **`aepcli` (36.5k tokens)** and **`aep-mcp` (40.2k tokens)** used **63% and 60% fewer total tokens** than `rest` (**99.4k tokens**), because fetching `/openapi.json` into context inflates every subsequent branching turn.
   - On `book-crud`, **`aepcli` (10.5k)** and **`aep-mcp` (16.3k)** also beat `rest` (**28.4k**) by 63% and 43%.
3. **Why `rest` won on `bookstore-nested` (12.6k)**: On that single run, the model sliced `/openapi.json` inside its shell command before printing, keeping context small and batching mutations into 3 shell calls. This highlights that raw REST efficiency is highly sensitive to whether the model filters the OpenAPI spec before reading it.
4. **`aep-mcp` consistently produces the smallest output tokens and fastest branching latency**:
   - Across all three scenarios, `aep-mcp` cut output+thought tokens by **50–60%** vs. `rest` (526 vs 1,327; 649 vs 1,479; 1,671 vs 3,338) and required **zero discovery tool calls** (exact 1:1 tool calls to HTTP calls: 6/6, 7/7, 12/12).
   - On `bookstore-triage`, `aep-mcp` finished in **29.7s** vs. **41.3s** (`rest`) and **41.8s** (`aepcli`) thanks to parallel function calls and zero `--help` or OpenAPI parsing round-trips.
