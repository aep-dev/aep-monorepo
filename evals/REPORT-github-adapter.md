# GitHub AEP Adapter Eval Report

Benchmark results comparing **token usage**, **accuracy**, **HTTP calls**, and **latency** across non-AEP GitHub REST and AEP's three agent interaction modalities via stateless GitHub-to-AEP adapters:

- **`native-rest`** — Non-AEP GitHub REST API v3 design (raw JSON arrays, `Link` header pagination, `state=open` default, PRs/change requests mixed into issues/tickets, nested label/tag objects, `422` duplicate errors)
- **`rest`** — Direct HTTP requests (`curl`) against the AEP adapter's `/openapi.json`
- **`aepcli`** — Dynamically generated CLI (`//aepcli/cmd/aepcli:aepcli`) pointed at the AEP adapter's `/openapi.json`
- **`aep-mcp`** — MCP stdio server (`aep-mcp-server/src/bin.js`) pointed at the AEP adapter's `/openapi.json`

> See [REPORT.md](REPORT.md) for the `aepbase` modality baseline report.

---

## Run Metadata

| Field | Value |
| :--- | :--- |
| **Date** | `2026-12-29` |
| **Model** | `default` (`agy` session default) |
| **Harness** | `agy` (Antigravity CLI) |
| **Harness Version** | `1.6.5` |
| **Trials per Modality** | `1` |
| **Fixed Harness Baseline** | `17,881` (`github-triage`) / `17,894` (`forge-triage`) input tokens |
| **System Under Test** | In-memory GitHub REST v3 simulator (`evals/internal/githubsim`) + stateless AEP & blinded adapters (`evals/internal/githubadapter`) |

---

## Scenario Results

### 1. `github-triage` (Unblinded GitHub REST vs. GitHub AEP Adapter)

Under repository `octocat/aep-demo` (seeded with 4 labels, 5 issues across `open`/`closed`, and 1 pull request mixed into `/issues`): list all labels and all issues (open + closed, excluding PRs), delete `deprecated`, create `needs-triage`, update `bug`, close open `stale` issues (keeping non-stale open issues untouched), re-label the open `"memory leak"` bug, conditionally create `"Add OpenAPI pagination support"`, and verify final state.
Artifacts: [github-triage-agy.md](results/github-triage-agy.md) | [github-triage-agy.json](results/github-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `native-rest` | 1/1 | 100.0% | 28,059 (24,609 / 39,659 / 3,450) | 2 | 11 (0) | 29.4s |
| `rest` | 1/1 | 100.0% | 44,098 (39,179 / 185,065 / 4,919) | 12 | 11 (0) | 58.8s |
| `aepcli` | 1/1 | 100.0% | 51,957 (46,935 / 202,284 / 5,022) | 14 | 11 (0) | 58.7s |
| `aep-mcp` | 1/1 | 100.0% | 39,270 (33,336 / 128,087 / 5,934) | 23 | 11 (0) | 55.1s |

### 2. `forge-triage` (Blinded A/B — "CodeVault": Non-AEP GitHub Design As-Is vs. Blinded AEP Adapter)

Exact same underlying GitHub simulator and 11-request triage workflow (`acme/core-api`), with **both** sides blinded to fictional "CodeVault" nouns (`tags` & `tickets`, `change_request` instead of `pull_request`, no mention of GitHub) and matched full OpenAPI 3.1 schemas (**28.7 KB** non-AEP vs. **24.9 KB** AEP) so pre-training memorization of GitHub URLs cannot skew the strictly-REST comparison.
Artifacts: [forge-triage-agy.md](results/forge-triage-agy.md) | [forge-triage-agy.json](results/forge-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `native-rest` (Blinded Non-AEP) | 1/1 | 100.0% | 43,615 (39,483 / 149,898 / 4,132) | 6 | 11 (0) | 45.5s |
| `rest` (Blinded AEP) | 1/1 | 100.0% | **40,551** (36,447 / 146,954 / 4,104) | 6 | 11 (0) | **44.5s** |
| `aepcli` (Blinded AEP) | 1/1 | 100.0% | 49,093 (42,738 / 186,875 / 6,355) | 14 | 11 (0) | 77.2s |
| `aep-mcp` (Blinded AEP) | 1/1 | 100.0% | 41,114 (35,509 / **124,014** / 5,605) | 24 | 11 (0) | 52.6s |

---

## Token Usage Breakdown & Analysis

A bare no-tool probe (`agy -p "Reply with just the word OK." --disable-slash-commands`) consumed **17,881–17,894 input tokens** on Turn 1 before any task work started (system prompt + built-in tool declarations). That fixed prefix is paid once as uncached input and re-read from cache on every subsequent LLM step.

| Cost Component | `native-rest` | `rest` (AEP) | `aepcli` (AEP) | `aep-mcp` (AEP) |
| :--- | :---: | :---: | :---: | :---: |
| **Fixed `agy` system prompt + built-in tools** | ~17,890 tok | ~17,890 tok | ~17,890 tok | ~17,890 tok |
| **Modality schema / discovery surface (measured)** | `/openapi.json`: ~5.2 KB subset (`github-triage`) / **28.7 KB (~7.2k tok)** full (`forge-triage`) | `/openapi.json`: **24.7 KB (~6.2k tok)** (`github-triage`) / **24.9 KB (~6.2k tok)** (`forge-triage`) | `--help`: **139 B (~34 tok)** root, **506–531 B (~130 tok)** per resource | `tools/list`: **20 tools** / **7.9 KB (~2.0k tok)** *(lazy-loaded per tool in `agy`)* |
| **Tool calls (`github` / `forge`)** | 2 / 6 | 12 / 6 | 14 / 14 | 23 / 24 |
| **Uncached Input (`github` / `forge`)** | 24.6k / 39.5k | 39.2k / 36.4k | 46.9k / 42.7k | 33.3k / **35.5k** |
| **Delta vs. Baseline (`github` / `forge`)** | +6.7k / +21.6k | +21.3k / +18.6k | +29.1k / +24.8k | +15.5k / **+17.6k** |
| **Cache Read (`github` / `forge`)** | 39.7k / 149.9k | 185.1k / 147.0k | 202.3k / 186.9k | 128.1k / **124.0k** |
| **Output (`github` / `forge`)** | 3.5k / 4.1k | 4.9k / **4.1k** | 5.0k / 6.4k | 5.9k / 5.6k |

---

## Side-by-Side: Pre-Training Bias (`github-triage`) vs. Blinded Design Test (`forge-triage`)

Comparing `native-rest` across the unblinded and blinded scenarios isolates the exact effect of GitHub REST v3 memorization:

| Dimension | `github-triage` `native-rest` (Unblinded) | `forge-triage` `native-rest` (Blinded Non-AEP) | `forge-triage` `rest` (Blinded AEP) |
| :--- | :---: | :---: | :---: |
| **Endpoint familiarity** | Memorized in pre-training (`/repos/{owner}/{repo}/issues`) | Novel (`/projects/{org}/{workspace}/tickets`) | Novel (`/orgs/{org}/workspaces/{workspace}/tickets`) |
| **OpenAPI spec size** | ~5.2 KB terse subset | 28.7 KB full schema | **24.9 KB full schema (-13%)** |
| **Tool calls** | 2 | 6 | 6 |
| **Delta vs. Baseline (Uncached Input)** | +6,728 tok | +21,589 tok *(3.2×)* | **+18,553 tok (-14.1% vs. non-AEP)** |
| **Cache Read Tokens** | 39,659 tok | 149,898 tok *(3.8×)* | **146,954 tok** |
| **Total Tokens (In + Out)** | 28,059 tok | 43,615 tok | **40,551 tok (-7.0% vs. non-AEP)** |
| **Latency** | 29.4s | 45.5s | **44.5s** |

### Key Takeaways

1. **100% accuracy across all 8 trials (0 HTTP errors)**: Every modality across both `github-triage` and `forge-triage` passed all deterministic state, HTTP trace, and output checks with zero failed HTTP calls.
2. **Pre-training memorization explains the unblinded gap**: In `github-triage`, `native-rest` recognized GitHub's REST v3 paths immediately and batched all 11 HTTP calls into 2 shell invocations (`+6.7k` uncached, `39.7k` cache). Once blinded to CodeVault (`forge-triage`) with matched OpenAPI completeness, `native-rest`'s uncached task delta jumped **3.2×** (`+6.7k` → `+21.6k`) and cache reads jumped **3.8×** (`39.7k` → `149.9k`).
3. **On equal footing (`forge-triage`), AEP `rest` beat Non-AEP `native-rest` on every metric**:
   - **-7.0% total tokens** (`40,551` vs. `43,615`), **-14.1% uncached task input** (`+18,553` vs. `+21,589`), lower cache reads (`147.0k` vs. `149.9k`), and faster latency (`44.5s` vs. `45.5s`) at the same 6 tool calls.
   - The AEP OpenAPI 3.1 spec (**24.9 KB**) was also **13% smaller** than the equivalent non-AEP GitHub-shaped spec (**28.7 KB**) because AEP reuses canonical resource schemas across CRUD methods instead of defining separate `*CreateRequest`/`*UpdateRequest` schemas and nested tag object arrays.
4. **On the adapted API, `aep-mcp` beat both Non-AEP `native-rest` (blinded) and `aepcli`**:
   - In `forge-triage`, `aep-mcp` achieved the **lowest uncached task delta (`+17,615`, -18.4% vs. non-AEP REST)** and **lowest cache reads (`124,014`, -17.3% vs. non-AEP REST)** of all four modalities, while beating `native-rest` on total tokens (`41,114` vs. `43,615`).
   - Across both scenarios, `aep-mcp` consistently beat `aepcli` on `agy` because parallel MCP schema reads and parallel tool execution compressed 23–24 tool calls into fewer LLM turns than `aepcli`'s 14 sequential shell turns.
5. **Non-AEP GitHub quirks abstracted away by the adapter**:
   - Always querying `state=all` on `/issues` (`/tickets`) so closed records aren't silently omitted.
   - Excluding pull requests (`change_request`s) from issue/ticket collections.
   - Flattening nested label/tag objects into `[]string` arrays.
   - Translating RFC 5988 `Link` headers into opaque AEP `page_token` cursors and `422 already_exists` into AEP-193 `409 Conflict` Problem Details.
