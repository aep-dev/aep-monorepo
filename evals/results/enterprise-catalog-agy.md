## AEP Modality Eval Report

- **Date**: `2026-12-31`
- **Model**: `default`
- **Harness**: `agy` (`1.6.7`)
- **Scenario**: `enterprise-catalog`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-31T04:57:55Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 30,710 (27,499 / 61,913 / 3,211) | 3 | 7 (0) | 34.1s |
| `aepcli` | 1/1 | 100.0% | 39,401 (36,449 / 110,234 / 2,952) | 6 | 8 (0) | 49.1s |
| `aep-mcp` | 0/1 | 90.0% | 53,213 (47,326 / 204,837 / 5,887) | 17 | 11 (4) | 76.4s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,995` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 27,499 | +9,504 | 61,913 | 3,211 | 3 |
| `aepcli` | 36,449 | +18,454 | 110,234 | 2,952 | 6 |
| `aep-mcp` | 47,326 | +29,331 | 204,837 | 5,887 | 17 |

**Observations:**
- Lowest total tokens: `rest` (30,710); highest: `aep-mcp` (53,213, +73.3%).
- Tool-call round-trips (`rest`: 3 vs `aep-mcp`: 17) directly drive cache-token re-reads as the system prefix is resent each step.
