## AEP Modality Eval Report

- **Date**: `2026-12-30`
- **Model**: `default`
- **Harness**: `agy` (`1.6.6`)
- **Scenario**: `bookstore-triage`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-30T13:24:49Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 43,332 (37,649 / 162,519 / 5,683) | 10 | 12 (0) | 57.9s |
| `aep-compact` | 1/1 | 100.0% | 39,697 (33,943 / 123,472 / 5,754) | 9 | 12 (0) | 53.8s |
| `aepcli` | 1/1 | 100.0% | 39,275 (35,103 / 116,917 / 4,172) | 9 | 12 (0) | 49.9s |
| `aep-mcp` | 1/1 | 100.0% | 47,966 (42,640 / 187,865 / 5,326) | 24 | 12 (0) | 60.2s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,887` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 37,649 | +19,762 | 162,519 | 5,683 | 10 |
| `aep-compact` | 33,943 | +16,056 | 123,472 | 5,754 | 9 |
| `aepcli` | 35,103 | +17,216 | 116,917 | 4,172 | 9 |
| `aep-mcp` | 42,640 | +24,753 | 187,865 | 5,326 | 24 |

**Observations:**
- Lowest total tokens: `aepcli` (39,275); highest: `aep-mcp` (47,966, +22.1%).
- Tool-call round-trips (`aepcli`: 9 vs `aep-mcp`: 24) directly drive cache-token re-reads as the system prefix is resent each step.

### Phase Token Breakdown

Per-phase token breakdown (`In / Cache / Out`, plus tool calls where applicable; aggregated across trials):

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,339 / 0 / 632 | 2,254 / 21,825 / 395 (2 calls) | 14,344 / 112,547 / 4,246 (8 calls) | 2,712 / 28,147 / 410 |
| `aep-compact` | 18,358 / 0 / 416 | 0 / 0 / 0 (1 calls) | 12,849 / 98,823 / 4,825 (8 calls) | 2,736 / 24,649 / 513 |
| `aepcli` | 18,399 / 0 / 380 | 0 / 0 / 0 (1 calls) | 14,071 / 93,788 / 3,408 (8 calls) | 2,633 / 23,129 / 384 |
| `aep-mcp` | 18,425 / 0 / 898 | 0 / 0 / 0 (6 calls) | 21,514 / 163,743 / 4,083 (18 calls) | 2,701 / 24,122 / 345 |
