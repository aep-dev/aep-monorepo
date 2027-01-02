## AEP Modality Eval Report

- **Date**: `2026-12-30`
- **Model**: `default`
- **Harness**: `agy` (`1.6.6`)
- **Scenario**: `bookstore-nested`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-30T17:46:32Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 29,821 (27,936 / 56,606 / 1,885) | 3 | 7 (0) | 26.4s |
| `aep-compact` | 1/1 | 100.0% | 27,321 (25,411 / 33,438 / 1,910) | 2 | 7 (0) | 19.7s |
| `aepcli` | 1/1 | 100.0% | 27,500 (25,367 / 53,113 / 2,133) | 3 | 7 (0) | 25.9s |
| `aep-mcp` | 1/1 | 100.0% | 39,084 (37,001 / 148,858 / 2,083) | 12 | 7 (0) | 41.7s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,886` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 27,936 | +10,050 | 56,606 | 1,885 | 3 |
| `aep-compact` | 25,411 | +7,525 | 33,438 | 1,910 | 2 |
| `aepcli` | 25,367 | +7,481 | 53,113 | 2,133 | 3 |
| `aep-mcp` | 37,001 | +19,115 | 148,858 | 2,083 | 12 |

**Observations:**
- Lowest total tokens: `aep-compact` (27,321); highest: `aep-mcp` (39,084, +43.1%).
- Tool-call round-trips (`aep-compact`: 2 vs `aep-mcp`: 12) directly drive cache-token re-reads as the system prefix is resent each step.

### Phase Token Breakdown

Per-phase token breakdown (`In / Cache / Out`, plus tool calls where applicable; aggregated across trials):

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,215 / 0 / 152 | 6,000 / 36,484 / 1,267 (2 calls) | 0 / 0 / 0 (1 calls) | 3,721 / 20,122 / 466 |
| `aep-compact` | 18,218 / 0 / 213 | 3,709 / 15,695 / 1,117 (1 calls) | 0 / 0 / 0 (1 calls) | 3,484 / 17,743 / 580 |
| `aepcli` | 18,264 / 0 / 549 | 4,766 / 33,955 / 1,031 (2 calls) | 0 / 0 / 0 (1 calls) | 2,337 / 19,158 / 553 |
| `aep-mcp` | 18,284 / 0 / 658 | 2,076 / 17,861 / 341 (5 calls) | 14,406 / 111,475 / 760 (7 calls) | 2,235 / 19,522 / 324 |
