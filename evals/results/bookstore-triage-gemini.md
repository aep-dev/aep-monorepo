## AEP Modality Eval Report

- **Date**: `2026-12-29`
- **Model**: `gemini-4-hydrogen`
- **Harness**: `gemini` (`interactions-v1`)
- **Scenario**: `bookstore-triage`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-29T21:28:50Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 99,441 (32,278 / 63,825 / 3,338) | 10 | 12 (0) | 41.3s |
| `aepcli` | 1/1 | 100.0% | 36,468 (21,399 / 12,507 / 2,562) | 10 | 12 (0) | 41.8s |
| `aep-mcp` | 1/1 | 100.0% | 40,163 (23,199 / 15,293 / 1,671) | 12 | 12 (0) | 29.7s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `149` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 32,278 | +32,129 | 63,825 | 3,338 | 10 |
| `aepcli` | 21,399 | +21,250 | 12,507 | 2,562 | 10 |
| `aep-mcp` | 23,199 | +23,050 | 15,293 | 1,671 | 12 |

**Observations:**
- Lowest total tokens: `aepcli` (36,468); highest: `rest` (99,441, +172.7%).
- Tool-call round-trips (`aepcli`: 10 vs `rest`: 10) directly drive cache-token re-reads as the system prefix is resent each step.
