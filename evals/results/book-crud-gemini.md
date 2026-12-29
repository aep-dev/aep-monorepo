## AEP Modality Eval Report

- **Date**: `2026-12-29`
- **Model**: `gemini-4-hydrogen`
- **Harness**: `gemini` (`interactions-v1`)
- **Scenario**: `book-crud`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-29T21:25:21Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 28,358 (13,128 / 13,903 / 1,327) | 4 | 6 (0) | 18.9s |
| `aepcli` | 1/1 | 100.0% | 10,534 (9,576 / 0 / 958) | 6 | 6 (0) | 20.8s |
| `aep-mcp` | 1/1 | 100.0% | 16,298 (15,259 / 513 / 526) | 6 | 6 (0) | 17.9s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `149` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 13,128 | +12,979 | 13,903 | 1,327 | 4 |
| `aepcli` | 9,576 | +9,427 | 0 | 958 | 6 |
| `aep-mcp` | 15,259 | +15,110 | 513 | 526 | 6 |

**Observations:**
- Lowest total tokens: `aepcli` (10,534); highest: `rest` (28,358, +169.2%).
- Tool-call round-trips (`aepcli`: 6 vs `rest`: 4) directly drive cache-token re-reads as the system prefix is resent each step.
