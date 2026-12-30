## AEP Modality Eval Report

- **Date**: `2026-12-30`
- **Model**: `default`
- **Harness**: `agy` (`1.6.6`)
- **Scenario**: `book-crud`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-30T17:44:31Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 32,932 (30,442 / 76,836 / 2,490) | 4 | 6 (0) | 35.6s |
| `aep-compact` | 1/1 | 100.0% | 26,535 (24,766 / 33,468 / 1,769) | 2 | 6 (0) | 21.9s |
| `aepcli` | 1/1 | 100.0% | 32,603 (31,133 / 84,422 / 1,470) | 5 | 6 (0) | 25.5s |
| `aep-mcp` | 1/1 | 100.0% | 38,085 (36,275 / 125,522 / 1,810) | 11 | 6 (0) | 39.6s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,890` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 30,442 | +12,552 | 76,836 | 2,490 | 4 |
| `aep-compact` | 24,766 | +6,876 | 33,468 | 1,769 | 2 |
| `aepcli` | 31,133 | +13,243 | 84,422 | 1,470 | 5 |
| `aep-mcp` | 36,275 | +18,385 | 125,522 | 1,810 | 11 |

**Observations:**
- Lowest total tokens: `aep-compact` (26,535); highest: `aep-mcp` (38,085, +43.5%).
- Tool-call round-trips (`aep-compact`: 2 vs `aep-mcp`: 11) directly drive cache-token re-reads as the system prefix is resent each step.

### Phase Token Breakdown

Per-phase token breakdown (`In / Cache / Out`, plus tool calls where applicable; aggregated across trials):

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,161 / 0 / 231 | 5,274 / 37,055 / 683 (2 calls) | 3,144 / 19,342 / 933 (2 calls) | 3,863 / 20,439 / 643 |
| `aep-compact` | 18,185 / 0 / 212 | 3,484 / 15,710 / 1,074 (1 calls) | 0 / 0 / 0 (1 calls) | 3,097 / 17,758 / 483 |
| `aepcli` | 18,223 / 0 / 233 | 5,109 / 32,196 / 298 (2 calls) | 4,901 / 34,473 / 627 (3 calls) | 2,900 / 17,753 / 312 |
| `aep-mcp` | 18,218 / 0 / 744 | 3,930 / 15,795 / 264 (5 calls) | 11,908 / 90,831 / 528 (6 calls) | 2,219 / 18,896 / 274 |
