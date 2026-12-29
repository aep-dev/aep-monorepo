## AEP Modality Eval Report

- **Date**: `2026-12-29`
- **Model**: `default`
- **Harness**: `agy` (`1.6.5`)
- **Scenario**: `forge-triage`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-29T23:17:36Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `native-rest` | 1/1 | 100.0% | 43,615 (39,483 / 149,898 / 4,132) | 6 | 11 (0) | 45.5s |
| `rest` | 1/1 | 100.0% | 40,551 (36,447 / 146,954 / 4,104) | 6 | 11 (0) | 44.5s |
| `aepcli` | 1/1 | 100.0% | 49,093 (42,738 / 186,875 / 6,355) | 14 | 11 (0) | 77.2s |
| `aep-mcp` | 1/1 | 100.0% | 41,114 (35,509 / 124,014 / 5,605) | 24 | 11 (0) | 52.6s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,894` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `native-rest` | 39,483 | +21,589 | 149,898 | 4,132 | 6 |
| `rest` | 36,447 | +18,553 | 146,954 | 4,104 | 6 |
| `aepcli` | 42,738 | +24,844 | 186,875 | 6,355 | 14 |
| `aep-mcp` | 35,509 | +17,615 | 124,014 | 5,605 | 24 |

**Observations:**
- Lowest total tokens: `rest` (40,551); highest: `aepcli` (49,093, +21.1%).
- Tool-call round-trips (`rest`: 6 vs `aepcli`: 14) directly drive cache-token re-reads as the system prefix is resent each step.
