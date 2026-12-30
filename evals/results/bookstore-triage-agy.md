## AEP Modality Eval Report

- **Date**: `2026-12-30`
- **Model**: `default`
- **Harness**: `agy` (`1.6.6`)
- **Scenario**: `bookstore-triage`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-30T17:50:33Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 48,307 (43,298 / 203,339 / 5,009) | 14 | 13 (0) | 59.0s |
| `aep-compact` | 1/1 | 100.0% | 35,442 (31,198 / 97,933 / 4,244) | 5 | 12 (0) | 39.8s |
| `aepcli` | 1/1 | 100.0% | 38,762 (34,257 / 119,590 / 4,505) | 9 | 12 (0) | 52.4s |
| `aep-mcp` | 1/1 | 100.0% | 47,958 (42,518 / 188,482 / 5,440) | 24 | 12 (0) | 83.7s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,882` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 43,298 | +25,416 | 203,339 | 5,009 | 14 |
| `aep-compact` | 31,198 | +13,316 | 97,933 | 4,244 | 5 |
| `aepcli` | 34,257 | +16,375 | 119,590 | 4,505 | 9 |
| `aep-mcp` | 42,518 | +24,636 | 188,482 | 5,440 | 24 |

**Observations:**
- Lowest total tokens: `aep-compact` (35,442); highest: `rest` (48,307, +36.3%).
- Tool-call round-trips (`aep-compact`: 5 vs `rest`: 14) directly drive cache-token re-reads as the system prefix is resent each step.

### Phase Token Breakdown

Per-phase token breakdown (`In / Cache / Out`, plus tool calls where applicable; aggregated across trials):

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,335 / 0 / 313 | 3,965 / 18,560 / 330 (2 calls) | 18,391 / 157,933 / 3,835 (12 calls) | 2,607 / 26,846 / 531 |
| `aep-compact` | 18,362 / 0 / 530 | 2,134 / 17,754 / 323 (1 calls) | 8,532 / 56,953 / 2,235 (4 calls) | 2,170 / 23,226 / 1,156 |
| `aepcli` | 18,398 / 0 / 652 | 2,069 / 17,747 / 361 (2 calls) | 11,170 / 78,403 / 3,083 (7 calls) | 2,620 / 23,440 / 409 |
| `aep-mcp` | 18,423 / 0 / 813 | 0 / 0 / 0 (6 calls) | 21,359 / 164,259 / 4,242 (18 calls) | 2,736 / 24,223 / 385 |
