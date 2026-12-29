## AEP Modality Eval Report

- **Date**: `2026-12-29`
- **Model**: `default`
- **Harness**: `agy` (`1.6.5`)
- **Scenario**: `github-triage`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-29T22:14:44Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `native-rest` | 1/1 | 100.0% | 28,059 (24,609 / 39,659 / 3,450) | 2 | 11 (0) | 29.4s |
| `rest` | 1/1 | 100.0% | 44,098 (39,179 / 185,065 / 4,919) | 12 | 11 (0) | 58.8s |
| `aepcli` | 1/1 | 100.0% | 51,957 (46,935 / 202,284 / 5,022) | 14 | 11 (0) | 58.7s |
| `aep-mcp` | 1/1 | 100.0% | 39,270 (33,336 / 128,087 / 5,934) | 23 | 11 (0) | 55.1s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,881` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `native-rest` | 24,609 | +6,728 | 39,659 | 3,450 | 2 |
| `rest` | 39,179 | +21,298 | 185,065 | 4,919 | 12 |
| `aepcli` | 46,935 | +29,054 | 202,284 | 5,022 | 14 |
| `aep-mcp` | 33,336 | +15,455 | 128,087 | 5,934 | 23 |

**Observations:**
- Lowest total tokens: `native-rest` (28,059); highest: `aepcli` (51,957, +85.2%).
- Tool-call round-trips (`native-rest`: 2 vs `aepcli`: 14) directly drive cache-token re-reads as the system prefix is resent each step.
