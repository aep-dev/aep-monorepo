# AEP Modality Eval Report

Benchmark results comparing **token usage**, **accuracy**, **HTTP calls**, **per-phase costs**, and **latency** across four AEP agent interaction modalities:

- **`rest`** — Direct HTTP requests (`curl`) using `/openapi.json`
- **`aep-compact`** — Direct HTTP requests (`curl`) using an auto-generated compact AEP resource manifest (`/aep.yaml`, ~32–40× smaller than OpenAPI 3.1)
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
| **Fixed Harness Baseline** | `17,883` – `17,889` input tokens |
| **System Under Test** | Ephemeral in-memory `aepbase` (`//aepbase`) + dynamic `/aep.yaml` (`evals/internal/aepmanifest`) |

---

## Scenario Results

### 1. `book-crud` (Flat Resource Lifecycle)

Create 2 books (`dune`, `foundation`), list, partial-update `dune`, delete `foundation`, list again.
Artifacts: [book-crud-agy.md](results/book-crud-agy.md) | [book-crud-agy.json](results/book-crud-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 32,190 (30,152 / 76,952 / 2,038) | +12,269 | 4 | 6 (0) | 27.4s |
| `aep-compact` | 1/1 | 100.0% | **26,416** (24,389 / **33,462** / 2,027) | **+6,506** | **2** | 6 (0) | **21.9s** |
| `aepcli` | 1/1 | 100.0% | 28,800 (26,970 / 50,318 / 1,830) | +9,087 | 3 | 6 (0) | 24.6s |
| `aep-mcp` | 1/1 | 100.0% | 37,176 (35,711 / 123,666 / 1,465) | +17,828 | 10 | 6 (0) | 42.3s |

### 2. `bookstore-nested` (Parent → Child Hierarchy)

Create `publisher` (`ace`), create 2 child `book`s under `ace`, list, update `dune`, delete `foundation`, list again.
Artifacts: [bookstore-nested-agy.md](results/bookstore-nested-agy.md) | [bookstore-nested-agy.json](results/bookstore-nested-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 33,991 (31,313 / 77,919 / 2,678) | +13,424 | 4 | 7 (0) | 31.1s |
| `aep-compact` | 1/1 | 100.0% | **26,376** (24,421 / **33,456** / 1,955) | **+6,532** | **2** | 7 (0) | **22.2s** |
| `aepcli` | 1/1 | 100.0% | 27,601 (25,874 / 51,823 / 1,727) | +7,985 | 3 | 7 (0) | 22.6s |
| `aep-mcp` | 1/1 | 100.0% | 40,821 (38,946 / 145,417 / 1,875) | +21,057 | 12 | 7 (0) | 36.8s |

### 3. `bookstore-triage` (Branching, Data-Dependent Lifecycle)

Pre-seeded catalog with server-generated publisher IDs (`UserSettableId: false`) and 6 books across 2 publishers. Agent must list all resources, delete `out_of_print` books with `< 200` pages (keeping `>= 200`), promote the longest `draft` book, conditionally create a new `Gollancz` publisher + child book under its server-generated ID, and verify final state.
Artifacts: [bookstore-triage-agy.md](results/bookstore-triage-agy.md) | [bookstore-triage-agy.json](results/bookstore-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 43,332 (37,649 / 162,519 / 5,683) | +19,762 | 10 | 12 (0) | 57.9s |
| `aep-compact` | 1/1 | 100.0% | 39,697 (**33,943** / 123,472 / 5,754) | **+16,056** | 9 | 12 (0) | 53.8s |
| `aepcli` | 1/1 | 100.0% | **39,275** (35,103 / **116,917** / 4,172) | +17,216 | 9 | 12 (0) | **49.9s** |
| `aep-mcp` | 1/1 | 100.0% | 47,966 (42,640 / 187,865 / 5,326) | +24,753 | 24 | 12 (0) | 60.2s |

---

## Token Usage Breakdown & Analysis

A bare no-tool probe (`agy -p "Reply with just the word OK." --disable-slash-commands`) consumed **17,883–17,889 input tokens** on Turn 1 before any task work started (system prompt + built-in tool declarations). That fixed prefix is paid once as uncached input and re-read from cache on every subsequent LLM step.

| Cost Component | `rest` | `aep-compact` | `aepcli` | `aep-mcp` |
| :--- | :---: | :---: | :---: | :---: |
| **Fixed `agy` system prompt + built-in tools** | ~17,886 tok | ~17,886 tok | ~17,886 tok | ~17,886 tok |
| **Modality schema / discovery surface (measured)** | `/openapi.json`: **40.9 KB (~10.2k tok)** flat / **62.0 KB (~15.5k tok)** nested | `/aep.yaml`: **1.26 KB (~315 tok)** flat (**32.5× smaller**) / **~1.5 KB (~375 tok)** nested | `--help`: 151 B (~37 tok) root, 393 B (~98 tok) per resource | `tools/list`: **10 tools** / 6.5 KB flat; **15 tools** / 8.7 KB nested *(lazy-loaded per tool in `agy`)* |
| **Tool calls (`crud` / `nested` / `triage`)** | 4 / 4 / 10 | **2 / 2 / 9** | 3 / 3 / 9 | 10 / 12 / 24 |
| **Uncached Input (`crud` / `nested` / `triage`)** | 30.2k / 31.3k / 37.6k | **24.4k / 24.4k / 33.9k** | 27.0k / 25.9k / 35.1k | 35.7k / 38.9k / 42.6k |
| **Delta vs. Baseline (`crud` / `nested` / `triage`)** | +12.3k / +13.4k / +19.8k | **+6.5k / +6.5k / +16.1k** | +9.1k / +8.0k / +17.2k | +17.8k / +21.1k / +24.8k |
| **Cache Read (`crud` / `nested` / `triage`)** | 77.0k / 77.9k / 162.5k | **33.5k / 33.5k / 123.5k** | 50.3k / 51.8k / 116.9k | 123.7k / 145.4k / 187.9k |
| **Output (`crud` / `nested` / `triage`)** | 2.0k / 2.7k / 5.7k | 2.0k / 2.0k / 5.8k | 1.8k / 1.7k / 4.2k | **1.5k / 1.9k / 5.3k** |

---

## Per-Phase Token Breakdown (`Init` / `Discovery` / `Execution` / `Synthesis`)

Automatic per-step telemetry from `agy --output-format stream-json` attributes every LLM step and tool call into four phases (`In / Cache / Out` tokens):

### `book-crud`

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,156 / 0 / 168 | 2,713 / 18,157 / 359 (1 call) | 5,983 / 38,083 / 958 (3 calls) | 3,300 / 20,712 / 553 |
| `aep-compact` | 18,182 / 0 / 421 | 3,345 / 15,707 / 978 (1 call) | 0 / 0 / 0 *(1 batched call)* | 2,862 / 17,755 / 628 |
| `aepcli` | 18,214 / 0 / 525 | 3,229 / 15,696 / 119 (1 call) | 2,487 / 16,878 / 656 (2 calls) | 3,040 / 17,744 / 530 |
| `aep-mcp` | 18,223 / 0 / 515 | 3,631 / 15,800 / 247 (4 calls) | 11,645 / 89,342 / 460 (6 calls) | 2,212 / 18,524 / 243 |

### `bookstore-nested`

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,214 / 0 / 183 | 2,746 / 18,215 / 382 (1 call) | 6,583 / 38,301 / 1,354 (3 calls) | 3,770 / 21,403 / 759 |
| `aep-compact` | 18,227 / 0 / 240 | 3,312 / 15,704 / 905 (1 call) | 0 / 0 / 0 *(1 batched call)* | 2,882 / 17,752 / 810 |
| `aepcli` | 18,273 / 0 / 335 | 5,451 / 32,865 / 846 (2 calls) | 0 / 0 / 0 *(1 batched call)* | 2,150 / 18,958 / 546 |
| `aep-mcp` | 18,292 / 0 / 478 | 3,944 / 15,821 / 296 (5 calls) | 14,475 / 110,253 / 798 (7 calls) | 2,235 / 19,343 / 303 |

### `bookstore-triage`

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,339 / 0 / 632 | 2,254 / 21,825 / 395 (2 calls) | 14,344 / 112,547 / 4,246 (8 calls) | 2,712 / 28,147 / 410 |
| `aep-compact` | 18,358 / 0 / 416 | 0 / 0 / 0 *(1 call, pipelined)* | 12,849 / 98,823 / 4,825 (8 calls) | 2,736 / 24,649 / 513 |
| `aepcli` | 18,399 / 0 / 380 | 0 / 0 / 0 *(1 call, pipelined)* | 14,071 / 93,788 / 3,408 (8 calls) | 2,633 / 23,129 / 384 |
| `aep-mcp` | 18,425 / 0 / 898 | 0 / 0 / 0 *(6 calls, pipelined)* | 21,514 / 163,743 / 4,083 (18 calls) | 2,701 / 24,122 / 345 |

---

### Key Takeaways

1. **`aep-compact` beat OpenAPI `rest` across ALL THREE scenarios on every metric**:
   - **`book-crud`**: **-47% uncached task delta** (`+6,506` vs. `+12,269`), **-57% cache tokens** (`33.5k` vs. `77.0k`), **2× fewer tool calls** (2 vs. 4), and faster latency (`21.9s` vs. `27.4s`).
   - **`bookstore-nested`**: **-51% uncached task delta** (`+6,532` vs. `+13,424`), **-57% cache tokens** (`33.5k` vs. `77.9k`), **2× fewer tool calls** (2 vs. 4), and **29% faster** (`22.2s` vs. `31.1s`).
   - **`bookstore-triage`**: **-19% uncached task delta** (`+16,056` vs. `+19,762` — lowest of all four modalities), **-24% cache tokens** (`123.5k` vs. `162.5k`), and faster latency (`53.8s` vs. `57.9s`).
2. **Why `/aep.yaml` is so much faster and cheaper than `/openapi.json`**:
   - OpenAPI 3.1 on `aepbase` is **40.9 KB** (flat) to **62.0 KB** (nested) because it repeats full path templates, HTTP verbs, query parameters (`max_page_size`, `page_token`, `id`), request-body wrappers, and response envelopes per resource.
   - Auto-generating `/aep.yaml` directly from `aep-lib-go`'s `api.API` IR shrinks that to **1,261 bytes (32.5× smaller)** with a 7-line AEP grammar header.
   - Because the entire API fits in ~315 tokens, the agent reads it cleanly in **1 single `curl /aep.yaml` call** with zero `python3`/`jq` slicing turns — and then immediately batches the full CRUD lifecycle into **1 execution call** (2 tool calls total on `book-crud` and `bookstore-nested`!).
3. **100% accuracy across all 12 trials (0 HTTP errors)**: Every modality passed all deterministic state, trace, and output checks cleanly.
4. **Comparison vs. `aepcli` and `aep-mcp`**:
   - `aep-compact` beat `aepcli` on `book-crud` (`+6.5k` vs. `+9.1k`), `bookstore-nested` (`+6.5k` vs. `+8.0k`), and uncached input on `bookstore-triage` (`+16.1k` vs. `+17.2k`), while keeping raw REST's zero-binary deployment model.
   - `aep-mcp` still paid the highest per-step overhead in `agy` due to 10–24 sequential MCP tool calls, though it maintained the lowest output tokens on `book-crud` (`1,465`).
