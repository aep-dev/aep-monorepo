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

### 4. `aep-assertions` (AEP Behavioral Precision Stress Test)

Run on `2026-12-31` (`agy` `1.6.7`, fixed harness baseline `17,890` input tokens, `/openapi.json` = `85.4 KB`). Tests AEP-160 CEL filtering, AEP-158 multi-page pagination, AEP-134 merge-patch `null` clearing, AEP-156 singleton resources, AEP-136/AEP-151 async custom-method LRO polling, and AEP-135 `?force=true` cascade delete (including a 10% `trace:zero_http_errors` check).
Artifacts: [aep-assertions-agy.md](results/aep-assertions-agy.md) | [aep-assertions-agy.json](results/aep-assertions-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 0/1 | 90.0% | 78,301 (71,600 / 189,299 / 6,701) | +53,710 | 9 | 10 (1) | 68.6s |
| `aepcli` | 0/1 | 43.0% | 104,696 (84,088 / 809,263 / 20,608) | +66,198 | 20 | 12 (1) | 211.4s |
| `aep-mcp` | 0/1 | 57.0% | 80,187 (59,239 / 434,510 / 20,948) | +41,349 | 34 | 16 (3) | 188.2s |

**Diagnostic findings surfaced by `aep-assertions`:**
- **`rest` (90.0%)**: Passed every state and protocol check, losing 10% solely on `trace:zero_http_errors` (1 initial 4xx retry on filter syntax).
- **`aepcli` (43.0%)**: Passed filter, pagination, async `:archive` + `/operations` polling, and `?force=true` cascade delete, but exposed two real gaps: `aep-lib-go`'s `GetAPI` omits `aepbase` singleton resources (`/publishers/{id}/setting`), and CLI flags cannot express explicit JSON `null` to clear a nullable field.
- **`aep-mcp` (57.0%)**: Passed merge-patch `null` clearing, singleton update, filtering, pagination, and `?force=true` cascade delete, but failed on the async `:archive` LRO custom method (`3` HTTP errors).

### 5. `enterprise-catalog` (25-Resource Scale & Discovery Benchmark)

Run on `2026-12-31` (`agy` `1.6.7`, fixed harness baseline `17,995` input tokens, `/openapi.json` = `591.7 KB`). Seeds 25 resources across 5 business domains while the workflow touches 4 Fulfillment resources (`warehouse`, `inventory-item`, `order`, `shipment`).
Artifacts: [enterprise-catalog-agy.md](results/enterprise-catalog-agy.md) | [enterprise-catalog-agy.json](results/enterprise-catalog-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 30,710 (27,499 / 61,913 / 3,211) | +9,504 | 3 | 7 (0) | 34.1s |
| `aepcli` | 1/1 | 100.0% | 39,401 (36,449 / 110,234 / 2,952) | +18,454 | 6 | 8 (0) | 49.1s |
| `aep-mcp` | 0/1 | 90.0% | 53,213 (47,326 / 204,837 / 5,887) | +29,331 | 17 | 11 (4) | 76.4s |

*(On `enterprise-catalog`, `aep-mcp` completed all state, trace, and output checks, losing 10% solely on `trace:zero_http_errors` with 4 HTTP errors.)*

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
3. **Harness lazy-loading vs. per-turn tax**: Per-step trace inspection (below) shows that `agy` lazy-loads MCP tool schemas on demand rather than dumping every tool schema into Turn 1 (`+413` tokens on Step 1). The extra input/cache cost of `aep-mcp` on linear tasks is therefore driven primarily by sequential round-trip overhead (~2.1k–2.6k uncached + ~18.6k cache read per turn) rather than upfront schema bloat.

---

## Per-Tool-Call Trace Analysis (`book-crud` on `agy` `1.6.4`)

Inspecting `agy --output-format stream-json` `step_update` events reveals the exact token cost of each discovery and execution step across all three modalities:

### 3-Way Side-by-Side Comparison

| Dimension | `rest` (`curl` + `python3`) | `aepcli` | `aep-mcp` |
| :--- | :--- | :--- | :--- |
| **Step 1 initial input** | 18,536 tok | 18,623 tok | 18,949 tok *(+413 tok; `agy` lazy-loads MCP schemas)* |
| **Schema discovery mechanism** | `curl /openapi.json \| python3 -c "..."` (client-side JSON slicing of 40.7 KB spec) | `aepcli <url> --help`, `book --help`, `book <verb> --help` (~1.8 KB total) | 1 parallel turn of `read_file` on the 4 needed `<tool>.json` schema files |
| **Discovery LLM turns** | 1–4 turns | 3 turns (`root` → `book` → verbs) | **1 turn** (parallel schema reads) |
| **CRUD execution style** | Batched 3–6 `curl` calls in **1–2 shell turns** | Typically 1 CLI command per turn | 1 `call_mcp_tool` per step (**6 turns** for sequential lifecycle) |
| **Tool response size** | ~160–350 B per HTTP response | ~46–573 B per CLI response | ~37–338 B per MCP response |
| **Output tokens per CRUD step** | ~290–530 tok (writing `curl` flags + JSON) | ~76–430 tok (writing CLI flags) | **~58–156 tok** (most compact structured JSON args) |
| **Per-step harness tax** | ~2.5k–3.1k uncached + ~18k–25k cache | ~2.2k–3.0k uncached + ~16k–21k cache | ~2.1k–2.6k uncached + ~17k–18.6k cache |

### Example `aep-mcp` Per-Step Trace (`book-crud`)

| Step | Tool Call | Output Size | Next LLM Step Usage (In / Cache / Out) |
| :---: | :--- | :---: | :---: |
| **1** | *(Initial prompt + MCP tool index)* | — | 18,949 / 0 / 354 |
| **2–5** | 4× parallel `read_file` (`create-book.json`, `list-book.json`, `update-book.json`, `delete-book.json`) | 4 × 18 B | 3,379 / 16,583 / 243 |
| **7** | `call_mcp_tool`: `create-book` (`dune`) | 159 B | 2,391 / 17,913 / 103 |
| **9** | `call_mcp_tool`: `create-book` (`foundation`) | 176 B | 2,251 / 18,255 / 61 |
| **11** | `call_mcp_tool`: `list-book` | 338 B | 2,109 / 18,633 / 156 |
| **13** | `call_mcp_tool`: `update-book` (`books/dune`, `pages: 688`) | 159 B | 2,364 / 18,633 / 75 |
| **15** | `call_mcp_tool`: `delete-book` (`books/foundation`) | 37 B | 2,466 / 18,633 / 58 |
| **17** | `call_mcp_tool`: `list-book` | 161 B | 2,623 / 18,633 / 308 |
| **Total** | **10 tool calls (4 schema reads + 6 MCP calls)** | — | **36,532 In / 127,283 Cache / 1,358 Out** |

### Why Per-Step Overhead Dominates
Even when a tool call returns only **37–46 bytes** (e.g., `delete-book` or `aepcli book delete`), the next LLM step still pays **~2.2k–2.5k uncached input tokens + ~18.6k–21k cache read tokens** in `agy`. Consequently:
- **`aep-mcp`** achieves the **cleanest discovery (1 turn)** and **smallest per-call output tokens (58–156 tok/call)**, but pays the harness per-turn tax once per sequential API call.
- **`aepcli`** has a very small discovery footprint (~1.8 KB across `--help` calls), with total tokens governed mainly by whether the model chains commands or runs them one per turn.
- **`rest`** achieves the lowest total tokens on `agy` because `curl` + `python3` lets the model both filter `/openapi.json` client-side and batch multiple HTTP operations into a single shell turn.
