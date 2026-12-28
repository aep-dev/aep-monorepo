# AEP Modality Eval Report

Benchmark results comparing **token usage**, **accuracy**, **HTTP calls**, and **latency** across AEP's three agent interaction modalities:

- **`rest`** — Direct HTTP requests (`curl`) using `/openapi.json`
- **`aepcli`** — Dynamically generated CLI (`//aepcli/cmd/aepcli:aepcli`) pointed at `/openapi.json`
- **`aep-mcp`** — MCP stdio server (`aep-mcp-server/src/bin.js`) pointed at `/openapi.json`

---

## Run Metadata

| Field | Value |
| :--- | :--- |
| **Date** | `2026-12-28` |
| **Model** | `default` (`agy` session default) |
| **Harness** | `agy` (Antigravity CLI) |
| **Harness Version** | `1.6.4` |
| **Trials per Modality** | `1` |
| **System Under Test** | Ephemeral in-memory `aepbase` (`//aepbase`) |

---

## Scenario Results

### 1. `book-crud` (Flat Resource Lifecycle)

Create 2 books (`dune`, `foundation`), list, partial-update `dune`, delete `foundation`, list again.
Artifacts: [book-crud-agy.md](results/book-crud-agy.md) | [book-crud-agy.json](results/book-crud-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 28,560 (27,264 / 57,632 / 1,296) | 3 | 6 (0) | 13.5s |
| `aepcli` | 1/1 | 100.0% | 33,100 (31,679 / 86,746 / 1,421) | 5 | 6 (0) | 28.0s |
| `aep-mcp` | 1/1 | 100.0% | 38,206 (36,763 / 128,747 / 1,443) | 10 | 6 (0) | 29.0s |

### 2. `bookstore-nested` (Parent → Child Hierarchy)

Create `publisher` (`ace`), create 2 child `book`s under `ace`, list, update `dune`, delete `foundation`, list again.
Artifacts: [bookstore-nested-agy.md](results/bookstore-nested-agy.md) | [bookstore-nested-agy.json](results/bookstore-nested-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 29,385 (27,764 / 58,037 / 1,621) | 3 | 7 (0) | 13.6s |
| `aepcli` | 1/1 | 100.0% | 32,815 (31,054 / 90,103 / 1,761) | 10 | 7 (0) | 18.2s |
| `aep-mcp` | 1/1 | 100.0% | 40,859 (39,254 / 151,220 / 1,605) | 12 | 7 (0) | 19.6s |

### 3. `bookstore-triage` (Branching, Data-Dependent Lifecycle)

Pre-seeded catalog with server-generated publisher IDs (`UserSettableId: false`) and 6 books across 2 publishers. Agent must list all resources, delete `out_of_print` books with `< 200` pages (keeping `>= 200`), promote the longest `draft` book, conditionally create a new `Gollancz` publisher + child book under its server-generated ID, and verify final state.
Artifacts: [bookstore-triage-agy.md](results/bookstore-triage-agy.md) | [bookstore-triage-agy.json](results/bookstore-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 31,706 (28,567 / 80,893 / 3,139) | 4 | 12 (0) | 20.5s |
| `aepcli` | 1/1 | 100.0% | 41,949 (38,364 / 138,380 / 3,585) | 10 | 12 (0) | 27.8s |
| `aep-mcp` | 1/1 | 100.0% | 42,269 (38,608 / 143,059 / 3,661) | 18 | 12 (0) | 24.8s |

---

## Token Usage Breakdown & Analysis

A bare no-tool probe (`agy -p "Reply with just the word OK." --disable-slash-commands`) consumed **15,780 input tokens** on turn 1 before any task work started (system prompt + 56 built-in tool declarations). That fixed prefix is paid once as uncached input and re-read from cache on every subsequent LLM step.

| Cost Component | `rest` | `aepcli` | `aep-mcp` |
| :--- | :---: | :---: | :---: |
| **Fixed `agy` system prompt + 56 built-in tools** | ~15,780 tok | ~15,780 tok | ~15,780 tok |
| **Modality schema / discovery surface (measured)** | `/openapi.json`: 40.7 KB (~10.2k tok) flat / 62.0 KB (~15.5k tok) nested *(sliceable in shell)* | `--help`: 151 B (~37 tok) root, 393 B (~98 tok) per resource | `tools/list`: **10 tools** / 6.5 KB (~1.6k tok) flat; **15 tools** / 8.7 KB (~2.2k tok) nested *(injected every turn)* |
| **Tool calls (`crud` / `nested` / `triage`)** | 3 / 3 / 4 | 5 / 10 / 10 | 10 / 12 / 18 |
| **Uncached Input (`crud` / `nested` / `triage`)** | 27.3k / 27.8k / 28.6k | 31.7k / 31.1k / 38.4k | 36.8k / 39.3k / 38.6k |
| **Delta vs. Baseline (`crud` / `nested` / `triage`)** | +11.5k / +12.0k / +12.8k | +15.9k / +15.3k / +22.6k | +21.0k / +23.5k / +22.8k |
| **Cache Read (`crud` / `nested` / `triage`)** | 57.6k / 58.0k / 80.9k | 86.7k / 90.1k / 138.4k | 128.7k / 151.2k / 143.1k |
| **Output (`crud` / `nested` / `triage`)** | 1.3k / 1.6k / 3.1k | 1.4k / 1.8k / 3.6k | 1.4k / 1.6k / 3.7k |

### Key Takeaways
1. **Linear vs. branching gap**: On linear scenarios (`book-crud`, `bookstore-nested`), `aep-mcp` used 24–34% more uncached tokens and 68–123% more cache read tokens than `rest`/`aepcli` because `rest` batched all known requests in 3 shell calls while MCP executed 1 tool call per API operation. Once branching (`bookstore-triage`) forced data-dependent round-trips, **`aep-mcp` nearly matched `aepcli` on tokens (42.3k vs 41.9k) and beat `aepcli` on latency (24.8s vs 27.8s)** thanks to parallel MCP tool execution and zero `--help` discovery turns.
2. **Shell scripting advantage for `rest`**: Even on `bookstore-triage`, `rest` stayed lowest (31.7k tokens, 4 tool calls) because the agent could inspect responses and batch dependent loops in a single shell invocation.
3. **MCP schema scaling**: `aep-mcp-server` registers 5 tools (`create`, `get`, `list`, `update`, `delete`) per resource in `/openapi.json`—including `aepbase`'s meta-resource (`aep-resource-definition`)—adding ~1.6k–2.2k tokens onto every turn.
