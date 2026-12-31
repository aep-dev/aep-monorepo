## AEP Modality Eval Report

- **Date**: `2026-12-31`
- **Model**: `default`
- **Harness**: `agy` (`1.6.7`)
- **Scenario**: `aep-assertions`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-31T04:55:09Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 0/1 | 90.0% | 78,301 (71,600 / 189,299 / 6,701) | 9 | 10 (1) | 68.6s |
| `aepcli` | 0/1 | 43.0% | 104,696 (84,088 / 809,263 / 20,608) | 20 | 12 (1) | 211.4s |
| `aep-mcp` | 0/1 | 57.0% | 80,187 (59,239 / 434,510 / 20,948) | 34 | 16 (3) | 188.2s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,890` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 71,600 | +53,710 | 189,299 | 6,701 | 9 |
| `aepcli` | 84,088 | +66,198 | 809,263 | 20,608 | 20 |
| `aep-mcp` | 59,239 | +41,349 | 434,510 | 20,948 | 34 |

**Observations:**
- Lowest total tokens: `rest` (78,301); highest: `aepcli` (104,696, +33.7%).
- Tool-call round-trips (`rest`: 9 vs `aepcli`: 20) directly drive cache-token re-reads as the system prefix is resent each step.
