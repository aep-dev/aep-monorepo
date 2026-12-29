# GitHub AEP Adapter Eval Report (`github-triage` & Blinded `forge-triage`)

Benchmark results evaluating stateless **GitHub-to-AEP translation adapters** ([evals/internal/githubadapter](internal/githubadapter)) against a faithful in-memory **GitHub REST API v3 simulator** ([evals/internal/githubsim](internal/githubsim)) across four interaction surfaces:

- **`native-rest`** — Non-AEP GitHub REST API v3 design (raw JSON arrays, `Link` pagination, `state=open` default, PRs/change requests mixed into issues/tickets, nested label/tag objects, `422` duplicate errors)
- **`rest`** — AEP-compliant REST API exposed by the adapter (auto-generated AEP OpenAPI 3.1 spec at `/openapi.json`)
- **`aepcli`** — Dynamically generated [aepcli](../aepcli) pointed at the adapter's `/openapi.json`
- **`aep-mcp`** — Dynamically generated [aep-mcp-server](../aep-mcp-server) pointed at the adapter's `/openapi.json`

To isolate **API design ergonomics** from **LLM pre-training memorization of GitHub URLs**, we benchmarked **two scenarios** backed by the exact same GitHub simulator and 11-request triage workflow:

1. **`github-triage` (Unblinded)**: Real GitHub paths (`/repos/{owner}/{repo}/issues`, `/labels`) vs. the GitHub AEP adapter (`/owners/{owner}/repos/{repo}/issues`, `/labels`).
2. **`forge-triage` (Blinded A/B — "CodeVault")**: A 1:1 non-AEP passthrough adapter preserving every GitHub REST quirk with renamed nouns (`/projects/{org}/{workspace}/tickets`, `/tags`, `change_request`, **28.7 KB** full OpenAPI 3.1 spec) vs. a matching blinded AEP adapter (`/orgs/{org}/workspaces/{workspace}/tickets`, `/tags`, **24.9 KB** OpenAPI 3.1 spec). Neither mentions GitHub.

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
| **System Under Test** | `githubsim` (native GitHub REST v3) + `githubadapter` (unblinded & blinded pairs) |

---

## 1. `github-triage` (Unblinded GitHub REST vs. AEP Adapter)

Under repository `octocat/aep-demo`: list all labels & issues (open + closed, excluding PRs), delete `deprecated`, create `needs-triage`, update `bug`, close open `stale` issues, re-label the open `"memory leak"` bug, conditionally create `"Add OpenAPI pagination support"`, and verify final state.

Artifacts: [github-triage-agy.md](results/github-triage-agy.md) | [github-triage-agy.json](results/github-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `native-rest` | 1/1 | 100.0% | 28,059 (24,609 / 39,659 / 3,450) | +6,728 | 2 | 11 (0) | 29.4s |
| `rest` (AEP adapter) | 1/1 | 100.0% | 44,098 (39,179 / 185,065 / 4,919) | +21,298 | 12 | 11 (0) | 58.8s |
| `aepcli` (AEP adapter) | 1/1 | 100.0% | 51,957 (46,935 / 202,284 / 5,022) | +29,054 | 14 | 11 (0) | 58.7s |
| `aep-mcp` (AEP adapter) | 1/1 | 100.0% | 39,270 (33,336 / 128,087 / 5,934) | +15,455 | 23 | 11 (0) | 55.1s |

---

## 2. `forge-triage` (Blinded CodeVault: Non-AEP GitHub Design As-Is vs. AEP Adapter)

Exact same 11-request triage workflow on the exact same underlying GitHub simulator, with both APIs blinded to CodeVault (`acme/core-api`, `tags` & `tickets`) and matched full OpenAPI 3.1 schemas (**28.7 KB** non-AEP vs. **24.9 KB** AEP).

Artifacts: [forge-triage-agy.md](results/forge-triage-agy.md) | [forge-triage-agy.json](results/forge-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `native-rest` (Blinded Non-AEP) | 1/1 | 100.0% | 43,615 (39,483 / 149,898 / 4,132) | +21,589 | 6 | 11 (0) | 45.5s |
| `rest` (Blinded AEP) | 1/1 | 100.0% | **40,551** (36,447 / 146,954 / 4,104) | +18,553 | 6 | 11 (0) | **44.5s** |
| `aepcli` (Blinded AEP) | 1/1 | 100.0% | 49,093 (42,738 / 186,875 / 6,355) | +24,844 | 14 | 11 (0) | 77.2s |
| `aep-mcp` (Blinded AEP) | 1/1 | 100.0% | 41,114 (35,509 / **124,014** / 5,605) | **+17,615** | 24 | 11 (0) | 52.6s |

---

## Analysis & Key Takeaways

1. **Removing pre-training memorization flips the strictly-REST winner to AEP**:
   - In unblinded `github-triage`, `native-rest` recognized GitHub REST v3 from pre-training and skipped spec exploration (only **2 tool calls**, **+6.7k** uncached input, **39.7k** cache).
   - Once blinded in `forge-triage` (exact same GitHub REST quirks, just renamed to CodeVault with a matching OpenAPI spec), `native-rest`'s tool calls jumped **2 → 6**, uncached task delta jumped **3.2× (`+6.7k` → `+21.6k`)**, and cache reads jumped **3.8× (`39.7k` → `149.9k`)**.
   - On equal footing, **Blinded AEP `rest` beat Blinded Non-AEP `native-rest` on every metric**: lower total tokens (`40,551` vs. `43,615`, **-7.0%**), **14.1% lower uncached task input** (`+18,553` vs. `+21,589`), lower cache reads (`146.9k` vs. `149.9k`), and faster latency (`44.5s` vs. `45.5s`).
2. **AEP schemas are also more compact**: Even with `:close`/`:reopen` custom methods and `x-aep-resource` annotations, the AEP OpenAPI spec (**24.9 KB**) was **13% smaller** than the equivalent non-AEP GitHub-shaped spec (**28.7 KB**) because AEP reuses the resource schema across CRUD operations instead of declaring bespoke `*CreateRequest` / `*UpdateRequest` shapes and nested tag objects.
3. **`aep-mcp` also beat Blinded Non-AEP `native-rest`**:
   - On `forge-triage`, `aep-mcp` delivered the **lowest uncached task input (`+17,615`, -18.4% vs. non-AEP REST)** and **lowest cache reads (`124,014`, -17.3% vs. non-AEP REST)** of all four modalities, while beating `native-rest` on total tokens (`41,114` vs. `43,615`).
   - Across both scenarios, `aep-mcp` consistently outperformed `aepcli` on `agy` thanks to parallel schema reads and parallel tool execution.
4. **What the AEP adapter abstracted away automatically**:
   - Always querying `state=all` on `/issues` (or `/tickets`) so closed items aren't silently omitted.
   - Filtering pull requests / change requests out of issue/ticket collections.
   - Flattening nested label/tag objects into clean `[]string` arrays.
   - Translating RFC 5988 `Link` headers into opaque AEP `page_token` cursors and `422 already_exists` into AEP-193 `409 Conflict` Problem Details.
