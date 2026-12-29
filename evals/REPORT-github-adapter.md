# GitHub AEP Adapter Eval Report (`github-triage`)

Benchmark results evaluating a stateless **GitHub-to-AEP translation adapter** ([evals/internal/githubadapter](internal/githubadapter)) against a faithful in-memory **GitHub REST API v3 simulator** ([evals/internal/githubsim](internal/githubsim)) across four interaction surfaces:

- **`native-rest`** — Direct non-AEP GitHub REST API v3 (`/repos/{owner}/{repo}/issues`, `/labels`, raw JSON arrays, `Link` pagination, `state=open` default, PRs mixed into `/issues`)
- **`rest`** — AEP-compliant REST API exposed by the GitHub adapter (`/owners/{owner}/repos/{repo}/issues`, `/labels`, auto-generated AEP OpenAPI 3.1 spec at `/openapi.json`)
- **`aepcli`** — Dynamically generated [aepcli](../aepcli) pointed at the GitHub adapter's `/openapi.json`
- **`aep-mcp`** — Dynamically generated [aep-mcp-server](../aep-mcp-server) pointed at the GitHub adapter's `/openapi.json`

---

## Run Metadata

| Field | Value |
| :--- | :--- |
| **Date** | `2026-12-29` |
| **Model** | `default` (`agy` session default) |
| **Harness** | `agy` (Antigravity CLI) |
| **Harness Version** | `1.6.5` |
| **Scenario** | `github-triage` |
| **Trials per Modality** | `1` |
| **Fixed Harness Baseline** | `17,881` input tokens |
| **System Under Test** | `githubsim` (native GitHub REST v3) vs. `githubadapter` → `githubsim` |

---

## Scenario: `github-triage`

Under repository `octocat/aep-demo` (seeded with 4 labels, 5 issues across `open`/`closed`, and 1 pull request mixed into `/issues`):

1. List all labels and all issues (open + closed, excluding pull requests).
2. Delete label `deprecated`.
3. Create label `needs-triage` (`fbca04`, `"Needs engineering triage"`).
4. Update label `bug` description to `"Confirmed software defect"`.
5. Close every open issue with the `stale` label (2 issues), preserving non-stale open issues.
6. Update the open `"memory leak"` bug issue's labels to `["bug", "needs-triage"]`.
7. Conditionally create `"Add OpenAPI pagination support"` if no issue with that title exists.
8. Re-list labels and issues and emit a structured JSON summary.

Artifacts: [github-triage-agy.md](results/github-triage-agy.md) | [github-triage-agy.json](results/github-triage-agy.json)

| Modality | Pass Rate | Accuracy | Total Tokens (In / Cache / Out) | Delta vs. Baseline | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| `native-rest` | 1/1 | 100.0% | 28,059 (24,609 / 39,659 / 3,450) | +6,728 | 2 | 11 (0) | 29.4s |
| `rest` (AEP adapter) | 1/1 | 100.0% | 44,098 (39,179 / 185,065 / 4,919) | +21,298 | 12 | 11 (0) | 58.8s |
| `aepcli` (AEP adapter) | 1/1 | 100.0% | 51,957 (46,935 / 202,284 / 5,022) | +29,054 | 14 | 11 (0) | 58.7s |
| `aep-mcp` (AEP adapter) | 1/1 | 100.0% | 39,270 (33,336 / 128,087 / 5,934) | +15,455 | 23 | 11 (0) | 55.1s |

---

## Analysis & Key Takeaways

1. **100% accuracy across all 4 surfaces (0 HTTP errors)**: Every modality—native GitHub REST as well as all three AEP adapter modalities (`rest`, `aepcli`, `aep-mcp`)—completed the full 11-request workflow cleanly.
2. **Why `native-rest` used far fewer tokens than the AEP adapter's `rest` (`+6.7k` vs. `+21.3k` over baseline)**:
   - **Pre-training memorization of GitHub REST v3**: Because GitHub's `/repos/{owner}/{repo}/issues` and `/labels` endpoints are deeply memorized in model weights (and our simulator's subset `/openapi.json` is compact), `native-rest` skipped exploration and batched all 11 HTTP requests into just **2 shell tool calls** (`39.7k` cache read tokens).
   - **Unfamiliar AEP adapter surface**: The adapted hierarchy (`owners/{owner}/repos/{repo}/labels`, `issues/{id}:close`) is novel to the model, so AEP `rest` took **12 tool calls** to inspect the auto-generated 4-resource AEP OpenAPI spec and execute step-by-step, paying `agy`'s ~18k/turn cache overhead on each turn (`185k` cache read tokens).
   - **Methodological takeaway**: Benchmarking a heavily memorized public API like GitHub REST v3 against a brand-new AEP wrapper conflates *AEP vs. non-AEP design* with *pre-trained familiarity vs. novel API*. A strict REST-vs-REST comparison of AEP ergonomics is sharpest on an unfamiliar/private API (or obscure endpoints where the model cannot guess paths from memory).
3. **On the adapted API itself, `aep-mcp` beat both AEP `rest` and `aepcli`**:
   - **`aep-mcp`** finished in **39,270 tokens** (`+15.5k` over baseline, `128k` cache, `55.1s`) vs. **44,098** for AEP `rest` (`+21.3k`, `185k` cache, `58.8s`) and **51,957** for `aepcli` (`+29.1k`, `202k` cache, `58.7s`), because parallel MCP schema reads and parallel tool calls reduced total LLM turns despite 23 individual tool calls.
4. **What the adapter abstracted away automatically**:
   - Always querying `state=all` on `/issues` so closed issues aren't silently omitted.
   - Filtering pull requests out of `/issues` responses.
   - Flattening GitHub's nested label objects into clean `[]string` arrays.
   - Translating RFC 5988 `Link` headers into opaque AEP `page_token` cursors and GitHub `422 already_exists` into AEP-193 `409 Conflict` Problem Details.
