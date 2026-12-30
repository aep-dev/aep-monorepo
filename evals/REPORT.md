# AEP Modality Eval Report

Benchmark results comparing **token usage**, **accuracy**, **HTTP calls**, **per-phase costs**, and **latency** across four AEP agent interaction modalities:

- **`rest`** — Direct HTTP requests (`curl`) using `/openapi.json`
- **`aep-compact`** — Direct HTTP requests (`curl`) using a semantically lossless, auto-generated compact AEP resource manifest (`/aep.yaml`, ~16–20× smaller than OpenAPI 3.1)
- **`aepcli`** — Dynamically generated CLI (`//aepcli/cmd/aepcli:aepcli`) pointed at `/openapi.json`
- **`aep-mcp`** — MCP stdio server (`aep-mcp-server/src/bin.js`) pointed at `/openapi.json`

---

## Run Metadata

| Field | Value |
| :--- | :--- |
| **Date** | `2026-12-30` |
| **Model** | `default` (`agy` session default) |
| **Harness** | `agy` (Antigravity CLI) |
| **Harness Version** | `1.6.6` |
| **Trials per Modality** | `1` |
| **Fixed Harness Baseline** | `17,882` – `17,890` input tokens |
| **System Under Test** | Ephemeral in-memory `aepbase` (`//aepbase`) + dynamic lossless `/aep.yaml` (`evals/internal/aepmanifest`) |

---

## Scenario Results

### 1. `book-crud` (Flat Resource Lifecycle)

Create 2 books (`dune`, `foundation`), list, partial-update `dune`, delete `foundation`, list again.
Artifacts: [book-crud-agy.md](results/book-crud-agy.md) | [book-crud-agy.json](results/book-crud-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 32,932 (30,442 / 76,836 / 2,490) | +12,552 | 4 | 6 (0) | 35.6s |
| `aep-compact` | 1/1 | 100.0% | **26,535** (**24,766** / **33,468** / 1,769) | **+6,876** | **2** | 6 (0) | **21.9s** |
| `aepcli` | 1/1 | 100.0% | 32,603 (31,133 / 84,422 / **1,470**) | +13,243 | 5 | 6 (0) | 25.5s |
| `aep-mcp` | 1/1 | 100.0% | 38,085 (36,275 / 125,522 / 1,810) | +18,385 | 11 | 6 (0) | 39.6s |

### 2. `bookstore-nested` (Parent → Child Hierarchy)

Create `publisher` (`ace`), create 2 child `book`s under `ace`, list, update `dune`, delete `foundation`, list again.
Artifacts: [bookstore-nested-agy.md](results/bookstore-nested-agy.md) | [bookstore-nested-agy.json](results/bookstore-nested-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 29,821 (27,936 / 56,606 / **1,885**) | +10,050 | 3 | 7 (0) | 26.4s |
| `aep-compact` | 1/1 | 100.0% | **27,321** (25,411 / **33,438** / 1,910) | +7,525 | **2** | 7 (0) | **19.7s** |
| `aepcli` | 1/1 | 100.0% | 27,500 (**25,367** / 53,113 / 2,133) | **+7,481** | 3 | 7 (0) | 25.9s |
| `aep-mcp` | 1/1 | 100.0% | 39,084 (37,001 / 148,858 / 2,083) | +19,115 | 12 | 7 (0) | 41.7s |

### 3. `bookstore-triage` (Branching, Data-Dependent Lifecycle)

Pre-seeded catalog with server-generated publisher IDs (`UserSettableId: false`) and 6 books across 2 publishers. Agent must list all resources, delete `out_of_print` books with `< 200` pages (keeping `>= 200`), promote the longest `draft` book, conditionally create a new `Gollancz` publisher + child book under its server-generated ID, and verify final state.
Artifacts: [bookstore-triage-agy.md](results/bookstore-triage-agy.md) | [bookstore-triage-agy.json](results/bookstore-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 48,307 (43,298 / 203,339 / 5,009) | +25,416 | 14 | 13 (0) | 59.0s |
| `aep-compact` | 1/1 | 100.0% | **35,442** (**31,198** / **97,933** / **4,244**) | **+13,316** | **5** | 12 (0) | **39.8s** |
| `aepcli` | 1/1 | 100.0% | 38,762 (34,257 / 119,590 / 4,505) | +16,375 | 9 | 12 (0) | 52.4s |
| `aep-mcp` | 1/1 | 100.0% | 47,958 (42,518 / 188,482 / 5,440) | +24,636 | 24 | 12 (0) | 83.7s |

---

## Token Usage Breakdown & Analysis

A bare no-tool probe (`agy -p "Reply with just the word OK." --disable-slash-commands`) consumed **17,882–17,890 input tokens** on Turn 1 before any task work started (system prompt + built-in tool declarations). That fixed prefix is paid once as uncached input and re-read from cache on every subsequent LLM step.

| Cost Component | `rest` | `aep-compact` (Lossless) | `aepcli` | `aep-mcp` |
| :--- | :---: | :---: | :---: | :---: |
| **Fixed `agy` system prompt + built-in tools** | ~17,886 tok | ~17,886 tok | ~17,886 tok | ~17,886 tok |
| **Modality schema / discovery surface (measured)** | `/openapi.json`: **40.9 KB (~10.2k tok)** flat / **62.0 KB (~15.5k tok)** nested | `/aep.yaml`: **2.45 KB (~613 tok)** flat (**16.7× smaller**, lossless) | `--help`: 151 B (~37 tok) root, 393 B (~98 tok) per resource | `tools/list`: **10 tools** / 6.5 KB flat; **15 tools** / 8.7 KB nested *(lazy-loaded per tool in `agy`)* |
| **Tool calls (`crud` / `nested` / `triage`)** | 4 / 3 / 14 | **2 / 2 / 5** | 5 / 3 / 9 | 11 / 12 / 24 |
| **Uncached Input (`crud` / `nested` / `triage`)** | 30.4k / 27.9k / 43.3k | **24.8k / 25.4k / 31.2k** | 31.1k / 25.4k / 34.3k | 36.3k / 37.0k / 42.5k |
| **Delta vs. Baseline (`crud` / `nested` / `triage`)** | +12.6k / +10.1k / +25.4k | **+6.9k / +7.5k / +13.3k** | +13.2k / +7.5k / +16.4k | +18.4k / +19.1k / +24.6k |
| **Cache Read (`crud` / `nested` / `triage`)** | 76.8k / 56.6k / 203.3k | **33.5k / 33.4k / 97.9k** | 84.4k / 53.1k / 119.6k | 125.5k / 148.9k / 188.5k |
| **Output (`crud` / `nested` / `triage`)** | 2.5k / 1.9k / 5.0k | 1.8k / 1.9k / **4.2k** | **1.5k** / 2.1k / 4.5k | 1.8k / 2.1k / 5.4k |

---

## Per-Phase Token Breakdown (`Init` / `Discovery` / `Execution` / `Synthesis`)

Automatic per-step telemetry from `agy --output-format stream-json` attributes every LLM step and tool call into four phases (`In / Cache / Out` tokens):

### `book-crud`

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,161 / 0 / 231 | 5,274 / 37,055 / 683 (2 calls) | 3,144 / 19,342 / 933 (2 calls) | 3,863 / 20,439 / 643 |
| `aep-compact` | 18,185 / 0 / 212 | **3,484 / 15,710 / 1,074 (1 call)** | 0 / 0 / 0 *(1 batched call)* | 3,097 / 17,758 / 483 |
| `aepcli` | 18,223 / 0 / 233 | 5,109 / 32,196 / 298 (2 calls) | 4,901 / 34,473 / 627 (3 calls) | 2,900 / 17,753 / 312 |
| `aep-mcp` | 18,218 / 0 / 744 | 3,930 / 15,795 / 264 (5 calls) | 11,908 / 90,831 / 528 (6 calls) | 2,219 / 18,896 / 274 |

### `bookstore-nested`

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,215 / 0 / 152 | 6,000 / 36,484 / 1,267 (2 calls) | 0 / 0 / 0 *(1 batched call)* | 3,721 / 20,122 / 466 |
| `aep-compact` | 18,218 / 0 / 213 | **3,709 / 15,695 / 1,117 (1 call)** | 0 / 0 / 0 *(1 batched call)* | 3,484 / 17,743 / 580 |
| `aepcli` | 18,264 / 0 / 549 | 4,766 / 33,955 / 1,031 (2 calls) | 0 / 0 / 0 *(1 batched call)* | 2,337 / 19,158 / 553 |
| `aep-mcp` | 18,284 / 0 / 658 | 2,076 / 17,861 / 341 (5 calls) | 14,406 / 111,475 / 760 (7 calls) | 2,235 / 19,522 / 324 |

### `bookstore-triage`

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,335 / 0 / 313 | 3,965 / 18,560 / 330 (2 calls) | 18,391 / 157,933 / 3,835 (12 calls) | 2,607 / 26,846 / 531 |
| `aep-compact` | 18,362 / 0 / 530 | **2,134 / 17,754 / 323 (1 call)** | **8,532 / 56,953 / 2,235 (4 calls)** | 2,170 / 23,226 / 1,156 |
| `aepcli` | 18,398 / 0 / 652 | 2,069 / 17,747 / 361 (2 calls) | 11,170 / 78,403 / 3,083 (7 calls) | 2,620 / 23,440 / 409 |
| `aep-mcp` | 18,423 / 0 / 813 | 0 / 0 / 0 *(6 calls, pipelined)* | 21,359 / 164,259 / 4,242 (18 calls) | 2,736 / 24,223 / 385 |

---

### Key Takeaways

1. **Semantically lossless `aep-compact` swept ALL THREE scenarios — lowest total tokens, lowest cache tokens, fewest tool calls, and fastest latency across `book-crud`, `bookstore-nested`, and `bookstore-triage`**:
   - **`book-crud`**: **-45% uncached delta** vs. `rest` (`+6,876` vs. `+12,552`), **-56% cache tokens** (`33.5k` vs. `76.8k`), **2× fewer tool calls** (2 vs. 4), **38% faster** (`21.9s` vs. `35.6s`).
   - **`bookstore-nested`**: **-25% uncached delta** vs. `rest` (`+7,525` vs. `+10,050`), **-41% cache tokens** (`33.4k` vs. `56.6k`), **25% faster** (`19.7s` vs. `26.4s`).
   - **`bookstore-triage`**: **-48% uncached delta** vs. `rest` (`+13,316` vs. `+25,416`), **-52% cache tokens** (`97.9k` vs. `203.3k`), **2.8× fewer tool calls** (5 vs. 14), **33% faster** (`39.8s` vs. `59.0s`), and beat `aepcli` by **-19% uncached delta** and **-18% cache**.
2. **Semantically lossless compression still cuts OpenAPI by 16.7×**:
   - Even after preserving **100% of domain semantics** (recursive nested objects/arrays, `$ref`/`allOf`/`oneOf`/`anyOf`, enums, formats, defaults, validation constraints, field descriptions, `x-aep-field` behaviors/refs, method modifiers `filter`/`order_by`/`skip`/`force`/`if_match`/`lro`/`user_id`/`request_id`, custom method request/response schemas, and `securitySchemes` auth), `aepbase` flat `/aep.yaml` is **2,452 bytes** vs. **40,930 bytes** for `/openapi.json`.
   - Across all three scenarios, `aep-compact` completed discovery in **1 single call** (vs. 2 discovery calls for `rest`), cutting discovery uncached input by **34–46%** and discovery cache reads by **57–58%** on linear scenarios.
3. **100% accuracy across all 12 trials (0 HTTP errors)**: Every modality passed all deterministic state, trace, and output checks cleanly.
